package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ncnlvp/offbox/internal/core"
	"github.com/ncnlvp/offbox/internal/egress"
	"github.com/spf13/cobra"
)

func addCreateFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("gui", false, "VM with XFCE desktop + SPICE access")
	cmd.Flags().Bool("cli", false, "force CLI mode (no GUI)")
	cmd.Flags().String("net", "allow", "allow (default, NAT like host), restricted, none")
	cmd.Flags().StringArray("domain", nil, "domain allowed in restricted mode (repeatable)")
	cmd.Flags().StringArray("ip", nil, "IP or CIDR allowed in restricted mode (repeatable)")
	cmd.Flags().Int("cpus", core.DefaultVCPUs, "number of vCPUs")
	cmd.Flags().Int("mem", core.DefaultMemoryMiB, "memory in MiB")
	cmd.Flags().Int("disk", core.DefaultDiskGiB, "disk size in GiB")
	cmd.Flags().String("user", core.DefaultUser, "user inside the VM")
	cmd.Flags().String("ssh-key-file", "", "extra SSH public key file(s)")
	cmd.Flags().StringArrayP("volume", "v", nil, "share HOST:GUEST[:ro|rw] (repeatable, e.g. loot:/loot or ./data:/data)")
	cmd.Flags().String("console-password", "", "set a console/serial login password for the VM user (stored in state, mode 0600)")
	cmd.Flags().String("keymap", core.DefaultKeymap, "keyboard layout for console and X11 (default fr/azerty; e.g. fr, us, de, gb)")
	cmd.Flags().Bool("artex", false, "prepare the VM as an ARTEX remote worker (share ARTEX data at /app/data + authorize ARTEX worker key)")
}

func metaFromFlags(cmd *cobra.Command, name string) (core.Meta, error) {
	gui, _ := cmd.Flags().GetBool("gui")
	cliMode, _ := cmd.Flags().GetBool("cli")
	netMode, _ := cmd.Flags().GetString("net")
	domains, _ := cmd.Flags().GetStringArray("domain")
	ips, _ := cmd.Flags().GetStringArray("ip")
	cpus, _ := cmd.Flags().GetInt("cpus")
	mem, _ := cmd.Flags().GetInt("mem")
	disk, _ := cmd.Flags().GetInt("disk")
	user, _ := cmd.Flags().GetString("user")
	keyfile, _ := cmd.Flags().GetString("ssh-key-file")
	volumes, _ := cmd.Flags().GetStringArray("volume")
	consolePassword, _ := cmd.Flags().GetString("console-password")
	keymap, _ := cmd.Flags().GetString("keymap")
	artexMode, _ := cmd.Flags().GetBool("artex")
	var extraSSHKeys []string
	if artexMode {
		cfg, err := core.LoadArtexConfig()
		if err != nil {
			return core.Meta{}, err
		}
		volumes = append(volumes, cfg.DataDir+":"+core.ArtexDataTarget+":rw")
		keys, err := core.ReadSSHPublicKeys(cfg.WorkerPubKey)
		if err != nil {
			return core.Meta{}, fmt.Errorf("ARTEX worker public key: %w", err)
		}
		extraSSHKeys = keys
	}
	return core.BuildMeta(core.CreateOpts{
		Name:            name,
		GUI:             gui,
		ForceCLI:        cliMode,
		Net:             netMode,
		Domains:         domains,
		IPs:             ips,
		CPUs:            cpus,
		MemoryMiB:       mem,
		DiskGiB:         disk,
		User:            user,
		SSHKeyFile:      keyfile,
		Volumes:         volumes,
		ConsolePassword: consolePassword,
		Keymap:          keymap,
		ExtraSSHKeys:    extraSSHKeys,
		Artex:           artexMode,
	})
}

