package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ncnlvp/offbox/internal/core"
	"github.com/ncnlvp/offbox/internal/version"
	"github.com/spf13/cobra"
)

func cmdVersion() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "print offbox version and build metadata",
		RunE: func(cmd *cobra.Command, args []string) error {
			if asJSON {
				fmt.Println(version.JSON())
				return nil
			}
			fmt.Println(version.String())
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print version as JSON")
	return cmd
}

func cmdUninstall() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "remove host network integration (keeps VMs, images, volumes)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				if !confirm("Remove offbox host helper, timer, sudoers, firewalld policy and firewall rules? [y/N] ") {
					fmt.Println("[+] cancelled")
					return nil
				}
			}
			if err := core.UninstallNetwork(); err != nil {
				return err
			}
			fmt.Println("[+] offbox host integration removed (VM state, images and volumes preserved)")
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

func cmdDeps() *cobra.Command {
	var install bool
	cmd := &cobra.Command{
		Use:   "deps",
		Short: "show or install host dependencies for this distribution",
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := core.DetectDistro()
			if err != nil {
				return err
			}
			fmt.Printf("Distribution : %s\n", d.PrettyName)
			fmt.Printf("Family       : %s (%s)\n", d.Family, d.Manager)
			fmt.Printf("Required     : %s\n", strings.Join(d.Required, " "))
			if len(d.Optional) > 0 {
				fmt.Printf("Optional     : %s\n", strings.Join(d.Optional, " "))
			}
			if !install {
				fmt.Println("[+] run with --install to install packages (sudo required)")
				return nil
			}
			fmt.Println("[+] installing host dependencies (sudo required)")
			if err := core.InstallHostDeps(d); err != nil {
				return err
			}
			fmt.Println("[+] host dependencies installed")
			return nil
		},
	}
	cmd.Flags().BoolVar(&install, "install", false, "install packages with the detected package manager")
	return cmd
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func cmdGC() *cobra.Command {
	var yes, dryRun bool
	cmd := &cobra.Command{
		Use:     "gc",
		Aliases: []string{"prune"},
		Short:   "remove unreferenced golden images, temp files and builder leftovers",
		RunE: func(cmd *cobra.Command, args []string) error {
			bases, temps, buildExists, bytes, err := core.PlanGC()
			if err != nil {
				return err
			}
			if len(bases) == 0 && len(temps) == 0 && !buildExists {
				fmt.Println("[+] nothing to clean")
				return nil
			}
			for _, b := range bases {
				fmt.Printf("[+] would remove base image: %s\n", b)
			}
			for _, t := range temps {
				fmt.Printf("[+] would remove temp file: %s\n", t)
			}
			if buildExists {
				fmt.Printf("[+] would remove builder leftovers: %s\n", core.BuildDir)
			}
			fmt.Printf("[+] reclaimable: %s\n", humanBytes(bytes))
			if dryRun {
				return nil
			}
			if !yes {
				if !confirm(fmt.Sprintf("Remove these files and free ~%s? [y/N] ", humanBytes(bytes))) {
					fmt.Println("[+] cancelled")
					return nil
				}
			}
			res, err := core.GC()
			if err != nil {
				return err
			}
			fmt.Printf("[+] removed %d base image(s), %d temp file(s), build leftovers=%v; reclaimed %s\n",
				len(res.RemovedBases), len(res.RemovedTemps), res.RemovedBuild, humanBytes(res.ReclaimedBytes))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "only show what would be removed")
	return cmd
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// splitVMRemote parses "vm:path" if vm names an existing VM.
func splitVMRemote(spec string) (string, string, bool) {
	idx := strings.IndexByte(spec, ':')
	if idx <= 0 {
		return "", spec, false
	}
	name, path := spec[:idx], spec[idx+1:]
	if _, err := core.LoadMeta(name); err != nil {
		return "", spec, false
	}
	return name, path, true
}

func cmdCP() *cobra.Command {
	return &cobra.Command{
		Use:   "cp <src> <dst>",
		Short: "copy files/directories to or from a running VM (VM:PATH)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			srcVM, srcPath, srcRemote := splitVMRemote(args[0])
			dstVM, dstPath, dstRemote := splitVMRemote(args[1])
			if srcRemote == dstRemote {
				return errors.New("exactly one of <src>/<dst> must be VM:PATH (VM to host or host to VM); remote-to-remote is not supported")
			}
			vmName := srcVM
			if dstRemote {
				vmName = dstVM
			}
			meta, err := core.LoadMeta(vmName)
			if err != nil {
				return err
			}
			if core.DomainState(vmName) != "running" {
				return fmt.Errorf("%s is not running (./offbox up %s)", vmName, vmName)
			}
			ip := core.GetVMIP(vmName)
			if ip == "" {
				ip, _, err = core.WaitForSSH(meta, 60*time.Second)
				if err != nil {
					return err
				}
			}
			key, _, err := core.ProjectKey()
			if err != nil {
				return err
			}
			user := meta.User
			if user == "" {
				user = core.DefaultUser
			}
			remoteSpec := fmt.Sprintf("%s@%s:%s", user, ip, shellQuote(srcPath))
			if dstRemote {
				remoteSpec = fmt.Sprintf("%s@%s:%s", user, ip, shellQuote(dstPath))
			}
			scpArgs := []string{
				"-r", "-i", key,
				"-o", "IdentitiesOnly=yes",
				"-o", "UserKnownHostsFile=/dev/null",
				"-o", "StrictHostKeyChecking=no",
				"-o", "LogLevel=ERROR",
			}
			if srcRemote {
				scpArgs = append(scpArgs, "--", remoteSpec, dstPath)
			} else {
				scpArgs = append(scpArgs, "--", srcPath, remoteSpec)
			}
			c := exec.Command("scp", scpArgs...)
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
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

var forwardHostRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,253}$`)

func cmdForward() *cobra.Command {
	var reverse bool
	cmd := &cobra.Command{
		Use:               "forward <name> <port>:<host>:<port>",
		Aliases:           []string{"tunnel"},
		Short:             "forward TCP ports between the host and a running VM over SSH",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeVMName,
		RunE: func(cmd *cobra.Command, args []string) error {
			meta, err := core.LoadMeta(args[0])
			if err != nil {
				return err
			}
			parts := strings.Split(args[1], ":")
			if len(parts) != 3 {
				return errors.New("mapping must be LOCAL_PORT:REMOTE_HOST:REMOTE_PORT (or with --reverse REMOTE_PORT:LOCAL_HOST:LOCAL_PORT)")
			}
			checkPort := func(s string) (int, error) {
				n, err := strconv.Atoi(s)
				if err != nil || n < 1 || n > 65535 {
					return 0, fmt.Errorf("invalid port %q", s)
				}
				return n, nil
			}
			lp, err := checkPort(parts[0])
			if err != nil {
				return err
			}
			rp, err := checkPort(parts[2])
			if err != nil {
				return err
			}
			if !forwardHostRe.MatchString(parts[1]) {
				return fmt.Errorf("invalid remote host %q", parts[1])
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
			key, _, err := core.ProjectKey()
			if err != nil {
				return err
			}
			user := meta.User
			if user == "" {
				user = core.DefaultUser
			}
			forwardFlag := "-L"
			if reverse {
				forwardFlag = "-R"
				fmt.Printf("[+] forwarding VM 127.0.0.1:%d -> host %s:%d via %s (Ctrl+C to stop)\n", lp, parts[1], rp, meta.Name)
			} else {
				fmt.Printf("[+] forwarding host 127.0.0.1:%d -> VM-side %s:%d via %s (Ctrl+C to stop)\n", lp, parts[1], rp, meta.Name)
			}
			mapping := fmt.Sprintf("127.0.0.1:%d:%s:%d", lp, parts[1], rp)
			c := exec.Command("ssh",
				"-i", key,
				"-o", "IdentitiesOnly=yes",
				"-o", "UserKnownHostsFile=/dev/null",
				"-o", "StrictHostKeyChecking=no",
				"-o", "LogLevel=ERROR",
				"-o", "ExitOnForwardFailure=yes",
				"-N", forwardFlag, mapping,
				fmt.Sprintf("%s@%s", user, ip),
			)
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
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
	cmd.Flags().BoolVarP(&reverse, "reverse", "R", false, "reverse forward: VM port -> host/network service")
	return cmd
}
