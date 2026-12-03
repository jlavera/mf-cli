package cmd

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/jlavera/mf-cli/internal/compose"
	"github.com/jlavera/mf-cli/internal/config"
	"github.com/jlavera/mf-cli/internal/dotnet"
	"github.com/jlavera/mf-cli/internal/maven"
	"github.com/jlavera/mf-cli/internal/nodejs"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Scan a docker-compose file and generate mf.yaml",
	Long: `Scans your docker-compose file, detects services and generates,
an mf.yaml configuration file for the project.

By default, looks for docker-compose.yml/yaml or compose.yml/yaml
in the current directory. Use --file to specify a different path.`,
	Annotations: map[string]string{"skipConfig": "true"},
	RunE:        runInit,
}

var (
	initFile    string
	initEnvFile string
	initForce   bool

	initCompletions bool
)

func init() {
	initCmd.Flags().StringVarP(&initFile, "file", "f", "", "path to docker-compose file")
	initCmd.Flags().StringVarP(&initEnvFile, "env-file", "e", ".env", "path to env file passed to docker-compose --env-file")
	initCmd.Flags().BoolVar(&initForce, "force", false, "overwrite existing mf.yaml without prompting")
	initCmd.Flags().BoolVar(&initCompletions, "completions", false, "install shell completions for $SHELL without prompting")
	initCmd.RegisterFlagCompletionFunc("file", completeComposeFiles)
	initCmd.GroupID = "general"
	rootCmd.AddCommand(initCmd)
}

func runInit(cmd *cobra.Command, args []string) error {
	// 1. Find compose file
	composePath, err := resolveComposeFile(initFile)
	if err != nil {
		return err
	}
	fmt.Printf("📄 Found compose file: %s\n", composePath)

	// 2. Check for existing mf.yaml
	outputPath := config.DefaultConfigFile
	if config.Exists(outputPath) && !initForce {
		fmt.Printf("\n%s already exists. Overwrite? [y/N] ", outputPath)
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(strings.ToLower(answer))
		if answer != "y" && answer != "yes" {
			fmt.Println("Aborted.")
			return nil
		}
	}

	// 3. Parse compose file
	cf, err := compose.ParseComposeFile(composePath)
	if err != nil {
		return err
	}

	// 4. Classify services
	detected := compose.ClassifyServices(cf, filepath.Dir(composePath))

	// 5. Derive project name from directory
	cwd, _ := os.Getwd()
	projectName := filepath.Base(cwd)

	// 6. Build config from detected services
	newCfg := buildConfig(projectName, filepath.Base(composePath), detected)
	newCfg.EnvFile = initEnvFile

	// 7. Detect local project/e2e paths from filesystem
	ambiguous := map[string][]string{}
	for _, ds := range detected {
		if len(ds.Candidates) > 0 {
			ambiguous[ds.Name] = ds.Candidates
		}
	}
	detectProjectPaths(cwd, &newCfg, ambiguous)

	// 8. Prompt for local DNS configuration
	promptDNS(&newCfg)

	// 9. Write config
	if err := config.Write(outputPath, &newCfg); err != nil {
		return err
	}

	// 10. Print summary
	printSummary(composePath, detected, ambiguous, outputPath)

	// 11. Offer to install shell completions (opt-in: prompt or --completions)
	setupCompletions(initCompletions)

	return nil
}

// resolveComposeFile finds the compose file either from the flag or by scanning CWD.
func resolveComposeFile(flagPath string) (string, error) {
	if flagPath != "" {
		if _, err := os.Stat(flagPath); err != nil {
			return "", fmt.Errorf("compose file not found: %s", flagPath)
		}
		return flagPath, nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("could not determine current directory: %w", err)
	}
	return compose.FindComposeFile(cwd)
}

// buildConfig creates a Config from detected services.
func buildConfig(projectName, composeFileName string, detected []DetectedService) config.Config {
	cfg := config.Config{
		Project:     projectName,
		ComposeFile: composeFileName,
	}

	for _, ds := range detected {
		svc := config.Service{
			Name: ds.Name,
			Type: ds.ServiceType,
		}

		svc.DBName = ds.DBName
		svc.DBUser = ds.DBUser

		// If the service has a non-root build context, record it as a local project path.
		if ds.BuildCtx != "" && ds.BuildCtx != "." {
			svc.Path = "./" + strings.TrimPrefix(ds.BuildCtx, "./")
		}

		cfg.Services = append(cfg.Services, svc)
	}

	return cfg
}

