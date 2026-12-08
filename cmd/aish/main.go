// Command aish is the desktop SSH client with inline local AI CLI agents.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"time"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/mcpbridge"
	"github.com/matheusmota/aish/internal/shellenv"
	"github.com/matheusmota/aish/internal/ui"
	"github.com/matheusmota/aish/internal/vault"
)

const version = "0.1.0"

func init() { ui.Version = version }

func main() {
	var (
		showVersion = flag.Bool("version", false, "print version and exit")
		configDir   = flag.String("config-dir", "", "configuration directory (default: OS user config dir/aish)")
		mcpBridge   = flag.String("mcp-bridge", "", "run as stdio MCP proxy to the given loopback endpoint URL (token in AISH_MCP_TOKEN)")
		installDesk = flag.Bool("install-desktop", false, "install the Linux launcher and icon for the current user and exit")
		smokeExit   = flag.Duration("smoke-exit", 0, "open the window and exit automatically after this duration (e.g. 3s)")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println("aish", version)
		return
	}

	if *installDesk {
		if err := installDesktop(); err != nil {
			fmt.Fprintf(os.Stderr, "aish: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *mcpBridge != "" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		if err := mcpbridge.RunStdioProxy(ctx, *mcpBridge, os.Getenv("AISH_MCP_TOKEN"), nil); err != nil {
			fmt.Fprintf(os.Stderr, "aish: mcp bridge: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := run(*configDir, *smokeExit); err != nil {
		fmt.Fprintf(os.Stderr, "aish: %v\n", err)
		os.Exit(1)
	}
}

func run(configDir string, smokeExit time.Duration) error {
	var paths config.AppPaths
	if configDir != "" {
		paths = config.NewAppPaths(configDir)
	} else {
		p, err := config.DefaultPaths()
		if err != nil {
			return err
		}
		paths = p
	}
	if err := paths.EnsureDir(); err != nil {
		return err
	}

	catalog, err := config.OpenCatalog(paths.CatalogPath())
	if err != nil {
		return fmt.Errorf("open server catalog: %w", err)
	}
	profiles := initProfiles(paths)

	if runtime.GOOS == "linux" && smokeExit == 0 {
		go ensureDesktopInstalled()
	}

	app := ui.NewApp(paths, catalog, profiles, vault.NewSystemVault())
	ui.RunMainLoop(app, smokeExit)
	return nil
}

func initProfiles(paths config.AppPaths) *config.ProfileRegistry {
	profiles, err := config.EnsureProfiles(paths.ProfilesPath())
	if err != nil || profiles == nil {
		profiles = config.DefaultProfileRegistry()
	}
	shellenv.Default.SetExtraDirs(profiles.ExtraPaths)
	return profiles
}
