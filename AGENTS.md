# AGENTS.md — offbox

Guidance for AI coding agents working in this repository.

## Language and style

- Keep **all** project text, user-facing messages, docs, comments and commit
  subjects in **English** (the tool previously used French; do not reintroduce
  French strings).
- Keep CLI/TUI output terse and aligned; user-facing errors are prefixed `[!]`
  by the CLI entry point, success/progress lines use `[+]`.
- Use Go standard library where reasonable. Current direct Go dependencies:
  Cobra, Bubble Tea, Lipgloss.
- Run `gofmt` on Go files (`make fmt`).
- Do not commit secrets or local state: `.state/` contains the generated
  project SSH key and VM state; `.cache/` contains large qcow2 images; `bin/`
  contains built binaries. All are gitignored.

## Project layout

- `cmd/offbox/` — Cobra CLI + TUI entry point (delegates to `internal/cli`).
- `cmd/offbox-net-helper/` — root helper binary installed as
  `/usr/local/lib/offbox/offbox-net-helper`.
- `internal/cli/` — Cobra commands (`root.go`, `vm.go`, `net.go`, `extra.go`,
  `features.go`, `artex.go`), dynamic completions.
- `internal/core/` — VM lifecycle, state JSON, cloud-init seed, libvirt XML,
  volumes (virtiofs), builder (`build.go`), host checks, base image versioning
  (`base.go`), clone/snapshots/export-import (`clone.go`, `snapshot.go`,
  `transfer.go`), tool profiles (`tools.go`), selftest (`selftest.go`), host
  deps/uninstall (`host.go`).
- `internal/egress/` — shared egress config validation, DNS cache, atomic
  nftables rendering and helper RPC (used by CLI and root helper).
- `internal/tui/` — Bubble Tea tabbed dashboard (`styles.go`, `actions.go`,
  `tui.go`, `view.go`); calls `internal/core`.
- `internal/version/` — build metadata injected through `-ldflags`.
- `provision/` — scripts embedded into the temporary builder VM by `build`.
- `scripts/setup-egress.sh` — one-time `sudo` setup (installs Go helper,
  sudoers drop-in, systemd timer, firewalld policy + persistent `virbr0`).
- `scripts/uninstall-egress.sh` — removes host helper/timer/sudoers/firewalld
  policy/Docker forwarding rules/libvirt Docker rule while preserving
  `.cache`/`.state`.
- `scripts/build-artex-mcps.sh` — builds ARTEX first-party MCP binaries from a
  local checkout into `.cache/artex-mcp` (no ARTEX network fetch).
- `scripts/download-fedora-image.sh` — pinned Fedora Cloud qcow2 download.
- `systemd/` — `offbox-egress-sync.{service,timer}`.
- `legacy/` — archived Terraform POC, Python helper, old keys. Do not build on
  it or reference it from active code.
- `docs/` — user guides split by topic (`installation`, `usage`, `networking`,
  `storage`, `images`, `tools`, `development`, `troubleshooting`) plus
  `docs/assets/logo.png`. Keep README as a concise landing page linking to the
  guides; update the docs index when adding a guide.

## Build and test

```bash
make build         # builds bin/offbox and bin/offbox-net-helper
make test          # go test ./...
make vet
make fmt
make completions   # regenerate fish/bash/zsh completions from the Cobra tree
make docker-image  # build docker/Dockerfile as offbox-builder:local
make golden-image  # rebuild the golden VM image via the Docker build image
```

The repo is not a git checkout in some environments; `-buildvcs=false` is set
in the Makefile and wrapper to avoid Go VCS stamping errors. Keep that flag.

`./offbox` is a small wrapper that execs `bin/offbox` and auto-builds both
binaries if `bin/offbox` is missing. It resolves symlinks via a `readlink` loop
so `~/.local/bin/offbox -> <repo>/offbox` works when invoked from any cwd; keep
that resolution logic intact.

