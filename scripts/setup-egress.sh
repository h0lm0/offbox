#!/usr/bin/env bash
# One-time root setup for offbox networking:
#  - installs the root egress helper + systemd timer
#  - allows a sudoers rule for the invoking user (no password for the helper only)
#  - configures firewalld so libvirt NAT works even when the host uses a
#    restrictive default zone, while nftables rules handle per-VM filtering
set -euo pipefail

if [ "${EUID}" -ne 0 ]; then
  echo "This script must be run with sudo: sudo $0" >&2
  exit 1
fi

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
target_user="${1:-${SUDO_USER:-}}"

if ! command -v nft >/dev/null 2>&1; then
  echo "[setup] nft (nftables) is required. Install the nftables package." >&2
  exit 1
fi

helper_src="${repo_root}/bin/offbox-net-helper"
if [ ! -x "${helper_src}" ]; then
  echo "bin/offbox-net-helper not found. Run first: make build" >&2
  exit 1
fi

echo "[setup] installing helper and systemd units"
install -d -m 0755 /usr/local/lib/offbox /etc/offbox /etc/offbox/egress
install -d -m 0700 /var/lib/offbox
install -m 0755 "${helper_src}" /usr/local/lib/offbox/offbox-net-helper
install -m 0644 "${repo_root}/systemd/offbox-egress-sync.service" /etc/systemd/system/offbox-egress-sync.service
install -m 0644 "${repo_root}/systemd/offbox-egress-sync.timer" /etc/systemd/system/offbox-egress-sync.timer

# Migrate/cleanup legacy pwnbox artifacts when renaming from the old project name.
if [ -f /etc/systemd/system/pwnbox-egress-sync.timer ] || [ -f /etc/systemd/system/pwnbox-egress-sync.service ]; then
  echo "[setup] cleaning legacy pwnbox systemd units"
  systemctl disable --now pwnbox-egress-sync.timer >/dev/null 2>&1 || true
  rm -f /etc/systemd/system/pwnbox-egress-sync.timer /etc/systemd/system/pwnbox-egress-sync.service
