package core

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ContainerEngine finds the available container engine (podman or docker).
func ContainerEngine() (string, error) {
	if env := strings.TrimSpace(os.Getenv("OFFBOX_CONTAINER_ENGINE")); env != "" {
		if strings.Contains(env, "/") {
			if st, err := os.Stat(env); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return env, nil
			}
			return "", fmt.Errorf("container engine not executable: %s", env)
		}
		if path, ok := LookPath(env); ok {
			return path, nil
		}
		return "", fmt.Errorf("container engine not found: %s", env)
	}
	for _, name := range []string{"podman", "docker"} {
		if path, ok := LookPath(name); ok {
			return path, nil
		}
	}
	return "", errors.New("no container engine found (install podman or docker, or set OFFBOX_CONTAINER_ENGINE)")
}

func engineIsRootless(engine string) bool {
	base := filepath.Base(engine)
	if base == "podman" {
		res, err := RunCmd(engine, []string{"info", "--format", "{{.Host.Security.Rootless}}"}, RunOpts{Timeout: 10 * time.Second})
		if err != nil {
			return false
		}
		return strings.EqualFold(strings.TrimSpace(res.Stdout), "true")
	}
	res, err := RunCmd(engine, []string{"info", "--format", "{{json .SecurityOptions}}"}, RunOpts{Timeout: 10 * time.Second})
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(res.Stdout), "rootless")
}

// BuildImageWithContainer builds the golden VM image using the project's
// Docker build image (docker/Dockerfile). The container needs /dev/kvm; it
// runs the Go builder directly with qemu-system-x86_64 and user-mode network.
func BuildImageWithContainer(force bool, timeout time.Duration, progress func(string)) error {
	if err := ensureInit(); err != nil {
		return err
	}
	logp := func(msg string) {
		if progress != nil {
			progress(msg)
		}
	}
	if cur, err := CurrentBaseImage(); err == nil && !force {
		logp(fmt.Sprintf("golden image already present: %s (use --force to rebuild)", cur))
		return nil
	}
	dockerfile := filepath.Join(Root, "docker", "Dockerfile")
	if _, err := os.Stat(dockerfile); err != nil {
		return fmt.Errorf("Dockerfile not found: %s", dockerfile)
	}
	engine, err := ContainerEngine()
	if err != nil {
		return err
	}
	image := strings.TrimSpace(os.Getenv("OFFBOX_BUILDER_IMAGE"))
	if image == "" {
		image = "offbox-builder:local"
	}
	if err := os.MkdirAll(CacheDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(StateDir, 0o755); err != nil {
		return err
	}

	logp(fmt.Sprintf("building container build image %s with %s...", image, filepath.Base(engine)))
	buildCmd := exec.Command(engine, "build", "-f", dockerfile, "-t", image, Root)
	buildCmd.Stdin = os.Stdin
	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr
	if err := buildCmd.Run(); err != nil {
		return fmt.Errorf("container image build failed: %w", err)
	}

	args := []string{"run", "--rm", "--device", "/dev/kvm"}
	if _, err := os.Stat("/sys/fs/selinux"); err == nil {
		// Avoid relabeling host files/directories (qcow2 backing images may
		// carry libvirt labels); the container is rootless/userns-confined and
		// only mounts .cache and .state.
		args = append(args, "--security-opt", "label=disable")
	}
	if !engineIsRootless(engine) {
		// Rootful engines write as container UID 0 by default: map the host
		// user so output files in .cache/.state stay owned by the caller.
		args = append(args, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()))
	}
	args = append(args,
		"-e", "HOME=/tmp",
		"-e", "OFFBOX_ROOT=/opt/offbox",
		"-v", CacheDir+":/opt/offbox/.cache",
		"-v", StateDir+":/opt/offbox/.state",
		image,
		"build",
	)
	if force {
		args = append(args, "--force")
	}
	if timeout > 0 {
		args = append(args, "--timeout", fmt.Sprintf("%.0f", timeout.Seconds()))
	}
	logp(fmt.Sprintf("running golden image build in container from %s", image))
	runCmd := exec.Command(engine, args...)
	runCmd.Stdin = os.Stdin
	runCmd.Stdout = os.Stdout
	runCmd.Stderr = os.Stderr
	if err := runCmd.Run(); err != nil {
		return fmt.Errorf("container build failed: %w", err)
	}
	cur, err := CurrentBaseImage()
	if err != nil {
		return fmt.Errorf("container build finished but golden image is missing: %w", err)
	}
	if info, err := os.Stat(cur); err != nil {
		return fmt.Errorf("container build finished but golden image is missing: %s", cur)
	} else {
		logp(fmt.Sprintf("container build finished: %s (%.2f GiB)", cur, humanGiB(info.Size())))
	}
	return nil
}
