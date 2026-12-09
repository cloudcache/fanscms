package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseOutputExtractsTemplateMetrics(t *testing.T) {
	t.Parallel()

	output := `
Pages            |  42
WARN something soft happened

Template Metrics:

       cumulative       average       maximum      cache  percent  cached  total  template
         12.345ms      12.345ms      12.345ms          0       0%       0      1  _default/single.html
          2.000ms       1.000ms       2.000ms          4      50%       2      4  index.html
`

	plugin := NewHugoPlugin()
	pagesBuilt, warnings, metrics := plugin.parseOutput(output)

	if pagesBuilt != 42 {
		t.Fatalf("pagesBuilt = %d, want 42", pagesBuilt)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %d, want 1", len(warnings))
	}
	if len(metrics) != 2 {
		t.Fatalf("metrics = %d, want 2", len(metrics))
	}
	if metrics[0].Template != "_default/single.html" || metrics[0].TotalCount != 1 {
		t.Fatalf("unexpected first metric: %+v", metrics[0])
	}
	if metrics[1].Template != "index.html" || metrics[1].CachedCount != 2 || metrics[1].PercentCached != 50 {
		t.Fatalf("unexpected second metric: %+v", metrics[1])
	}
}

func TestPrepareModuleBuildEnvironmentCreatesWritableDirs(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available in test environment")
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module demo\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}

	env, info, err := prepareModuleBuildEnvironment(root)
	if err != nil {
		t.Fatalf("prepareModuleBuildEnvironment: %v", err)
	}
	if len(env) == 0 {
		t.Fatalf("expected env entries")
	}
	if !info.RequiresHugoModules || !info.Prepared {
		t.Fatalf("unexpected module env info: %+v", info)
	}
	for _, dir := range []string{info.HugoCacheDir, info.HomeDir, info.GoPath, info.GoModCache, info.GoBuildCache} {
		stat, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		if !stat.IsDir() {
			t.Fatalf("%s is not a dir", dir)
		}
	}
}

func TestPrepareModuleBuildEnvironmentAllowsLocalThemeImportsWithoutGo(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config", "_default"), 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "config", "_default", "module.yaml"), []byte("module:\n  imports:\n    - path: active\n    - path: cms-runtime\n"), 0o644); err != nil {
		t.Fatalf("write module.yaml: %v", err)
	}

	originalPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", ""); err != nil {
		t.Fatalf("clear PATH: %v", err)
	}
	defer func() {
		_ = os.Setenv("PATH", originalPath)
	}()

	env, info, err := prepareModuleBuildEnvironment(root)
	if err != nil {
		t.Fatalf("prepareModuleBuildEnvironment: %v", err)
	}
	if len(env) == 0 {
		t.Fatalf("expected env entries")
	}
	if !info.RequiresHugoModules {
		t.Fatalf("expected requires_hugo_modules")
	}
	if info.Prepared {
		t.Fatalf("local-only module imports should not prepare go runtime: %+v", info)
	}
}

func TestPrepareModuleBuildEnvironmentNormalizesRelativeWorkspacePathToAbsoluteCache(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatalf("mkdir workspace: %v", err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir root: %v", err)
	}
	defer func() {
		_ = os.Chdir(cwd)
	}()

	_, info, err := prepareModuleBuildEnvironment("workspace")
	if err != nil {
		t.Fatalf("prepareModuleBuildEnvironment: %v", err)
	}
	if !filepath.IsAbs(info.HugoCacheDir) {
		t.Fatalf("expected absolute hugo cache dir, got %q", info.HugoCacheDir)
	}
}

