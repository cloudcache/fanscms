package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type workspaceModuleFeatures struct {
	RequiresHugoModules  bool
	RequiresModuleMounts bool
	RequiresCustomOutput bool
}

type moduleBuildEnvironment struct {
	workspaceModuleFeatures
	HugoCacheDir      string
	ModuleRuntimeRoot string
	HomeDir           string
	GoPath            string
	GoModCache        string
	GoBuildCache      string
	Prepared          bool
}

func detectWorkspaceModuleFeatures(root string) workspaceModuleFeatures {
	root = strings.TrimSpace(root)
	if root == "" {
		return workspaceModuleFeatures{}
	}
	features := workspaceModuleFeatures{}
	if fileExists(filepath.Join(root, "go.mod")) {
		features.RequiresHugoModules = true
	}
	for _, path := range moduleConfigCandidates(root) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := strings.ToLower(string(data))
		if strings.Contains(text, "module:") ||
			strings.Contains(text, "[module]") ||
			strings.Contains(text, "module.imports") ||
			strings.Contains(text, "[[module.imports]]") {
			features.RequiresHugoModules = true
		}
		if strings.Contains(text, "module.mounts") ||
			strings.Contains(text, "[[module.mounts]]") ||
			strings.Contains(text, "mounts:") ||
			strings.Contains(text, "[mounts]") ||
			strings.Contains(text, "target = \"assets\"") {
			features.RequiresModuleMounts = true
		}
		if strings.Contains(text, "outputs:") ||
			strings.Contains(text, "[outputs]") ||
			strings.Contains(text, "outputformats:") ||
			strings.Contains(text, "[outputformats]") ||
			strings.Contains(text, "mediatypes:") ||
			strings.Contains(text, "[mediatypes]") {
			features.RequiresCustomOutput = true
		}
	}
	return features
}

func prepareModuleBuildEnvironment(contentDir string) ([]string, moduleBuildEnvironment, error) {
	contentDir = strings.TrimSpace(contentDir)
	envInfo := moduleBuildEnvironment{
		workspaceModuleFeatures: detectWorkspaceModuleFeatures(contentDir),
		HugoCacheDir:            filepath.Join(contentDir, ".hugo-cache"),
	}
	if err := os.MkdirAll(envInfo.HugoCacheDir, 0o755); err != nil {
		return nil, moduleBuildEnvironment{}, err
	}
	env := append(os.Environ(), "HUGO_CACHEDIR="+envInfo.HugoCacheDir)
	if !envInfo.RequiresHugoModules {
		return env, envInfo, nil
	}
	if _, err := exec.LookPath("go"); err != nil {
		return nil, moduleBuildEnvironment{}, err
	}

	envInfo.ModuleRuntimeRoot = filepath.Join(contentDir, ".hugo-mod")
	envInfo.HomeDir = filepath.Join(envInfo.ModuleRuntimeRoot, "home")
	envInfo.GoPath = filepath.Join(envInfo.ModuleRuntimeRoot, "gopath")
	envInfo.GoModCache = filepath.Join(envInfo.GoPath, "pkg", "mod")
	envInfo.GoBuildCache = filepath.Join(envInfo.ModuleRuntimeRoot, ".cache", "go-build")
	for _, dir := range []string{
		envInfo.ModuleRuntimeRoot,
		envInfo.HomeDir,
		envInfo.GoPath,
		envInfo.GoModCache,
		envInfo.GoBuildCache,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, moduleBuildEnvironment{}, err
		}
	}
	envInfo.Prepared = true
	env = append(env,
		"HOME="+envInfo.HomeDir,
		"GOPATH="+envInfo.GoPath,
		"GOMODCACHE="+envInfo.GoModCache,
		"GOCACHE="+envInfo.GoBuildCache,
		"GO111MODULE=on",
	)
	return env, envInfo, nil
}

func moduleConfigCandidates(root string) []string {
	return []string{
		filepath.Join(root, "config.toml"),
		filepath.Join(root, "config.yaml"),
		filepath.Join(root, "config.yml"),
		filepath.Join(root, "config.json"),
		filepath.Join(root, "config", "_default", "module.toml"),
		filepath.Join(root, "config", "_default", "module.yaml"),
		filepath.Join(root, "config", "_default", "module.yml"),
		filepath.Join(root, "config", "_default", "hugo.toml"),
		filepath.Join(root, "config", "_default", "hugo.yaml"),
		filepath.Join(root, "config", "_default", "hugo.yml"),
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