func printSummary(meta core.Meta, ip string, dur *time.Duration) {
	mode := meta.Net.Mode
	if mode == "" {
		mode = "allow"
	}
	extra := ""
	if mode == "restricted" {
		var parts []string
		if len(meta.Net.Domains) > 0 {
			parts = append(parts, "domain="+strings.Join(meta.Net.Domains, ","))
		}
		if len(meta.Net.IPs) > 0 {
			parts = append(parts, "ip="+strings.Join(meta.Net.IPs, ","))
		}
		if len(parts) > 0 {
			extra = " [" + strings.Join(parts, "; ") + "]"
		} else {
			extra = " [no destination allowed]"
		}
	}
	typ := "CLI"
	if meta.GUI {
		typ = "GUI (XFCE/SPICE)"
	}
	fmt.Printf("[+] VM %s — %s — %d vCPU / %d MiB / %d GiB\n", meta.Name, typ, meta.CPUs, meta.MemoryMiB, meta.DiskGiB)
	fmt.Printf("[+] network: %s%s\n", mode, extra)
	fmt.Printf("[+] keyboard layout: %s\n", core.KeymapForMeta(meta))
	for _, v := range core.VolumesForMeta(meta) {
		ro := "rw"
		if v.ReadOnly {
			ro = "ro"
		}
		fmt.Printf("[+] volume: %s → %s (%s)\n", v.Source, v.Target, ro)
	}
	if ip != "" {
		key, _, _ := core.ProjectKey()
		user := meta.User
		if user == "" {
			user = core.DefaultUser
		}
		line := fmt.Sprintf("SSH: ssh -i %s %s@%s", key, user, ip)
		if dur != nil {
			line += fmt.Sprintf("  (ready in %.1fs)", dur.Seconds())
		}
		fmt.Printf("[+] %s\n", line)
	}
	if meta.Artex {
		if ip != "" {
			fmt.Printf("[+] %s\n", core.ArtexRemoteHint(meta, ip))
		} else {
			fmt.Printf("[+] ARTEX worker VM: shared data at %s, worker key authorized\n", core.ArtexDataTarget)
		}
	}
	if meta.GUI {
		fmt.Printf("[+] GUI: ./offbox gui %s\n", meta.Name)
	}
	fmt.Printf("[+] enter the VM: ./offbox ssh %s\n", meta.Name)
}

func cmdNew() *cobra.Command {
	var sshAfter bool
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "create and start a disposable VM",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := metaFromFlags(cmd, args[0])
			if err != nil {
				return err
			}
			if err := core.CreateVM(meta); err != nil {
				return err
			}
			res, err := core.StartVM(meta)
			if err != nil {
				return err
			}
			printSummary(meta, res.IP, &res.Duration)
			if sshAfter {
				return interactiveSSH(meta, res.IP, nil, false)
			}
			return nil
		},
	}
	addCreateFlags(cmd)
	cmd.Flags().BoolVar(&sshAfter, "ssh", false, "open an SSH session after startup")
	return cmd
}

func cmdCreate() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "create a VM without starting it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := metaFromFlags(cmd, args[0])
			if err != nil {
				return err
			}
			if err := core.CreateVM(meta); err != nil {
				return err
			}
			fmt.Printf("[+] VM %s created (not started)\n", meta.Name)
			printSummary(meta, "", nil)
			fmt.Printf("[+] start it with: ./offbox up %s\n", meta.Name)
			return nil
		},
	}
	addCreateFlags(cmd)
	return cmd
}

