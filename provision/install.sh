#!/usr/bin/env bash
# Provisioning script executed as root inside the builder VM.
# Installs the base toolset, languages, optional XFCE desktop and shell defaults.
set -euo pipefail

export LANG=C.UTF-8
export LC_ALL=C.UTF-8

log() { printf '[offbox-provision] %s\n' "$*"; }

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
  krb5-devel libxml2-devel libxslt-devel openssl-devel libffi-devel \
  openssh-server qemu-guest-agent spice-vdagent cloud-init \
  tor torsocks proxychains-ng hashcat pocl ocl-icd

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
EOF

# ---------------------------------------------------------------------------
# 2. Metasploit Framework (Rapid7 official RPM repository)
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
# 3. NetExec (isolated pipx environment, binaries in /usr/local/bin)
# ---------------------------------------------------------------------------
if ! command -v nxc >/dev/null 2>&1; then
  log "installing NetExec ${NETEXEC_REF}"
  nxc_ok=0
  for attempt in 1 2 3; do
    if PIPX_HOME=/opt/pipx PIPX_BIN_DIR=/usr/local/bin \
      pipx install "git+https://github.com/Pennyw0rth/NetExec@${NETEXEC_REF}"; then
      nxc_ok=1
      break
    fi
    log "NetExec install attempt ${attempt} failed; retrying..."
    sleep $((attempt * 3))
  done
  if [ "${nxc_ok}" -ne 1 ]; then
    log "failed to install NetExec after 3 attempts"
    exit 1
  fi
fi

# ---------------------------------------------------------------------------
# 4. ExploitDB + searchsploit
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
# 5. ProjectDiscovery suite + nuclei templates
# ---------------------------------------------------------------------------
log "installing ProjectDiscovery suite"
bash /opt/offbox-provision/install-projectdiscovery.sh

# ---------------------------------------------------------------------------
# 6. Shell defaults, motd, system services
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
         searchsploit (exploitdb), msfconsole (Metasploit), Go, C/C++, Python.
         Tor (SOCKS5 127.0.0.1:9050), torsocks, proxychains, hashcat.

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
  printf 'rockyou: %s\n' "18e28f9053a2449451e39a15210d168224a703d1"
  printf 'seclists: %s\n' "c1c46f91759826d6a5f67871525e662a2f3817e8"
} >> /etc/offbox/image-manifest.txt
chmod 0644 /etc/offbox/image-manifest.txt
log "packages and tools done"
