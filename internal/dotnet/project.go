// Package dotnet discovers .NET projects and the dotnet CLI tasks they support.
package dotnet

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ProjectPatterns are the project and solution files that mark a .NET project directory.
var ProjectPatterns = []string{"*.csproj", "*.fsproj", "*.vbproj", "*.sln", "*.slnx"}

// Commands are the dotnet CLI commands always offered as tasks.
var Commands = []string{
	"build", "clean", "format", "pack", "publish", "restore", "run", "test", "tool", "watch",
}

// toolManifestPaths are where a local tool manifest can live, relative to the project dir.
var toolManifestPaths = []string{
	filepath.Join(".config", "dotnet-tools.json"),
	"dotnet-tools.json",
}

type toolManifest struct {
	Tools map[string]struct {
		Commands []string `json:"commands"`
	} `json:"tools"`
}

// HasProject reports whether dir contains a .NET project or solution file.
func HasProject(dir string) bool {
	for _, pattern := range ProjectPatterns {
		if matches, _ := filepath.Glob(filepath.Join(dir, pattern)); len(matches) > 0 {
			return true
		}
	}
	return false
}

// DetectBuildTool returns the command used to run tasks. .NET has no wrapper
// script like mvnw, so this is always "dotnet".
func DetectBuildTool(dir string) string {
	return "dotnet"
}

// ReadTasks returns the dotnet CLI commands plus the commands of local tools
// declared in the tool manifest in dir (e.g. dotnet-ef → "ef"), deduped and
// sorted. A missing manifest is not an error; an unreadable one is.
func ReadTasks(dir string) ([]string, error) {
	seen := map[string]bool{}
	var tasks []string
	add := func(t string) {
		if t != "" && !seen[t] {
			seen[t] = true
			tasks = append(tasks, t)
		}
	}
	for _, c := range Commands {
		add(c)
	}

	for _, rel := range toolManifestPaths {
		path := filepath.Join(dir, rel)
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("could not read %s: %w", path, err)
		}
		var m toolManifest
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("could not parse %s: %w", path, err)
		}
		for _, tool := range m.Tools {
			for _, cmd := range tool.Commands {
				// Local tools named dotnet-<x> are invoked as `dotnet <x>`.
				add(strings.TrimPrefix(cmd, "dotnet-"))
			}
		}
		break
	}

	sort.Strings(tasks)
	return tasks, nil
}

// IsRuntimeOnlyImage reports whether image is a .NET runtime image without
// the SDK (mcr.microsoft.com/dotnet/aspnet, /runtime or /runtime-deps), in
// which dotnet CLI commands like build and test can't run.
func IsRuntimeOnlyImage(image string) bool {
	repo := strings.ToLower(image)
	if i := strings.Index(repo, "@"); i >= 0 {
		repo = repo[:i]
	}
	parts := strings.Split(repo, "/")
	last := parts[len(parts)-1]
	if i := strings.Index(last, ":"); i >= 0 {
		last = last[:i]
	}
	if len(parts) < 2 || parts[len(parts)-2] != "dotnet" {
		return false
	}
	switch last {
	case "aspnet", "runtime", "runtime-deps":
		return true
	}
	return false
}
