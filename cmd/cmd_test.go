package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain builds the mf binary once before all tests.
var binaryPath string

func TestMain(m *testing.M) {
	// Build the binary into a temp location
	tmp, err := os.MkdirTemp("", "mf-test-*")
	if err != nil {
		panic(err)
	}
	binaryPath = filepath.Join(tmp, "mf")

	cmd := exec.Command("go", "build", "-o", binaryPath, "..")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		panic("failed to build mf binary: " + err.Error())
	}

	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

// runMF executes the mf binary with the given args and returns stdout, stderr, error.
func runMF(dir string, args ...string) (string, string, error) {
	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestRootHelp(t *testing.T) {
	stdout, _, err := runMF("", "--help")
	if err != nil {
		t.Fatalf("mf --help failed: %v", err)
	}

	expectedCommands := []string{
		"up", "stop", "build", "down", "logs", "bounce", "clean", "rebuild",
		"shell", "psql", "redis-cli",
		"celery", "flower",
		"run",
		"e2e",
		"pre-commit",
		"init",
		"completion",
	}

	for _, cmd := range expectedCommands {
		if !strings.Contains(stdout, cmd) {
			t.Errorf("help output missing command %q", cmd)
		}
	}
}

func TestInitHelp(t *testing.T) {
	stdout, _, err := runMF("", "init", "--help")
	if err != nil {
		t.Fatalf("mf init --help failed: %v", err)
	}

	if !strings.Contains(stdout, "--file") {
		t.Error("init help missing --file flag")
	}
	if !strings.Contains(stdout, "--env-file") {
		t.Error("init help missing --env-file flag")
	}
	if !strings.Contains(stdout, "--force") {
		t.Error("init help missing --force flag")
	}
	if !strings.Contains(stdout, "--completions") {
		t.Error("init help missing --completions flag")
	}
	if !strings.Contains(stdout, "docker-compose") {
		t.Error("init help missing docker-compose description")
	}
}

func TestInitGeneratesConfig(t *testing.T) {
	// Create a temp dir with a docker-compose.yml
	dir := t.TempDir()
	composeContent := `services:
  web:
    build: .
    ports:
      - "8000:8000"
  db:
    image: postgres:15
    environment:
      POSTGRES_DB: testdb
      POSTGRES_USER: testuser
  redis:
    image: redis:7-alpine
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)

	stdout, stderr, err := runMF(dir, "init")
	if err != nil {
		t.Fatalf("mf init failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Check summary output
	if !strings.Contains(stdout, "found 3 services") {
		t.Errorf("expected '3 services' in output, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Generated mf.yaml") {
		t.Errorf("expected 'Generated mf.yaml' in output, got:\n%s", stdout)
	}

	// Check config file was created
	configPath := filepath.Join(dir, "mf.yaml")
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("mf.yaml not created: %v", err)
	}

	config := string(data)
	if !strings.Contains(config, "name: web") {
		t.Error("config missing 'name: web'")
	}
	if !strings.Contains(config, "type: postgres") {
		t.Error("config missing 'type: postgres'")
	}
	if !strings.Contains(config, "db_name: testdb") {
		t.Error("config missing 'db_name: testdb'")
	}
	if !strings.Contains(config, "db_user: testuser") {
		t.Error("config missing 'db_user: testuser'")
	}
}

func TestInitWithFileFlag(t *testing.T) {
	dir := t.TempDir()
	composeContent := `services:
  app:
    build: .
    ports:
      - "3000:3000"
`
	customPath := filepath.Join(dir, "custom-compose.yml")
	os.WriteFile(customPath, []byte(composeContent), 0644)

	stdout, _, err := runMF(dir, "init", "--file", customPath)
	if err != nil {
		t.Fatalf("mf init --file failed: %v", err)
	}

	if !strings.Contains(stdout, "found 1 services") {
		t.Errorf("expected '1 services' in output, got:\n%s", stdout)
	}
}

func TestInitWithEnvFileFlag(t *testing.T) {
	dir := t.TempDir()
	composeContent := `services:
  web:
    build: .
    ports:
      - "8000:8000"
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)

	stdout, stderr, err := runMF(dir, "init", "--env-file", ".env.dev")
	if err != nil {
		t.Fatalf("mf init --env-file failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	data, err := os.ReadFile(filepath.Join(dir, "mf.yaml"))
	if err != nil {
		t.Fatalf("mf.yaml not created: %v", err)
	}
	if !strings.Contains(string(data), "env_file: .env.dev") {
		t.Errorf("expected 'env_file: .env.dev' in mf.yaml, got:\n%s", string(data))
	}
}

func TestInitDefaultEnvFile(t *testing.T) {
	dir := t.TempDir()
	composeContent := `services:
  web:
    build: .
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)

	if _, _, err := runMF(dir, "init"); err != nil {
		t.Fatalf("mf init failed: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "mf.yaml"))
	if !strings.Contains(string(data), "env_file: .env") {
		t.Errorf("expected default 'env_file: .env' in mf.yaml, got:\n%s", string(data))
	}
}

func TestInitNoComposeFile(t *testing.T) {
	dir := t.TempDir()
	_, stderr, err := runMF(dir, "init")
	if err == nil {
		t.Fatal("expected error when no compose file exists")
	}

	if !strings.Contains(stderr, "no docker-compose file found") {
		t.Errorf("expected 'no docker-compose file found' error, got:\n%s", stderr)
	}
}

func TestInitForceOverwrite(t *testing.T) {
	dir := t.TempDir()
	composeContent := `services:
  web:
    build: .
    ports:
      - "8000:8000"
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)

	// First init
	_, _, err := runMF(dir, "init")
	if err != nil {
		t.Fatalf("first init failed: %v", err)
	}

	// Second init with --force
	stdout, _, err := runMF(dir, "init", "--force")
	if err != nil {
		t.Fatalf("init --force failed: %v", err)
	}
	if !strings.Contains(stdout, "Generated mf.yaml") {
		t.Error("force overwrite didn't generate config")
	}
}

// runMFWithHome runs mf in dir with HOME pointed at home and SHELL set to shell,
// so completion installs land in a temp dir instead of the real home.
func runMFWithHome(dir, home, shell string, args ...string) (string, string, error) {
	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+home, "SHELL="+shell)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func writeMinimalCompose(t *testing.T, dir string) {
	t.Helper()
	content := "services:\n  web:\n    build: .\n"
	if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// Without a TTY and without --completions, init must not write anything outside
// the project; it only prints how to enable completions.
func TestInitSkipsCompletionsByDefault(t *testing.T) {
	for _, shell := range []string{"bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			dir, home := t.TempDir(), t.TempDir()
			writeMinimalCompose(t, dir)

			stdout, stderr, err := runMFWithHome(dir, home, "/bin/"+shell, "init", "--force")
			if err != nil {
				t.Fatalf("mf init failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
			}
			entries, _ := os.ReadDir(home)
			if len(entries) != 0 {
				t.Errorf("init wrote into HOME without opt-in: %v", entries)
			}
			if !strings.Contains(stdout, "mf completion "+shell+" --help") {
				t.Errorf("expected completion hint, got:\n%s", stdout)
			}
		})
	}
}

func TestInitCompletionsFlagInstalls(t *testing.T) {
	cases := map[string]string{
		"bash": filepath.Join(".bash_completion.d", "mf"),
		"fish": filepath.Join(".config", "fish", "completions", "mf.fish"),
	}
	for shell, rel := range cases {
		t.Run(shell, func(t *testing.T) {
			dir, home := t.TempDir(), t.TempDir()
			writeMinimalCompose(t, dir)

			stdout, stderr, err := runMFWithHome(dir, home, "/bin/"+shell, "init", "--force", "--completions")
			if err != nil {
				t.Fatalf("mf init --completions failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
			}
			dest := filepath.Join(home, rel)
			data, err := os.ReadFile(dest)
			if err != nil {
				t.Fatalf("expected completions at %s: %v\nstdout: %s", dest, err, stdout)
			}
			if !strings.Contains(string(data), "mf") || len(data) == 0 {
				t.Errorf("completion file at %s looks empty", dest)
			}
			if !strings.Contains(stdout, "Installed "+shell+" completions") {
				t.Errorf("expected install message, got:\n%s", stdout)
			}
		})
	}
}

func TestSubcommandHelp(t *testing.T) {
	subcommands := []struct {
		args     []string
		contains []string
	}{
		{[]string{"celery", "--help"}, []string{"start", "stop", "restart", "logs"}},
		{[]string{"e2e", "--help"}, []string{"install", "run", "ui", "headed", "debug", "report"}},
		{[]string{"build", "--help"}, []string{"--no-cache"}},
		{[]string{"pre-commit", "--help"}, []string{"--all", "--local"}},
	}

	for _, tc := range subcommands {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			stdout, _, err := runMF("", tc.args...)
			if err != nil {
				t.Fatalf("%v failed: %v", tc.args, err)
			}
			for _, s := range tc.contains {
				if !strings.Contains(stdout, s) {
					t.Errorf("help for %v missing %q", tc.args, s)
				}
			}
		})
	}
}

