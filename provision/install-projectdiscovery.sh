#!/usr/bin/env bash
# Installs the ProjectDiscovery CLI suite from GitHub releases into /usr/local/bin
# and fetches the nuclei templates once.
set -euo pipefail

export LANG=C.UTF-8

# Use /var/tmp (disk) rather than /tmp, which is often a small tmpfs.
tmp_dir="$(mktemp -d /var/tmp/offbox-pd.XXXXXX)"
cleanup() { rm -rf "${tmp_dir}"; }
trap cleanup EXIT
mkdir -p /etc/offbox
touch /etc/offbox/image-manifest.txt

fetch() {
  local url="$1" out="$2" attempt
  for attempt in 1 2 3 4; do
    if curl -fsSL --retry 3 --retry-delay 2 --retry-all-errors -o "${out}" "${url}"; then
      return 0
    fi
    sleep $((attempt * 3))
  done
  return 1
}

# repo:binary-name (most binaries share the repo name; interactsh is the exception)
repos=(nuclei naabu httpx subfinder dnsx katana tlsx cdncheck notify mapcidr cloudlist shuffledns alterx asnmap proxify uncover interactsh)

for repo in "${repos[@]}"; do
  tool="${repo}"
  [ "${repo}" = "interactsh" ] && tool="interactsh-client"

  tag_url="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/projectdiscovery/${repo}/releases/latest")"
  tag="${tag_url##*/}"
  version="${tag#v}"

  archive="${tmp_dir}/${tool}.zip"
  url="https://github.com/projectdiscovery/${repo}/releases/download/${tag}/${tool}_${version}_linux_amd64.zip"
  printf '[projectdiscovery] %-18s %s\n' "${tool}" "${tag}"
  fetch "${url}" "${archive}"

  out_dir="${tmp_dir}/${tool}-out"
  rm -rf "${out_dir}"
  mkdir -p "${out_dir}"
  unzip -qo "${archive}" -d "${out_dir}"

  bin_path="$(find "${out_dir}" -maxdepth 3 -type f -name "${tool}" | head -n 1 || true)"
  if [ -z "${bin_path}" ]; then
    # Some archives name the binary without a matching filename pattern.
    bin_path="$(find "${out_dir}" -maxdepth 3 -type f -perm -u+x | head -n 1 || true)"
  fi
  if [ -z "${bin_path}" ]; then
    echo "[projectdiscovery] binary not found in archive for ${tool}" >&2
    exit 1
  fi
  install -m 0755 "${bin_path}" "/usr/local/bin/${tool}"
  printf 'projectdiscovery/%s: %s\n' "${tool}" "${tag}" >> /etc/offbox/image-manifest.txt
  rm -rf "${out_dir}" "${archive}"
done

if [ ! -d /opt/nuclei-templates/.git ]; then
  printf '[projectdiscovery] cloning nuclei-templates\n'
  clone_ok=0
  for attempt in 1 2 3 4; do
    rm -rf /opt/nuclei-templates
    if git -c http.version=HTTP/1.1 clone --depth 1 https://github.com/projectdiscovery/nuclei-templates.git /opt/nuclei-templates; then
      clone_ok=1
      break
    fi
    echo "[projectdiscovery] nuclei-templates clone attempt ${attempt} failed; retrying..." >&2
    sleep $((attempt * 3))
  done
  if [ "${clone_ok}" -ne 1 ]; then
    echo "[projectdiscovery] failed to clone nuclei-templates" >&2
    exit 1
  fi
  printf 'projectdiscovery/nuclei-templates: %s\n' "$(git -C /opt/nuclei-templates rev-parse --short HEAD 2>/dev/null || echo unknown)" >> /etc/offbox/image-manifest.txt
else
  printf '[projectdiscovery] nuclei-templates already present\n'
fi

/bin/true