fi
rm -f /etc/sudoers.d/pwnbox-egress
rm -f /usr/local/lib/pwnbox/pwnbox-net-helper
if [ -d /etc/pwnbox/egress ]; then
  cp -n /etc/pwnbox/egress/*.json /etc/offbox/egress/ 2>/dev/null || true
fi
if [ -f /var/lib/pwnbox/dns-cache.json ] && [ ! -f /var/lib/offbox/dns-cache.json ]; then
  cp -n /var/lib/pwnbox/dns-cache.json /var/lib/offbox/dns-cache.json 2>/dev/null || true
fi
# Remove the legacy runtime rules file (new helper pipes rules to nft on stdin).
rm -f /run/offbox/egress.nft 2>/dev/null || true
rmdir /run/offbox 2>/dev/null || true

if [ -n "${target_user}" ] && id "${target_user}" >/dev/null 2>&1; then
  tmp_sudo="$(mktemp)"
  cat > "${tmp_sudo}" <<EOF
${target_user} ALL=(root) NOPASSWD: /usr/local/lib/offbox/offbox-net-helper
EOF
  chmod 0440 "${tmp_sudo}"
  if command -v visudo >/dev/null 2>&1; then
    visudo -cf "${tmp_sudo}" >/dev/null
  fi
  install -m 0440 -o root -g root "${tmp_sudo}" /etc/sudoers.d/offbox-egress
  rm -f "${tmp_sudo}"
  echo "[setup] sudoers: ${target_user} may run the helper without a password"
else
  echo "[setup] warning: target user not found (${target_user}); sudoers not installed" >&2
fi

echo "[setup] enabling IPv4 forwarding"
printf 'net.ipv4.ip_forward=1\n' > /etc/sysctl.d/90-offbox.conf
sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true

# Make sure the libvirt bridge exists before configuring firewalld so the
# permanent libvirt zone binding and policy dispatch match the real interface.
if ! ip link show virbr0 >/dev/null 2>&1; then
  if command -v virsh >/dev/null 2>&1; then
    virsh -c qemu:///system net-start default >/dev/null 2>&1 || true
  fi
fi

# Make the libvirt NAT network work with firewalld, even if the host default
# zone is restrictive (target DROP). Our nftables table drops restricted VMs
# earlier (priority -10), so only explicitly allowed VMs rely on this policy.
if command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
  echo "[setup] configuring firewalld (offbox-libvirt-out policy: libvirt -> ANY + masquerade)"
  # --get-policies prints a single space-separated line; use grep -w (not -x).
  if ! firewall-cmd --permanent --zone=libvirt --query-forward >/dev/null 2>&1; then
    firewall-cmd --permanent --zone=libvirt --add-forward >/dev/null
  fi
  # Persistent interface binding: without it, a firewalld reload may leave the
  # libvirt zone without virbr0 and the offbox-libvirt-out policy would be
  # generated without an ingress interface match.
  if ip link show virbr0 >/dev/null 2>&1; then
    if ! firewall-cmd --permanent --zone=libvirt --query-interface=virbr0 >/dev/null 2>&1; then
      firewall-cmd --permanent --zone=libvirt --add-interface=virbr0 >/dev/null
    fi
  fi
  # Remove the legacy policy from the previous project name if present.
  if firewall-cmd --permanent --get-policies 2>/dev/null | grep -qw 'pwnbox-libvirt-out'; then
    firewall-cmd --permanent --delete-policy=pwnbox-libvirt-out >/dev/null 2>&1 || true
  fi
  if ! firewall-cmd --permanent --get-policies 2>/dev/null | grep -qw 'offbox-libvirt-out'; then
    firewall-cmd --permanent --new-policy=offbox-libvirt-out >/dev/null
    firewall-cmd --permanent --policy=offbox-libvirt-out --set-target=ACCEPT >/dev/null
    firewall-cmd --permanent --policy=offbox-libvirt-out --add-ingress-zone=libvirt >/dev/null
    firewall-cmd --permanent --policy=offbox-libvirt-out --add-egress-zone=ANY >/dev/null
  fi
  # Masquerade is attached to the policy (ingress=libvirt, egress=ANY) so only
  # traffic coming from the libvirt bridge is NATed, regardless of the host's
  # default firewalld zone.
  if ! firewall-cmd --permanent --policy=offbox-libvirt-out --query-masquerade >/dev/null 2>&1; then
    firewall-cmd --permanent --policy=offbox-libvirt-out --add-masquerade >/dev/null
  fi
  # Always reload: this regenerates runtime policy dispatch rules for the
  # current interfaces/zones, even after fixing an earlier incomplete setup.
  firewall-cmd --reload >/dev/null
  # Re-attach the bridge if the default network is currently up.
  if ip link show virbr0 >/dev/null 2>&1; then
    firewall-cmd --zone=libvirt --change-interface=virbr0 >/dev/null 2>&1 || true
  fi
else
  echo "[setup] firewalld inactive/absent: libvirt NAT left as-is"
fi

# Docker sets the IPv4 FORWARD policy to DROP in its nft table "ip filter".
# Allow libvirt bridge traffic through Docker's supported DOCKER-USER chain
# (the helper also ensures these rules on every sync so they survive Docker
# restarts and host reboots).
docker_iptables=""
for ipt in iptables iptables-nft iptables-legacy; do
  if command -v "${ipt}" >/dev/null 2>&1 && "${ipt}" -w -S DOCKER-USER >/dev/null 2>&1; then
    docker_iptables="${ipt}"
    break
  fi
done
if [ -n "${docker_iptables}" ]; then
  echo "[setup] allowing libvirt bridge through Docker's FORWARD policy"
  "${docker_iptables}" -w -C DOCKER-USER -i virbr0 -j ACCEPT >/dev/null 2>&1 || \
    "${docker_iptables}" -w -I DOCKER-USER -i virbr0 -j ACCEPT >/dev/null
  "${docker_iptables}" -w -C DOCKER-USER -o virbr0 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT >/dev/null 2>&1 || \
    "${docker_iptables}" -w -I DOCKER-USER -o virbr0 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT >/dev/null
fi

echo "[setup] enabling DNS sync timer"
systemctl daemon-reload
systemctl enable --now offbox-egress-sync.timer
/usr/local/lib/offbox/offbox-net-helper sync
# Remove the legacy nftables table from the previous project name.
if command -v nft >/dev/null 2>&1; then
  nft delete table inet pwnbox 2>/dev/null || true
fi

touch /etc/offbox/.setup-ok
echo "[setup] done. Restricted network modes are available."
