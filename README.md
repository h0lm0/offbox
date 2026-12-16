# offbox — disposable pentest VMs on KVM/libvirt

`offbox` is a **Go** tool (Cobra CLI + Bubble Tea TUI) that creates and manages
**disposable** Fedora VMs for offensive work: red teaming, pentesting,
reconnaissance, AD labs, and so on. It takes inspiration from Exegol
(ready-to-use tooling, isolation) but uses **real KVM virtualization** through
libvirt, like Offbox, while staying simple.

Principles borrowed from microVMs (Firecracker / microsandbox):
- **immutable golden image** with all tools preinstalled;
- **copy-on-write qcow2 overlay** per VM (instant creation, nothing to install
  at boot);
- **disposable lifecycle**: `new`, `reset`, `destroy`;
- operationally ready in ~10-15 seconds with SSH available.

KVM/libvirt is kept instead of Firecracker so that an XFCE/SPICE desktop can be
started on demand, with a standard Fedora kernel and the entire ecosystem of
tools (Metasploit, NetExec, ProjectDiscovery, etc.).

---

## Host prerequisites

- Linux x86_64 with systemd and VT-x/AMD-V (`/dev/kvm`).
- QEMU/KVM + libvirt, libvirt `default` network active (NAT 192.168.122.0/24).
- The user must be able to manage `qemu:///system` (member of `libvirt`, and
  usually `kvm`, groups).
- Runtime tools: `virsh`, `qemu-system-x86_64`, `qemu-img`, `ssh`,
  `ssh-keygen`, `curl`, `nft` (nftables), `ip` (iproute2).
- ISO generation: at least one of `genisoimage`, `xorriso` or `mkisofs`
  (auto-detected; no single distro-specific requirement).
- Native `build` (without Docker): `guestfish` (`guestfs-tools` /
  `libguestfs-tools` + appliance/supermin packages) and `qemu-system-x86_64`.
  The builder VM itself is Fedora, so the host distro does not affect the
  installed tools.
- Volumes (`-v`): `virtiofsd` and a guest kernel with virtiofs (included in
  the golden image).
- Optional: `spicy` / `virt-viewer` for the SPICE GUI; `firewalld` if your
  distro uses it (configured when active); `iptables`/`iptables-nft` if Docker
  is installed (Docker's `FORWARD DROP` policy is handled automatically through
  `DOCKER-USER`).
- `./offbox setup` requires `sudo`, `systemd`, `nft`, and `bash`; it skips
  firewalld integration if firewalld is absent and auto-detects
  `iptables`/`iptables-nft`/`iptables-legacy`.
- Prebuilt static binaries for Linux x86_64 are in `bin/` (built with
  `CGO_ENABLED=0`). To build from source: Go ≥ 1.24 (`make build`).
