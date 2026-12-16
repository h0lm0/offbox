# offbox documentation

<p align="center">
  <img src="assets/logo.png" alt="offbox logo" width="260">
</p>

[Back to project README](../README.md)

This directory contains the detailed documentation for **offbox**, a Go CLI and
Bubble Tea TUI for disposable KVM/libvirt pentest VMs.

| Guide | Contents |
| --- | --- |
| [Installation](installation.md) | Host prerequisites, packages per distribution, `offbox check`/`deps`, installed layout and state/cache paths |
| [Usage](usage.md) | Quick start, ARTEX remote-worker integration, TUI, CLI reference, `new`/`create` options, shell completion, file copy, SSH tunnels and console rescue |
| [Networking](networking.md) | `allow`/`restricted`/`none` policies, nftables/firewalld/Docker integration, limitations, host VPNs and reverse connections |
| [Storage and lifecycle](storage.md) | virtiofs bind mounts and named volumes, snapshots, clones and VM export/import |
| [Golden images](images.md) | Versioned base images, host and Docker builds, provisioning pins, manifest and garbage collection |
| [Tools](tools.md) | Tools included in the image, wordlists, Tor/hashcat, runtime tool profiles, default account and console password |
| [Development](development.md) | Project structure, architecture, Makefile targets, tests, CI and legacy POC |
| [Troubleshooting](troubleshooting.md) | Common build, network, volume and VM issues |