// TestServiceFilterHelp verifies that commands supporting service filtering
// advertise [services...] in their usage line.
func TestServiceFilterHelp(t *testing.T) {
	cmds := []string{"up", "down", "stop", "logs", "build", "bounce", "rebuild"}
	for _, name := range cmds {
		t.Run(name, func(t *testing.T) {
			stdout, _, err := runMF("", name, "--help")
			if err != nil {
				t.Fatalf("mf %s --help failed: %v", name, err)
			}
			if !strings.Contains(stdout, "[services...]") {
				t.Errorf("mf %s --help missing [services...] in usage", name)
			}
		})
	}
}

// TestServiceArgAccepted verifies that passing a service name arg to each
// service-filter command is accepted by the CLI (fails with missing mf.yaml,
// not with an "unknown argument" or parse error).
func TestServiceArgAccepted(t *testing.T) {
	dir := t.TempDir()
	cmds := [][]string{
		{"up", "web"},
		{"down", "web"},
		{"stop", "web"},
		{"logs", "web"},
		{"build", "web"},
		{"bounce", "web"},
		{"rebuild", "web"},
	}
	for _, args := range cmds {
		t.Run(args[0], func(t *testing.T) {
			_, stderr, err := runMF(dir, args...)
			if err == nil {
				t.Fatalf("mf %v expected error (no mf.yaml), got none", args)
			}
			if !strings.Contains(stderr, "mf.yaml") {
				t.Errorf("mf %v: expected mf.yaml error, got: %s", args, stderr)
			}
		})
	}
}