- To build the golden image with a container instead of host tools: Podman or
  Docker and access to `/dev/kvm` (see [Docker build image](#docker-build-image)).
  This is the most portable way to build the golden image across distributions.

Check the host with:

```bash
./offbox check
```

### Installing host packages

Package names vary across distributions. The commands below install the host
runtime and native-build prerequisites; `./offbox check` tells you what is
still missing.

**Fedora** (tested on Fedora 44):

```bash
sudo dnf install -y \
  libvirt-daemon-driver-qemu libvirt-client qemu-kvm qemu-img qemu-system-x86-core \
  genisoimage xorriso guestfs-tools libguestfs-appliance supermin \
  openssh-clients curl nftables iproute2 virtiofsd
# Optional with Docker: sudo dnf install -y iptables-nft
# Optional GUI client: sudo dnf install -y spice-gtk-tools virt-viewer
sudo usermod -aG libvirt,kvm "$USER"
```

**Debian 12+ / Ubuntu 22.04+**:

```bash
sudo apt update
sudo apt install -y \
  libvirt-daemon-system libvirt-clients qemu-system-x86 qemu-utils \
  genisoimage xorriso libguestfs-tools openssh-client curl nftables iproute2 sudo
# Required for -v volumes if your release provides it: sudo apt install -y virtiofsd
# Docker installs its own iptables/iptables-nft dependency.
# Optional GUI client: sudo apt install -y virt-manager virt-viewer spice-client-gtk
sudo usermod -aG libvirt,kvm "$USER"
```

Log out and back in (or reboot) after changing groups. If `virsh -c
qemu:///system net-info default` fails, define/start the default network:

```bash
sudo virsh net-define /usr/share/libvirt/networks/default.xml 2>/dev/null || true
sudo virsh net-autostart default
sudo virsh net-start default
```

**Arch Linux**:

```bash
sudo pacman -S --needed libvirt qemu-full cdrtools xorriso libguestfs nftables \
  openssh curl iproute2 virtiofsd
# Optional with Docker: sudo pacman -S --needed iptables-nft
# Optional GUI client: sudo pacman -S --needed spice-gtk virt-viewer virt-manager
sudo usermod -aG libvirt,kvm "$USER"
```

If the Arch `default` network is not defined, see the `virsh net-define`
commands above (path `/usr/share/libvirt/networks/default.xml`).

**openSUSE Tumbleweed / Leap** (package names can vary):

```bash
sudo zypper install -y libvirt libvirt-client qemu-kvm qemu-tools genisoimage \
  xorriso guestfs-tools nftables iproute2 openssh curl
# Optional: virtiofsd, iptables (or iptables-nft) with Docker, spice-gtk, virt-viewer
sudo usermod -aG libvirt,kvm "$USER"
```

> Fedora 44 is the tested reference host. Debian/Ubuntu, Arch and openSUSE use
> the same standard primitives (libvirt, QEMU, nftables, systemd, optional
> firewalld/Docker); `./offbox build --docker` is distribution-independent and
> only needs Podman/Docker + `/dev/kvm`.

## Quick start

A golden image is stored versioned in `.cache/offbox-base-<checksum>.qcow2`
(~3.9 GiB, `offbox-base.current` points to the active one). A legacy
`.cache/offbox-base.qcow2` is still recognised for old VMs. To build or rebuild
it (~5 minutes):

```bash
./offbox build          # downloads the Fedora Cloud image if needed, installs all tools
```

Configure networking **once** (asks for `sudo`, installs the root helper +
systemd timer + firewalld policy + persistent `virbr0` binding):

```bash
./offbox setup
```

> If you are upgrading from an older installation, run it once again: it
> installs the Go helper, adds `virbr0` permanently to the `libvirt` zone,
> fixes NAT (offbox-owned masquerade rule) and cleans up legacy units, sudoers,
> firewalld policy and nftables table from the previous project name.

Create and start a CLI VM:

```bash
./offbox new lab1
./offbox ssh lab1
```

Launch the interactive TUI (or simply run `./offbox` with no argument in a
terminal):

```bash
./offbox tui
```

Create a VM with the XFCE desktop (SPICE access):

```bash
./offbox new desktop --gui
./offbox gui desktop     # launches spicy on spice://127.0.0.1:<port>
```

Create a VM restricted to selected domains/IPs:

```bash
./offbox new web --net restricted --domain example.com --domain api.example.com --ip 10.10.10.0/24
```

Share folders with the VM (Docker-like volumes):

```bash
./offbox new lab2 -v loot:/loot -v ~/engagements/clientA:/work -v ./wordlists:/wordlists:ro
```

Everything lives in `.state/` (project SSH key, VM metadata, qcow2 overlays,
cloud-init ISO, named volumes). VMs run on `qemu:///system` and can also be
inspected with `virsh`/`virt-manager` if needed.

## TUI (Bubble Tea)

`./offbox tui` (or `./offbox`) opens a tabbed dashboard built with Bubble Tea
and Lip Gloss:

- **VMs** — VM table plus a live details pane (state, type, network/allowlist,
  resources, base image, IP, console status, volumes, snapshots). A full
  creation form handles name, CLI/GUI, network mode (`allow`/`restricted`/
  `none` with domains and IP/CIDR lists), vCPUs, memory, disk, volume specs and
  an optional console password. From the same tab you can SSH/start, stop,
  open the serial console or SPICE GUI, reset, destroy, clone, attach/detach
  volumes and create/restore/delete snapshots.
- **Volumes** — named volumes with their host path and the VMs using them;
  create and delete named volumes.
- **Images** — versioned golden images (current marker, size, usage, modified
  date, checksum) with one-key garbage collection of unreferenced images.
- **Host** — version/platform information and the `offbox check` prerequisites
  with color-coded status.

| Key | Action |
| --- | --- |
| `1`–`4`, `Tab` / `Shift+Tab` | switch tabs (VMs, Volumes, Images, Host) |
| `↑`/`↓` or `j`/`k` | select an item |
| `Enter` | SSH into a running VM, or start a stopped one |
| `n` / `g` | open the full create form for a CLI / GUI VM |
| `u` / `s` | start / stop the selected VM |
| `x` / `G` | serial console / SPICE display for a GUI VM |
| `R` / `d` | reset / destroy (confirmation required) |
| `c` | clone configuration + disk (`--fresh` equivalent is CLI) |
| `v` / `V` | attach / detach a virtiofs volume (stopped VM) |
| `S` / `T` / `D` | create / restore / delete an internal snapshot (stopped VM) |
| `r` | refresh all data |
| `?` | help overlay |
| `q` / `Ctrl+C` | quit |

In the create form: `↑`/`↓` or `Tab` moves between fields, `←`/`→` toggles
CLI/GUI and network mode or adjusts numeric values, `Ctrl+S` creates and starts
the VM, `Esc` cancels. Pressing `y` confirms destructive dialogs; the TUI
launches SSH/console/GUI sessions through `tea.ExecProcess` so the terminal is
restored cleanly afterwards.

## CLI commands

| Command | Purpose |
| --- | --- |
| `./offbox check` (`doctor`) | check host prerequisites, golden image and network helper |
| `./offbox setup` | one-time network setup (sudo: Go helper, timer, firewalld, sudoers) |
| `./offbox uninstall [-y]` | remove host network integration (keeps VMs, images, volumes) |
| `./offbox deps [--install]` | show/install host packages for Fedora, Debian/Ubuntu, Arch, openSUSE |
| `./offbox build [--force] [--docker]` | build/refresh the golden Fedora image with all tools |
| `./offbox new <name> [options]` | create **and start** a VM, wait for SSH |
| `./offbox create <name> [options]` | create the VM without starting it |
| `./offbox up <name> [--ssh]` (`start`) | start (or check) the VM and wait for SSH |
| `./offbox stop <name> [--force]` | graceful stop, `--force` = destroy |
| `./offbox ssh <name> [-- command...]` | SSH session or remote command |
| `./offbox console <name>` | `virsh console` serial console (supports `--console-password`) |
| `./offbox gui <name> [--print]` | open the SPICE console (or print the URI) |
| `./offbox list` (`ls`) | list VMs, state, type, network mode, IP |
| `./offbox info <name>` | VM details (volumes, snapshots, network, IP, egress rules) |
| `./offbox net <name> [show]` | show the network policy |
| `./offbox net <name> allow` | full network access (NAT, same as host) |
| `./offbox net <name> restricted [--domain D]... [--ip CIDR]...` | replace the allowlist |
| `./offbox net <name> none` | block external access (host/SSH preserved) |
| `./offbox reset <name> [-y]` | recreate a fresh disk with the same config/volumes, then start |
| `./offbox destroy <name> [-y]` | stop, remove domain/disk/network rules (volumes preserved) |
| `./offbox clone <src> <dst> [--fresh] [--start]` | clone config + disk, or fresh disk from golden image |
| `./offbox export <vm> <archive.tar.gz>` / `import <archive> [name]` | move a stopped VM (manifest + disk) |
| `./offbox snapshot <vm> [ls\|create <tag>\|restore <tag>\|delete <tag>]` | internal qcow2 snapshots (stopped VM) |
| `./offbox cp <src> <dst>` | copy files/directories to/from a running VM using `VM:PATH` |
| `./offbox forward <vm> <local>:<host>:<remote>` (`tunnel`) | SSH local port forward (`-R` for reverse) |
| `./offbox tools list [profile]` / `tools add <vm> <profile\|pkg>...` | install tool profiles inside a running VM |
| `./offbox selftest [--keep] [--name N]` | end-to-end smoke test in a disposable VM |
| `./offbox gc [--dry-run] [-y]` (`prune`) | remove unreferenced base images, temp files, builder leftovers |
| `./offbox volume ls\|create\|rm\|attach\|detach\|export\|import` | manage host shared folders and named volumes |
| `./offbox version [--json]` | print version, commit, build date and platform |
| `./offbox completion fish\|bash\|zsh` | generate shell completion scripts |
| `./offbox tui` | interactive terminal interface |

Options for `new`/`create`:
- `--gui` (XFCE + LightDM autologin + SPICE) or `--cli` (default, no graphical server);
- `--net allow|restricted|none` (default `allow`);
- `--domain <fqdn>` and `--ip <ip/cidr>` (repeatable, `restricted` mode);
- `-v`/`--volume HOST:GUEST[:ro|rw]` (repeatable, see below);
- `--cpus N` (default 2), `--mem MIB` (default 4096), `--disk GIB` (default 20);
- `--user <name>` (default `pwn`);
- `--ssh-key-file <file.pub>` to add extra public keys;
- `--console-password <password>` to enable serial/virsh console login for the
  VM user (stored in the VM state file with mode `0600`; SSH stays key-only);
- `--ssh` to open SSH right after startup (`new`, `up`, `reset`).

## Shell completion (fish, bash, zsh)

Cobra generates completion scripts with dynamic suggestions for existing VM
names, network actions, named volumes, snapshot tags, tool profiles and
completion candidates. Generated files are committed under `completions/`:

- `completions/offbox.fish` (fish)
- `completions/offbox.bash` (bash)
- `completions/_offbox` (zsh)

Regenerate them after changing commands/flags with `make completions`:

```bash
# fish
mkdir -p ~/.local/bin ~/.config/fish/completions
ln -sf "$PWD/offbox" ~/.local/bin/offbox
ln -sf "$PWD/completions/offbox.fish" ~/.config/fish/completions/offbox.fish

# bash
source completions/offbox.bash

# zsh (fpath)
fpath=("$PWD/completions" $fpath)
autoload -Uz compinit && compinit
```

`make install PREFIX=/usr/local` installs the binary to `PREFIX/bin/offbox`,
the runtime data (`provision/`, `scripts/`, `docker/`, etc.) to
`PREFIX/share/offbox`, and all three completion files into standard system
locations. When running an installed binary outside a checkout, offbox stores
its state and cache in `$XDG_STATE_HOME/offbox` / `$XDG_CACHE_HOME/offbox`
(defaults `~/.local/state/offbox` and `~/.cache/offbox`; override with
`OFFBOX_STATE_DIR` and `OFFBOX_CACHE_DIR`). A git checkout keeps using
`.state/` and `.cache/` in the repository. Open a new shell (or run `offbox
completion fish | source` for the current session) and TAB completes
subcommands, flags, VM names, network actions, volumes and profiles.

## Volumes / shared folders (virtiofs)

Each VM can mount host folders through **virtiofs** (mounted automatically on
first boot and written to `/etc/fstab` for subsequent reboots):

```bash
# Bind-mount a host directory (created if missing) read/write
./offbox new lab2 -v ~/loot:/loot -v ./share:/work

# Read-only (ro mount + virtiofsd --readonly, enforced host-side)
./offbox new lab2 -v ./wordlists:/wordlists:ro

# Named volume (stored in .state/volumes/<name>, persists across destroy)
./offbox new lab2 -v loot:/loot
```

- Syntax: `HOST:GUEST[:ro|rw]`. If `HOST` contains no `/` (e.g. `loot`), it is
  a **named volume** stored in `.state/volumes/loot`. Otherwise it is a host
  path (absolute, `~/...` or relative `./...`), created if needed.
- The guest mount point must be an absolute path (e.g. `/work`), not `/` and
  not under `/proc`, `/sys`, `/dev`.
- Volumes are **preserved** by `reset` and `destroy` (only named volumes can be
  removed with `./offbox volume rm <name>`). Bind mounts belong to the host and
  are never deleted by offbox.
- Volumes can be added/removed on a **stopped** VM without recreating it:
  `./offbox volume attach <vm> loot:/loot` and
  `./offbox volume detach <vm> /loot`. The volume is mounted automatically the
  next time the VM starts.
- Manage named volumes with `./offbox volume ls|create|rm`, and archive them
  with `./offbox volume export <name> <file.tar.gz>` /
  `./offbox volume import <file.tar.gz> <name>`. `volume ls` shows which VMs
  reference each volume.
- UID mapping: the `pwn` user inside the VM has UID/GID 1000, like the usual
  host user; files created from the VM therefore appear with your host UID.
  However, `root` inside the VM can change permissions in the shared folder:
  only share trusted folders (not `/` or your entire home without thinking).

## Versioned images, clones, snapshots, export/import

- **Golden images are versioned** as `.cache/offbox-base-<sha256-prefix>.qcow2`
  and selected by `.cache/offbox-base.current`. Each VM records its
  `base_image` in `.state/vms/<name>.json` and keeps working when a newer image
  is built. `./offbox gc` (`prune`) removes golden images that are neither
  current nor referenced by any VM, plus stale temporary files and
  `.state/build/` leftovers. `./offbox check`/`Host` shows how many stale bases
  are eligible for GC.
- **Clone**: `./offbox clone lab1 lab2` copies configuration and the qcow2 disk
  overlay (source must be stopped) with new MAC/UUID; `--fresh` creates a clean
  disk from the VM's golden image instead.
- **Snapshots** are internal qcow2 snapshots of the VM overlay (VM stopped):
  `./offbox snapshot lab1 create clean`, `ls`, `restore clean`, `delete clean`.
- **Export/import**: `./offbox export lab1 lab1.tar.gz` stores a manifest and
  the disk of a stopped VM. `./offbox import lab1.tar.gz [new-name]` restores
  it with a new MAC/UUID and requires the matching golden image to be present
  in `.cache`. Named/bind volume *contents* are not included; export named
  volumes separately with `./offbox volume export` and re-attach them.
- **Serial console rescue**: `--console-password` enables password login on
  the serial console (for `./offbox console <vm>` when SSH is unavailable).
  The password is stored in the VM state file with mode `0600`; SSH keeps
  `PasswordAuthentication no`.
- **File copy / tunnels**: `./offbox cp ./file vm:/tmp/` and
  `./offbox cp vm:/etc/hosts ./hosts` use `scp` with the project key;
  `./offbox forward vm 8080:localhost:80` forwards a host port through the VM,
  and `--reverse 4444:localhost:4444` exposes a host-side listener inside the
  VM (both are plain SSH tunnels, Ctrl+C to stop).

## Per-VM networking

All VMs are attached to the libvirt `default` network (NAT); policies are
applied by the Go root helper `/usr/local/lib/offbox/offbox-net-helper` in a
dedicated nftables table `inet offbox`:

- `forward` chain (priority -10, before firewalld): per-MAC `drop` for
  `restricted`/`none` VMs, with `accept` only towards allowed IP sets;
- `postrouting` chain: `ip saddr 192.168.122.0/24 oifname != "virbr0"
  masquerade`, which guarantees NAT even if firewalld misbehaves.

Matching is done by the virtio NIC **MAC address**, independent of the DHCP
lease.

| Mode | Effect |
| --- | --- |
| `allow` | No filtering rules: the VM goes out via libvirt NAT like the host. |
| `restricted` | Only listed destinations are reachable: domains resolved to IPv4 (refreshed every 30 s by a systemd timer, cached on DNS failure) and IP/CIDR. DNS to the libvirt gateway is allowed for resolution. All other routed outbound traffic is dropped. |
| `none` | All routed outbound traffic is dropped (host/SSH access and VMs on the same bridge are preserved). |

Change mode live (without restarting the VM):

```bash
./offbox net lab1 restricted --domain github.com --ip 1.2.3.4
./offbox net lab1 show
./offbox net lab1 allow
```

`./offbox setup` is distribution-agnostic:
- if firewalld is active, it configures the `libvirt` zone with a
  **persistent** `virbr0` binding + `forward`, and the `offbox-libvirt-out`
  policy (ingress `libvirt`, egress `ANY`, ACCEPT target + masquerade); if
  firewalld is absent/inactive it is skipped and libvirt + the nftables helper
  handle NAT/forwarding;
- Docker's IPv4 `FORWARD` policy (`DROP`) is handled by adding allow rules to
  `DOCKER-USER` via `iptables`, `iptables-nft` or `iptables-legacy` (whichever
  controls the chain), re-applied by the helper timer;
- a sudoers drop-in limited to the helper, and the
  `systemd/offbox-egress-sync.{service,timer}` units (DNS sync every 30 s).

Known limitations: per-MAC filtering only covers **routed** outbound IPv4
traffic and is per destination, not per port (an allowed domain/IP exposes all
TCP/UDP ports); L2 traffic between VMs on the same bridge is not filtered; DNS
to the libvirt gateway is allowed so the guest can resolve names; outbound
IPv6 is blocked in restricted/isolated modes; per-MAC matching is not
anti-spoofing at the bridge level; root inside the VM remains in control of its
VM (this is a tool to contain offensive tooling, not a hostile sandbox).

## Docker build image

The golden VM image can be built inside a Docker/Podman build image so the host
only needs a container engine and `/dev/kvm` (no Go, QEMU, libguestfs or libvirt
for the build):

```bash
./offbox build --docker --force
# or
make docker-image   # build offbox-builder:local from docker/Dockerfile
make golden-image   # build the container image then the golden VM image
```

`docker/Dockerfile` is a multi-stage build:
- `gobuild` stage (Fedora 44 minimal) compiles `offbox` and
  `offbox-net-helper` with CGO disabled;
- `builder` stage installs `qemu-system-x86-core`, `qemu-img`, `genisoimage`,
  `guestfs-tools`, `libguestfs-appliance`, `supermin` and `curl`, copies the
  binaries + `provision/` + download script into `/opt/offbox`, and sets
  `OFFBOX_ROOT=/opt/offbox`.

When running `./offbox build --docker`, the CLI builds the image, then starts a
container with `--device /dev/kvm`, bind-mounts `.cache` and `.state`, runs
`offbox build` inside it and stores the resulting golden image versioned as
`.cache/offbox-base-<checksum>.qcow2` with `.cache/offbox-base.current`
updated atomically. Inside the container the builder VM is
started directly with `qemu-system-x86_64` (user-mode networking, no libvirt).
On SELinux hosts the container runs with `--security-opt label=disable` to
avoid relabeling host files; rootless Podman/Docker maps container root to the
host user, while rootful engines get `--user <uid>:<gid>`.

Environment overrides: `OFFBOX_CONTAINER_ENGINE` (`podman`/`docker` or path),
`OFFBOX_BUILDER_IMAGE` (image name, default `offbox-builder:local`).
`.dockerignore` keeps `.cache/`, `.state/`, `bin/` and `legacy/` out of the
build context.

## Tools included in the golden image

- **Network / recon**: `nmap` (+ `ncat`), `dig`, `whois`, `tcpdump`, `socat`,
  `mtr`, `traceroute`.
- **ProjectDiscovery** (`/usr/local/bin`): `nuclei`, `naabu`, `httpx`,
  `subfinder`, `dnsx`, `katana`, `tlsx`, `cdncheck`, `notify`, `mapcidr`,
  `cloudlist`, `shuffledns`, `alterx`, `asnmap`, `proxify`, `uncover`,
  `interactsh-client`. Nuclei templates in `/opt/nuclei-templates`
  (`disable-update-check: true` so it works offline).
- **Active Directory / network**: NetExec (`nxc`, `netexec`, `nxcdb`) in an
  isolated pipx environment (`/opt/pipx`).
- **Exploitation / cracking**: Metasploit Framework (`msfconsole`, Rapid7 RPM
  package), ExploitDB + `searchsploit` (`/opt/exploitdb`, config
  `/etc/searchsploit_rc`), `hashcat` (with `pocl` CPU OpenCL runtime so it works
  without a GPU), rockyou wordlist (`/usr/share/wordlists/rockyou.txt`) and
  SecLists (`/opt/SecLists`, linked as `/usr/share/seclists` and
  `/usr/share/wordlists/seclists`).
- **Anonymity / proxying**: `tor` (`tor.service` enabled, local SOCKS5 on
  `127.0.0.1:9050`), `torsocks`, `proxychains`/`proxychains4` (configured to
  use the local Tor SOCKS5 proxy). Usage:
  `torsocks curl https://example.com`, `proxychains4 curl https://example.com`.
  Tor needs outbound Internet access: it will not bootstrap in `none` mode or
  unless Tor relay/guard IPs are reachable in `restricted` mode.
- **Languages**: Go 1.26, GCC/G++ (C/C++), Python 3.14 + pip, Ruby (bundled by
  Metasploit), make/cmake.
- **Desktop (optional, `--gui`)**: XFCE, LightDM with autologin for `pwn`,
  Firefox, SPICE agent.

- **Profiles at runtime** (lighter than growing the image further):
  `./offbox tools list` shows profiles and `./offbox tools add <vm> <profile|pkg>...`
  installs them inside a running VM with network access (`ad`: Impacket,
  Certipy, evil-winrm, Kerberos/SMB/LDAP clients; `web`: ffuf, gobuster,
  whatweb, sqlmap; `network`: Wireshark CLI, SNMP tools, mitm6; `cracking`:
  john, hydra; `all` installs every profile). Raw Fedora package names are also
  accepted.
- **Reproducibility**: provisioning retries transient network failures and
  pins NetExec `v1.5.1`, the SecLists commit and the rockyou/Kali wordlists
  commit. Installed versions are recorded in `/etc/offbox/image-manifest.txt`
  inside each VM.

Default account: `pwn`, passwordless sudo, SSH key-only login (locked
password). The project key is generated in `.state/keys/id_ed25519`. SSH is
only reachable from the host (private libvirt network); in `--gui` mode the
SPICE display listens on `127.0.0.1` only. An optional `--console-password`
enables password login on the serial console and is kept in the state file
with mode `0600`.

## Project structure

```text
.
├── cmd/
│   ├── offbox/                 # main binary (CLI + TUI)
│   └── offbox-net-helper/      # root nftables helper
├── internal/
│   ├── cli/                    # Cobra commands + dynamic completions
│   ├── core/                   # VM lifecycle, cloud-init, XML, volumes, builder,
│   │                           # base images, clone, snapshots, export/import,
│   │                           # tool profiles, selftest, host deps
│   ├── egress/                 # network policy validation + nft render + helper
│   ├── tui/                    # Bubble Tea / Lipgloss tabbed interface
│   └── version/                # build metadata injected via -ldflags
├── provision/                  # scripts run inside the builder (tools, cleanup)
├── scripts/
│   ├── download-fedora-image.sh
│   ├── setup-egress.sh         # one-time root setup (sudo)
│   └── uninstall-egress.sh     # remove root host integration
├── docker/Dockerfile           # multi-stage container build image
├── completions/                # generated fish/bash/zsh completions
├── systemd/                    # offbox-egress-sync.{service,timer}
├── Makefile                    # build/test/vet/fmt/completions/docker-image/golden-image/install
├── offbox                      # wrapper around bin/offbox (auto-build if missing)
├── LICENSE / CHANGELOG.md
├── go.mod / go.sum
├── .dockerignore
└── legacy/                     # archived original Terraform POC and Python helper
```

How it works:

1. `build` boots a temporary **builder VM** directly with
   `qemu-system-x86_64` (KVM, user-mode networking, no libvirt needed), runs
   `provision/install.sh` via cloud-init, cleans the image
   (`provision/finalize.sh`), then converts the disk into a compressed,
   checksum-named golden qcow2 image `.cache/offbox-base-<sha>.qcow2` and
   points `.cache/offbox-base.current` to it. `build --docker` executes this
   same step inside the Docker build image.
2. Each VM is a qcow2 overlay (`qemu-img create -b`) backed by its recorded
   base image: instant boot, no packages to install at boot. The cloud-init
   seed (NoCloud ISO generated by `genisoimage`/`xorriso`/`mkisofs`) creates
   the user, injects SSH keys, sets the systemd target (`multi-user` for CLI,
   `graphical` + LightDM autologin for GUI), mounts virtiofs volumes and
   writes `/etc/fstab`.
3. `setup` installs `/usr/local/lib/offbox/offbox-net-helper`, the systemd
   units, the sudoers rule limited to the helper, and configures firewalld.
4. `destroy` removes the libvirt domain, overlay, seed and egress config
   (shared folders/named volumes are preserved). `reset` does the same and
   creates a fresh disk. `clone`, snapshots and export/import build on the same
   qcow2 overlays.

## Development

```bash
make build        # rebuild bin/offbox and bin/offbox-net-helper (injects version/commit/date)
make test         # Go tests (egress, volumes, snapshots, transfers, tool profiles, TUI)
make vet
make fmt
make completions  # regenerate fish, bash and zsh completions
make docker-image # build docker/Dockerfile as offbox-builder:local
make golden-image # rebuild the golden VM image via the Docker build image
make install      # install binary + completions (PREFIX=/usr/local by default)
./offbox selftest # end-to-end disposable VM smoke test (tools, Tor, volumes, network, reset)
```

After changing `cmd/offbox-net-helper` or `internal/egress`, run
`./offbox setup` once to reinstall the root helper. After changing
`provision/`, run `./offbox build --force` (or `--docker --force`) to rebuild
the golden image; existing VMs keep their recorded base image, and `./offbox
gc` cleans old unreferenced images. After adding or changing CLI
commands/flags/arguments, run `make completions`.

## Troubleshooting

- `./offbox build` fails: the builder disk is kept in `.state/build/` and the
  last 60 lines of the provisioning log are printed. Fix `provision/`, then
  rerun `./offbox build --force`.
- `./offbox build --docker` fails: check `podman`/`docker` are installed, the
  engine can access `/dev/kvm`, and the current user can write `.cache` and
  `.state`. Set `OFFBOX_CONTAINER_ENGINE`/`OFFBOX_BUILDER_IMAGE` if needed.
  A stale container image can be refreshed with `make docker-image` (the CLI
  rebuilds it on each invocation anyway, using cache).
- `restricted`/`none` mode refused: run `./offbox setup` once.
- No Internet in a VM in `allow` mode: run `./offbox setup` (or rerun it after
  an update), check `./offbox check`, then restart the VM (`./offbox stop <name>`
  then `./offbox up <name>`).
- `no ISO generator found`: install one of `genisoimage`, `xorriso` or
  `mkisofs`; `./offbox check` shows which one was detected.
- A volume does not mount: check that `virtiofsd` is installed (`virtiofsd`
  package) and the guest `virtiofs` module is loaded; mount it manually in the
  VM: `sudo mount -t virtiofs offbox0 /path`. On AppArmor hosts (Debian/Ubuntu)
  allow virtiofsd to read the shared directory if the profile denies it.
- `offbox setup` says `nft (nftables) is required`: install the `nftables`
  package (required for both NAT and per-VM egress filtering).
- VMs have no Internet while host networking works: Docker sets the IPv4
  `FORWARD` policy to `DROP` (`table ip filter`). The helper and setup add
  allow rules to Docker's `DOCKER-USER` chain for `virbr0` (re-applied by the
  systemd timer after Docker restarts); rerun `./offbox setup` to install them.
- SELinux alerts about `nft` reading `/run/offbox/egress.nft`: the helper pipes
  rules to `nft -f -` on stdin; rerun `./offbox setup` to reinstall the updated
  helper and remove the old runtime file.
- SSH does not answer: `./offbox console <name>` to see the serial console, or
  `virsh -c qemu:///system domifaddr <name>`.
- Full reset: `./offbox destroy -y <name>`, then (optionally) `./offbox gc`
  and `./offbox build --force`.
- A VM references an old golden image after `build --force`: this is expected
  with versioned images. `reset <vm> -y` moves it to the current image;
  `./offbox gc` frees old unreferenced images.
- Need a clean end-to-end validation after host/provision changes:
  `./offbox selftest` (uses a disposable VM and removes it on success unless
  `--keep` is passed).

## Security / usage

This tooling is intended only for authorized penetration tests and labs. VMs
are disposable and meant to be destroyed after use; do not store sensitive data
in them.

## Legacy POC

The original Terraform POC and the old Python helper are archived, unmaintained,
under `legacy/`. The archived `vm1`/`vm1.pub` key pair is not used by `offbox`.
