#!/usr/bin/env bash
# Provisioning script executed as root inside the builder VM.
# Installs the base toolset, languages, optional XFCE desktop and shell defaults.
set -euo pipefail

export LANG=C.UTF-8
export LC_ALL=C.UTF-8

log() { printf '[offbox-provision] %s\n' "$*"; }

pipx_install() {
  local spec="$1" bin="${2:-}" attempt ok=0
  if [ -n "${bin}" ] && command -v "${bin}" >/dev/null 2>&1; then
    return 0
  fi
  for attempt in 1 2 3; do
    if PIPX_HOME=/opt/pipx PIPX_BIN_DIR=/usr/local/bin pipx install "${spec}"; then
      ok=1
      break
    fi
    log "pipx install ${spec} attempt ${attempt} failed; retrying..."
    sleep $((attempt * 3))
  done
  if [ "${ok}" -ne 1 ]; then
    log "failed to install ${spec}"
    exit 1
  fi
}

log "start $(date -Is)"

# ---------------------------------------------------------------------------
# 1. Base packages, languages, XFCE desktop (kept on the image but booted only
#    when a VM is created with --gui).
# ---------------------------------------------------------------------------
log "installing Fedora packages"
dnf -y --setopt=install_weak_deps=False install \
  @xfce-desktop lightdm lightdm-gtk firefox \
  nmap nmap-ncat \
  git curl wget unzip tar jq less vim-enhanced tmux bash-completion \
  file which procps-ng bind-utils whois iproute tcpdump socat openssl \
  ca-certificates iputils traceroute mtr \
  golang gcc gcc-c++ make cmake pkgconf-pkg-config \
  python3 python3-pip python3-devel pipx \
  krb5-devel libxml2-devel libxslt-devel openssl-devel libffi-devel redhat-rpm-config \
  readline-devel libyaml-devel zlib-devel \
  openssh-server qemu-guest-agent spice-vdagent cloud-init bubblewrap \
  tor torsocks proxychains-ng hashcat pocl ocl-icd \
  krb5-workstation samba-client samba-common-tools openldap-clients ruby ruby-devel \
  ffuf gobuster whatweb john hydra wireshark-cli net-snmp-utils

# Reproducibility pins for external archives/repositories.
NETEXEC_REF="v1.5.1"
SECLISTS_REF="c1c46f91759826d6a5f67871525e662a2f3817e8"
ROCKYOU_REF="18e28f9053a2449451e39a15210d168224a703d1"

mkdir -p /etc/offbox
cat > /etc/offbox/image-manifest.txt <<EOF
offbox golden image manifest
built: $(date -u +%Y-%m-%dT%H:%M:%SZ)
base: Fedora Cloud Base Generic 44-1.7 x86_64
netexec: ${NETEXEC_REF}
seclists: ${SECLISTS_REF}
rockyou: ${ROCKYOU_REF}
metasploit: rapid7-omnibus-installer
docker_repo: docker-ce-official
EOF

# ---------------------------------------------------------------------------
# 2. Docker Engine (official Docker CE repository for Fedora)
# ---------------------------------------------------------------------------
log "installing Docker Engine"
docker_repo_ok=0
for attempt in 1 2 3; do
  if curl -fsSL --retry 5 --retry-delay 3 --retry-all-errors \
    https://download.docker.com/linux/fedora/docker-ce.repo \
    -o /etc/yum.repos.d/docker-ce.repo; then
    docker_repo_ok=1
    break
  fi
  log "Docker CE repo download attempt ${attempt} failed; retrying..."
  sleep $((attempt * 3))
done
if [ "${docker_repo_ok}" -ne 1 ]; then
  log "failed to download the Docker CE repository"
  exit 1
fi
docker_ok=0
for attempt in 1 2 3; do
  if dnf -y --setopt=install_weak_deps=False install \
      docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin; then
    docker_ok=1
    break
  fi
  log "Docker Engine install attempt ${attempt} failed; retrying..."
  sleep $((attempt * 3))
done
if [ "${docker_ok}" -ne 1 ]; then
  log "failed to install Docker Engine"
  exit 1
fi
systemctl enable docker.service

