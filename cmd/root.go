package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/jlavera/mf-cli/internal/compose"
	"github.com/jlavera/mf-cli/internal/config"
	"github.com/spf13/cobra"
)

var (
	cfgFile     string
	profileFlag string
	cfg         *config.Config
	comp        *compose.Compose
	appVersion  = "dev"
)

// SetVersion is called from main to inject the build-time version.
func SetVersion(v string) {
	appVersion = v
	rootCmd.Version = v
}

var rootCmd = &cobra.Command{
	Use:          "mf",
	Short:        "mf — a CLI for docker-compose based projects",
	Long: `mf is a project CLI that wraps docker-compose with sensible
defaults and organized subcommands. Configure it with an mf.yaml
file in your project root (run 'mf init' to generate one).`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", config.DefaultConfigFile, "config file path")
	rootCmd.PersistentFlags().StringVar(&profileFlag, "profile", "", "comma-separated docker-compose profiles to enable (merged with mf.yaml profiles)")

	rootCmd.AddGroup(
		&cobra.Group{ID: "general", Title: "General Commands:"},
		&cobra.Group{ID: "stack", Title: "Stack Commands:"},
	)

	cobra.OnInitialize(loadConfig)
}

// commandsSkipConfig lists command names that should never trigger config loading.
// This includes Cobra built-in commands and our own init command.
var commandsSkipConfig = map[string]bool{
	"init":             true,
	"help":             true,
	"completion":       true,
	"__complete":       true,
	"__completeNoDesc": true,
}

// loadConfig loads the mf.yaml config file. Skipped for commands that
// don't need it (init, help, completion, etc.).
func loadConfig() {
	if shouldSkipConfig() {
		// For completion commands, still try to load config silently
		// so that dynamic completions (service names) work when possible.
		if isCompletionCommand() {
			loadConfigSilent()
		}
		return
	}

	var err error
	cfg, err = config.Load(cfgFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	warnUnknownTypes(cfg)
	mergeProfileFlags()
	comp = compose.New(cfg)
}

// warnUnknownTypes prints a warning to stderr for every service whose type
// mf doesn't know (usually a typo). The command still runs. An empty type is
// not reported: it is normal for services mf can't classify.
func warnUnknownTypes(c *config.Config) {
	known := compose.KnownServiceTypes()
	isKnown := make(map[string]bool, len(known))
	for _, t := range known {
		isKnown[t] = true
	}
	for _, s := range c.Services {
		if s.Type != "" && !isKnown[s.Type] {
			fmt.Fprintf(os.Stderr, "Warning: service %q has unknown type %q in %s (known types: %s)\n",
				s.Name, s.Type, cfgFile, strings.Join(known, ", "))
		}
	}
}

// mergeProfileFlags appends the comma-separated --profile values from the CLI
// onto the profiles declared in mf.yaml, de-duplicating while preserving order.
func mergeProfileFlags() {
	if cfg == nil || profileFlag == "" {
		return
	}
	seen := make(map[string]bool, len(cfg.Profiles))
	for _, p := range cfg.Profiles {
		seen[p] = true
	}
	for _, p := range strings.Split(profileFlag, ",") {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			cfg.Profiles = append(cfg.Profiles, p)
			seen[p] = true
		}
	}
}

// shouldSkipConfig checks if the current command should skip mandatory config loading.
func shouldSkipConfig() bool {
	if len(os.Args) < 2 {
		return true // root command with no args — just shows help
	}

	// Skip for help invocations. Commands with DisableFlagParsing (e.g. psql,
	// shell, redis-cli) don't let Cobra auto-detect --help, so we check here
	// to ensure `mf <cmd> --help` works without a mf.yaml.
	for _, a := range os.Args[1:] {
		if a == "-h" || a == "--help" {
			return true
		}
	}

	cmd, _, _ := rootCmd.Find(os.Args[1:])
	if cmd != nil {
		// Check annotation
		if _, ok := cmd.Annotations["skipConfig"]; ok {
			return true
		}
		// Check built-in skip list (walk up to check parent commands too)
		for c := cmd; c != nil; c = c.Parent() {
			if commandsSkipConfig[c.Name()] {
				return true
			}
		}
	}

	return false
}

// isCompletionCommand returns true if the current invocation is a completion request.
func isCompletionCommand() bool {
	if len(os.Args) < 2 {
		return false
	}
	return os.Args[1] == "__complete" || os.Args[1] == "__completeNoDesc"
}

// loadConfigSilent tries to load config without failing. Used during completion
// so that service name suggestions work when config exists, but TAB doesn't
// break when it doesn't.
func loadConfigSilent() {
	var err error
	cfg, err = config.Load(cfgFile)
	if err != nil {
		return // silently skip — completions will degrade gracefully
	}
	mergeProfileFlags()
	comp = compose.New(cfg)
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