func cmdUp() *cobra.Command {
	var sshAfter bool
	cmd := &cobra.Command{
		Use:               "up <name>",
		Aliases:           []string{"start"},
		Short:             "start a VM and wait for SSH",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			res, err := core.StartVM(meta)
			if err != nil {
				return err
			}
			printSummary(meta, res.IP, &res.Duration)
			if sshAfter {
				return interactiveSSH(meta, res.IP, nil, false)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&sshAfter, "ssh", false, "open SSH after startup")
	return cmd
}

func cmdStop() *cobra.Command {
	var force bool
	var timeout float64
	cmd := &cobra.Command{
		Use:               "stop <name>",
		Short:             "stop a VM",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			st := core.DomainState(meta.Name)
			if st == "absent" || st == "shut off" {
				fmt.Printf("[+] %s is already stopped\n", meta.Name)
				return nil
			}
			forced, err := core.StopVM(meta, force, time.Duration(timeout*float64(time.Second)))
			if err != nil {
				return err
			}
			if force {
				fmt.Printf("[+] %s stopped (destroy)\n", meta.Name)
			} else if forced {
				fmt.Fprintf(os.Stderr, "[!] graceful shutdown timed out, forcing destroy\n")
				fmt.Printf("[+] %s stopped\n", meta.Name)
			} else {
				fmt.Printf("[+] %s stopped gracefully\n", meta.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "force stop (destroy)")
	cmd.Flags().Float64Var(&timeout, "timeout", 20, "graceful shutdown timeout in seconds")
	return cmd
}

func cmdDestroy() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:               "destroy <name>",
		Short:             "permanently delete a VM and its disk",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			if !yes {
				if !confirm(fmt.Sprintf("Permanently destroy VM '%s' and its disk? [y/N] ", meta.Name)) {
					fmt.Println("[+] cancelled")
					return nil
				}
			}
			if err := core.DestroyVM(meta); err != nil {
				return err
			}
			fmt.Printf("[+] VM %s destroyed\n", meta.Name)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

func cmdReset() *cobra.Command {
	var yes, noStart, sshAfter bool
	cmd := &cobra.Command{
		Use:               "reset <name>",
		Short:             "reset a VM (fresh disk, same options and volumes)",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			old, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			if !yes {
				if !confirm(fmt.Sprintf("Reset VM '%s' (fresh disk, configuration preserved)? [y/N] ", old.Name)) {
					fmt.Println("[+] cancelled")
					return nil
				}
			}
			newMeta, err := core.ResetVM(old)
			if err != nil {
				return err
			}
			if noStart {
				fmt.Printf("[+] VM %s reset (not started)\n", newMeta.Name)
				return nil
			}
			res, err := core.StartVM(newMeta)
			if err != nil {
				return err
			}
			printSummary(newMeta, res.IP, &res.Duration)
			if sshAfter {
				return interactiveSSH(newMeta, res.IP, nil, false)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	cmd.Flags().BoolVar(&noStart, "no-start", false, "do not start after reset")
	cmd.Flags().BoolVar(&sshAfter, "ssh", false, "open SSH after startup")
	return cmd
}

func cmdList() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "list VMs",
		RunE: func(cmd *cobra.Command, args []string) error {
			infos := core.ListVMInfos()
			if len(infos) == 0 {
				fmt.Println("[+] no offbox VMs (create one: ./offbox new lab1)")
				return nil
			}
			fmt.Printf("%-16s %-10s %-5s %-12s %4s %6s %-15s\n", "NAME", "STATE", "TYPE", "NETWORK", "CPU", "RAM", "IP")
			fmt.Println(strings.Repeat("-", 78))
			for _, v := range infos {
				typ := "cli"
				if v.GUI {
					typ = "gui"
				}
				ip := v.IP
				if ip == "" {
					ip = "-"
				}
				fmt.Printf("%-16s %-10s %-5s %-12s %4d %6d %-15s\n",
					v.Name, v.State, typ, v.NetMode, v.CPUs, v.MemoryMiB, ip)
			}
			return nil
		},
	}
}

func cmdInfo() *cobra.Command {
	return &cobra.Command{
		Use:               "info <name>",
		Short:             "show VM details",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			st := core.DomainState(meta.Name)
			typ := "CLI"
			if meta.GUI {
				typ = "GUI (XFCE/SPICE)"
			}
			fmt.Printf("Name       : %s\n", meta.Name)
			fmt.Printf("State      : %s\n", st)
			fmt.Printf("Type       : %s\n", typ)
			fmt.Printf("Resources  : %d vCPU, %d MiB, %d GiB\n", meta.CPUs, meta.MemoryMiB, meta.DiskGiB)
			fmt.Printf("User       : %s\n", meta.User)
			fmt.Printf("Keyboard   : %s\n", core.KeymapForMeta(meta))
			fmt.Printf("MAC        : %s\n", meta.MAC)
			mode := meta.Net.Mode
			if mode == "" {
				mode = "allow"
			}
			fmt.Printf("Network    : %s\n", mode)
			if len(meta.Net.Domains) > 0 {
				fmt.Printf("  domains  : %s\n", strings.Join(meta.Net.Domains, ", "))
			}
			if len(meta.Net.IPs) > 0 {
				fmt.Printf("  IP/CIDR  : %s\n", strings.Join(meta.Net.IPs, ", "))
			}
			if meta.ConsolePassword != "" {
				fmt.Println("Console pw : set (serial console login enabled)")
			}
			if meta.BaseImage != "" {
				fmt.Printf("Base image : %s\n", meta.BaseImage)
			} else {
				fmt.Println("Base image : legacy")
			}
			vols := core.VolumesForMeta(meta)
			if len(vols) > 0 {
				fmt.Println("Volumes    :")
				for _, v := range vols {
					ro := "rw"
					if v.ReadOnly {
						ro = "ro"
					}
					fmt.Printf("  %s → %s (%s) [%s]\n", v.Source, v.Target, ro, v.Tag)
				}
			}
			if snaps, err := core.ListSnapshots(meta.Name); err == nil && len(snaps) > 0 {
				fmt.Println("Snapshots  :")
				for _, s := range snaps {
					fmt.Printf("  %s (%s, %s)\n", s.Name, core.FormatSnapshotDate(s), humanBytes(s.Size))
				}
			}
			if st == "running" {
				if ip := core.GetVMIP(meta.Name); ip != "" {
					key, _, _ := core.ProjectKey()
					fmt.Printf("IP         : %s\n", ip)
					fmt.Printf("SSH        : ssh -i %s %s@%s\n", key, meta.User, ip)
				}
				if meta.GUI {
					if uri, err := core.SpiceURI(meta); err == nil {
						fmt.Printf("SPICE      : %s\n", uri)
					}
				}
			}
			fmt.Printf("Disk       : %s\n", core.VMDiskPath(meta.Name))
			fmt.Printf("Created    : %s\n", meta.Created)
			if core.SetupDone() {
				if out, err := egress.HelperStatus(); err == nil && strings.TrimSpace(out) != "" {
					fmt.Println("--- egress rules ---")
					fmt.Println(strings.TrimSpace(out))
				}
			}
			return nil
		},
	}
}

func cmdSSH() *cobra.Command {
	cmd := &cobra.Command{
		Use:                "ssh <name> [-- command...]",
		Short:              "connect over SSH (or run a command)",
		DisableFlagParsing: true,
		ValidArgsFunction:  completeSSHArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
				return cmd.Help()
			}
			name := args[0]
			rest := args[1:]
			if len(rest) > 0 && rest[0] == "--" {
				rest = rest[1:]
			}
			meta, err := core.LoadMeta(name)
			if err != nil {
				return err
			}
			if core.DomainState(meta.Name) != "running" {
				return fmt.Errorf("%s is not running (./offbox up %s)", meta.Name, meta.Name)
			}
			ip := core.GetVMIP(meta.Name)
			if ip == "" {
				ip, _, err = core.WaitForSSH(meta, 60*time.Second)
				if err != nil {
					return err
				}
			}
			return interactiveSSH(meta, ip, rest, false)
		},
	}
	return cmd
}