# ---------------------------------------------------------------------------
# 3. Metasploit Framework (Rapid7 official RPM repository)
# ---------------------------------------------------------------------------
if ! command -v msfconsole >/dev/null 2>&1; then
  log "installing Metasploit Framework"
  curl -fsSL --retry 5 --retry-delay 3 --retry-all-errors \
    https://raw.githubusercontent.com/rapid7/metasploit-omnibus/master/config/templates/metasploit-framework-wrappers/msfupdate.erb \
    -o /tmp/msfinstall
  chmod 0755 /tmp/msfinstall
  msf_ok=0
  for attempt in 1 2 3; do
    if /tmp/msfinstall; then
      msf_ok=1
      break
    fi
    log "Metasploit installer attempt ${attempt} failed; retrying..."
    sleep $((attempt * 3))
  done
  rm -f /tmp/msfinstall
  if [ "${msf_ok}" -ne 1 ]; then
    log "failed to install Metasploit after 3 attempts"
    exit 1
  fi
fi

# ---------------------------------------------------------------------------
# 4. NetExec (isolated pipx environment, binaries in /usr/local/bin)
# ---------------------------------------------------------------------------
if ! command -v nxc >/dev/null 2>&1; then
  log "installing NetExec ${NETEXEC_REF}"
  # v1.5.1 pins certipy-ad to a git URL, but the fork's package metadata was
  # renamed upstream to certipy-nxc; modern pip rejects the name mismatch.
  # Build from the pinned commit locally with the requirement renamed to match
  # the fork's metadata so pip can resolve it with NetExec's impacket version.
  netexec_src="/var/tmp/offbox-netexec-src"
  nxc_ok=0
  for attempt in 1 2 3; do
    rm -rf "${netexec_src}"
    if git -c http.version=HTTP/1.1 clone --depth 1 --branch "${NETEXEC_REF}" \
        https://github.com/Pennyw0rth/NetExec "${netexec_src}"; then
      sed -i -E 's#"certipy-ad @ git\+https://github\.com/Pennyw0rth/Certipy"#"certipy-nxc @ git+https://github.com/Pennyw0rth/Certipy"#g' "${netexec_src}/pyproject.toml"
      if PIPX_HOME=/opt/pipx PIPX_BIN_DIR=/usr/local/bin pipx install "${netexec_src}"; then
        nxc_ok=1
        break
      fi
    fi
    log "NetExec install attempt ${attempt} failed; retrying..."
    sleep $((attempt * 3))
  done
  rm -rf "${netexec_src}"
  if [ "${nxc_ok}" -ne 1 ]; then
    log "failed to install NetExec after 3 attempts"
    exit 1
  fi
fi

# Additional ARTEX-relevant tooling (AD, web, network, cracking). These are
# installed in the golden image so a fresh offbox VM is usable immediately as an
# ARTEX remote worker without a runtime `offbox tools add` step.
log "installing Impacket, Certipy, enum4linux-ng, sqlmap, mitm6 and BloodHound"
pipx_install impacket impacket-secretsdump
pipx_install certipy-ad certipy
pipx_install "git+https://github.com/cddmp/enum4linux-ng.git" enum4linux-ng
pipx_install sqlmap sqlmap
pipx_install mitm6 mitm6
pipx_install bloodhound bloodhound-python
if ! command -v evil-winrm >/dev/null 2>&1; then
  gem_ok=0
  for attempt in 1 2 3; do
    if gem install --no-document evil-winrm; then
      gem_ok=1
      break
    fi
    log "evil-winrm gem install attempt ${attempt} failed; retrying..."
    sleep $((attempt * 3))
  done
  if [ "${gem_ok}" -ne 1 ]; then
    log "failed to install evil-winrm"
    exit 1
  fi
fi

# ---------------------------------------------------------------------------
# 5. ExploitDB + searchsploit
# ---------------------------------------------------------------------------
if [ ! -f /opt/exploitdb/files_exploits.csv ]; then
  log "installing ExploitDB"
  clone_ok=0
  for attempt in 1 2 3 4; do
    rm -rf /opt/exploitdb
    if git -c http.version=HTTP/1.1 clone --depth 1 \
      https://gitlab.com/exploit-database/exploitdb.git /opt/exploitdb; then
      clone_ok=1
      break
    fi
    log "ExploitDB clone attempt ${attempt} failed; retrying..."
    sleep 5
  done
  if [ "${clone_ok}" -ne 1 ]; then
    log "failed to clone ExploitDB after 4 attempts"
    exit 1
  fi
fi

cat > /etc/searchsploit_rc <<'EOF'
##-- Program Settings
progname="$( basename "$0" )"

