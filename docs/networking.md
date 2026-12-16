# Networking

[Back to README](../README.md) · [Documentation index](README.md)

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

## Direct access from Docker / ARTEX containers

The libvirt nftables backend rejects new forwarded connections into `virbr0`
from other bridges by default (`ip libvirt_network` chain `guest_input`). A
firewalld policy cannot override that earlier reject. `offbox setup` installs a
helper rule that accepts traffic from the Docker address pool
(`172.16.0.0/12`) to `192.168.122.0/24` in the libvirt `guest_input` chain:

```text
insert rule ip libvirt_network guest_input oifname "virbr0" \
  ip saddr 172.16.0.0/12 ip daddr 192.168.122.0/24 accept comment "offbox-docker-in"
```

The `offbox-egress-sync` timer re-applies it if libvirt recreates its table.
`./offbox uninstall` removes it. With this rule in place, containers (including
ARTEX) can reach any offbox VM directly by its `192.168.122.x` IP without a
per-VM relay; rerun `./offbox setup` once after upgrading offbox.

## Host VPNs (OpenVPN, WireGuard, HTB)

Host VPNs such as `openvpn --config ...` for Hack The Box work with offbox VMs
in `allow` mode without extra configuration:

- the VM sits behind the libvirt NAT (`192.168.122.0/24`);
- the host routes traffic for VPN subnets through `tun0`/`wg0`;
- the offbox postrouting rule `ip saddr 192.168.122.0/24 oifname != "virbr0"
  masquerade` NATs the VM traffic onto the VPN interface.

Targets on the VPN see connections from the host's VPN IP, not from the VM's
`192.168.122.x` address. If the VPN pushes a default route, all VM Internet
traffic also goes through it; with a split tunnel only the pushed subnets use
the VPN.

Verify the path after starting the VPN:

```bash
ip -4 route get 10.10.10.5        # host: should show dev tun0/wg0
./offbox ssh lab1 -- 'nmap -Pn -p 80,443 10.10.10.5'
```

In `restricted` mode, allow the VPN subnet explicitly, for example:

```bash
./offbox net lab1 restricted --ip 10.10.0.0/16
```

`none` blocks all egress, including VPN destinations.

### Reverse connections from VPN targets

A VPN target cannot reach the VM's private `192.168.122.x` address directly.
For a reverse shell or callback, relay a port from the host's VPN IP to the VM:

```bash
ssh -N -L <host-tun0-ip>:4444:127.0.0.1:4444 \
  -i .state/keys/id_ed25519 \
  pwn@<vm-ip>
```

The target connects to `<host-tun0-ip>:4444`, and the host forwards it to port
`4444` in the VM. `./offbox forward` currently binds only `127.0.0.1`; use an
SSH `-L` tunnel bound to the VPN interface for inbound connections from the
VPN.

Alternatively, install OpenVPN inside the VM (`./offbox tools add <vm> openvpn`)
and run the client there if you want the VM itself to have a VPN IP and receive
connections directly on the tunnel.

## Related topics

- [Usage: file copy and SSH tunnels](usage.md#file-copy-and-ssh-tunnels)
- [Installation](installation.md) — host packages and `offbox setup`
- [Troubleshooting](troubleshooting.md)
