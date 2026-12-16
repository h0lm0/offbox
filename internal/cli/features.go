package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ncnlvp/offbox/internal/core"
	"github.com/spf13/cobra"
)

func cmdClone() *cobra.Command {
	var fresh, start bool
	cmd := &cobra.Command{
		Use:               "clone <source> <destination>",
		Short:             "clone a VM configuration and disk (or use --fresh for a clean disk)",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.CloneVM(core.CloneOpts{Source: args[0], Dest: args[1], Fresh: fresh})
			if err != nil {
				return err
			}
			msg := "disk copied"
			if fresh {
				msg = "fresh disk"
			}
			fmt.Printf("[+] VM %s cloned to %s (%s, new MAC/UUID)\n", args[0], meta.Name, msg)
			if start {
				res, err := core.StartVM(meta)
				if err != nil {
					return err
				}
				printSummary(meta, res.IP, &res.Duration)
				return nil
			}
			fmt.Printf("[+] start it with: ./offbox up %s\n", meta.Name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&fresh, "fresh", false, "create a clean disk from the golden image instead of copying the source disk")
	cmd.Flags().BoolVar(&start, "start", false, "start the clone after cloning")
	return cmd
}

func cmdSnapshot() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "snapshot <vm> [ls|create <tag>|restore <tag>|delete <tag>]",
		Aliases: []string{"snap", "snapshots"},
		Short:   "manage internal qcow2 snapshots of a VM disk (stopped VM)",
		Args:    cobra.RangeArgs(1, 3),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completeVMName(cmd, args, toComplete)
			case 1:
				return []string{
					"ls\tlist snapshots",
					"create\tcreate a snapshot",
					"restore\trestore a snapshot",
					"delete\tdelete a snapshot",
				}, cobra.ShellCompDirectiveNoFileComp
			case 2:
				if args[1] == "restore" || args[1] == "delete" {
					return core.SnapshotNames(args[0]), cobra.ShellCompDirectiveNoFileComp
				}
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			action := "ls"
			if len(args) > 1 {
				action = strings.ToLower(args[1])
			}
			switch action {
			case "ls", "list":
				snaps, err := core.ListSnapshots(name)
				if err != nil {
					return err
				}
				if len(snaps) == 0 {
					fmt.Printf("[+] no snapshots for %s\n", name)
					return nil
				}
				fmt.Printf("%-24s %-22s %s\n", "TAG", "DATE (UTC)", "SIZE")
				fmt.Println(strings.Repeat("-", 60))
				for _, s := range snaps {
					fmt.Printf("%-24s %-22s %s\n", s.Name, core.FormatSnapshotDate(s), humanBytes(s.Size))
				}
				return nil
			case "create":
				if len(args) < 3 {
					return errors.New("usage: offbox snapshot <vm> create <tag>")
				}
				if err := core.CreateSnapshot(name, args[2]); err != nil {
					return err
				}
				fmt.Printf("[+] snapshot %q created for %s\n", args[2], name)
				return nil
			case "restore":
				if len(args) < 3 {
					return errors.New("usage: offbox snapshot <vm> restore <tag>")
				}
				if err := core.RestoreSnapshot(name, args[2]); err != nil {
					return err
				}
				fmt.Printf("[+] snapshot %q restored for %s (start with ./offbox up %s)\n", args[2], name, name)
				return nil
			case "delete", "rm", "del":
				if len(args) < 3 {
					return errors.New("usage: offbox snapshot <vm> delete <tag>")
				}
				if err := core.DeleteSnapshot(name, args[2]); err != nil {
					return err
				}
				fmt.Printf("[+] snapshot %q deleted from %s\n", args[2], name)
				return nil
			default:
				return fmt.Errorf("unknown snapshot action %q (ls, create, restore, delete)", args[1])
			}
		},
	}
	return cmd
}

