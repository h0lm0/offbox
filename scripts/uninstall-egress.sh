#!/usr/bin/env bash
# Remove offbox host network integration while preserving VM state/images.
set -euo pipefail
if [ "${EUID}" -ne 0 ]; then
  echo "This script must be run with sudo: sudo $0" >&2
  exit 1
fi
echo "[uninstall] disabling offbox egress timer/helper"
if command -v systemctl >/dev/null 2>&1; then
  systemctl disable --now offbox-egress-sync.timer >/dev/null 2>&1 || true
  systemctl stop offbox-egress-sync.service >/dev/null 2>&1 || true
fi
rm -f /etc/systemd/system/offbox-egress-sync.timer /etc/systemd/system/offbox-egress-sync.service
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload >/dev/null 2>&1 || true
fi
if command -v nft >/dev/null 2>&1; then
  if nft list chain ip libvirt_network guest_input >/dev/null 2>&1; then
    handle="$(nft -a list chain ip libvirt_network guest_input 2>/dev/null | awk '/offbox-docker-in/ {for (i=1;i<=NF;i++) if ($i=="#") {print $(i+2); exit}}')"
    if [ -n "${handle}" ]; then
      nft delete rule ip libvirt_network guest_input handle "${handle}" >/dev/null 2>&1 || true
    fi
  fi
  nft delete table inet offbox 2>/dev/null || true
fi
for ipt in iptables iptables-nft iptables-legacy; do
  if command -v "${ipt}" >/dev/null 2>&1 && "${ipt}" -w -S DOCKER-USER >/dev/null 2>&1; then
    "${ipt}" -w -D DOCKER-USER -i virbr0 -j ACCEPT >/dev/null 2>&1 || true
    "${ipt}" -w -D DOCKER-USER -o virbr0 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT >/dev/null 2>&1 || true
  fi
done
if command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
  if firewall-cmd --permanent --get-policies 2>/dev/null | grep -qw 'offbox-libvirt-out'; then
    firewall-cmd --permanent --delete-policy=offbox-libvirt-out >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
  fi
fi
rm -f /usr/local/lib/offbox/offbox-net-helper /etc/sudoers.d/offbox-egress
rm -f /etc/sysctl.d/90-offbox.conf
rm -rf /etc/offbox /var/lib/offbox /run/offbox
echo "[uninstall] offbox host helpers removed (VM state, images and volumes preserved)"