// projectManifestTypes returns the sorted service types whose project
// manifest exists in dir (*.csproj/*.sln → dotnet, pom.xml → java,
// package.json → nodejs).
func projectManifestTypes(dir string) []string {
	var types []string
	if dotnet.HasProject(dir) {
		types = append(types, "dotnet")
	}
	if maven.HasPomXML(dir) {
		types = append(types, "java")
	}
	if nodejs.HasPackageJSON(dir) {
		types = append(types, "nodejs")
	}
	return types
}

// hasManifestFor reports whether dir holds the project manifest for serviceType.
func hasManifestFor(serviceType, dir string) bool {
	for _, t := range projectManifestTypes(dir) {
		if t == serviceType {
			return true
		}
	}
	return false
}

// detectPackageManager returns the package manager / build tool for a project dir.
func detectPackageManager(serviceType, dir string) string {
	switch serviceType {
	case "java":
		return maven.DetectBuildTool(dir)
	case "dotnet":
		return dotnet.DetectBuildTool(dir)
	}
	return nodejs.DetectPackageManager(dir)
}

// detectProjectPaths scans the filesystem for local project and e2e directories.
// For each nodejs/java/dotnet service, it tries to locate its manifest
// (package.json / pom.xml / *.csproj, *.sln) in common locations (./<name>, ./apps/<name>, ./packages/<name>)
// and fills in path/package_manager. Also scans well-known top-level
// directories for additional projects not yet in the service list.
//
// ambiguous maps service name → candidate types for services whose type could
// not be determined; those are never assigned a type here, and new ambiguous
// directories are added to it.
func detectProjectPaths(cwd string, cfg *config.Config, ambiguous map[string][]string) {
	// First pass: for each existing task-type service, find its manifest
	for i := range cfg.Services {
		svc := &cfg.Services[i]
		if !config.IsTaskType(svc.Type) {
			continue
		}
		if svc.Path != "" {
			absPath := filepath.Join(cwd, svc.Path)
			if svc.PackageManager == "" && hasManifestFor(svc.Type, absPath) {
				svc.PackageManager = detectPackageManager(svc.Type, absPath)
			}
			continue
		}
		candidates := []string{
			svc.Name,
			"apps/" + svc.Name,
			"packages/" + svc.Name,
		}
		for _, dir := range candidates {
			absPath := filepath.Join(cwd, dir)
			if hasManifestFor(svc.Type, absPath) {
				svc.Path = "./" + dir
				svc.PackageManager = detectPackageManager(svc.Type, absPath)
				break
			}
		}
	}

	// Second pass: scan well-known top-level directories for projects not yet listed
	projectDirs := []string{"frontend", "client", "web", "app", "api", "server", "backend"}
	for _, dir := range projectDirs {
		absPath := filepath.Join(cwd, dir)
		types := projectManifestTypes(absPath)
		if len(types) == 0 {
			continue
		}

		svc := cfg.FindService(dir)
		if svc == nil {
			cfg.Services = append(cfg.Services, config.Service{Name: dir})
			svc = &cfg.Services[len(cfg.Services)-1]
		}
		if svc.Type == "" {
			if _, isAmbiguous := ambiguous[dir]; isAmbiguous {
				continue
			}
			if len(types) > 1 {
				if svc.Path == "" {
					svc.Path = "./" + dir
				}
				ambiguous[dir] = types
				continue
			}
			svc.Type = types[0]
		}
		if !hasManifestFor(svc.Type, absPath) {
			continue
		}
		if svc.Path == "" {
			svc.Path = "./" + dir
		}
		if svc.PackageManager == "" {
			svc.PackageManager = detectPackageManager(svc.Type, absPath)
		}
	}

	// Detect e2e path
	e2eDirs := []string{"e2e", "tests/e2e", "e2e-tests", "test/e2e"}
	for _, dir := range e2eDirs {
		path := filepath.Join(cwd, dir)
		if hasPlaywrightConfig(path) {
			cfg.E2E.Path = "./" + dir
			cfg.E2E.Framework = "playwright"
			cfg.E2E.Browser = "chromium"
			break
		}
		if hasCypressConfig(path) {
			cfg.E2E.Path = "./" + dir
			cfg.E2E.Framework = "cypress"
			cfg.E2E.Browser = "chromium"
			break
		}
	}
}

func hasPlaywrightConfig(dir string) bool {
	configs := []string{"playwright.config.ts", "playwright.config.js", "playwright.config.mjs"}
	for _, c := range configs {
		if _, err := os.Stat(filepath.Join(dir, c)); err == nil {
			return true
		}
	}
	return false
}

func hasCypressConfig(dir string) bool {
	configs := []string{"cypress.config.ts", "cypress.config.js", "cypress.json"}
	for _, c := range configs {
		if _, err := os.Stat(filepath.Join(dir, c)); err == nil {
			return true
		}
	}
	return false
}

