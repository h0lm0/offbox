# Installation

[Back to README](../README.md) · [Documentation index](README.md)

This guide covers host prerequisites, host package installation and the two ways
to run offbox (from a git checkout or via `make install`).

## Installing offbox

### From a git checkout

The repository provides the `./offbox` wrapper which builds `bin/offbox` and
`bin/offbox-net-helper` on first use and resolves symlinks, so it works from
any working directory:

```bash
git clone <repository-url> offbox
cd offbox
make build          # optional: build static binaries now
./offbox check      # verify host prerequisites
```

When running from a checkout, state lives in `.state/` and large images in
`.cache/` inside the repository.

### System install

```bash
make install PREFIX=/usr/local
```

This installs:

- `PREFIX/bin/offbox`;
- the runtime data (`provision/`, `scripts/`, `docker/`, helper binary, ...) to
  `PREFIX/share/offbox`;
- fish, bash and zsh completion files to the standard system locations.

An installed binary invoked outside a checkout keeps its state and cache in
`$XDG_STATE_HOME/offbox` and `$XDG_CACHE_HOME/offbox` (defaults
`~/.local/state/offbox` and `~/.cache/offbox`). Override them with
`OFFBOX_STATE_DIR` and `OFFBOX_CACHE_DIR`.

To install help/package prerequisites automatically for the detected
distribution (Fedora, Debian/Ubuntu, Arch, openSUSE):

```bash
./offbox deps            # show the package list for this host
./offbox deps --install  # install via sudo
```

To remove the host network integration (helper, timer, sudoers, firewalld
policy, Docker forwarding rules) while preserving VMs, images and volumes:

```bash
./offbox uninstall
```

Then run the initial network setup described in [Networking](networking.md).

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
  Docker and access to `/dev/kvm` (see [Docker build image](images.md#docker-build-image)).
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

## Next steps

- [Usage](usage.md) — create your first VM and explore the TUI and CLI.
- [Networking](networking.md) — run `./offbox setup` once and choose a network mode.
- [Golden images](images.md) — build or rebuild the golden image.
