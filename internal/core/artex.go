package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// ArtexGroupName and ArtexGroupID are shared between the ARTEX controller
	// and its SSH workers: task directories are group-writable for this group.
	ArtexGroupName = "artex-worker"
	ArtexGroupID   = 10001
	// ArtexDataTarget is where the ARTEX data directory is mounted in a VM.
	ArtexDataTarget = "/app/data"
)

// ArtexConfig is the local checkout/config used by `offbox artex setup` and
// `offbox new --artex`. It contains no private key material.
type ArtexConfig struct {
	Root         string `json:"root"`
	DataDir      string `json:"data_dir"`
	WorkerPubKey string `json:"worker_pubkey"`
}

// ArtexConfigPath returns the local (gitignored) offbox ARTEX integration file.
func ArtexConfigPath() string {
	return filepath.Join(StateDir, "artex.json")
}

// ArtexMCPCacheDir returns the directory holding locally built ARTEX MCP
// binaries that are embedded into the golden image during build.
func ArtexMCPCacheDir() string {
	if v := strings.TrimSpace(os.Getenv("OFFBOX_ARTEX_MCP_DIR")); v != "" {
		if abs, err := filepath.Abs(v); err == nil {
			return abs
		}
		return v
	}
	return filepath.Join(CacheDir, "artex-mcp")
}

// ArtexMCPBinaryNames lists the first-party ARTEX MCP binaries installed in
// every golden image so offbox VMs work as ARTEX SSH workers out of the box.
func ArtexMCPBinaryNames() []string {
	return []string{"mcp-nmap", "mcp-netexec", "mcp-enum4linux"}
}

// artexMCPFiles returns the files to embed in the builder's ARTEX MCP ISO.
func artexMCPFiles() []string {
	dir := ArtexMCPCacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "mcp-") || name == "artex-commit" {
			out = append(out, filepath.Join(dir, name))
		}
	}
	sort.Strings(out)
	return out
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// ResolveArtexConfig validates an ARTEX checkout path (or explicit data/key
// paths) and derives the default keys/worker.pub and data directory.
func ResolveArtexConfig(root, dataDir, workerPubKey string) (ArtexConfig, error) {
	var cfg ArtexConfig
	root = strings.TrimSpace(root)
	if root == "" {
		return cfg, errors.New("ARTEX root is required: use --root /path/to/ARTEX or OFFBOX_ARTEX_ROOT")
	}
	absRoot, err := filepath.Abs(expandHome(root))
	if err != nil {
		return cfg, err
	}
	st, err := os.Stat(absRoot)
	if err != nil || !st.IsDir() {
		return cfg, fmt.Errorf("ARTEX checkout not found: %s", absRoot)
	}
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		dataDir = filepath.Join(absRoot, "data")
	} else {
		dataDir = expandHome(dataDir)
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return cfg, err
	}
	if st, err := os.Stat(absData); err != nil || !st.IsDir() {
		return cfg, fmt.Errorf("ARTEX data directory not found: %s", absData)
	}
	workerPubKey = strings.TrimSpace(workerPubKey)
	if workerPubKey == "" {
		workerPubKey = filepath.Join(absRoot, "keys", "worker.pub")
	} else {
		workerPubKey = expandHome(workerPubKey)
	}
	absKey, err := filepath.Abs(workerPubKey)
	if err != nil {
		return cfg, err
	}
	if _, err := ReadSSHPublicKeys(absKey); err != nil {
		return cfg, fmt.Errorf("ARTEX worker public key: %w", err)
	}
	return ArtexConfig{Root: absRoot, DataDir: absData, WorkerPubKey: absKey}, nil
}

// SaveArtexConfig writes the local integration config atomically.
func SaveArtexConfig(cfg ArtexConfig) error {
	if err := ensureInit(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := ArtexConfigPath() + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, ArtexConfigPath())
}

// LoadArtexConfig reads the saved integration config, with optional env
// overrides OFFBOX_ARTEX_ROOT / OFFBOX_ARTEX_DATA / OFFBOX_ARTEX_WORKER_PUBKEY.
func LoadArtexConfig() (ArtexConfig, error) {
	if err := ensureInit(); err != nil {
		return ArtexConfig{}, err
	}
	var cfg ArtexConfig
	if data, err := os.ReadFile(ArtexConfigPath()); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return ArtexConfig{}, fmt.Errorf("invalid ARTEX config %s: %w", ArtexConfigPath(), err)
		}
	}
	envRoot := strings.TrimSpace(os.Getenv("OFFBOX_ARTEX_ROOT"))
	envData := strings.TrimSpace(os.Getenv("OFFBOX_ARTEX_DATA"))
	envKey := strings.TrimSpace(os.Getenv("OFFBOX_ARTEX_WORKER_PUBKEY"))
	if envRoot != "" || envData != "" || envKey != "" {
		root := cfg.Root
		if envRoot != "" {
			root = envRoot
		}
		dataDir := cfg.DataDir
		if envData != "" {
			dataDir = envData
		}
		key := cfg.WorkerPubKey
		if envKey != "" {
			key = envKey
		}
		if envRoot == "" && root == "" {
			return ArtexConfig{}, errors.New("OFFBOX_ARTEX_DATA/OFFBOX_ARTEX_WORKER_PUBKEY require OFFBOX_ARTEX_ROOT or an existing config")
		}
		return ResolveArtexConfig(root, dataDir, key)
	}
	if cfg.Root == "" {
		return ArtexConfig{}, errors.New("ARTEX integration is not configured. Run once:\n    ./offbox artex setup --root /path/to/ARTEX")
	}
	return ResolveArtexConfig(cfg.Root, cfg.DataDir, cfg.WorkerPubKey)
}

func artexQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func artexSSHRun(meta Meta, ip, script string, timeout time.Duration) (CmdResult, error) {
	args, err := SSHArgs(meta, ip, []string{script}, true)
	if err != nil {
		return CmdResult{}, err
	}
	return RunCmd("ssh", args, RunOpts{Timeout: timeout})
}

// prepareArtexWorker is called after an ARTEX-enabled VM starts. It makes sure
// the VM user is in the shared GID 10001 group and that the ARTEX MCP binaries
// are installed (pushing cached binaries only for older golden images).
func prepareArtexWorker(meta Meta, ip string) error {
	user := meta.User
	if user == "" {
		user = DefaultUser
	}
	script := fmt.Sprintf(`set -e
if ! getent group %d >/dev/null 2>&1; then
  sudo groupadd -g %d %s
fi
grp="$(getent group %d | cut -d: -f1)"
if ! id -nG %s | tr ' ' '\n' | grep -qx "$grp"; then
  sudo usermod -aG "$grp" %s
fi
if [ ! -d %s ]; then
  echo "ARTEX shared volume is not mounted: %s" >&2
  exit 1
fi
`, ArtexGroupID, ArtexGroupID, ArtexGroupName, ArtexGroupID, artexQuote(user), artexQuote(user), ArtexDataTarget, ArtexDataTarget)
	if res, err := artexSSHRun(meta, ip, script, 45*time.Second); err != nil {
		return fmt.Errorf("configure ARTEX worker group: %v: %s", err, strings.TrimSpace(res.Stderr+res.Stdout))
	}
	return syncArtexMCPs(meta, ip)
}

// syncArtexMCPs verifies the first-party MCP binaries exist in the VM and
// copies them from the local offbox cache when an older golden image is used.
func syncArtexMCPs(meta Meta, ip string) error {
	names := ArtexMCPBinaryNames()
	var check strings.Builder
	check.WriteString("missing=''\n")
	for _, b := range names {
		fmt.Fprintf(&check, "test -x %s || missing=\"$missing %s\"\n", artexQuote("/usr/local/bin/"+b), b)
	}
	check.WriteString("if [ -n \"$missing\" ]; then echo \"$missing\"; exit 10; fi\n")
	if _, err := artexSSHRun(meta, ip, check.String(), 30*time.Second); err == nil {
		return nil
	}
	dir := ArtexMCPCacheDir()
	for _, b := range names {
		local := filepath.Join(dir, b)
		f, err := os.Open(local)
		if err != nil {
			return fmt.Errorf("ARTEX MCP binary %s missing in VM and in %s (run: ./offbox artex setup --root /path/to/ARTEX)", b, dir)
		}
		remote := fmt.Sprintf(
			"sudo tee /tmp/%s >/dev/null && sudo install -o root -g root -m 0755 /tmp/%s /usr/local/bin/%s && sudo rm -f /tmp/%s",
			b, b, b, b)
		args, aerr := SSHArgs(meta, ip, []string{remote}, true)
		if aerr != nil {
			f.Close()
			return aerr
		}
		cmd := exec.Command("ssh", args...)
		cmd.Stdin = f
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		runErr := cmd.Run()
		f.Close()
		if runErr != nil {
			return fmt.Errorf("install ARTEX MCP %s in VM: %v: %s", b, runErr, strings.TrimSpace(out.String()))
		}
	}
	return nil
}

// ArtexRemoteHint returns the ARTEX remote-worker settings to enter for a VM.
func ArtexRemoteHint(meta Meta, ip string) string {
	user := meta.User
	if user == "" {
		user = DefaultUser
	}
	return fmt.Sprintf("ARTEX remote worker: host=%s port=22 user=%s root=%s key_path=/app/keys/worker known_hosts=/app/keys/known_hosts (trust/register the VM host key in ARTEX)",
		ip, user, ArtexDataTarget)
}