func cmdExport() *cobra.Command {
	return &cobra.Command{
		Use:               "export <vm> <archive.tar.gz>",
		Short:             "export a stopped VM (manifest + disk) to a compressed archive",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := core.ExportVM(args[0], args[1]); err != nil {
				return err
			}
			fmt.Printf("[+] VM %s exported to %s (volumes not included; use ./offbox volume export)\n", args[0], args[1])
			return nil
		},
	}
}

func cmdImport() *cobra.Command {
	return &cobra.Command{
		Use:   "import <archive.tar.gz> [new-name]",
		Short: "import a VM archive created by offbox export",
		Args:  cobra.RangeArgs(1, 2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveDefault
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := ""
			if len(args) > 1 {
				name = args[1]
			}
			meta, err := core.ImportVM(args[0], name)
			if err != nil {
				return err
			}
			fmt.Printf("[+] VM %s imported (MAC/UUID regenerated)\n", meta.Name)
			fmt.Printf("[+] start it with: ./offbox up %s\n", meta.Name)
			return nil
		},
	}
}

func cmdTools() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tools",
		Short: "list tool profiles or install them inside a running VM",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listToolProfiles("")
		},
	}
	listCmd := &cobra.Command{
		Use:     "list [profile]",
		Aliases: []string{"ls", "show"},
		Short:   "list available tool profiles",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := ""
			if len(args) > 0 {
				name = args[0]
			}
			return listToolProfiles(name)
		},
	}
	addCmd := &cobra.Command{
		Use:   "add <vm> <profile|package>...",
		Short: "install tool profiles or Fedora packages inside a running VM",
		Args:  cobra.MinimumNArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return completeVMName(cmd, args, toComplete)
			}
			var out []string
			for _, p := range core.ToolProfiles() {
				out = append(out, p.Name+"\t"+p.Title)
			}
			out = append(out, "all\tinstall every profile")
			return out, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			return core.InstallTools(meta, args[1:], os.Stdout)
		},
	}
	cmd.AddCommand(listCmd, addCmd)
	return cmd
}

func listToolProfiles(only string) error {
	found := false
	for _, p := range core.ToolProfiles() {
		if only != "" && p.Name != strings.ToLower(only) {
			continue
		}
		found = true
		fmt.Printf("%-10s %s\n", p.Name, p.Title)
		fmt.Printf("           %s\n", p.Description)
		if len(p.Packages) > 0 {
			fmt.Printf("           packages: %s\n", strings.Join(p.Packages, " "))
		}
		if len(p.Pipx) > 0 {
			fmt.Printf("           pipx: %s\n", strings.Join(p.Pipx, " "))
		}
		if len(p.RootCmds) > 0 {
			fmt.Printf("           commands: %s\n", strings.Join(p.RootCmds, "; "))
		}
	}
	if only != "" && !found {
		return fmt.Errorf("unknown tool profile %q (see: ./offbox tools list)", only)
	}
	fmt.Println("[+] install in a running VM: ./offbox tools add <vm> <profile|package>... (use 'all' for every profile)")
	return nil
}

func cmdSelfTest() *cobra.Command {
	var keep bool
	var name string
	var timeoutSec float64
	cmd := &cobra.Command{
		Use:   "selftest",
		Short: "end-to-end smoke test in a disposable VM (tools, Tor, volumes, network, reset)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isTTY() {
				fmt.Println("[+] running selftest (non-interactive)")
			}
			return core.RunSelfTest(core.SelfTestOpts{
				Name:    name,
				Keep:    keep,
				Timeout: time.Duration(timeoutSec * float64(time.Second)),
				Progress: func(msg string) {
					fmt.Printf("[+] %s\n", msg)
				},
			})
		},
	}
	cmd.Flags().BoolVar(&keep, "keep", false, "keep the temporary VM (and volumes) after a successful test")
	cmd.Flags().StringVar(&name, "name", "", "VM name to use for the selftest")
	cmd.Flags().Float64Var(&timeoutSec, "timeout", 480, "maximum selftest duration in seconds")
	return cmd
}