// TestRebuildCleanFlagHelp verifies the --clean/-c flag is advertised.
func TestRebuildCleanFlagHelp(t *testing.T) {
	stdout, _, err := runMF("", "rebuild", "--help")
	if err != nil {
		t.Fatalf("mf rebuild --help failed: %v", err)
	}
	for _, s := range []string{"--clean", "-c", "volumes", "--cache"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("rebuild --help missing %q, got:\n%s", s, stdout)
		}
	}
}

// TestRebuildCleanWithServicesAborts verifies that combining --clean with
// service args aborts with a clear explanation (before invoking docker-compose).
func TestRebuildCleanWithServicesAborts(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: web
    type: python
`), 0644)

	_, stderr, err := runMF(dir, "rebuild", "-c", "web")
	if err == nil {
		t.Fatal("expected error when combining --clean with services")
	}
	for _, s := range []string{"--clean", "cannot be combined", "volumes"} {
		if !strings.Contains(stderr, s) {
			t.Errorf("expected stderr to contain %q, got: %s", s, stderr)
		}
	}
}

func TestNoConfigError(t *testing.T) {
	dir := t.TempDir()
	// Commands that require config should fail gracefully
	_, stderr, err := runMF(dir, "up")
	if err == nil {
		t.Fatal("expected error when no mf.yaml exists")
	}
	if !strings.Contains(stderr, "mf.yaml") {
		t.Errorf("expected mf.yaml error message, got:\n%s", stderr)
	}
}

func TestServiceNameCompletion(t *testing.T) {
	dir := t.TempDir()

	// Create compose file + mf.yaml
	composeContent := `services:
  web:
    build: .
    ports:
      - "8000:8000"
  db:
    image: postgres:15
  redis:
    image: redis:7
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)

	// Run init to create mf.yaml
	_, _, err := runMF(dir, "init")
	if err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// Test service completion for 'up'
	stdout, _, err := runMF(dir, "__complete", "up", "")
	if err != nil {
		t.Fatalf("completion failed: %v", err)
	}

	for _, svc := range []string{"web", "db", "redis"} {
		if !strings.Contains(stdout, svc) {
			t.Errorf("completion for 'up' missing service %q\nstdout: %s", svc, stdout)
		}
	}

	// Verify ShellCompDirectiveNoFileComp is set (directive :4)
	if !strings.Contains(stdout, ":4") {
		t.Error("expected ShellCompDirectiveNoFileComp (:4) in completion output")
	}
}