// setupCompletions installs mf completions for the current shell. Writing outside
// the project is opt-in: with install=false it asks first in an interactive
// terminal, and otherwise only prints how to enable completions manually.
func setupCompletions(install bool) {
	shell := filepath.Base(os.Getenv("SHELL"))
	hint := fmt.Sprintf("\n💡 To enable tab completions, run: mf completion %s --help\n", shell)

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Print(hint)
		return
	}
	dest, ok := completionDest(shell, home)
	if !ok {
		fmt.Print(hint)
		return
	}

	if !install {
		if !isInteractive() {
			fmt.Print(hint)
			return
		}
		err := huh.NewConfirm().
			Title(fmt.Sprintf("Install %s tab completions?", shell)).
			Description("Writes " + dest).
			Affirmative("Yes").
			Negative("No").
			Value(&install).
			Run()
		if err != nil || !install {
			fmt.Print(hint)
			return
		}
	}

	switch shell {
	case "zsh":
		installZshCompletions(home, dest)
	case "bash":
		installBashCompletions(home, dest)
	case "fish":
		installFishCompletions(dest)
	}
}

// completionDest returns where completions for shell are installed, or false
// if the shell is not supported.
func completionDest(shell, home string) (string, bool) {
	switch shell {
	case "zsh":
		dest, _ := zshCompletionDest(home)
		return dest, true
	case "bash":
		return filepath.Join(home, ".bash_completion.d", "mf"), true
	case "fish":
		return filepath.Join(home, ".config", "fish", "completions", "mf.fish"), true
	}
	return "", false
}

// isInteractive reports whether stdin is a terminal. Prompts are skipped otherwise
// (tests, CI, piped input): huh/bubbletea would fall back to /dev/tty and hang.
func isInteractive() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
}

func installZshCompletions(home, dest string) {
	// dest prefers Homebrew's site-functions dir — already in fpath, no .zshrc changes needed.
	_, noRcNeeded := zshCompletionDest(home)

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		fmt.Printf("\n⚠️  Could not create completions dir: %v\n", err)
		return
	}

	var buf bytes.Buffer
	if err := rootCmd.GenZshCompletion(&buf); err != nil {
		return
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0644); err != nil {
		fmt.Printf("\n⚠️  Could not write completion file: %v\n", err)
		return
	}

	fmt.Printf("\n✅ Installed zsh completions → %s\n", dest)

	if noRcNeeded {
		fmt.Println("   No shell config changes needed. Reload your shell to activate.")
		return
	}

	// ~/.zsh/completions fallback: check if fpath entry is already in ~/.zshrc
	compDir := filepath.Dir(dest)
	zshrc := filepath.Join(home, ".zshrc")
	if !fileContains(zshrc, compDir) {
		fmt.Printf("   Add to ~/.zshrc:\n")
		fmt.Printf("     fpath=(%s $fpath)\n", compDir)
		fmt.Printf("     autoload -U compinit && compinit\n")
		fmt.Printf("   Then: source ~/.zshrc\n")
	} else {
		fmt.Println("   Reload your shell or run: source ~/.zshrc")
	}
}

// zshCompletionDest returns the best destination for the zsh completion file.
// It prefers Homebrew's site-functions (already in fpath, no .zshrc edits needed).
// Returns (path, noRcNeeded).
func zshCompletionDest(home string) (string, bool) {
	brewPrefixes := []string{"/opt/homebrew", "/usr/local"}
	for _, prefix := range brewPrefixes {
		dir := filepath.Join(prefix, "share", "zsh", "site-functions")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return filepath.Join(dir, "_mf"), true
		}
	}
	return filepath.Join(home, ".zsh", "completions", "_mf"), false
}

func installBashCompletions(home, dest string) {
	compDir := filepath.Dir(dest)
	if err := os.MkdirAll(compDir, 0755); err != nil {
		fmt.Printf("\n⚠️  Could not create %s: %v\n", compDir, err)
		return
	}

	var buf bytes.Buffer
	// V2 is required for tasks containing ':' (spring-boot:run, test:watch);
	// the legacy V1 script mis-completes them.
	if err := rootCmd.GenBashCompletionV2(&buf, true); err != nil {
		return
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0644); err != nil {
		fmt.Printf("\n⚠️  Could not write completion file: %v\n", err)
		return
	}

	fmt.Printf("\n✅ Installed bash completions → %s\n", dest)

	bashrc := filepath.Join(home, ".bashrc")
	sourceLine := fmt.Sprintf("source %s", dest)
	if !fileContains(bashrc, sourceLine) {
		fmt.Printf("   Add to ~/.bashrc:\n")
		fmt.Printf("     %s\n", sourceLine)
		fmt.Printf("   Then: source ~/.bashrc\n")
	} else {
		fmt.Println("   Reload your shell or run: source ~/.bashrc")
	}
}

