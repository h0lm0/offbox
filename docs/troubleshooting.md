# Troubleshooting

[Back to README](../README.md) · [Documentation index](README.md)

## Common issues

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
