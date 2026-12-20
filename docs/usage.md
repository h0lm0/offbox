# Usage

[Back to README](../README.md) · [Documentation index](README.md)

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

GUI VMs autologin as `pwn` and have the XFCE screensaver/lock screen disabled
(and user switching disabled in LightDM), because `pwn` has a locked password
for key-only SSH. Idle periods therefore do not lock or log out the desktop.
If a VM is stuck at the LightDM greeter (for example after a manual logout),
restart LightDM from SSH to trigger autologin again:

```bash
./offbox ssh desktop -- 'sudo systemctl restart lightdm'
```

Create a VM restricted to selected domains/IPs:

```bash
./offbox new web --net restricted --domain example.com --domain api.example.com --ip 10.10.10.0/24
```

Share folders with the VM (Docker-like volumes):

```bash
./offbox new lab2 -v loot:/loot -v ~/engagements/clientA:/work -v ./wordlists:/wordlists:ro
```

In a checkout everything lives in `.state/` (project SSH key, VM metadata,
qcow2 overlays, cloud-init ISO, named volumes); a system install uses the XDG
state/cache directories (see [Installation](installation.md)). VMs run on
`qemu:///system` and can also be inspected with `virsh`/`virt-manager` if
needed.

## ARTEX remote worker integration

offbox can prepare a new VM as an ARTEX SSH execution host in one command.

One-time setup on the host:

```bash
./offbox artex setup --root /path/to/ARTEX   # save .state/artex.json + build MCP binaries into .cache/artex-mcp
make build && ./offbox build --docker --force # embed tools + ARTEX MCP binaries into the golden image
./offbox setup                                # sudo: installs the helper incl. direct Docker->VM forwarding rule
```

Create a new worker VM:

```bash
./offbox new lab2 --artex
```

`--artex` automatically:

- mounts `<ARTEX>/data` on `/app/data` (virtiofs) and writes the fstab entry;
- authorizes `<ARTEX>/keys/worker.pub` through cloud-init;
- adds the VM user to the `artex-worker` group (GID `10001`);
- verifies the first-party MCP binaries (`mcp-nmap`, `mcp-netexec`,
  `mcp-enum4linux`) are in `/usr/local/bin` (pushing them from
  `.cache/artex-mcp` if the VM uses an older golden image).

The golden image built after `offbox artex setup` already includes the ARTEX
MCP binaries and common AD/web/network/cracking tools (`enum4linux-ng` with
Samba, Impacket, Certipy, BloodHound, sqlmap, mitm6, evil-winrm, ffuf,
gobuster, whatweb, john, hydra, tshark, SNMP tools) plus `bubblewrap`.

In the ARTEX console, configure the remote worker settings with:

| Field | Value |
| --- | --- |
| host | the new VM IP (shown by `offbox new`) |
| port | `22` |
| user | `pwn` |
| root | `/app/data` |
| key_path | `/app/keys/worker` |
| known_hosts | `/app/keys/known_hosts` |

Trust/register the VM host key in ARTEX, then start tasks. Signed mission
scope files live in ARTEX `data/mcp-scopes` and are shared automatically; sign
new manifests for each target.

Only the ARTEX worker **public** key is injected into each VM; the private key
stays in ARTEX `keys/worker` and is never copied into the golden image or a VM.
Reusing one worker key across VMs is the default; separate ARTEX instances can
use separate keypairs.

## TUI (Bubble Tea)

`./offbox tui` (or `./offbox`) opens a btop-inspired full-screen dashboard built
with Bubble Tea and Lip Gloss. Colored framed panels fill the terminal, the top
bar shows the live clock, version and menu tabs, and host telemetry refreshes
every second.

- **VMs** — VM table plus a live details pane (state, type, keyboard layout,
  network/allowlist, resources, base image, IP, console status, volumes,
  snapshots) and a compact host monitor. A full creation form handles name,
  CLI/GUI, keyboard layout, network mode (`allow`/`restricted`/`none` with
  domains and IP/CIDR lists), vCPUs, memory, disk, volume specs and an optional
  console password. From the same tab you can SSH/start, stop, change the
  network policy, open the serial console or SPICE GUI, reset, destroy, clone,
  attach/detach volumes and create/restore/delete snapshots. The SPICE viewer
  launched with `G` runs in the background so the TUI remains usable.
- **Volumes** — named volumes with their host path and the VMs using them;
  create and delete named volumes, with a detail pane and host monitor.
- **Images** — versioned golden images (current marker, size, usage, modified
  date, checksum) with one-key garbage collection of unreferenced images.
- **Host** — btop-style live monitor: total CPU usage with a history graph and
  per-core breakdown, RAM/swap/cache gauges, filesystem usage bars, load
  average, uptime, network counters and process count, followed by
  version/platform information and the color-coded `offbox check`
  prerequisites.

