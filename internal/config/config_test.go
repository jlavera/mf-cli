package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAndDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")
	content := `project: test-project
services:
  - name: web
    type: python
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.Project != "test-project" {
		t.Errorf("expected project 'test-project', got %q", cfg.Project)
	}
	if cfg.Backend() != "web" {
		t.Errorf("expected backend 'web', got %q", cfg.Backend())
	}
	if cfg.ComposeFile != "docker-compose.yml" {
		t.Errorf("expected default compose_file 'docker-compose.yml', got %q", cfg.ComposeFile)
	}
}

func TestLoadMinimalHasNoBackend(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")
	content := `project: bare
services: []
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.Backend() != "" {
		t.Errorf("expected no backend, got %q", cfg.Backend())
	}
	if len(cfg.Services) != 0 {
		t.Errorf("expected no services, got %v", cfg.Services)
	}
}

func TestLoadFullConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")
	content := `project: my-project
compose_file: compose.yml
services:
  - name: api
    type: python
  - name: postgres
    type: postgres
    db_name: mydb
    db_user: admin
  - name: cache
    type: redis
  - name: worker1
    type: celery_worker
  - name: worker2
    type: celery_beat
  - name: monitor
    type: flower
  - name: frontend
    type: nodejs
    path: ./client
    package_manager: yarn
e2e:
  path: ./e2e
  framework: playwright
  browser: firefox
scripts:
  pre_commit: ./hooks/pre-commit.sh
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.ComposeFile != "compose.yml" {
		t.Errorf("compose_file: got %q", cfg.ComposeFile)
	}
	if cfg.Backend() != "api" {
		t.Errorf("backend: got %q", cfg.Backend())
	}
	workers := cfg.Workers()
	if len(workers) != 2 {
		t.Errorf("workers: expected 2, got %d", len(workers))
	}
	dbs := cfg.Databases()
	if len(dbs) != 1 {
		t.Errorf("databases: expected 1, got %d", len(dbs))
	}
	if dbs[0].Type != "postgres" {
		t.Errorf("db type: got %q", dbs[0].Type)
	}
	if dbs[0].DBName != "mydb" {
		t.Errorf("db name: got %q", dbs[0].DBName)
	}
	if cfg.Redis() != "cache" {
		t.Errorf("redis: got %q", cfg.Redis())
	}
	if cfg.Flower() != "monitor" {
		t.Errorf("flower: got %q", cfg.Flower())
	}

	projs := cfg.NodeJSProjects()
	if len(projs) != 1 {
		t.Fatalf("nodejs projects: expected 1, got %d", len(projs))
	}
	if projs[0].Path != "./client" {
		t.Errorf("nodejs path: got %q", projs[0].Path)
	}
	if projs[0].PackageManager != "yarn" {
		t.Errorf("nodejs package_manager: got %q", projs[0].PackageManager)
	}

	if cfg.E2E.Browser != "firefox" {
		t.Errorf("e2e browser: got %q", cfg.E2E.Browser)
	}
	if cfg.Scripts.PreCommit != "./hooks/pre-commit.sh" {
		t.Errorf("pre_commit script: got %q", cfg.Scripts.PreCommit)
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := Load("/nonexistent/mf.yaml")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestLoadInvalidYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")
	if err := os.WriteFile(path, []byte(":::invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Error("expected error for invalid YAML")
	}
}

func TestWriteAndReadback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")

	cfg := &Config{
		Project:     "roundtrip",
		ComposeFile: "docker-compose.yml",
		Services: []Service{
			{Name: "web", Type: "python"},
			{Name: "db", Type: "postgres", DBName: "testdb", DBUser: "testuser"},
		},
	}

	if err := Write(path, cfg); err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load after write failed: %v", err)
	}

	if loaded.Project != "roundtrip" {
		t.Errorf("roundtrip project: got %q", loaded.Project)
	}
	dbs := loaded.Databases()
	if len(dbs) != 1 || dbs[0].DBName != "testdb" {
		t.Errorf("roundtrip db name: got %+v", dbs)
	}
}

func TestExists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")

	if Exists(path) {
		t.Error("expected Exists=false for non-existent file")
	}

	os.WriteFile(path, []byte("project: x"), 0644)
	if !Exists(path) {
		t.Error("expected Exists=true after creating file")
	}
}

func TestPackageManagerDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")
	content := `project: test
services:
  - name: frontend
    type: nodejs
    path: ./frontend
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	projs := cfg.NodeJSProjects()
	if len(projs) != 1 {
		t.Fatalf("expected 1 nodejs project, got %d", len(projs))
	}
	if projs[0].PackageManager != "npm" {
		t.Errorf("expected default package_manager 'npm', got %q", projs[0].PackageManager)
	}
}

func TestJavaDefaultsAndTaskProjects(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")
	content := `project: test
services:
  - name: web
    type: python
  - name: frontend
    type: nodejs
    path: ./frontend
  - name: api
    type: java
    path: ./api
  - name: billing
    type: java
    path: ./billing
    package_manager: ./mvnw
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if got := cfg.FindService("api").PackageManager; got != "mvn" {
		t.Errorf("api: expected default package_manager 'mvn', got %q", got)
	}
	if got := cfg.FindService("billing").PackageManager; got != "./mvnw" {
		t.Errorf("billing: expected explicit package_manager './mvnw' kept, got %q", got)
	}

	var names []string
	for _, p := range cfg.TaskProjects() {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "frontend,api,billing" {
		t.Errorf("TaskProjects: got %v, want [frontend api billing]", names)
	}
}

func TestDotnetDefaultsAndTaskProjects(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mf.yaml")
	content := `project: test
services:
  - name: db
    type: postgres
  - name: api
    type: dotnet
    path: ./api
  - name: worker
    type: java
    path: ./worker
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if got := cfg.FindService("api").PackageManager; got != "dotnet" {
		t.Errorf("api: expected default package_manager 'dotnet', got %q", got)
	}
	if !IsTaskType("dotnet") {
		t.Error("expected dotnet to be a task type")
	}
	if got := cfg.Backend(); got != "api" {
		t.Errorf("Backend: got %q, want api", got)
	}

	var names []string
	for _, p := range cfg.TaskProjects() {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "api,worker" {
		t.Errorf("TaskProjects: got %v, want [api worker]", names)
	}
}