When adding/changing CLI commands, flags or positional arguments, update
`ValidArgsFunction` helpers (`internal/cli/completion.go`, `features.go`,
`net.go`) and regenerate `completions/offbox.fish`, `completions/offbox.bash`
and `completions/_offbox` with `make completions`. Builds inject
`VERSION`/`COMMIT`/`DATE` into `internal/version` via ldflags.

## Key invariants

- **Root helper path is fixed**: `/usr/local/lib/offbox/offbox-net-helper`,
  referenced by sudoers and systemd. The CLI calls it via `sudo -n` (with an
  interactive fallback) and exchanges JSON on stdin.
- **nft invocation**: the helper pipes the ruleset to `nft -f -` on stdin and
  never writes a rules file under `/run` passed to `nft`. Passing a file path
  triggers SELinux `nft_t` `getattr` alerts on `/run/offbox/egress.nft`.
- **nftables table**: `inet offbox`. The rendered ruleset always atomically
  replaces the table (`table ...` / `delete table ...` / table block) and
  includes:
  - `forward` chain priority `-10` dropping per-MAC traffic for `restricted`/
    `none` VMs, accepting only allowed IPv4 sets;
  - `postrouting` NAT chain (`ip saddr 192.168.122.0/24 oifname != "virbr0"
    masquerade`) so NAT does not depend solely on firewalld.
- **firewalld setup**: `scripts/setup-egress.sh` must keep `virbr0` as a
  permanent interface in zone `libvirt` and the `offbox-libvirt-out` policy
  (ingress `libvirt`, egress `ANY`, ACCEPT + masquerade); without the
  persistent binding, reloads regenerate policy rules without an interface
  match and VM forwarding breaks. `firewall-cmd --permanent --get-policies`
  prints a single space-separated line, so use `grep -qw` (not `grep -qx`) when
  checking policy names; always run `firewall-cmd --reload` on setup so runtime
  policy dispatch is regenerated for the current interfaces/zones. The script
  also migrates/cleans legacy units, sudoers, firewalld policy and the old
  nftables table from the previous project name.
- **Docker FORWARD policy**: Docker creates nft table `ip filter` with chain
  `FORWARD` policy `drop`; even if firewalld and libvirt's `ip libvirt_network`
  accept, Docker drops VM forwarding. The helper (`ensureDockerForwardRules`)
  and `setup-egress.sh` add idempotent rules to `DOCKER-USER`:
  `-i virbr0 -j ACCEPT` and `-o virbr0 -m conntrack --ctstate
  RELATED,ESTABLISHED -j ACCEPT`. Both auto-detect `iptables`, `iptables-nft`,
  `iptables-legacy` (Debian/Docker may expose either backend). The timer
  re-applies them because Docker recreates its chains on restart/reboot. Do not
  remove this without checking `nft list table ip filter`.
- **Root/state resolution**: `core.Init` prefers an explicit `OFFBOX_ROOT`,
  then a checkout/data directory containing `provision/`, then
  `PREFIX/share/offbox` for an installed `PREFIX/bin/offbox`. Checkouts use
  `Root/.state` and `Root/.cache`; installed layouts use user XDG state/cache
  directories (`OFFBOX_STATE_DIR`/`OFFBOX_CACHE_DIR` override both). Keep
  `make install` copying the runtime data directory in sync with this lookup.
- **Distro portability**: active CLI/setup/helper code must stay
  distro-agnostic (no Fedora-only paths/commands outside the guest provisioning
  scripts). ISO generation falls back across `genisoimage`, `xorriso -as
  mkisofs`, and `mkisofs` (`isoCommand` in `internal/core/cloudinit.go`).
  `setup-egress.sh` requires `nft` and handles missing firewalld/visudo. Go
  binaries are built with `CGO_ENABLED=0` (static) in Makefile/wrapper and
  Dockerfile. Keep per-distro package documentation (Fedora, Debian/Ubuntu,
  Arch, openSUSE) in README in sync with `offbox check`.
- **Network modes**: `allow` (no helper config; deletes stale config),
  `restricted` (domains + IP/CIDR allowlist, DNS cache refreshed by timer),
  `none` (all routed egress dropped). Configs are stored in
  `/etc/offbox/egress/<vm>.json` by the helper. Domains are IPv4-only and
  normalized; never interpolate unvalidated input into nft rules.
