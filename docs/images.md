# Golden images

[Back to README](../README.md) · [Documentation index](README.md)

## Versioned base images

Golden images are stored as `.cache/offbox-base-<sha256-prefix>.qcow2` and
selected through the atomic `.cache/offbox-base.current` pointer. Each VM
records its `base_image` in `.state/vms/<name>.json`, so rebuilding a newer
image does not break existing VMs; `reset <vm>` and `clone --fresh` move a VM to
the current image. A legacy `.cache/offbox-base.qcow2` is still recognised when
a VM has no recorded `base_image`.

`./offbox gc` (alias `prune`) removes golden images that are neither current
nor referenced by any VM, plus stale temporary files and `.state/build/`
leftovers:

```bash
./offbox gc --dry-run
./offbox gc -y
```

`./offbox check` and the TUI **Images** tab show the current image, referenced
bases and stale images eligible for GC.

## Building the image

The host build boots a temporary builder VM directly with
`qemu-system-x86_64` (KVM, user-mode networking, no libvirt required), runs
`provision/install.sh` via cloud-init, cleans the image with
`provision/finalize.sh`, converts it to a compressed qcow2, hashes it and
publishes the versioned base + pointer.

```bash
./offbox build                 # build if no current golden image exists
./offbox build --force         # rebuild and create a new versioned image
./offbox build --docker --force
```

The host build needs `guestfish` and `qemu-system-x86_64` (see
[Installation](installation.md)); `--docker` only needs Podman/Docker and
`/dev/kvm`.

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

## Embedding ARTEX MCP binaries

The first-party ARTEX MCP binaries (`mcp-nmap`, `mcp-netexec`,
`mcp-enum4linux`) are Go programs built from a local ARTEX checkout, not
distribution packages. To embed them in the golden image:

```bash
./offbox artex setup --root /path/to/ARTEX   # builds into .cache/artex-mcp (or use: make artex-mcps ARTEX_SRC=...)
./offbox build --docker --force
```

`offbox build` detects `.cache/artex-mcp/` and attaches it to the temporary
builder VM as a small secondary ISO (volume label `offbox_artex`); provisioning
installs the binaries into `/usr/local/bin` and records the ARTEX commit and
SHA-256 sums in `/etc/offbox/image-manifest.txt`. No GitHub/network fetch of
ARTEX is required. Building without the cache is still supported, and `offbox
new --artex` can push the binaries from `.cache/artex-mcp` into an older image
on startup.

The same provisioning step installs the ARTEX-relevant toolset already in the
base image (`bubblewrap`, `enum4linux-ng` + Samba clients, Impacket, Certipy,
BloodHound Python, sqlmap, mitm6, evil-winrm, ffuf, gobuster, whatweb, john,
hydra, tshark, SNMP tools, Docker Engine with Compose/Buildx from the official
Docker CE repository, plus the existing nmap/NetExec/MSF/ProjectDiscovery/
hashcat/Tor stack) and creates the `artex-worker` group with GID `10001`.

## Reproducibility and provisioning

Provisioning retries transient network failures and pins external inputs:
NetExec `v1.5.1`, the SecLists commit and the rockyou/Kali wordlists commit.
Docker Engine is installed from the official Docker CE repository for Fedora.
ProjectDiscovery tools are fetched from latest releases; their installed tags
and the nuclei-templates commit are recorded in the image manifest at
`/etc/offbox/image-manifest.txt` inside each VM, along with Go, Python, hashcat,
nmap, NetExec and Docker versions.

After changing `provision/`, rebuild with `./offbox build --force` or
`./offbox build --docker --force`. Existing VMs keep their recorded base image
until `reset`; then `./offbox gc` removes unreferenced old images.