func TestServiceCompletionFiltersUsedArgs(t *testing.T) {
	dir := t.TempDir()

	composeContent := `services:
  web:
    build: .
  db:
    image: postgres:15
  redis:
    image: redis:7
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)
	runMF(dir, "init")

	// Complete 'up web <TAB>' — web should be filtered out
	stdout, _, _ := runMF(dir, "__complete", "up", "web", "")
	if strings.Contains(stdout, "\nweb\n") {
		t.Error("completion should filter out already-used service 'web'")
	}
	// db and redis should still be present
	if !strings.Contains(stdout, "db") || !strings.Contains(stdout, "redis") {
		t.Errorf("expected db and redis in completion, got:\n%s", stdout)
	}
}

func TestShellCompletionSingleArg(t *testing.T) {
	dir := t.TempDir()

	composeContent := `services:
  web:
    build: .
  db:
    image: postgres:15
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)
	runMF(dir, "init")

	// Complete 'shell web <TAB>' — should return nothing (only 1 arg)
	stdout, _, _ := runMF(dir, "__complete", "shell", "web", "")
	if strings.Contains(stdout, "db") {
		t.Error("shell completion should not suggest more services after first arg")
	}
}

// TestShellPassthroughHelp verifies that commands with DisableFlagParsing
// still handle --help correctly (even without an mf.yaml) and advertise the
// extra-args passthrough in their usage.
func TestShellPassthroughHelp(t *testing.T) {
	dir := t.TempDir() // no mf.yaml on purpose

	cases := []string{"psql", "shell", "redis-cli"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, err := runMF(dir, name, "--help")
			if err != nil {
				t.Fatalf("mf %s --help failed: %v\nstderr: %s", name, err, stderr)
			}
			if !strings.Contains(stdout, "-- extra-args") {
				t.Errorf("mf %s --help should document the `--` passthrough, got:\n%s", name, stdout)
			}
		})
	}
}

// TestPsqlUnknownServiceError verifies that a non-flag first arg that doesn't
// match any configured DB service produces a helpful error, while a flag-like
// first arg is accepted (passthrough to psql).
func TestPsqlUnknownServiceError(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: db
    type: postgres
    db_name: appdb
    db_user: appuser
`), 0644)

	// Non-flag, non-service first arg should error clearly.
	_, stderr, err := runMF(dir, "psql", "nosuch")
	if err == nil {
		t.Fatal("expected error for unknown service")
	}
	if !strings.Contains(stderr, "unknown service") {
		t.Errorf("expected 'unknown service' error, got: %s", stderr)
	}

	// Flag-like first arg should NOT trip the service check (it reaches the
	// docker exec stage which fails in this test env — that's fine, we just
	// want to assert it got past arg parsing).
	_, stderr, err = runMF(dir, "psql", "-c", `\dt`)
	if err == nil {
		return // unlikely but ok
	}
	if strings.Contains(stderr, "unknown service") {
		t.Errorf("flag-like first arg should not be treated as a service name, got: %s", stderr)
	}
}

func TestFileCompletionDirectives(t *testing.T) {
	dir := t.TempDir()

	composeContent := `services:
  web:
    build: .
`
	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(composeContent), 0644)
	runMF(dir, "init")

	// Init --file completion filters to yml/yaml
	stdout, _, _ := runMF(dir, "__complete", "init", "--file", "")
	if !strings.Contains(stdout, "yml") || !strings.Contains(stdout, "yaml") {
		t.Error("init --file completion should suggest yml/yaml extension filter")
	}
	// Directive :8 = ShellCompDirectiveFilterFileExt
	if !strings.Contains(stdout, ":8") {
		t.Error("expected ShellCompDirectiveFilterFileExt (:8)")
	}
}

func TestInitDetectsNodeJSProjects(t *testing.T) {
	dir := t.TempDir()

	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(`services:
  web:
    build: .
    ports:
      - "8000:8000"
`), 0644)

	frontendDir := filepath.Join(dir, "frontend")
	os.MkdirAll(frontendDir, 0755)
	os.WriteFile(filepath.Join(frontendDir, "package.json"), []byte(`{"name":"fe","scripts":{"dev":"vite","build":"vite build"}}`), 0644)

	_, stderr, err := runMF(dir, "init")
	if err != nil {
		t.Fatalf("mf init failed: %v\nstderr: %s", err, stderr)
	}

	data, _ := os.ReadFile(filepath.Join(dir, "mf.yaml"))
	config := string(data)
	if !strings.Contains(config, "name: frontend") {
		t.Error("mf.yaml missing frontend service entry")
	}
	if !strings.Contains(config, "path: ./frontend") {
		t.Error("mf.yaml missing path for frontend service")
	}
}

func TestRunHelp(t *testing.T) {
	stdout, _, err := runMF("", "run", "--help")
	if err != nil {
		t.Fatalf("mf run --help failed: %v", err)
	}
	for _, s := range []string{"service", "script", "install"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("run --help missing %q", s)
		}
	}
}

func TestRunProjectCompletion(t *testing.T) {
	dir := t.TempDir()

	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: web
    type: python
  - name: frontend
    type: nodejs
    path: ./frontend
    package_manager: npm
  - name: api
    type: nodejs
    path: ./api
    package_manager: npm
`), 0644)

	stdout, _, err := runMF(dir, "__complete", "run", "")
	if err != nil {
		t.Fatalf("completion failed: %v", err)
	}
	if !strings.Contains(stdout, "frontend") {
		t.Errorf("expected 'frontend' in project completion, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "api") {
		t.Errorf("expected 'api' in project completion, got:\n%s", stdout)
	}
}

