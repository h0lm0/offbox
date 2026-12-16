#!/usr/bin/env bash
# Entry point executed by cloud-init inside the builder VM.
set -uo pipefail
mkdir -p /var/lib/offbox
log=/var/log/offbox-provision.log
rc=0
bash /opt/offbox-provision/install.sh >>"${log}" 2>&1 || rc=$?
if [ "${rc}" -eq 0 ]; then
  bash /opt/offbox-provision/finalize.sh >>"${log}" 2>&1 || rc=$?
fi
printf '%s\n' "${rc}" > /var/lib/offbox/provision.status
printf '[offbox-run] finished rc=%s at %s\n' "${rc}" "$(date -Is)" >>"${log}"
sync
exec systemctl poweroff --no-block
