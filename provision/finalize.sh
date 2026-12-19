#!/usr/bin/env bash
# Cleans the builder VM before turning its disk into the reusable golden image.
set -euo pipefail
export LANG=C.UTF-8

# Remove the temporary cloud-init account and its sudo rules.
if id builder >/dev/null 2>&1; then
  userdel -r builder >/dev/null 2>&1 || userdel builder >/dev/null 2>&1 || true
fi
rm -f /etc/sudoers.d/90-cloud-init-users /etc/sudoers.d/builder
rm -rf /home/builder

# The golden image must not keep builder cloud-init state or host keys.
cloud-init clean --logs --seed --machine-id >/dev/null 2>&1 \
  || cloud-init clean --logs --seed >/dev/null 2>&1 || true
rm -f /etc/ssh/ssh_host_*
: > /etc/machine-id

# Unmount and remove the temporary ARTEX MCP installer ISO mount.
if mountpoint -q /opt/offbox-artex-mcp 2>/dev/null; then
  umount /opt/offbox-artex-mcp >/dev/null 2>&1 || true
fi
rm -rf /opt/offbox-artex-mcp

# Trim caches and logs to keep the template small and clean.
dnf clean all >/dev/null 2>&1 || true
rm -rf /var/cache/dnf/* /var/cache/PackageKit/* /root/.cache /home/builder \
       /var/tmp/* /tmp/msfinstall /root/.bash_history
journalctl --rotate >/dev/null 2>&1 || true
journalctl --vacuum-time=1s >/dev/null 2>&1 || true
truncate -s 0 /var/log/dnf.log /var/log/dnf.rpm.log 2>/dev/null || true

# Reset the default target to CLI; per-VM cloud-init switches GUI VMs.
systemctl set-default multi-user.target >/dev/null 2>&1 || true
systemctl disable lightdm >/dev/null 2>&1 || true
systemctl enable sshd qemu-guest-agent docker >/dev/null 2>&1 || true

sync
/bin/true