func TestRunScriptCompletion(t *testing.T) {
	dir := t.TempDir()

	apiDir := filepath.Join(dir, "api")
	os.MkdirAll(apiDir, 0755)
	os.WriteFile(filepath.Join(apiDir, "package.json"), []byte(`{
		"scripts": {"test": "jest", "test:watch": "jest --watch", "build": "tsc"}
	}`), 0644)

	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: web
    type: python
  - name: api
    type: nodejs
    path: ./api
    package_manager: npm
`), 0644)

	stdout, _, err := runMF(dir, "__complete", "run", "api", "")
	if err != nil {
		t.Fatalf("completion failed: %v", err)
	}
	for _, s := range []string{"test", "test:watch", "build", "install"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("expected %q in script completion, got:\n%s", s, stdout)
		}
	}
}

func TestNodeJSMultipleProjects(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"frontend", "api"} {
		d := filepath.Join(dir, name)
		os.MkdirAll(d, 0755)
		os.WriteFile(filepath.Join(d, "package.json"), []byte(`{"scripts":{"dev":"node .","build":"tsc"}}`), 0644)
	}

	os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(`services:
  web:
    build: .
    ports:
      - "8000:8000"
`), 0644)

	_, stderr, err := runMF(dir, "init")
	if err != nil {
		t.Fatalf("mf init failed: %v\nstderr: %s", err, stderr)
	}

	data, _ := os.ReadFile(filepath.Join(dir, "mf.yaml"))
	config := string(data)
	if !strings.Contains(config, "name: frontend") {
		t.Error("mf.yaml missing nodejs entry 'frontend'")
	}
	if !strings.Contains(config, "name: api") {
		t.Error("mf.yaml missing nodejs entry 'api'")
	}
}

func TestInitAmbiguousWarning(t *testing.T) {
	dir := setupFixtureDir(t, "ambiguous-project", "testproject")

	stdout, stderr, err := runMF(dir, "init", "--force")
	if err != nil {
		t.Fatalf("mf init failed: %v\nstderr: %s", err, stderr)
	}
	for _, want := range []string{
		"ambiguous (java, nodejs)",
		"Could not determine the type",
		"app (matches: java, nodejs)",
		"server (matches: java, nodejs)",
		`Set "type:" manually`,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("init output missing %q\nstdout:\n%s", want, stdout)
		}
	}
}

func TestJavaScriptCompletionFallback(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: api
    type: java
`), 0644)

	stdout, _, err := runMF(dir, "__complete", "run", "api", "")
	if err != nil {
		t.Fatalf("completion failed: %v", err)
	}
	for _, s := range []string{"clean", "compile", "test", "package", "install"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("expected lifecycle phase %q without pom.xml, got:\n%s", s, stdout)
		}
	}
}

