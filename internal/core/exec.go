package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// CmdResult captures the output of a command.
type CmdResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// RunOpts customizes RunCmd.
type RunOpts struct {
	Stdin   string
	Timeout time.Duration
	Env     []string
	Dir     string
}

// RunCmd runs a command capturing stdout/stderr.
func RunCmd(name string, args []string, opts RunOpts) (CmdResult, error) {
	ctx := context.Background()
	var cancel context.CancelFunc
	if opts.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if opts.Env != nil {
		cmd.Env = opts.Env
	}
	if opts.Stdin != "" {
		cmd.Stdin = strings.NewReader(opts.Stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	res := CmdResult{Stdout: out.String(), Stderr: errb.String()}
	if ctx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("command timed out: %s", name)
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.ExitCode = ee.ExitCode()
		} else {
			res.ExitCode = 1
		}
		return res, err
	}
	return res, nil
}

// RunCapture is a convenience wrapper for quick commands.
func RunCapture(name string, args ...string) (CmdResult, error) {
	return RunCmd(name, args, RunOpts{})
}

func resultError(prefix string, res CmdResult, err error) error {
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(res.Stderr)
	if msg == "" {
		msg = strings.TrimSpace(res.Stdout)
	}
	if msg == "" {
		msg = err.Error()
	}
	return fmt.Errorf("%s: %s", prefix, msg)
}

// Virsh runs a virsh command on the configured libvirt URI.
func Virsh(args ...string) (CmdResult, error) {
	full := append([]string{"-c", LibvirtURI()}, args...)
	return RunCmd("virsh", full, RunOpts{})
}

// VirshOut runs virsh and returns trimmed stdout, error on failure.
func VirshOut(args ...string) (string, error) {
	res, err := Virsh(args...)
	if err != nil {
		return "", resultError("virsh "+firstArg(args), res, err)
	}
	return strings.TrimSpace(res.Stdout), nil
}

// VirshQuiet runs virsh ignoring errors and returns exit code/stdout.
func VirshQuiet(args ...string) CmdResult {
	res, _ := Virsh(args...)
	return res
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// LookPath wraps exec.LookPath.
func LookPath(name string) (string, bool) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", false
	}
	return p, true
}

// EnsureCommands verifies host commands exist.
func EnsureCommands(cmds ...string) error {
	var missing []string
	for _, c := range cmds {
		if _, ok := LookPath(c); !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing host commands: %s (install libvirt/qemu/genisoimage/openssh packages)", strings.Join(missing, ", "))
	}
	return nil
}

// SudoBash runs a root shell script attached to the current terminal.
func SudoBash(script string, args ...string) error {
	full := append([]string{"bash", script}, args...)
	cmd := exec.Command("sudo", full...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", script, err)
	}
	return nil
}

// ExecInteractive replaces the current process with an interactive command.
func ExecInteractive(name string, args []string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
