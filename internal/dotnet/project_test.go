package dotnet

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const sampleToolManifest = `{
  "version": 1,
  "isRoot": true,
  "tools": {
    "dotnet-ef": {"version": "8.0.10", "commands": ["dotnet-ef"]},
    "csharpier": {"version": "0.29.2", "commands": ["dotnet-csharpier"]},
    "dotnet-reportgenerator-globaltool": {"version": "5.3.0", "commands": ["reportgenerator"]}
  }
}`

func TestHasProject(t *testing.T) {
	for _, name := range []string{"Api.csproj", "Lib.fsproj", "Legacy.vbproj", "Bridge.sln", "Bridge.slnx"} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, name), []byte(""), 0644)
		if !HasProject(dir) {
			t.Errorf("%s: expected HasProject true", name)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0644)
	if HasProject(dir) {
		t.Error("expected HasProject false without a project file")
	}
}

func TestDetectBuildTool(t *testing.T) {
	if got := DetectBuildTool(t.TempDir()); got != "dotnet" {
		t.Errorf("DetectBuildTool() = %q, want dotnet", got)
	}
}

func TestReadTasksWithoutManifest(t *testing.T) {
	got, err := ReadTasks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Commands) {
		t.Errorf("ReadTasks() = %v, want %v", got, Commands)
	}
}

func TestReadTasksWithToolManifest(t *testing.T) {
	for _, rel := range toolManifestPaths {
		t.Run(rel, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, rel)
			os.MkdirAll(filepath.Dir(path), 0755)
			os.WriteFile(path, []byte(sampleToolManifest), 0644)

			got, err := ReadTasks(dir)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{
				"build", "clean", "csharpier", "ef", "format", "pack", "publish",
				"reportgenerator", "restore", "run", "test", "tool", "watch",
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ReadTasks() = %v, want %v", got, want)
			}
		})
	}
}

func TestReadTasksInvalidManifest(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".config"), 0755)
	os.WriteFile(filepath.Join(dir, ".config", "dotnet-tools.json"), []byte("{not json"), 0644)
	if _, err := ReadTasks(dir); err == nil {
		t.Error("expected an error for an invalid tool manifest")
	}
}

func TestIsRuntimeOnlyImage(t *testing.T) {
	tests := map[string]bool{
		"mcr.microsoft.com/dotnet/aspnet:8.0":        true,
		"mcr.microsoft.com/dotnet/aspnet:8.0-alpine": true,
		"mcr.microsoft.com/dotnet/runtime:9.0":       true,
		"mcr.microsoft.com/dotnet/runtime-deps:8.0":  true,
		"MCR.microsoft.com/dotnet/ASPNET":            true,
		"mcr.microsoft.com/dotnet/aspnet@sha256:abc": true,
		"mcr.microsoft.com/dotnet/sdk:8.0":           false,
		"mcr.microsoft.com/dotnet/nightly/sdk:10.0":  false,
		"node:20":               false,
		"example.com/runtime:1": false,
		"":                      false,
	}
	for image, want := range tests {
		if got := IsRuntimeOnlyImage(image); got != want {
			t.Errorf("IsRuntimeOnlyImage(%q) = %v, want %v", image, got, want)
		}
	}
}
