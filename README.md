<p align="center">
  <img src="docs/assets/logo.png" alt="offbox logo" width="420">
</p>

# offbox

**Disposable pentest VMs on KVM/libvirt.**

`offbox` is a Go CLI and Bubble Tea TUI that creates and manages disposable
Fedora VMs for offensive work: red teaming, pentests, reconnaissance and AD
labs. It combines ready-to-use tooling with real KVM virtualization and
libvirt.

<p align="center">
  <img src="docs/assets/demo.gif" alt="offbox demo: creating a restricted disposable VM, running tools over SSH, snapshotting and cloning it, then browsing the TUI" width="900">
</p>

<p align="center"><em>Create a network-restricted VM, run tools over SSH, snapshot/clone it and browse the TUI (<a href="docs/demo.tape">demo.tape</a>).</em></p>

- **Immutable golden image** with tools preinstalled, served through a
  copy-on-write qcow2 overlay per VM.
- **Fast lifecycle**: create, SSH, reset and destroy in seconds; CLI and a
  tabbed TUI dashboard.
- **GUI on demand**: XFCE desktop with SPICE access when a VM is created with
  `--gui`.
- **Per-VM network policies**: `allow`, `restricted` (domain/IP allowlist) or
  `none`, enforced with nftables.
- **virtiofs storage**: host bind mounts and named volumes, read-only or
  read-write.
- **Versioned golden images**, clones, internal snapshots, export/import and
  garbage collection.
- **ARTEX-ready workers**: `offbox new <vm> --artex` shares ARTEX data at
  `/app/data`, authorizes its worker public key and embeds the first-party MCP
  binaries and toolset in the golden image.

## Quick start

```bash
# From a git checkout (rootless Podman/Docker users can build with --docker)
./offbox check
./offbox build              # build the golden image if missing
./offbox setup              # once, with sudo: network helper + firewall setup

# Create and use a VM
./offbox new lab1
./offbox ssh lab1

# Or open the interactive TUI
./offbox tui                # ./offbox with no argument also launches it

# Optional: GUI VM and a restricted-network VM
./offbox new desktop --gui
./offbox gui desktop

./offbox new web --net restricted --domain example.com --ip 10.10.10.0/24
```

A golden image is kept versioned in `.cache/offbox-base-<checksum>.qcow2`
(~3.9 GiB). Host prerequisites, per-distribution packages and `make install`
are in [Installation](docs/installation.md); day-to-day commands are in
[Usage](docs/usage.md).

## Documentation

| Guide | What it covers |
| --- | --- |
| [Documentation index](docs/README.md) | all guides in one place |
| [Installation](docs/installation.md) | host prerequisites, packages per distribution, `offbox check`/`deps`, installed layout and state/cache paths |
| [Usage](docs/usage.md) | quick start, TUI, CLI reference, create options, shell completion, file copy, SSH tunnels and console rescue |
| [Networking](docs/networking.md) | `allow`/`restricted`/`none` policies, nftables/firewalld/Docker integration, limitations, host VPNs and reverse connections |
| [Storage and lifecycle](docs/storage.md) | virtiofs bind mounts and named volumes, snapshots, clones and VM export/import |
| [Golden images](docs/images.md) | versioned base images, host and Docker builds, provisioning pins, manifest and garbage collection |
| [Tools](docs/tools.md) | tools included in the image, wordlists, Tor/hashcat, runtime tool profiles, default account and console password |
| [Development](docs/development.md) | project structure, architecture, Makefile targets, tests, CI and legacy POC |
| [Troubleshooting](docs/troubleshooting.md) | common build, network, volume and VM issues |

## Security

This tooling is intended only for authorized penetration tests and labs. VMs
are disposable and meant to be destroyed after use; do not store sensitive data
in them. See [Networking](docs/networking.md) for the security model and known
network limitations.

## License

[MIT](LICENSE) © ncnlvp