##-- Exploits
files_array+=("files_exploits.csv")
path_array+=("/opt/exploitdb")
name_array+=("Exploit")
git_array+=("https://gitlab.com/exploit-database/exploitdb.git")
package_array+=("exploitdb")

##-- Shellcodes
files_array+=("files_shellcodes.csv")
path_array+=("/opt/exploitdb")
name_array+=("Shellcode")
git_array+=("https://gitlab.com/exploit-database/exploitdb.git")
package_array+=("exploitdb")
EOF
chmod 0644 /etc/searchsploit_rc
ln -sf /opt/exploitdb/searchsploit /usr/local/bin/searchsploit
chmod 0755 /opt/exploitdb/searchsploit

# ---------------------------------------------------------------------------
# 6. ProjectDiscovery suite + nuclei templates
# ---------------------------------------------------------------------------
log "installing ProjectDiscovery suite"
bash /opt/offbox-provision/install-projectdiscovery.sh

# ---------------------------------------------------------------------------
# 6b. ARTEX worker integration: first-party MCP binaries + shared group
# ---------------------------------------------------------------------------
log "creating artex-worker group and installing ARTEX MCP binaries"
getent group 10001 >/dev/null 2>&1 || groupadd -g 10001 artex-worker
if [ -d /opt/offbox-artex-mcp ]; then
  for b in mcp-nmap mcp-netexec mcp-enum4linux; do
    if [ -f "/opt/offbox-artex-mcp/${b}" ]; then
      install -o root -g root -m 0755 "/opt/offbox-artex-mcp/${b}" "/usr/local/bin/${b}"
      log "installed /usr/local/bin/${b}"
    else
      log "warning: /opt/offbox-artex-mcp/${b} not present in builder media"
    fi
  done
else
  log "warning: /opt/offbox-artex-mcp not mounted; building without ARTEX MCP binaries"
fi

# ---------------------------------------------------------------------------
# 7. Shell defaults, motd, system services
# ---------------------------------------------------------------------------
cat > /etc/profile.d/offbox.sh <<'EOF'
# offbox defaults
case ":$PATH:" in
  *":$HOME/.local/bin:"*) ;;
  *) export PATH="$HOME/.local/bin:$PATH" ;;
esac
case ":$PATH:" in
  *":/usr/local/go/bin:"*) ;;
  *) export PATH="$PATH:/usr/local/go/bin" ;;
esac
export GOPATH="${GOPATH:-$HOME/go}"
case ":$PATH:" in
  *":$GOPATH/bin:"*) ;;
  *) export PATH="$PATH:$GOPATH/bin" ;;
esac
EOF
chmod 0644 /etc/profile.d/offbox.sh

# ---------------------------------------------------------------------------
# Wordlists: SecLists + rockyou
# ---------------------------------------------------------------------------
log "installing SecLists wordlists"
if [ ! -d /opt/SecLists/Discovery ]; then
  rm -rf /opt/SecLists
  mkdir -p /opt/SecLists
  curl -fsSL --retry 5 --retry-delay 3 --retry-all-errors \
    "https://github.com/danielmiessler/SecLists/archive/${SECLISTS_REF}.tar.gz" \
    | tar -xz --strip-components=1 -C /opt/SecLists
fi
ln -sfn /opt/SecLists /usr/share/seclists
mkdir -p /usr/share/wordlists
ln -sfn /opt/SecLists /usr/share/wordlists/SecLists
ln -sfn /opt/SecLists /usr/share/wordlists/seclists

log "installing rockyou wordlist"
mkdir -p /usr/share/wordlists
if [ ! -s /usr/share/wordlists/rockyou.txt ]; then
  tmp_rockyou="/var/tmp/rockyou.txt.gz"
  curl -fsSL --retry 5 --retry-delay 3 --retry-all-errors \
    "https://gitlab.com/kalilinux/packages/wordlists/-/raw/${ROCKYOU_REF}/rockyou.txt.gz" \
    -o "${tmp_rockyou}"
  gzip -t "${tmp_rockyou}"
  gzip -dc "${tmp_rockyou}" > /usr/share/wordlists/rockyou.txt
  rm -f "${tmp_rockyou}"
fi
chmod 0644 /usr/share/wordlists/rockyou.txt