func installFishCompletions(dest string) {
	compDir := filepath.Dir(dest)
	if err := os.MkdirAll(compDir, 0755); err != nil {
		fmt.Printf("\n⚠️  Could not create %s: %v\n", compDir, err)
		return
	}

	var buf bytes.Buffer
	if err := rootCmd.GenFishCompletion(&buf, true); err != nil {
		return
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0644); err != nil {
		fmt.Printf("\n⚠️  Could not write completion file: %v\n", err)
		return
	}

	fmt.Printf("\n✅ Installed fish completions → %s\n", dest)
	fmt.Println("   Completions are active in new shell sessions.")
}

// promptDNS asks the user whether to enable local DNS and, if so, which TLD and address to use.
// Skipped entirely in non-interactive contexts (see isInteractive).
func promptDNS(cfg *config.Config) {
	if !isInteractive() {
		return
	}

	var enableDNS = true

	err := huh.NewConfirm().
		Title("Enable local DNS?").
		Description("Services accessible via name instead of localhost:port").
		Affirmative("Yes").
		Negative("No").
		Value(&enableDNS).
		Run()
	if err != nil || !enableDNS {
		return
	}

	cfg.DNS.Enabled = true
	cfg.DNS.TLD = "mf"
	cfg.DNS.Address = "127.0.0.1"

	err = huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("TLD suffix").
				Description("e.g. web.my-project.<tld>").
				Value(&cfg.DNS.TLD),
			huh.NewInput().
				Title("DNS address").
				Description("IP address returned by the DNS server").
				Value(&cfg.DNS.Address),
		),
	).Run()
	if err != nil {
		cfg.DNS.Enabled = false
	}
}

// fileContains reports whether the file at path contains the given substring.
func fileContains(path, substr string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), substr)
}

// printSummary outputs what was detected.
func printSummary(composePath string, detected []DetectedService, ambiguous map[string][]string, outputPath string) {
	fmt.Printf("\n✅ Scanned %s — found %d services\n\n", filepath.Base(composePath), len(detected))

	maxName := 0
	for _, ds := range detected {
		if len(ds.Name) > maxName {
			maxName = len(ds.Name)
		}
	}

	for _, ds := range detected {
		extra := ""
		switch ds.ServiceType {
		case "postgres", "mysql", "mongo":
			parts := []string{}
			if ds.DBName != "" {
				parts = append(parts, fmt.Sprintf("db: %s", ds.DBName))
			}
			if ds.DBUser != "" {
				parts = append(parts, fmt.Sprintf("user: %s", ds.DBUser))
			}
			if len(parts) > 0 {
				extra = fmt.Sprintf(" (%s)", strings.Join(parts, ", "))
			}
		}

		svcType := ds.ServiceType
		if candidates, ok := ambiguous[ds.Name]; ok && svcType == "" {
			svcType = fmt.Sprintf("ambiguous (%s)", strings.Join(candidates, ", "))
		} else if svcType == "" {
			svcType = "unknown"
		}
		fmt.Printf("  %-*s → %s%s\n", maxName, ds.Name, svcType, extra)
	}

	fmt.Printf("\n✅ Generated %s\n", outputPath)

	if len(ambiguous) > 0 {
		names := make([]string, 0, len(ambiguous))
		for name := range ambiguous {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Println("\n⚠️  Could not determine the type of some services:")
		for _, name := range names {
			fmt.Printf("  %s (matches: %s)\n", name, strings.Join(ambiguous[name], ", "))
		}
		fmt.Printf("   Set \"type:\" manually for them in %s.\n", outputPath)
	}

	printRuntimeOnlyWarning(detected)
}

// printRuntimeOnlyWarning warns about dotnet services whose container runs a
// runtime-only image (aspnet/runtime), where `mf run` can't use the dotnet CLI.
func printRuntimeOnlyWarning(detected []DetectedService) {
	var lines []string
	for _, ds := range detected {
		if ds.ServiceType == "dotnet" && dotnet.IsRuntimeOnlyImage(ds.FinalImage) {
			lines = append(lines, fmt.Sprintf("  %s (%s)", ds.Name, ds.FinalImage))
		}
	}
	if len(lines) == 0 {
		return
	}
	sort.Strings(lines)
	fmt.Println("\n⚠️  These .NET services run on an image without the .NET SDK:")
	for _, l := range lines {
		fmt.Println(l)
	}
	fmt.Println("   mf run executes dotnet inside the container, so tasks like build and test will fail there.")
	fmt.Println("   For local development, run them on an SDK image (mcr.microsoft.com/dotnet/sdk).")
}

// DetectedService is re-exported for use in this package.
type DetectedService = compose.DetectedService
