#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cache_dir="${repo_root}/.cache"
image_name="Fedora-Cloud-Base-Generic-44-1.7.x86_64.qcow2"
image_path="${cache_dir}/${image_name}"
image_url="https://download.fedoraproject.org/pub/fedora/linux/releases/44/Cloud/x86_64/images/${image_name}"
expected_sha256="28680fe5b371a5a82ebf43a31926e086a168e59949d03969c5093e7071f90b7f"

mkdir -p "${cache_dir}"

if [[ ! -f "${image_path}" ]]; then
  partial_path="${image_path}.partial"
  trap 'rm -f "${partial_path}"' EXIT
  curl --fail --location --retry 3 "${image_url}" --output "${partial_path}"
  printf '%s  %s\n' "${expected_sha256}" "${partial_path}" | sha256sum --check --status
  mv "${partial_path}" "${image_path}"
  trap - EXIT
fi

printf '%s  %s\n' "${expected_sha256}" "${image_path}" | sha256sum --check
