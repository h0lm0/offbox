# Storage and VM lifecycle

[Back to README](../README.md) · [Documentation index](README.md)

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

## Snapshots

Snapshots are internal qcow2 snapshots of the VM overlay (the golden base image
itself is never modified). The VM must be stopped:

```bash
./offbox snapshot lab1 ls
./offbox snapshot lab1 create clean
./offbox snapshot lab1 restore clean
./offbox snapshot lab1 delete clean
```

## Clones

```bash
./offbox clone lab1 lab2
./offbox clone lab1 lab2 --fresh
```

`clone` copies the configuration and qcow2 disk overlay with a new MAC/UUID.
The source VM must be stopped for a disk copy. `--fresh` creates a clean disk
from the source VM's golden image instead.

## VM export and import

```bash
./offbox export lab1 lab1.tar.gz
./offbox import lab1.tar.gz
./offbox import lab1.tar.gz lab1-copy
```

`export` archives a manifest and the disk of a stopped VM. `import` restores it
with a new MAC/UUID and requires the matching golden image to be present in
`.cache`. Named/bind volume contents are not included in VM archives; export
named volumes separately with `./offbox volume export` and re-attach them.