- **State**: `.state/vms/<name>.json` (`core.Meta`, including `base_image` and
  optional `console_password`, written mode `0600` when a password is set) +
  `.state/vms/<name>/` (`disk.qcow2` overlay, `seed.iso`, `domain.xml`,
  `user-data`, `meta-data`). `.state/keys/id_ed25519` is the project SSH key
  injected into each VM. `.state/volumes/<name>/` holds named volumes.
  `.state/` (keys, VM state, volumes) is local and must not be committed.
- **Golden image versioning**: `build` writes
  `.cache/offbox-base-<sha256-prefix>.qcow2` and atomically updates
  `.cache/offbox-base.current`. VMs record `base_image` and overlays use
  `BaseImageForMeta`; both host and container builds must keep this flow.
  Legacy `.cache/offbox-base.qcow2` is still accepted when `base_image` is
  empty. `reset`/`clone --fresh` use the current image. `gc`/`prune` removes
  only unreferenced non-current images, temp files and `.state/build/`;
  referenced images must never be deleted. `destroy` deletes VM
  state/disk/egress config but **never** named volumes or bind-mounted host
  folders.
- **Clone/snapshots/transfer**: `clone` copies a stopped overlay and new
  MAC/UUID (or fresh disk); snapshots use `qemu-img snapshot` on the stopped
  overlay; `export`/`import` archives use manifest format `offbox-vm-v1` and
  `qemu-img rebase -u` to the local base image; named volume archives use
  `offbox-volume-v1`. Import must validate archive paths (no traversal) and
  require the matching base image; volume contents are never included in VM
  archives.
- **Tool profiles**: `offbox tools add` runs static profile definitions
  (validated Fedora package names + pipx packages + fixed root commands) in a
  running VM over SSH. Never interpolate arbitrary user input into remote
  shell scripts without validation/quoting.
- **Host deps/uninstall**: `offbox deps` detects `os-release` families
  (fedora, debian/ubuntu, arch, suse) and runs the matching package manager
  via sudo; `offbox uninstall` calls `scripts/uninstall-egress.sh`. Keep
  `offbox check` and README package lists in sync with `DetectDistro`.
- **ARTEX integration**: `.state/artex.json` stores only local paths (ARTEX
  root, data dir, `keys/worker.pub`) and no secret. `offbox artex setup` builds
  `mcp-nmap`/`mcp-netexec`/`mcp-enum4linux` into `.cache/artex-mcp` from the
  local ARTEX checkout; `build` embeds `mcp-*` + `artex-commit` as a secondary
  ISO (`-volid offbox_artex`), provisioning installs them and records hashes in
  `/etc/offbox/image-manifest.txt`, and finalize unmounts/removes
  `/opt/offbox-artex-mcp`. `offbox new/create --artex` records `Meta.Artex`,
  appends `<ARTEX>/data:/app/data:rw`, injects only `keys/worker.pub` into
  cloud-init, and `StartVM` runs `prepareArtexWorker` (group GID 10001,
  `/app/data` check, MCP binary sync from cache for older images). Never bake
  a private key into the image or VM.
- **Direct container-to-VM networking**: the libvirt nftables backend rejects
  new forwarded traffic to `virbr0` in `ip libvirt_network`/`guest_input`;
  the root helper's `ensureLibvirtDockerForwardRules` inserts an idempotent
  `accept` rule for `172.16.0.0/12 -> 192.168.122.0/24` with comment
  `offbox-docker-in` on every sync (timer re-applies after libvirt recreates
  its table). `uninstall-egress.sh` removes the rule by handle.
- **Volumes**: virtiofs (`<filesystem type='mount' accessmode='passthrough'>`
  with `<driver type='virtiofs'/>` and tag `offboxN`), requires
  `<memoryBacking><source type='memfd'/><access mode='shared'/></memoryBacking>`
  in domain XML. Read-only uses libvirt `<readonly/>` (virtiofsd `--readonly`).
  Cloud-init mounts them and writes `/etc/fstab` + modules-load config.