func TestNormalizeHugoPluginBuildContextPathsMakesSourceAndOutputAbsolute(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	contentDir := filepath.Join(root, "workspace")
	outputDir := filepath.Join(root, "output")
	themeDir := filepath.Join(root, "theme")
	for _, dir := range []string{contentDir, outputDir, themeDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir root: %v", err)
	}
	defer func() {
		_ = os.Chdir(cwd)
	}()

	ctx, err := normalizeHugoPluginBuildContextPaths(PluginBuildContext{
		ContentDir: "workspace",
		OutputDir:  "output",
		ThemeDir:   "theme",
	})
	if err != nil {
		t.Fatalf("normalizeHugoPluginBuildContextPaths: %v", err)
	}
	if !filepath.IsAbs(ctx.ContentDir) || !filepath.IsAbs(ctx.OutputDir) || !filepath.IsAbs(ctx.ThemeDir) {
		t.Fatalf("expected absolute paths, got content=%q output=%q theme=%q", ctx.ContentDir, ctx.OutputDir, ctx.ThemeDir)
	}
}

func TestDetectWorkspaceModuleFeaturesFromConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config", "_default"), 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	body := []byte("module:\n  imports:\n    - path: github.com/example/theme\n  mounts:\n    - source: assets\n      target: assets\noutputs:\n  home: [\"HTML\",\"RSS\"]\n")
	if err := os.WriteFile(filepath.Join(root, "config", "_default", "hugo.yaml"), body, 0o644); err != nil {
		t.Fatalf("write hugo.yaml: %v", err)
	}

	features := detectWorkspaceModuleFeatures(root)
	if !features.RequiresHugoModules {
		t.Fatalf("expected requires_hugo_modules")
	}
	if !features.RequiresModuleMounts {
		t.Fatalf("expected requires_module_mounts")
	}
	if !features.RequiresCustomOutput {
		t.Fatalf("expected requires_custom_outputs")
	}
}

func TestWorkspaceModuleRequiresGoToolchain(t *testing.T) {
	t.Parallel()

	localRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(localRoot, "config", "_default"), 0o755); err != nil {
		t.Fatalf("mkdir local config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localRoot, "config", "_default", "module.yaml"), []byte("module:\n  imports:\n    - path: active\n    - path: cms-runtime\n"), 0o644); err != nil {
		t.Fatalf("write local module.yaml: %v", err)
	}
	if workspaceModuleRequiresGoToolchain(localRoot) {
		t.Fatalf("expected local theme imports to avoid go toolchain")
	}

	externalRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(externalRoot, "config", "_default"), 0o755); err != nil {
		t.Fatalf("mkdir external config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(externalRoot, "config", "_default", "module.yaml"), []byte("module:\n  imports:\n    - path: github.com/example/theme\n"), 0o644); err != nil {
		t.Fatalf("write external module.yaml: %v", err)
	}
	if !workspaceModuleRequiresGoToolchain(externalRoot) {
		t.Fatalf("expected external module imports to require go toolchain")
	}
}

func TestPrepareFrontendBuildEnvironmentCreatesPathAndCaches(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"package.json":       `{"name":"demo"}`,
		"package-lock.json":  `{"lockfileVersion":3}`,
		"postcss.config.js":  `module.exports = {};`,
		"tailwind.config.js": `module.exports = {};`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	for _, binary := range []string{"node", "npm", "postcss", "tailwindcss"} {
		path := filepath.Join(root, "node_modules", ".bin", binary)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	env, info, err := prepareFrontendBuildEnvironment(root, []string{"PATH=/usr/bin"})
	if err != nil {
		t.Fatalf("prepareFrontendBuildEnvironment: %v", err)
	}
	if len(env) == 0 {
		t.Fatalf("expected env entries")
	}
	if !info.Prepared || !info.RequiresNode || !info.RequiresPostCSS || !info.RequiresTailwind {
		t.Fatalf("unexpected frontend env info: %+v", info)
	}
	if !info.NodeBinaryAvailable || !info.NPMBinaryAvailable || !info.PostCSSBinaryAvailable || !info.TailwindBinaryAvailable {
		t.Fatalf("expected frontend binaries to be available: %+v", info)
	}
	for _, dir := range []string{info.NPMCacheDir} {
		stat, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		if !stat.IsDir() {
			t.Fatalf("%s is not a dir", dir)
		}
	}
}

func TestPrepareFrontendBuildEnvironmentFailsWithoutPostCSS(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "postcss.config.js"), []byte("module.exports = {};"), 0o644); err != nil {
		t.Fatalf("write postcss config: %v", err)
	}
	nodePath := filepath.Join(root, "node_modules", ".bin", "node")
	if err := os.MkdirAll(filepath.Dir(nodePath), 0o755); err != nil {
		t.Fatalf("mkdir node bin: %v", err)
	}
	if err := os.WriteFile(nodePath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write node: %v", err)
	}

	if _, _, err := prepareFrontendBuildEnvironment(root, []string{"PATH=/usr/bin"}); err == nil {
		t.Fatalf("expected postcss availability error")
	}
}