func cmdConsole() *cobra.Command {
	return &cobra.Command{
		Use:               "console <name>",
		Short:             "virsh serial console",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			if !isTTY() {
				fmt.Fprintln(os.Stderr, "[!] virsh console requires an interactive terminal")
			}
			c := exec.Command("virsh", "-c", core.LibvirtURI(), "console", meta.Name)
			c.Stdin = os.Stdin
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					return &ExitError{Code: ee.ExitCode()}
				}
				return err
			}
			return nil
		},
	}
}

func cmdGUI() *cobra.Command {
	var printOnly bool
	cmd := &cobra.Command{
		Use:               "gui <name>",
		Short:             "open the SPICE display of a GUI VM",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			uri, err := core.SpiceURI(meta)
			if err != nil {
				return err
			}
			fmt.Printf("SPICE: %s\n", uri)
			if printOnly || (os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "") {
				fmt.Printf("Launch a SPICE client: spicy --uri '%s'\n", uri)
				return nil
			}
			for _, bin := range []string{"spicy", "remote-viewer", "virt-viewer"} {
				if path, ok := core.LookPath(bin); ok {
					argv := []string{"--uri", uri}
					if bin != "spicy" {
						argv = []string{"--connect", uri}
					}
					c := exec.Command(path, argv...)
					c.Stdin = os.Stdin
					c.Stdout = os.Stdout
					c.Stderr = os.Stderr
					if err := c.Run(); err != nil {
						return fmt.Errorf("SPICE client failed: %w", err)
					}
					return nil
				}
			}
			fmt.Printf("SPICE client not found. Install spicy/virt-viewer or use: spicy --uri '%s'\n", uri)
			return nil
		},
	}
	cmd.Flags().BoolVar(&printOnly, "print", false, "only print the SPICE URI")
	return cmd
}