- **Cloud-init**: per-VM user-data creates user `pwn` (password locked unless
  `--console-password` is set, passwordless sudo), injects SSH keys, sets
  `ssh_deletekeys: true`, configures CLI (`multi-user.target`) or GUI
  (`graphical.target`, LightDM autologin, user session `xfce`), writes the
  per-VM keyboard layout (`Meta.Keymap`, default `fr`) to `/etc/vconsole.conf`
  and `/etc/X11/xorg.conf.d/00-keyboard.conf`, disables the XFCE screensaver,
  lock screen and LightDM user switching on GUI VMs (the default user has a
  locked password, so locking would make the desktop unrecoverable), adds the
  user to group `docker` when present, installs virtiofs modules-load config
  and mounts/fstab volumes.
  Host-side `wait_for_ssh` waits for SSH then `cloud-init status --wait`. With
  `--console-password`, SSH stays `PasswordAuthentication no`; only the
  console gets a password. Store that state file mode `0600`.
- **GUI**: libvirt SPICE on `127.0.0.1` with QXL video, spicevmc channel and USB
  tablet; CLI domains have no graphics device. `gui` launches `spicy` (or
  `remote-viewer`/`virt-viewer`) with `--uri`/`--connect`.
- **SSH**: `ssh -i .state/keys/id_ed25519 -o IdentitiesOnly=yes -o
  UserKnownHostsFile=/dev/null -o StrictHostKeyChecking=no -o LogLevel=ERROR
  pwn@<ip>`; batch mode for readiness checks. Exit codes from interactive
  ssh/console are propagated via `cli.ExitError` without extra noise.
- **TUI** is a btop-style dashboard (colored framed panels, menu/header bar,
  live clock, rounded modal forms) with tabs (VMs, Volumes, Images, Host) and a
  details pane, full create form (CLI/GUI, keymap, network modes with
  domain/IP allowlists, resources, volumes, console password), network-policy
  editor (`m`: allow/restricted/none + allowlists via `core.SetNet`), volume
  create/delete/attach/detach, clone, snapshots, base-image GC, host checks,
  live host telemetry (CPU total/per-core + area history graph, RAM/swap/cache,
  disks, load/uptime, network counters, process count) and help overlay. SSH
  and console use `tea.ExecProcess` so the terminal is suspended/restored; the
  SPICE viewer (`G`) is launched detached in the background so the TUI keeps
  its terminal and stays interactive. Destructive actions require
  confirmation. Keep keybindings documented in README and TUI help in sync
  when adding actions.

## Provisioning / golden image

- `provision/install.sh` runs as root in the builder VM: Fedora packages
  (XFCE group, nmap, Go, gcc/g++, Python, pipx, qemu-guest-agent,
  spice-vdagent, tor/torsocks/proxychains-ng, hashcat/pocl/ocl-icd), Docker CE
  from the official Docker repo (`docker-ce`, CLI, containerd, compose/buildx,
  `docker.service` enabled; cloud-init adds the VM user to `docker`), Metasploit via
  Rapid7 RPM repo (msfinstall), NetExec via pipx git pinned to `v1.5.1`,
  ExploitDB clone + `/etc/searchsploit_rc`, ProjectDiscovery tools from GitHub
  release latest redirect, nuclei templates in `/opt/nuclei-templates` with
  `/etc/skel` links/config, SecLists pinned tarball in `/opt/SecLists` (linked
  as `/usr/share/seclists` and `/usr/share/wordlists/seclists`), and rockyou
  pinned from Kali wordlists (`/usr/share/wordlists/rockyou.txt`). Tor is
  enabled with `SocksPort 127.0.0.1:9050` via
  `/etc/tor/torrc.d/10-offbox.conf`; torsocks and proxychains
  (`socks5 127.0.0.1 9050`) point to that local SOCKS5 endpoint. Hashcat uses
  the CPU `pocl` OpenCL runtime plus `ocl-icd` because VMs have no GPU by
  default. Provisioning retries transient Git/curl failures and writes
  `/etc/offbox/image-manifest.txt` (pins, tool tags/versions, nuclei templates
  commit). `provision/install-projectdiscovery.sh` both fetches tools and
  appends manifest lines; keep manifest writes before finalize (which only
  removes `/opt/offbox-provision` and `/var/lib/offbox`).