func TestPrepareFrontendBuildEnvironmentRunsInstallStrategy(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"package.json":      `{"name":"demo"}`,
		"package-lock.json": `{"lockfileVersion":3}`,
		"postcss.config.js": `module.exports = {};`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	binDir := filepath.Join(root, "fake-bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir fake-bin: %v", err)
	}
	for _, binary := range []string{"node"} {
		path := filepath.Join(binDir, binary)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	npmScript := "#!/bin/sh\n/bin/mkdir -p \"$PWD/node_modules/.bin\"\n/bin/cat > \"$PWD/node_modules/.bin/postcss\" <<'EOF'\n#!/bin/sh\nexit 0\nEOF\n/bin/chmod +x \"$PWD/node_modules/.bin/postcss\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(binDir, "npm"), []byte(npmScript), 0o755); err != nil {
		t.Fatalf("write npm script: %v", err)
	}

	_, info, err := prepareFrontendBuildEnvironment(root, []string{"PATH=" + binDir})
	if err != nil {
		t.Fatalf("prepareFrontendBuildEnvironment: %v", err)
	}
	if !info.InstallAttempted || !info.InstallSucceeded {
		t.Fatalf("expected install attempt to succeed: %+v", info)
	}
	if !info.PostCSSBinaryAvailable {
		t.Fatalf("expected postcss binary after install: %+v", info)
	}
}

func TestApplyConfiguredDependencyMirrors(t *testing.T) {
	t.Parallel()

	plugin := &HugoPlugin{
		GoProxy:     "https://goproxy.cn,direct",
		GoNoSumDB:   "example.com/private",
		GoPrivate:   "example.com/private",
		NPMRegistry: "https://registry.npmmirror.com",
	}

	env := plugin.applyConfiguredDependencyMirrors([]string{"PATH=/usr/bin"})
	envMap := envMapFromList(env)
	if envMap["GOPROXY"] != "https://goproxy.cn,direct" {
		t.Fatalf("GOPROXY = %q", envMap["GOPROXY"])
	}
	if envMap["GONOSUMDB"] != "example.com/private" {
		t.Fatalf("GONOSUMDB = %q", envMap["GONOSUMDB"])
	}
	if envMap["GOPRIVATE"] != "example.com/private" {
		t.Fatalf("GOPRIVATE = %q", envMap["GOPRIVATE"])
	}
	if envMap["NPM_CONFIG_REGISTRY"] != "https://registry.npmmirror.com" {
		t.Fatalf("NPM_CONFIG_REGISTRY = %q", envMap["NPM_CONFIG_REGISTRY"])
	}
	if envMap["npm_config_registry"] != "https://registry.npmmirror.com" {
		t.Fatalf("npm_config_registry = %q", envMap["npm_config_registry"])
	}
	if envMap["YARN_NPM_REGISTRY_SERVER"] != "https://registry.npmmirror.com" {
		t.Fatalf("YARN_NPM_REGISTRY_SERVER = %q", envMap["YARN_NPM_REGISTRY_SERVER"])
	}
}
