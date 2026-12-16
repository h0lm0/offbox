package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/ncnlvp/offbox/internal/core"
	"github.com/ncnlvp/offbox/internal/egress"
	"github.com/spf13/cobra"
)

func cmdNet() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "net <name> [show|allow|restricted|none]",
		Short:             "show/change a VM network policy",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: completeNetArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			action := "show"
			if len(args) > 1 {
				action = args[1]
			}
			domains, _ := cmd.Flags().GetStringArray("domain")
			ips, _ := cmd.Flags().GetStringArray("ip")
			low := strings.ToLower(action)
			if low == "show" || low == "status" || low == "info" {
				mode := meta.Net.Mode
				if mode == "" {
					mode = "allow"
				}
				fmt.Printf("VM %s: mode=%s\n", meta.Name, mode)
				if len(meta.Net.Domains) > 0 {
					fmt.Println("  allowed domains: " + strings.Join(meta.Net.Domains, ", "))
				}
				if len(meta.Net.IPs) > 0 {
					fmt.Println("  allowed IP/CIDR: " + strings.Join(meta.Net.IPs, ", "))
				}
				switch mode {
				case "allow":
					fmt.Println("  (no restriction: the VM goes out like the host via libvirt NAT)")
				case "none":
					fmt.Println("  (external access blocked; host/SSH and VMs on the same bridge allowed)")
				default:
					fmt.Println("  (only listed destinations + DNS to the gateway are allowed)")
				}
				if core.SetupDone() {
					if out, err := egress.HelperStatus(); err == nil && strings.TrimSpace(out) != "" {
						fmt.Println(strings.TrimSpace(out))
					}
				}
				return nil
			}
			mode, err := core.NormalizeNetMode(action)
			if err != nil {
				return err
			}
			if mode == "restricted" {
				ds, err := core.ValidateDomains(domains)
				if err != nil {
					return err
				}
				is, err := core.ValidateIPs(ips)
				if err != nil {
					return err
				}
				if len(ds) == 0 && len(is) == 0 {
					fmt.Fprintln(os.Stderr, "[!] restricted mode without --domain/--ip: all outbound traffic will be blocked")
				}
			}
			newMeta, err := core.SetNet(meta, mode, domains, ips)
			if err != nil {
				return err
			}
			fmt.Printf("[+] network for %s updated: %s\n", newMeta.Name, newMeta.Net.Mode)
			if len(newMeta.Net.Domains) > 0 {
				fmt.Println("[+] domains: " + strings.Join(newMeta.Net.Domains, ", "))
			}
			if len(newMeta.Net.IPs) > 0 {
				fmt.Println("[+] IP/CIDR: " + strings.Join(newMeta.Net.IPs, ", "))
			}
			return nil
		},
	}
	cmd.Flags().StringArray("domain", nil, "domain allowed in restricted mode (repeatable)")
	cmd.Flags().StringArray("ip", nil, "IP or CIDR allowed in restricted mode (repeatable)")
	return cmd
}

func cmdVolume() *cobra.Command {
	volCmd := &cobra.Command{
		Use:     "volume",
		Aliases: []string{"volumes", "vol"},
		Short:   "manage named volumes (.state/volumes)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listVolumes()
		},
	}
	lsCmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "list named volumes",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listVolumes()
		},
	}
	var yes, force bool
	rmCmd := &cobra.Command{
		Use:               "rm <name>",
		Aliases:           []string{"remove"},
		Short:             "delete a named volume",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeVolumeName,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				if !confirm(fmt.Sprintf("Permanently delete named volume '%s'? [y/N] ", args[0])) {
					fmt.Println("[+] cancelled")
					return nil
				}
			}
			path, err := core.RemoveNamedVolume(args[0], force)
			if err != nil {
				return err
			}
			fmt.Printf("[+] volume deleted: %s\n", path)
			return nil
		},
	}
	rmCmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	rmCmd.Flags().BoolVar(&force, "force", false, "delete even if used by a VM")
	attachCmd := &cobra.Command{
		Use:               "attach <vm> <HOST:GUEST[:ro|rw]>",
		Short:             "attach a virtiofs volume to a stopped VM",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeVolumeAttach,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.AttachVolume(args[0], args[1])
			if err != nil {
				return err
			}
			v := meta.Volumes[len(meta.Volumes)-1]
			fmt.Printf("[+] attached volume %s -> %s (tag %s) to %s\n", v.Source, v.Target, v.Tag, meta.Name)
			fmt.Printf("[+] start the VM with ./offbox up %s; the volume will be mounted automatically\n", meta.Name)
			return nil
		},
	}
	detachCmd := &cobra.Command{
		Use:               "detach <vm> <GUEST_TARGET>",
		Short:             "detach a virtiofs volume from a stopped VM",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeVolumeDetach,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.DetachVolume(args[0], args[1])
			if err != nil {
				return err
			}
			fmt.Printf("[+] detached volume at %s from %s\n", args[1], meta.Name)
			return nil
		},
	}
	createCmd := &cobra.Command{
		Use:   "create <name>",
		Short: "create an empty named volume",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			v, err := core.CreateNamedVolume(args[0])
			if err != nil {
				return err
			}
			fmt.Printf("[+] named volume created: %s (%s)\n", v.Name, v.Path)
			return nil
		},
	}
	exportCmd := &cobra.Command{
		Use:               "export <name> <archive.tar.gz>",
		Short:             "export a named volume to a compressed archive",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeVolumeName,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := core.ExportNamedVolume(args[0], args[1]); err != nil {
				return err
			}
			fmt.Printf("[+] named volume %s exported to %s\n", args[0], args[1])
			return nil
		},
	}
	importCmd := &cobra.Command{
		Use:   "import <archive.tar.gz> <name>",
		Short: "import a named volume archive as a new named volume",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := core.ImportNamedVolume(args[0], args[1]); err != nil {
				return err
			}
			fmt.Printf("[+] named volume %s imported\n", args[1])
			return nil
		},
	}
	volCmd.AddCommand(lsCmd, rmCmd, createCmd, attachCmd, detachCmd, exportCmd, importCmd)
	return volCmd
}

func listVolumes() error {
	vols := core.ListNamedVolumes()
	if len(vols) == 0 {
		fmt.Println("[+] no named volumes (use -v name:/path when creating a VM)")
		return nil
	}
	fmt.Printf("%-24s %-40s %s\n", "NAME", "HOST PATH", "USED BY")
	fmt.Println(strings.Repeat("-", 90))
	for _, v := range vols {
		used := strings.Join(v.UsedBy, ",")
		if used == "" {
			used = "-"
		}
		fmt.Printf("%-24s %-40s %s\n", v.Name, v.Path, used)
	}
	return nil
}
