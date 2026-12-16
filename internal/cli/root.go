// Package cli implements the offbox Cobra command line interface.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ncnlvp/offbox/internal/core"
	"github.com/ncnlvp/offbox/internal/tui"
	"github.com/spf13/cobra"
)

// ExitError carries a specific exit code (for ssh/console propagation).
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

func isTTY() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func confirm(prompt string) bool {
	fmt.Print(prompt)
	r := bufio.NewReader(os.Stdin)
	line, _ := r.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "o", "oui":
		return true
	}
	return false
}

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "offbox",
		Short:         "Disposable pentest VMs (KVM/libvirt + cloud-init)",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return core.Init()
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && isTTY() {
				return tui.Run()
			}
			return cmd.Help()
		},
	}
	root.AddCommand(
		cmdCheck(),
		cmdSetup(),
		cmdBuild(),
		cmdNew(),
		cmdCreate(),
		cmdUp(),
		cmdStop(),
		cmdDestroy(),
		cmdReset(),
		cmdList(),
		cmdInfo(),
		cmdSSH(),
		cmdConsole(),
		cmdGUI(),
		cmdNet(),
		cmdVolume(),
		cmdVersion(),
		cmdUninstall(),
		cmdDeps(),
		cmdGC(),
		cmdCP(),
		cmdForward(),
		cmdClone(),
		cmdSnapshot(),
		cmdExport(),
		cmdImport(),
		cmdTools(),
		cmdArtex(),
		cmdSelfTest(),
		cmdTUI(),
	)
	return root
}

func cmdTUI() *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "interactive terminal UI (Bubble Tea)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isTTY() {
				return errors.New("the TUI requires an interactive terminal")
			}
			return tui.Run()
		},
	}
}

func cmdCheck() *cobra.Command {
	return &cobra.Command{
		Use:     "check",
		Aliases: []string{"doctor"},
		Short:   "check host prerequisites",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("== Host check ==")
			for _, it := range core.CheckHost() {
				status := "ok   "
				if !it.OK {
					if it.Missing {
						status = "absent"
					} else {
						status = "ERROR"
					}
				}
				if it.Label != "" && it.Label != "MISSING" {
					fmt.Printf("%-6s %-12s %s\n", status, it.Label, it.Detail)
				} else {
					fmt.Printf("%-6s %s\n", status, it.Detail)
				}
			}
			if label := core.BaseImageSizeLabel(); label != "" {
				fmt.Printf("[+] %s\n", label)
			}
			return nil
		},
	}
}

func cmdSetup() *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "one-time network setup (sudo: nft helper + firewalld)",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("[+] network setup (sudo required once)")
			if err := core.SetupNetwork(); err != nil {
				return err
			}
			fmt.Println("[+] network setup complete")
			return nil
		},
	}
}

func cmdBuild() *cobra.Command {
	var force bool
	var docker bool
	var timeoutSec float64
	cmd := &cobra.Command{
		Use:   "build",
		Short: "build the golden Fedora image with all tools",
		RunE: func(cmd *cobra.Command, args []string) error {
			progress := func(msg string) { fmt.Printf("[+] %s\n", msg) }
			timeout := time.Duration(timeoutSec * float64(time.Second))
			if docker {
				return core.BuildImageWithContainer(force, timeout, progress)
			}
			return core.BuildBaseImage(force, timeout, progress)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "rebuild even if the image already exists")
	cmd.Flags().BoolVar(&docker, "docker", false, "build the golden image inside the Docker build image (docker/Dockerfile)")
	cmd.Flags().Float64Var(&timeoutSec, "timeout", 2400, "max provisioning timeout in seconds")
	return cmd
}

func interactiveSSH(meta core.Meta, ip string, command []string, batch bool) error {
	c, err := core.SSHCommand(meta, ip, command, batch)
	if err != nil {
		return err
	}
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
}