| Key | Action |
| --- | --- |
| `1`–`4`, `Tab` / `Shift+Tab` | switch tabs (VMs, Volumes, Images, Host) |
| `↑`/`↓` or `j`/`k` | select an item |
| `Enter` | SSH into a running VM, or start a stopped one |
| `n` / `g` | open the full create form for a CLI / GUI VM |
| `u` / `s` | start / stop the selected VM |
| `m` | change the selected VM network policy (`allow`/`restricted`/`none` + allowlists) |
| `x` / `G` | serial console / SPICE display for a GUI VM (viewer runs in the background, TUI stays available) |
| `R` / `d` | reset / destroy (confirmation required) |
| `c` | clone configuration + disk (`--fresh` equivalent is CLI) |
| `v` / `V` | attach / detach a virtiofs volume (stopped VM) |
| `S` / `T` / `D` | create / restore / delete an internal snapshot (stopped VM) |
| `r` | refresh all data |
| `?` | help overlay |
| `q` / `Ctrl+C` | quit |

In the create form: `↑`/`↓` or `Tab` moves between fields, `←`/`→` toggles
CLI/GUI and network mode or adjusts numeric values, `Ctrl+S` creates and starts
the VM, `Esc` cancels. In the network policy dialog (`m`), `←`/`→` or space
cycles `allow`/`restricted`/`none`; restricted mode adds editable domain and
IP/CIDR fields, and `Ctrl+S` applies the change. Pressing `y` confirms
destructive dialogs; SSH and the serial console suspend/restore the terminal
through `tea.ExecProcess`, while the SPICE viewer is launched detached so the
TUI regains control immediately.

## Keyboard layout

New VMs default to the French AZERTY layout (`fr`) for both the serial/Linux
console and X11/LightDM. Override it at creation time with `--keymap`:

```bash
./offbox new desktop --gui --keymap fr    # default (AZERTY)
./offbox new desktop --gui --keymap us    # QWERTY US
./offbox new lab1 --keymap de
```

The layout is stored in the VM state (`offbox info <vm>` shows it) and written
by cloud-init to `/etc/vconsole.conf` and
`/etc/X11/xorg.conf.d/00-keyboard.conf`. Inside a running VM, switch it live
with `sudo localectl set-keymap us` for the console,
`setxkbmap us` (or XFCE Settings → Keyboard) for the current X session, or
reset/recreate the VM to apply the stored `--keymap`.

## Serial console rescue

If SSH is unavailable, enable a password for the serial console when creating
the VM:

```bash
./offbox new lab1 --console-password 'change-me'
./offbox console lab1
```

The password is stored in clear text in `.state/vms/<name>.json` (mode `0600`)
and in the cloud-init seed inside the VM state directory, because cloud-init
needs it to configure the account. SSH remains key-only
(`PasswordAuthentication no`); the password only unlocks the serial console.

## File copy and SSH tunnels

`./offbox cp` copies files or directories over `scp` using the project key:

```bash
./offbox cp ./payload.sh lab1:/tmp/
./offbox cp lab1:/etc/hosts ./hosts
```

`./offbox forward` (alias `tunnel`) forwards TCP ports over SSH:

```bash
# Host 127.0.0.1:8080 -> service reachable from the VM
./offbox forward lab1 8080:localhost:80

# Reverse: VM 127.0.0.1:4444 -> host-side service at localhost:4444
./offbox forward --reverse lab1 4444:localhost:4444
```

Both commands run in the foreground; press `Ctrl+C` to close the tunnel. For
connections from a target to a VM through a host VPN, see
[Networking](networking.md#host-vpns-openvpn-wireguard-htb).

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
- `--keymap LAYOUT` (default `fr`; console + X11 keyboard layout, e.g. `fr`, `us`, `de`, `gb`);
- `--cpus N` (default 2), `--mem MIB` (default 4096), `--disk GIB` (default 20);
- `--user <name>` (default `pwn`);
- `--ssh-key-file <file.pub>` to add extra public keys;
- `--console-password <password>` to enable serial/virsh console login for the
  VM user (stored in the VM state file with mode `0600`; SSH stays key-only);
- `--artex` to prepare the VM as an ARTEX remote worker (shared data volume,
  ARTEX worker public key, `artex-worker` group and MCP binaries);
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

## End-to-end self-test

After host or provisioning changes, validate a disposable VM end-to-end:

```bash
./offbox selftest            # create, test tools/Tor/volumes/network/reset, destroy
./offbox selftest --keep     # keep the test VM for inspection
```

See [Development](development.md#testing) for details.
