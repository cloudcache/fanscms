package build

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type frontendPipelineFeatures struct {
	RequiresNode     bool
	RequiresPostCSS  bool
	RequiresTailwind bool
}

type frontendBuildEnvironment struct {
	frontendPipelineFeatures
	NodeModulesBinDir       string
	NPMCacheDir             string
	InstallRequired         bool
	InstallStrategy         string
	InstallAttempted        bool
	InstallSucceeded        bool
	Prepared                bool
	NodeBinaryAvailable     bool
	NPMBinaryAvailable      bool
	PostCSSBinaryAvailable  bool
	TailwindBinaryAvailable bool
}

func detectFrontendPipelineFeatures(root string) frontendPipelineFeatures {
	root = strings.TrimSpace(root)
	if root == "" {
		return frontendPipelineFeatures{}
	}
	return frontendPipelineFeatures{
		RequiresNode:     fileExists(filepath.Join(root, "package.json")),
		RequiresPostCSS:  anyFileExists(root, "postcss.config.js", "postcss.config.cjs", "postcss.config.mjs"),
		RequiresTailwind: anyFileExists(root, "tailwind.config.js", "tailwind.config.cjs", "tailwind.config.mjs"),
	}
}

func prepareFrontendBuildEnvironment(contentDir string, baseEnv []string) ([]string, frontendBuildEnvironment, error) {
	contentDir = strings.TrimSpace(contentDir)
	envMap := envMapFromList(baseEnv)
	info := frontendBuildEnvironment{
		frontendPipelineFeatures: detectFrontendPipelineFeatures(contentDir),
		NodeModulesBinDir:        filepath.Join(contentDir, "node_modules", ".bin"),
		NPMCacheDir:              filepath.Join(contentDir, ".frontend-cache", "npm"),
		InstallStrategy:          detectFrontendInstallStrategy(contentDir),
	}
	if !info.RequiresNode && !info.RequiresPostCSS && !info.RequiresTailwind {
		return baseEnv, info, nil
	}
	if err := os.MkdirAll(info.NPMCacheDir, 0o755); err != nil {
		return nil, frontendBuildEnvironment{}, err
	}
	if strings.TrimSpace(envMap["PATH"]) != "" {
		envMap["PATH"] = joinEnvPath(info.NodeModulesBinDir, envMap["PATH"])
	} else {
		envMap["PATH"] = info.NodeModulesBinDir
	}
	envMap["NPM_CONFIG_CACHE"] = info.NPMCacheDir
	envMap["npm_config_cache"] = info.NPMCacheDir

	info.NodeBinaryAvailable = binaryExistsInEnv("node", envMap)
	info.NPMBinaryAvailable = binaryExistsInEnv("npm", envMap)
	info.Prepared = true
	info.InstallRequired = info.RequiresNode && !pathExists(filepath.Join(contentDir, "node_modules"))

	if (info.RequiresNode || info.RequiresPostCSS || info.RequiresTailwind) && !info.NodeBinaryAvailable {
		return nil, frontendBuildEnvironment{}, fmt.Errorf("frontend asset pipeline requires node in PATH")
	}
	if info.InstallRequired {
		if err := installFrontendDependencies(contentDir, envMap, &info); err != nil {
			return nil, frontendBuildEnvironment{}, err
		}
	}
	info.PostCSSBinaryAvailable = binaryExistsInEnv("postcss", envMap)
	info.TailwindBinaryAvailable = binaryExistsInEnv("tailwindcss", envMap)
	if info.RequiresPostCSS && !info.PostCSSBinaryAvailable {
		return nil, frontendBuildEnvironment{}, fmt.Errorf("frontend asset pipeline requires postcss in PATH or node_modules/.bin")
	}
	return envListFromMap(envMap), info, nil
}

func detectFrontendInstallStrategy(root string) string {
	switch {
	case fileExists(filepath.Join(root, "pnpm-lock.yaml")):
		return "pnpm_frozen"
	case fileExists(filepath.Join(root, "yarn.lock")):
		return "yarn_frozen"
	case fileExists(filepath.Join(root, "package-lock.json")):
		return "npm_ci"
	case fileExists(filepath.Join(root, "package.json")):
		return "npm_install"
	default:
		return ""
	}
}

func installFrontendDependencies(contentDir string, envMap map[string]string, info *frontendBuildEnvironment) error {
	info.InstallAttempted = true
	var binary string
	var args []string
	switch info.InstallStrategy {
	case "pnpm_frozen":
		binary = "pnpm"
		args = []string{"install", "--frozen-lockfile"}
	case "yarn_frozen":
		binary = "yarn"
		args = []string{"install", "--frozen-lockfile"}
	case "npm_ci":
		binary = "npm"
		args = []string{"ci", "--no-audit", "--fund=false"}
	case "npm_install":
		binary = "npm"
		args = []string{"install", "--no-audit", "--fund=false"}
	default:
		return fmt.Errorf("frontend asset pipeline requires dependency install but no supported lockfile or package strategy was found")
	}
	resolvedBinary, ok := resolveBinaryInEnv(binary, envMap)
	if !ok {
		return fmt.Errorf("frontend asset pipeline requires %s in PATH for %s", binary, info.InstallStrategy)
	}
	cmd := exec.Command(resolvedBinary, args...)
	cmd.Dir = contentDir
	cmd.Env = envListFromMap(envMap)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("frontend dependency install failed (%s %s): %w: %s", binary, strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	info.InstallSucceeded = true
	return nil
}

func anyFileExists(root string, names ...string) bool {
	for _, name := range names {
		if fileExists(filepath.Join(root, name)) {
			return true
		}
	}
	return false
}

func envMapFromList(env []string) map[string]string {
	out := make(map[string]string, len(env))
	for _, entry := range env {
		if entry == "" {
			continue
		}
		name, value, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			continue
		}
		out[name] = value
	}
	return out
}

func envListFromMap(envMap map[string]string) []string {
	out := make([]string, 0, len(envMap))
	for key, value := range envMap {
		out = append(out, key+"="+value)
	}
	return out
}

func joinEnvPath(parts ...string) string {
	filtered := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		for _, entry := range filepath.SplitList(part) {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if _, ok := seen[entry]; ok {
				continue
			}
			seen[entry] = struct{}{}
			filtered = append(filtered, entry)
		}
	}
	return strings.Join(filtered, string(os.PathListSeparator))
}

func binaryExistsInEnv(name string, envMap map[string]string) bool {
	_, ok := resolveBinaryInEnv(name, envMap)
	return ok
}

func resolveBinaryInEnv(name string, envMap map[string]string) (string, bool) {
	pathEnv := envMap["PATH"]
	for _, dir := range filepath.SplitList(pathEnv) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, true
		}
	}
	return "", false
}
