# Changelog

All notable changes to offbox are documented in this file.

## [0.4.0](https://github.com/h0lm0/offbox/compare/v0.3.1...v0.4.0) (2026-12-20)


### Features

* **tui:** redesign dashboard in btop style ([65e1a34](https://github.com/h0lm0/offbox/commit/65e1a34376cc4f0a0f04b901caf64f092f2b4fd9))

## [0.3.1](https://github.com/h0lm0/offbox/compare/v0.3.0...v0.3.1) (2026-12-20)


### Bug Fixes

* **release:** trigger releases from main ([b3f7f76](https://github.com/h0lm0/offbox/commit/b3f7f76ac7096fc9626e13cc9e8b78b7f6222fdb))

## [0.3.0](https://github.com/h0lm0/offbox/compare/v0.2.0...v0.3.0) (2026-12-19)


### Features

* **demo:** add terminal demo GIF to README ([4fb986c](https://github.com/h0lm0/offbox/commit/4fb986ca374e7d7a477823ebdd87a652a9080a51))
* **release:** automate releases with release-please ([c1e219e](https://github.com/h0lm0/offbox/commit/c1e219e4361b64935f69e907a40aa734a6ca3c91))


### Bug Fixes

* **build:** strip leading v from build version ([dd8de7a](https://github.com/h0lm0/offbox/commit/dd8de7a75c124cb94c7ad26e62e920cb059faf19))

## [0.2.0] - 2026-12-19

### Added

- Docker Engine (`docker`, `docker compose`, `docker buildx`) in the golden
  image from the official Docker CE repository, with `docker.service` enabled
  and the default VM user added to group `docker` by cloud-init.
- TUI network-policy editor (`m` on the VMs tab) to switch between
  `allow`/`restricted`/`none` and edit domain/IP allowlists, backed by
  `core.SetNet`.
- Per-VM keyboard layout support (`Meta.Keymap`, `--keymap`, TUI `Keymap`
  field), defaulting to French AZERTY (`fr`) and written by cloud-init to both
  `/etc/vconsole.conf` and `/etc/X11/xorg.conf.d/00-keyboard.conf`.

### Fixed

- GUI VMs disable the XFCE screensaver/lock screen and LightDM user switching
  so idle periods no longer lock out the key-only `pwn` account.
- The TUI launches the SPICE viewer detached in the background (`G`) and keeps
  the terminal/TUI usable instead of suspending it until the viewer exits.

## [0.1.0] - 2026-12-16

### Added

- Disposable KVM/libvirt pentest VMs created from a provisioned Fedora golden
  image, with CLI (`offbox`) and interactive Bubble Tea TUI (`offbox tui`).
- CLI/TUI VM lifecycle: create, start, stop, reset, clone, destroy, SSH,
  serial console, SPICE GUI access and file copy (`offbox cp`).
- Versioned golden images: `.cache/offbox-base-<sha>.qcow2` with an atomic
  `offbox-base.current` pointer, per-VM `base_image` metadata and garbage
  collection (`offbox gc` / `prune`).
- Network policies (`allow`, `restricted`, `none`) enforced by nftables through
  a restricted root helper, with dynamic DNS cache refresh and Docker
  `DOCKER-USER` compatibility.
- virtiofs volumes: bind mounts and named volumes, read-only support, hot
  attach/detach for stopped VMs, named volume create/list/rm/export/import.
- Internal qcow2 snapshots (`offbox snapshot <vm> ls|create|restore|delete`).
- VM export/import archives (`offbox export` / `offbox import`).
- SSH port forwarding in both directions (`offbox forward` / `offbox tunnel`).
- Optional serial console password stored in state with mode `0600`.
- Tool profiles installable inside running VMs (`offbox tools list/add`):
  `ad`, `web`, `network`, `cracking`, or raw Fedora package names.
- End-to-end smoke test (`offbox selftest`) covering tools, Tor, wordlists,
  CPU hashcat/OpenCL, rw/ro volumes, outbound network and reset.
- Host dependency detection/installer (`offbox deps [--install]`) for Fedora,
  Debian/Ubuntu, Arch and openSUSE, plus clean host uninstall
  (`offbox uninstall`).
- Bash, fish and zsh completions; build metadata in `offbox version`.
- Reproducible provisioning pins for NetExec, SecLists and rockyou, installer
  retries and an in-image manifest at `/etc/offbox/image-manifest.txt`.
- Project logo (`docs/assets/logo.png`) and user documentation split into
  topic-focused guides under `docs/`, with a concise landing-page README.
- ARTEX remote-worker integration: `offbox artex setup/status`,
  `offbox new/create --artex` (shared `/app/data` volume + worker public key +
  GID 10001 + MCP sync), local MCP binary build (`make artex-mcps`), embedded
  ARTEX MCP ISO during golden image build, expanded base toolset (AD/web/
  network/cracking tools and `bubblewrap`) and direct Docker-to-libvirt
  forwarding in the egress helper.
