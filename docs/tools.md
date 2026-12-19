# Tools and runtime profiles

[Back to README](../README.md) · [Documentation index](README.md)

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
- **Containers**: Docker Engine (`docker`, `docker compose`, `docker buildx`)
  from the official Docker CE repository, with `docker.service` enabled. The
  default `pwn` user is added to the `docker` group by cloud-init, so
  `docker run` works without `sudo`.
- **Anonymity / proxying**: `tor` (`tor.service` enabled, local SOCKS5 on
  `127.0.0.1:9050`), `torsocks`, `proxychains`/`proxychains4` (configured to
  use the local Tor SOCKS5 proxy). Usage:
  `torsocks curl https://example.com`, `proxychains4 curl https://example.com`.
  Tor needs outbound Internet access: it will not bootstrap in `none` mode or
  unless Tor relay/guard IPs are reachable in `restricted` mode.
- **Languages**: Go 1.26, GCC/G++ (C/C++), Python 3.14 + pip, Ruby (bundled by
  Metasploit), make/cmake.
- **Desktop (optional, `--gui`)**: XFCE, LightDM with autologin for `pwn`,
  Firefox, SPICE agent. The XFCE screensaver/lock screen and LightDM user
  switching are disabled since `pwn` uses key-only SSH with a locked password.
  Keyboard layout defaults to French AZERTY (`fr`) for both console and X11;
  override with `--keymap us` (or `de`, `gb`, ...) at creation, or switch live
  with `localectl`/`setxkbmap`.

- **ARTEX integration**: `mcp-nmap`, `mcp-netexec` and `mcp-enum4linux`
  (built from the local ARTEX checkout during `offbox artex setup`/`offbox
  build`), plus `bubblewrap`, `enum4linux-ng` with Samba tools, Impacket,
  Certipy, BloodHound Python, `sqlmap`, `mitm6`, `evil-winrm`, `ffuf`,
  `gobuster`, `whatweb`, `john`, `hydra`, `tshark` and SNMP utilities. The
  image also defines the `artex-worker` group (GID `10001`) used by the shared
  ARTEX task directories.

## Runtime tool profiles

The golden image stays focused; additional classic tools can be installed in a
running VM with network access:

```bash
./offbox tools list                     # show profiles
./offbox tools add lab1 web             # install one profile
./offbox tools add lab1 ad network      # install several
./offbox tools add lab1 ffuf sqlmap     # raw Fedora package names also work
./offbox tools add lab1 all             # install every profile
```

| Profile | Tools |
| --- | --- |
| `ad` | Impacket, Certipy, evil-winrm, Kerberos/SMB/LDAP clients (`krb5-workstation`, `samba-client`, `openldap-clients`) |
| `web` | `ffuf`, `gobuster`, `whatweb`, `sqlmap` |
| `network` | Wireshark CLI (`tshark`), SNMP tools, `tcpdump`, `mitm6` |
| `cracking` | John the Ripper, Hydra (`hashcat` is already in the image) |
| `all` | Every profile above |

## Default account and console access

Default account: `pwn`, passwordless sudo, SSH key-only login (locked
password). The project key is generated in `.state/keys/id_ed25519`. SSH is
only reachable from the host (private libvirt network); in `--gui` mode the
SPICE display listens on `127.0.0.1` only. An optional `--console-password`
enables password login on the serial console and is kept in the state file
with mode `0600`. See [Usage: serial console rescue](usage.md#serial-console-rescue)
for the optional `--console-password`.