- Nuclei config must disable update checks (`disable-update-check: true`) so it
  works offline in `none`/`restricted` VMs.
- `provision/finalize.sh` removes builder user/cloud-init state/host keys,
  cleans caches/logs, resets machine-id, leaves default target `multi-user`.
- `build` boots the builder VM directly with `qemu-system-x86_64` (KVM,
  user-mode networking, no libvirt required), reads
  `/var/lib/offbox/provision.status` with `guestfish --ro`, prints the last 60
  log lines on failure and keeps `.state/build/`, then runs guestfish cleanup
  and `qemu-img convert -O qcow2 -c`, hashes the result and publishes the
  versioned base + `offbox-base.current` pointer.
- `build --docker` (`core.BuildImageWithContainer`) builds
  `docker/Dockerfile` and runs the builder inside a container with
  `--device /dev/kvm`, mounting `.cache` and `.state` at `/opt/offbox/...`.
  The Dockerfile is multi-stage (Fedora 44 minimal `gobuild` + `builder` with
  QEMU/libguestfs/curl/provision scripts, `OFFBOX_ROOT=/opt/offbox`).
  On SELinux hosts the container uses `--security-opt label=disable` (do not
  use `:Z`, which can relabel `.cache`/`.state` and break libvirt/QEMU access);
  rootful engines get `--user <uid>:<gid>`, rootless engines rely on userns
  mapping. Keep `.dockerignore` excluding `.cache`, `.state`, `bin`, `legacy`.
  `OFFBOX_CONTAINER_ENGINE` and `OFFBOX_BUILDER_IMAGE` are env overrides.

## Testing expectations

- Unit tests cover egress validation/rendering, volume spec parsing/errors,
  cloud-init rendering with volumes/GUI, snapshot lifecycle, transfer/archive
  path safety, named volume export/import, tool profile resolution and TUI
  form/render, panel geometry, gauge/graph and host telemetry helpers. Add
  tests for new core logic. `make test`, `make vet`.
- Validate generated shell completions with `fish -n completions/offbox.fish`,
  `bash -n completions/offbox.bash`, `zsh -n completions/_offbox` and
  spot-check `./offbox __complete ...` when changing CLI completions.
- ISO fallback commands can be checked with `xorriso -as mkisofs` and
  `mkisofs`; `./offbox check` shows the detected ISO builder and `nft`.
- `bin/offbox-net-helper` can be tested for real inside `unshare -rn` using
  `OFFBOX_NET_ETC`, `OFFBOX_NET_STATE`, `OFFBOX_NET_CACHE`
  env overrides and `nft list table inet offbox`.
- VM smoke tests: `./offbox selftest` (disposable VM: tools, Tor, wordlists,
  hashcat OpenCL, rw/ro volumes, outbound HTTPS, reset, cleanup; `--keep` to
  inspect), plus targeted tests for `new`, `ssh`, `clone`, snapshots,
  `export`/`import`, `tools add`, `reset`, `destroy`. Clean up temporary VMs
  and test artifacts afterwards; never destroy the user's VMs unless explicitly
  asked. `offbox selftest` creates/removes only its own uniquely named VM,
  volumes and temp dirs.
- `sudo ./offbox setup` requires the user's authentication. Do not assume
  passwordless sudo beyond the installed helper path.

## Safety / permissions

- Do not run destructive commands (`rm -rf`, `git reset --hard`, `git clean -fd`,
  `git push --force`, database drops, `sudo`) without explicit user approval.
- Do not read `~/.ssh`, `~/.aws`, `~/.gnupg`, agent auth files or `.env` files
  outside the workspace.
- Offensive tooling must only target explicitly named/authorized systems.