# ---------------------------------------------------------------------------
# Tor + torsocks + proxychains
# ---------------------------------------------------------------------------
mkdir -p /etc/tor/torrc.d
cat > /etc/tor/torrc.d/10-offbox.conf <<'EOF'
# offbox: local SOCKS5 proxy for torsocks and proxychains
SocksPort 127.0.0.1:9050
EOF
chmod 0644 /etc/tor/torrc.d/10-offbox.conf
if [ -f /etc/proxychains.conf ]; then
  sed -i -E 's/^[[:space:]]*socks4[[:space:]]+127\.0\.0\.1[[:space:]]+9050[[:space:]]*$/socks5 127.0.0.1 9050/' /etc/proxychains.conf
fi
systemctl enable tor.service

cat > /etc/motd <<'EOF'

  offbox — disposable pentest VM (Fedora/KVM)

  Tools: nmap, netexec (nxc), nuclei, naabu, httpx, subfinder, katana,
         tlsx, dnsx, cdncheck, notify, mapcidr, cloudlist, shuffledns,
         alterx, asnmap, proxify, uncover, interactsh-client,
         searchsploit (exploitdb), msfconsole (Metasploit), Go, C/C++, Python,
         Impacket, Certipy, enum4linux-ng, BloodHound, evil-winrm, ffuf, gobuster,
         whatweb, sqlmap, mitm6, john, hydra, tshark, snmp tools,
         ARTEX MCPs (mcp-nmap, mcp-netexec, mcp-enum4linux).
         Tor (SOCKS5 127.0.0.1:9050), torsocks, proxychains, hashcat,
         Docker Engine (docker, docker compose, docker buildx).

  Wordlists: /usr/share/wordlists/rockyou.txt, /usr/share/seclists (SecLists)
  Nuclei templates: /opt/nuclei-templates (or ~/nuclei-templates)
  Tool documentation: /opt/exploitdb, /usr/share/doc

EOF
chmod 0644 /etc/motd

# Ensure a sane default target; GUI VMs switch to graphical at first boot.
systemctl set-default multi-user.target
systemctl disable lightdm >/dev/null 2>&1 || true
systemctl enable qemu-guest-agent.service
systemctl enable sshd.service
systemctl enable spice-vdagentd.service >/dev/null 2>&1 || true

# A skeleton symlink for new users created by cloud-init.
mkdir -p /etc/skel
ln -sfn /opt/nuclei-templates /etc/skel/nuclei-templates
ln -sfn /opt/nuclei-templates /root/nuclei-templates
mkdir -p /root/.config/nuclei
cat > /root/.config/nuclei/config.yaml <<'EOF'
templates: /opt/nuclei-templates
disable-update-check: true
EOF
mkdir -p /etc/skel/.config/nuclei
cat > /etc/skel/.config/nuclei/config.yaml <<'EOF'
templates: /opt/nuclei-templates
disable-update-check: true
EOF

# Record tool versions available in the image for reproducibility/audits.
{
  printf 'go: %s\n' "$(go version 2>/dev/null || echo unknown)"
  printf 'python: %s\n' "$(python3 --version 2>&1 || echo unknown)"
  printf 'hashcat: %s\n' "$(hashcat --version 2>/dev/null | head -n 1 || echo unknown)"
  printf 'nmap: %s\n' "$(nmap --version 2>/dev/null | head -n 1 || echo unknown)"
  printf 'nxc: %s\n' "$(nxc --version 2>/dev/null | head -n 1 || echo unknown)"
  printf 'docker: %s\n' "$(docker --version 2>/dev/null | head -n 1 || echo unknown)"
  printf 'docker-compose: %s\n' "$(docker compose version 2>/dev/null | head -n 1 || echo unknown)"
  printf 'rockyou: %s\n' "18e28f9053a2449451e39a15210d168224a703d1"
  printf 'seclists: %s\n' "c1c46f91759826d6a5f67871525e662a2f3817e8"
  if [ -f /opt/offbox-artex-mcp/artex-commit ]; then cat /opt/offbox-artex-mcp/artex-commit; fi
  for b in mcp-nmap mcp-netexec mcp-enum4linux; do
    if [ -x "/usr/local/bin/${b}" ]; then
      printf '%s: sha256=%s\n' "${b}" "$(sha256sum "/usr/local/bin/${b}" | awk '{print $1}')"
    fi
  done
} >> /etc/offbox/image-manifest.txt
chmod 0644 /etc/offbox/image-manifest.txt
log "packages and tools done"