// TestRunExec checks the docker-compose exec command built by `mf run` using
// a fake docker-compose that prints its arguments.
func TestRunExec(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	os.MkdirAll(binDir, 0755)
	os.WriteFile(filepath.Join(binDir, "docker-compose"), []byte("#!/bin/sh\necho \"$@\"\n"), 0755)

	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: web
    type: python
  - name: frontend
    type: nodejs
    path: ./frontend
    package_manager: yarn
  - name: api
    type: java
    path: ./api
    package_manager: ./mvnw
  - name: billing
    type: java
    path: ./billing
  - name: bridge
    type: dotnet
    path: ./bridge
`), 0644)

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"run", "frontend", "dev"}, "exec frontend yarn run dev"},
		{[]string{"run", "frontend", "install"}, "exec frontend yarn install"},
		{[]string{"run", "frontend", "build", "--", "--mode", "production"}, "exec frontend yarn run build --mode production"},
		{[]string{"run", "frontend", "test", "--watch"}, "exec frontend yarn run test --watch"},
		{[]string{"run", "api", "spring-boot:run"}, "exec api ./mvnw spring-boot:run"},
		{[]string{"run", "api", "clean", "install", "-DskipTests"}, "exec api ./mvnw clean install -DskipTests"},
		{[]string{"run", "billing", "install"}, "exec billing mvn install"},
		{[]string{"run", "bridge", "build", "Bridge.slnx"}, "exec bridge dotnet build Bridge.slnx"},
		{[]string{"run", "bridge", "format", "--verify-no-changes"}, "exec bridge dotnet format --verify-no-changes"},
		{[]string{"run", "bridge", "ef", "database", "update"}, "exec bridge dotnet ef database update"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, "_"), func(t *testing.T) {
			cmd := exec.Command(binaryPath, tt.args...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("mf %v failed: %v\n%s", tt.args, err, out)
			}
			if !strings.HasSuffix(strings.TrimSpace(string(out)), tt.want) {
				t.Errorf("mf %v ran %q, want suffix %q", tt.args, strings.TrimSpace(string(out)), tt.want)
			}
		})
	}

	_, stderr, err := runMF(dir, "run", "web", "dev")
	if err == nil || !strings.Contains(stderr, "no runnable type") {
		t.Errorf("expected 'no runnable type' error for python service, got err=%v stderr=%s", err, stderr)
	}
}

func TestInitDotnetRuntimeOnlyWarning(t *testing.T) {
	dir := setupFixtureDir(t, "dotnet-project", "testproject")
	stdout, stderr, err := runMF(dir, "init", "--force")
	if err != nil {
		t.Fatalf("mf init failed: %v\nstderr: %s", err, stderr)
	}
	for _, want := range []string{
		"without the .NET SDK",
		"api (mcr.microsoft.com/dotnet/aspnet:8.0)",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("init output missing %q\nstdout:\n%s", want, stdout)
		}
	}

	// A service running on the SDK image gets no warning.
	dir = setupFixtureDir(t, "dotnet-sdk-image", "testproject")
	stdout, stderr, err = runMF(dir, "init", "--force")
	if err != nil {
		t.Fatalf("mf init failed: %v\nstderr: %s", err, stderr)
	}
	if strings.Contains(stdout, "without the .NET SDK") {
		t.Errorf("unexpected runtime-only warning for an SDK image:\n%s", stdout)
	}
}

func TestDotnetCompletionFallback(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: api
    type: dotnet
`), 0644)

	stdout, _, err := runMF(dir, "__complete", "run", "api", "")
	if err != nil {
		t.Fatalf("completion failed: %v", err)
	}
	for _, s := range []string{"build", "test", "restore", "publish", "format"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("expected dotnet command %q without a project path, got:\n%s", s, stdout)
		}
	}
}

// TestUnknownTypeWarning checks that a service type mf doesn't know is
// reported on stderr without stopping the command.
func TestUnknownTypeWarning(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	os.MkdirAll(binDir, 0755)
	os.WriteFile(filepath.Join(binDir, "docker-compose"), []byte("#!/bin/sh\necho \"$@\"\n"), 0755)
	os.WriteFile(filepath.Join(dir, "mf.yaml"), []byte(`project: test
compose_file: docker-compose.yml
services:
  - name: api
    type: dotnte
  - name: frontend
    type: nodejs
    path: ./frontend
  - name: sidecar
    type: ""
`), 0644)

	run := func(args ...string) (string, string, error) {
		cmd := exec.Command(binaryPath, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}

	stdout, stderr, err := run("run", "frontend", "dev")
	if err != nil {
		t.Fatalf("mf run failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "exec frontend npm run dev") {
		t.Errorf("command did not run, stdout: %s", stdout)
	}
	if !strings.Contains(stderr, `service "api" has unknown type "dotnte"`) {
		t.Errorf("expected unknown-type warning, stderr:\n%s", stderr)
	}
	if strings.Count(stderr, "Warning: service") != 1 {
		t.Errorf("expected exactly one warning (empty and known types are not reported), stderr:\n%s", stderr)
	}

	_, stderr, _ = run("__complete", "run", "")
	if strings.Contains(stderr, "unknown type") {
		t.Errorf("completion should not print warnings, stderr:\n%s", stderr)
	}
}
