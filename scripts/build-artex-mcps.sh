#!/usr/bin/env bash
# Build the ARTEX first-party MCP binaries from a local ARTEX checkout into
# offbox's build cache. No network fetch of ARTEX is performed.
set -euo pipefail

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
src="${1:-${OFFBOX_ARTEX_SRC:-}}"
out="${2:-${OFFBOX_ARTEX_MCP_DIR:-${repo_root}/.cache/artex-mcp}}"

if [ -z "${src}" ]; then
  echo "usage: $0 <ARTEX_SRC> [OUT_DIR]" >&2
  echo "  or set OFFBOX_ARTEX_SRC=/path/to/ARTEX" >&2
  exit 2
fi
if [ ! -d "${src}" ] || [ ! -f "${src}/go.mod" ]; then
  echo "ARTEX checkout not found or missing go.mod: ${src}" >&2
  exit 1
fi
src="$(cd -- "${src}" && pwd)"
if ! command -v go >/dev/null 2>&1; then
  echo "go is required to build the ARTEX MCP binaries" >&2
  exit 1
fi

mkdir -p "${out}"
export CGO_ENABLED=0
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
for bin in mcp-nmap mcp-netexec mcp-enum4linux; do
  if [ ! -d "${src}/cmd/${bin}" ]; then
    echo "missing ${src}/cmd/${bin}" >&2
    exit 1
  fi
  echo "[artex-mcps] building ${bin}"
  (cd "${src}" && go build -trimpath -ldflags "-s -w" -o "${out}/${bin}" "./cmd/${bin}")
  chmod 0755 "${out}/${bin}"
done
commit="$(git -C "${src}" rev-parse --short HEAD 2>/dev/null || echo unknown)"
printf 'artex: %s\n' "${commit}" > "${out}/artex-commit"
chmod 0644 "${out}/artex-commit"
echo "[artex-mcps] ready in ${out} (ARTEX ${commit})"
