package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ncnlvp/offbox/internal/core"
	"github.com/spf13/cobra"
)

func cmdArtex() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "artex",
		Short: "ARTEX remote-worker integration (shared data, worker key, MCP binaries)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(cmdArtexSetup(), cmdArtexStatus())
	return cmd
}

func cmdArtexSetup() *cobra.Command {
	var root, dataDir, workerPubKey string
	var skipMcps bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "configure local ARTEX integration and build its MCP binaries into .cache/artex-mcp",
		RunE: func(cmd *cobra.Command, args []string) error {
			root = strings.TrimSpace(root)
			dataDir = strings.TrimSpace(dataDir)
			workerPubKey = strings.TrimSpace(workerPubKey)
			if root == "" && dataDir == "" && workerPubKey == "" {
				if existing, err := core.LoadArtexConfig(); err == nil {
					root, dataDir, workerPubKey = existing.Root, existing.DataDir, existing.WorkerPubKey
				}
			}
			cfg, err := core.ResolveArtexConfig(root, dataDir, workerPubKey)
			if err != nil {
				return err
			}
			if err := core.SaveArtexConfig(cfg); err != nil {
				return err
			}
			fmt.Printf("[+] ARTEX integration saved in %s\n", core.ArtexConfigPath())
			fmt.Printf("[+] root: %s\n", cfg.Root)
			fmt.Printf("[+] data: %s (mounted at %s on --artex VMs)\n", cfg.DataDir, core.ArtexDataTarget)
			fmt.Printf("[+] worker public key: %s\n", cfg.WorkerPubKey)
			if skipMcps {
				fmt.Println("[+] skipped building ARTEX MCP binaries (--skip-mcps)")
				return nil
			}
			script := filepath.Join(core.Root, "scripts", "build-artex-mcps.sh")
			if _, err := os.Stat(script); err != nil {
				fmt.Fprintf(os.Stderr, "[!] %s not found; cannot build MCP binaries automatically\n", script)
				return nil
			}
			fmt.Printf("[+] building ARTEX MCP binaries into %s\n", core.ArtexMCPCacheDir())
			c := exec.Command("bash", script, cfg.Root, core.ArtexMCPCacheDir())
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("build ARTEX MCP binaries: %w", err)
			}
			fmt.Println("[+] run ./offbox build --docker --force once to embed them in the next golden image")
			return nil
		},
	}
	cmd.Flags().StringVar(&root, "root", "", "path to the local ARTEX checkout (default: OFFBOX_ARTEX_ROOT or saved config)")
	cmd.Flags().StringVar(&dataDir, "data", "", "ARTEX data directory to share at /app/data (default: <root>/data)")
	cmd.Flags().StringVar(&workerPubKey, "worker-pubkey", "", "ARTEX worker SSH public key (default: <root>/keys/worker.pub)")
	cmd.Flags().BoolVar(&skipMcps, "skip-mcps", false, "do not build mcp-nmap/mcp-netexec/mcp-enum4linux into .cache/artex-mcp")
	return cmd
}

func cmdArtexStatus() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "show the local ARTEX integration configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.LoadArtexConfig()
			if err != nil {
				return err
			}
			fmt.Printf("config        : %s\n", core.ArtexConfigPath())
			fmt.Printf("root          : %s\n", cfg.Root)
			fmt.Printf("data dir      : %s\n", cfg.DataDir)
			fmt.Printf("worker pubkey : %s\n", cfg.WorkerPubKey)
			cache := core.ArtexMCPCacheDir()
			fmt.Printf("mcp cache     : %s\n", cache)
			found := 0
			for _, b := range core.ArtexMCPBinaryNames() {
				path := filepath.Join(cache, b)
				if st, err := os.Stat(path); err == nil && !st.IsDir() {
					fmt.Printf("  %-16s %s\n", b, path)
					found++
				} else {
					fmt.Printf("  %-16s missing\n", b)
				}
			}
			if found == 0 {
				fmt.Println("[+] run: ./offbox artex setup --root /path/to/ARTEX")
			}
			return nil
		},
	}
}
