package plugins

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/engine"
	"phillychi3/moredesk/internal/platform/windows"
)

type fakeEnv struct {
	home string
	vars map[string]string
}

func (e fakeEnv) BootTime() time.Time      { return time.Now() }
func (e fakeEnv) Home() string             { return e.home }
func (e fakeEnv) Getenv(key string) string { return e.vars[key] }

type fakeProcesses []string

func (p fakeProcesses) Running(context.Context) ([]string, error) { return p, nil }

type recorder struct{ found map[string]core.Item }

func (r *recorder) Found(i core.Item)   { r.found[i.Path] = i }
func (*recorder) TooSmall(core.Item)    {}
func (*recorder) Visiting(string)       {}
func (*recorder) Skipped(string, error) {}

type noRemover struct{}

func (noRemover) Info() core.RemoverInfo                 { return core.RemoverInfo{ID: "none"} }
func (noRemover) Remove(context.Context, []string) error { return nil }

const cargoTag = "Signature: 8a477f597d28d172789f06886806bc55\n# This file is a cache directory tag created by cargo.\n"

type tree struct {
	t       *testing.T
	home    string
	plugins []core.Plugin
	found   map[string]core.Item
}

func scan(t *testing.T, vars map[string]string, files map[string]string) *tree {
	t.Helper()
	return scanFiles(t, t.TempDir(), vars, files)
}

func scanFiles(t *testing.T, home string, vars, files map[string]string) *tree {
	t.Helper()
	writeFiles(t, home, files)
	return scanHome(t, home, vars)
}

func writeFiles(t *testing.T, home string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		content = strings.ReplaceAll(content, "$HOME", filepath.ToSlash(home))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func scanHome(t *testing.T, home string, vars map[string]string) *tree {
	t.Helper()
	vars = maps.Clone(vars)
	if vars == nil {
		vars = map[string]string{}
	}
	if vars["ProgramData"] == "" {
		vars["ProgramData"] = filepath.Join(home, "ProgramData")
	}
	vars["SystemDrive"] = home
	tr := &tree{t: t, home: home, plugins: Builtin(Deps{Env: fakeEnv{home, vars}, Processes: fakeProcesses{}})}
	e, err := engine.New(engine.Options{Plugins: tr.plugins, Removers: []core.Remover{noRemover{}}, Sizer: windows.NewSizer(8),
		Guard: engine.NewGuard(nil, nil), Skip: engine.SkipPolicy{Home: home, Paths: []string{filepath.Join(home, "AppData")}}})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{found: map[string]core.Item{}}
	if err := e.Scan(context.Background(), []string{home}, rec); err != nil {
		t.Fatal(err)
	}
	tr.found = rec.found
	return tr
}

type want struct {
	plugin string
	risk   core.Risk
}

func (tr *tree) check(expected map[string]want) {
	tr.t.Helper()
	for name, w := range expected {
		path := filepath.Join(tr.home, filepath.FromSlash(name))
		i, ok := tr.found[path]
		if !ok {
			tr.t.Errorf("沒找到 %s", name)
			continue
		}
		if i.PluginID != w.plugin || i.Risk != w.risk {
			tr.t.Errorf("%s：%s 風險 %d，應為 %s 風險 %d", name, i.PluginID, i.Risk, w.plugin, w.risk)
		}
		for _, p := range tr.plugins {
			if p.Info().ID == i.PluginID {
				if _, err := p.Verify(context.Background(), i.Candidate); err != nil {
					tr.t.Errorf("%s 無法通過 Verify：%v", name, err)
				}
			}
		}
		delete(tr.found, path)
	}
	for path := range tr.found {
		tr.t.Errorf("不該列出 %s", path)
	}
}

const safe, download, caution = core.RiskSafe, core.RiskDownload, core.RiskCaution

func TestProjects(t *testing.T) {
	scan(t, nil, map[string]string{
		"c/rs/target/CACHEDIR.TAG": cargoTag, "c/rs/target/.rustc_info.json": "{}", "c/rs/target/debug/x": "x",
		"c/rs/target/wasm32-unknown-unknown/CACHEDIR.TAG": cargoTag, "c/rs/target/custom/.fingerprint/x": "x",
		"c/mixed/target/CACHEDIR.TAG": cargoTag, "c/mixed/target/.rustc_info.json": "{}", "c/mixed/target/chrome/x": "x",
		"c/web/package.json": "{}", "c/web/yarn.lock": "", "c/web/node_modules/a/package.json": "{}", "c/web/node_modules/a/node_modules/b/x": "x",
		"c/web/.next/x": "x", "c/web/dist/x": "x", "c/web/packages/ui/package.json": "{}", "c/web/packages/ui/node_modules/x": "x",
		"c/tool/package.json": "{}", "c/tool/node_modules/x": "x", "c/loose/node_modules/x": "x",
		".vscode/extensions/e/package.json": "{}", ".vscode/extensions/e/node_modules/x": "x",
		"c/py/pyproject.toml": "", "c/py/.venv/pyvenv.cfg": "", "c/py/.venv/Lib/a/__pycache__/x": "x", "c/py/.venv/Lib/a/a.py": "x", "c/py/.venv/Scripts/x": "x",
		"c/py/a.py": "", "c/py/__pycache__/x": "x", "c/py/.pytest_cache/x": "x",
		"c/lost/env/pyvenv.cfg": "", "c/lost/env/Lib/x": "x", "c/lost/env/Scripts/x": "x",
		"c/gr/build.gradle.kts": "", "c/gr/build/x": "x", "c/gr/.gradle/x": "x", "c/mvn/pom.xml": "", "c/mvn/target/x": "x",
		"c/net/a.csproj": "", "c/net/bin/Debug/x": "x", "c/net/obj/x": "x",
		"c/net2/a.csproj": "", "c/net2/bin/Release/x": "x", "c/net2/bin/data.db": "x",
		"c/cm/CMakeLists.txt": "", "c/cm/out/CMakeCache.txt": "CMAKE_HOME_DIRECTORY:INTERNAL=$HOME/c/cm\n", "c/cm/out/CMakeFiles/x": "x",
		"c/in/CMakeLists.txt": "", "c/in/CMakeCache.txt": "CMAKE_HOME_DIRECTORY:INTERNAL=$HOME/c/in\n", "c/in/CMakeFiles/x": "x",
		"c/rev/CMakeCache.txt": "CMAKE_HOME_DIRECTORY:INTERNAL=$HOME/c/rev/src\n", "c/rev/CMakeFiles/x": "x", "c/rev/src/CMakeLists.txt": "x",
		"c/fl/pubspec.yaml": "", "c/fl/build/x": "x", "c/fl/.dart_tool/x": "x",
		"c/php/composer.json": "", "c/php/vendor/autoload.php": "x", "c/go/vendor/modules.txt": "x",
		"c/rb/Gemfile": "", "c/rb/vendor/bundle/x": "x", "c/rb/vendor/assets/x": "x",
		"c/zig/build.zig": "", "c/zig/.zig-cache/x": "x", "c/ex/mix.exs": "", "c/ex/deps/x": "x",
		"c/plain/build/x": "x", "c/plain/target/x": "x", "c/plain/bin/x": "x", "c/plain/deps/x": "x", "c/plain/__pycache__/x": "x",
	}).check(map[string]want{
		"c/rs/target": {"rust", safe}, "c/mixed/target": {"rust", caution},
		"c/web/node_modules": {"node", download}, "c/web/.next": {"node", safe}, "c/web/packages/ui/node_modules": {"node", download}, "c/tool/node_modules": {"node", caution},
		"c/py/.venv": {"python", download}, "c/py/__pycache__": {"python", safe}, "c/py/.pytest_cache": {"python", safe}, "c/lost/env": {"python", caution},
		"c/gr/build": {"java", safe}, "c/gr/.gradle": {"java", download}, "c/mvn/target": {"java", safe},
		"c/net/bin": {"dotnet", safe}, "c/net/obj": {"dotnet", safe}, "c/net2/bin": {"dotnet", caution},
		"c/cm/out": {"cpp", safe}, "c/fl/build": {"dart", safe}, "c/fl/.dart_tool": {"dart", safe},
		"c/php/vendor": {"php", download}, "c/rb/vendor/bundle": {"ruby", download},
		"c/zig/.zig-cache": {"others", safe}, "c/ex/deps": {"others", download},
	})
}

func TestCaches(t *testing.T) {
	custom := t.TempDir()
	if err := os.MkdirAll(filepath.Join(custom, "registry", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(custom, "registry", "src", "x"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	tr := scan(t, map[string]string{"CARGO_HOME": custom}, map[string]string{
		".cargo/registry/src/x":              "x",
		"AppData/Local/npm-cache/_cacache/x": "x", "AppData/Local/npm-cache/_logs/x": "x",
		"AppData/Local/go-build/x": "x", "go/pkg/mod/x": "x", "go/bin/tool.exe": "x",
		"AppData/Local/pypoetry/Cache/cache/x": "x", "AppData/Local/pypoetry/Cache/virtualenvs/x": "x",
		"AppData/Local/Pub/Cache/hosted/x": "x", "AppData/Local/Pub/Cache/bin/x": "x",
		"AppData/Local/deno/npm/x": "x", "AppData/Local/deno/location_data/x": "x",
		".m2/repository/x": "x", ".m2/settings.xml": "x", ".gradle/caches/x": "x", ".gradle/gradle.properties": "x",
	})
	src := filepath.Join(custom, "registry", "src")
	if _, ok := tr.found[src]; !ok {
		t.Error("沒有使用 CARGO_HOME")
	}
	delete(tr.found, src)
	tr.check(map[string]want{
		"AppData/Local/npm-cache/_cacache": {"node", download}, "AppData/Local/go-build": {"go", safe}, "go/pkg/mod": {"go", download},
		"AppData/Local/pypoetry/Cache/cache": {"python", download}, "AppData/Local/Pub/Cache/hosted": {"dart", download},
		"AppData/Local/deno/npm": {"node", download}, ".m2/repository": {"java", caution}, ".gradle/caches": {"java", download},
	})
}

func TestVerifyRejects(t *testing.T) {
	home := t.TempDir()
	project := filepath.Join(home, "p")
	modules := filepath.Join(project, "node_modules")
	if err := os.MkdirAll(modules, 0o755); err != nil {
		t.Fatal(err)
	}
	verify := func(id, path string, running ...string) error {
		for _, p := range Builtin(Deps{Env: fakeEnv{home: home}, Processes: fakeProcesses(running)}) {
			if p.Info().ID == id {
				_, err := p.Verify(context.Background(), core.Candidate{Path: path})
				return err
			}
		}
		t.Fatalf("沒有 plugin %s", id)
		return nil
	}
	if verify("node", modules) == nil {
		t.Error("package.json 消失後仍允許清理")
	}
	if verify("rust", filepath.Join(home, ".cargo", "bin")) == nil {
		t.Error("允許清理清單以外的資料夾")
	}
	registry := filepath.Join(home, ".cargo", "registry", "src")
	if err := verify("rust", registry, "explorer.exe"); err != nil {
		t.Error(err)
	}
	if verify("rust", registry, "Cargo.exe") == nil {
		t.Error("cargo 執行中仍允許清理")
	}
}

func TestGameEngines(t *testing.T) {
	scan(t, nil, map[string]string{
		"v/av/Assets/a.fbx": "x", "v/av/ProjectSettings/ProjectVersion.txt": "x", "v/av/Library/x": "x", "v/av/Temp/x": "x",
		"v/av/Logs/x": "x", "v/av/Packages/x": "x", "v/av/Build/x": "x", "v/av/UserSettings/x": "x",
		"v/fake/Assets/x": "x", "v/fake/Library/x": "x",
		"u/g/g.uproject": "{}", "u/g/Intermediate/x": "x", "u/g/DerivedDataCache/x": "x", "u/g/Saved/Cooked/x": "x",
		"u/g/Saved/Autosaves/x": "x", "u/g/Saved/Screenshots/x": "x", "u/g/Saved/Config/x": "x", "u/g/Binaries/x": "x", "u/g/Content/x": "x",
		"u/g/Plugins/p/p.uplugin": "{}", "u/g/Plugins/p/Intermediate/x": "x", "u/g/Plugins/p/Binaries/x": "x",
		"u/other/Saved/Logs/x": "x", "u/other/Intermediate/x": "x",
	}).check(map[string]want{
		"v/av/Library": {"unity", download}, "v/av/Temp": {"unity", safe}, "v/av/Logs": {"unity", safe},
		"u/g/Intermediate": {"unreal", safe}, "u/g/DerivedDataCache": {"unreal", safe}, "u/g/Saved/Cooked": {"unreal", safe},
		"u/g/Plugins/p/Intermediate": {"unreal", safe},
	})
}

func TestApps(t *testing.T) {
	const game, code, local = "AppData/LocalLow/VRChat/VRChat/", "AppData/Roaming/Code/", "AppData/Local/"
	scan(t, nil, map[string]string{
		game + "config.json": `{"cache_directory": "$HOME/vrc"}`, "vrc/Cache-WindowsPlayer/x": "x",
		game + "TextureCache-WindowsPlayer/x": "x", game + "Avatars/a.vrca": "x",
		game + "Cookies/x": "x", game + "LocalAvatarData/x": "x", game + "OSC/x": "x", "Pictures/VRChat/a.png": "x",
		local + "VRChatCreatorCompanion/ProjectBackups/a.zip": "x", local + "VRChatCreatorCompanion/settings.json": "x",
		"AppData/Roaming/VRCX/ImageCache/x": "x", "AppData/Roaming/VRCX/VRCX.sqlite3": "x",
		code + "CachedData/x": "x", code + "Service Worker/ScriptCache/x": "x", code + "Service Worker/Database/x": "x",
		code + "User/workspaceStorage/x": "x", code + "Backups/x": "x", code + "Local Storage/x": "x", "AppData/Roaming/Cursor/Cache/x": "x",
		local + "UnrealEngine/5.8/Saved/x":        "x",
		"AppData/LocalLow/Unity/Caches/GiCache/x": "x", "AppData/Roaming/Unity/Asset Store-5.x/x": "x",
	}).check(map[string]want{
		"vrc/Cache-WindowsPlayer": {"vrchat", download}, game + "TextureCache-WindowsPlayer": {"vrchat", download},
		game + "Avatars": {"vrchat", caution}, local + "VRChatCreatorCompanion/ProjectBackups": {"vrchat", caution},
		"AppData/Roaming/VRCX/ImageCache": {"vrchat", download}, code + "CachedData": {"vscode", safe},
		code + "Service Worker/ScriptCache": {"vscode", safe}, "AppData/Roaming/Cursor/Cache": {"vscode", safe},
		"AppData/LocalLow/Unity/Caches/GiCache": {"unity", safe}, "AppData/Roaming/Unity/Asset Store-5.x": {"unity", caution},
	})
}

func TestBusyPerCache(t *testing.T) {
	home := t.TempDir()
	for _, p := range Builtin(Deps{Env: fakeEnv{home: home}, Processes: fakeProcesses{"Code.exe"}}) {
		if p.Info().ID != "vscode" {
			continue
		}
		at := func(app string) core.Candidate {
			return core.Candidate{Path: filepath.Join(home, "AppData", "Roaming", app, "Cache")}
		}
		if _, err := p.Verify(context.Background(), at("Code")); err == nil {
			t.Error("VS Code 執行中仍允許清理")
		}
		if _, err := p.Verify(context.Background(), at("Cursor")); err != nil {
			t.Error(err)
		}
	}
}

func (tr *tree) partsOf(name string) map[string]uint32 {
	tr.t.Helper()
	i, ok := tr.found[filepath.Join(tr.home, filepath.FromSlash(name))]
	if !ok {
		tr.t.Fatalf("沒找到 %s", name)
	}
	out := map[string]uint32{}
	for _, p := range i.Parts {
		rel, err := filepath.Rel(tr.home, p.Path)
		if err != nil {
			tr.t.Fatal(err)
		}
		out[filepath.ToSlash(rel)] = max(p.Users, 1)
	}
	return out
}

func (tr *tree) verify(name string) []string {
	tr.t.Helper()
	i := tr.found[filepath.Join(tr.home, filepath.FromSlash(name))]
	for _, p := range tr.plugins {
		if p.Info().ID == i.PluginID {
			paths, err := p.Verify(context.Background(), i.Candidate)
			if err != nil {
				tr.t.Fatal(err)
			}
			for n := range paths {
				rel, _ := filepath.Rel(tr.home, paths[n])
				paths[n] = filepath.ToSlash(rel)
			}
			return paths
		}
	}
	return nil
}

func TestHuggingFaceSharedBlobs(t *testing.T) {
	const hub = ".cache/huggingface/hub/"
	home := t.TempDir()
	at := func(n string) string { return filepath.Join(home, filepath.FromSlash(n)) }
	put := func(name, content string) {
		if err := os.MkdirAll(filepath.Dir(at(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(name, target string) {
		if err := os.MkdirAll(filepath.Dir(at(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.FromSlash(target), at(name)); err != nil {
			t.Skip("這台電腦不允許建立符號連結：", err)
		}
	}
	put(hub+"blobs/.huggingface-shared-blobs", "1")
	put(hub+"blobs/aa/aa1", "own")
	put(hub+"blobs/aa/aa1.refs", "models--o--a/blobs/x\nmodels--deleted--z/blobs/x\n")
	put(hub+"blobs/bb/bb1", "both")
	put(hub+"blobs/bb/bb1.refs", "models--o--a/blobs/y\nmodels--o--b/blobs/y\n")
	put(hub+"blobs/cc/cc1", "沒有 refs，不知道誰在用")
	put("private/secret/file", "x")
	put("private/secret/file.refs", "models--o--a/blobs/evil\n")
	link(hub+"models--o--a/blobs/x", "../../blobs/aa/aa1")
	link(hub+"models--o--a/blobs/y", "../../blobs/bb/bb1")
	link(hub+"models--o--a/blobs/w", "../../blobs/cc/cc1")
	link(hub+"models--o--a/blobs/evil", "../../../../../private/secret/file")
	link(hub+"models--o--b/blobs/y", "../../blobs/bb/bb1")
	put(hub+"models--o--a/refs/main", "1")
	put(hub+"models--o--b/refs/main", "1")

	tr := scanHome(t, home, nil)
	got := tr.partsOf(hub + "models--o--a")
	expected := map[string]uint32{hub + "models--o--a": 1, hub + "blobs/aa/aa1": 1, hub + "blobs/aa/aa1.refs": 1,
		hub + "blobs/bb/bb1": 2, hub + "blobs/bb/bb1.refs": 2}
	if !maps.Equal(got, expected) {
		t.Errorf("各部分 %v", got)
	}
	if got := tr.verify(hub + "models--o--b"); !slices.Equal(got, []string{hub + "models--o--b"}) {
		t.Errorf("a 還在用時，b 不能刪共用檔：%q", got)
	}
	if err := os.RemoveAll(at(hub + "models--o--a")); err != nil {
		t.Fatal(err)
	}
	if got := tr.verify(hub + "models--o--b"); !slices.Contains(got, hub+"blobs/bb/bb1") {
		t.Errorf("a 刪除後，b 應連同共用檔刪除：%q", got)
	}
}

func TestModels(t *testing.T) {
	const manifests, blobs = ".ollama/models/manifests/registry.ollama.ai/", ".ollama/models/blobs/"
	tr := scan(t, nil, map[string]string{
		manifests + "library/llama/8b": `{"config":{"digest":"sha256:c1"},"layers":[{"digest":"sha256:base"},{"digest":"sha256:../../../x"}]}`,
		manifests + "me/tuned/latest":  `{"config":{"digest":"sha256:c2"},"layers":[{"digest":"sha256:base"}]}`,
		blobs + "sha256-c1":            "x", blobs + "sha256-c2": "x", blobs + "sha256-base": "x", ".ollama/id_ed25519": "x",
		".lmstudio/models/org/m/m.gguf": "x", ".lmstudio/settings.json": "x",
		".cache/huggingface/token": "x", ".cache/huggingface/hub/datasets--o--d/refs/main": "x", ".cache/huggingface/hub/version.txt": "1",
		".cache/whisper/base.pt": "x", ".cache/torch/hub/checkpoints/x.pt": "x",
	})
	if got := tr.partsOf(manifests + "library/llama"); !maps.Equal(got, map[string]uint32{
		manifests + "library/llama": 1, blobs + "sha256-c1": 1, blobs + "sha256-base": 2}) {
		t.Errorf("Ollama %v", got)
	}
	tr.check(map[string]want{
		manifests + "library/llama": {"models", caution}, manifests + "me/tuned": {"models", caution},
		".lmstudio/models/org/m": {"models", caution}, ".cache/huggingface/hub/datasets--o--d": {"models", download},
		".cache/whisper": {"models", download}, ".cache/torch/hub": {"models", download},
	})
}

func TestSystem(t *testing.T) {
	const local = "AppData/Local/"
	home := t.TempDir()
	tr := scanFiles(t, home, map[string]string{"ProgramData": filepath.Join(home, "pd")}, map[string]string{
		local + "NVIDIA/DXCache/a.nvph": "x", local + "D3DSCache/x/y": "x",
		"pd/NVIDIA Corporation/NVIDIA app/UpdateFramework/ota-artifacts/grd/x.exe": "x", "pd/NVIDIA Corporation/Drs/nvdrs.bin": "x",
		local + "good-updater/installer.exe": "x", local + "good-updater/pending/update-info.json": "x",
		local + "odd-updater/installer.exe": "x", local + "odd-updater/notes.txt": "x", local + "real-updater/updater.exe": "x",
		local + "CrashDumps/a.dmp": "x", local + "Microsoft/Windows/WER/ReportArchive/r/Report.wer": "x",
		local + "Temp/new.txt": "x",
	})
	if got := tr.partsOf(local + "NVIDIA/DXCache"); !maps.Equal(got, map[string]uint32{local + "NVIDIA/DXCache/a.nvph": 1}) {
		t.Errorf("DXCache %v", got)
	}
	tr.check(map[string]want{
		local + "NVIDIA/DXCache": {"graphics", safe}, local + "D3DSCache": {"graphics", safe},
		"pd/NVIDIA Corporation/NVIDIA app/UpdateFramework/ota-artifacts": {"graphics", download},
		local + "good-updater": {"updates", download}, local + "odd-updater": {"updates", caution},
		local + "CrashDumps": {"windows", safe}, local + "Microsoft/Windows/WER/ReportArchive": {"windows", safe},
	})
}

func age(t *testing.T, path string, created, modified int) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.FILE_WRITE_ATTRIBUTES, 7, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	ago := func(days int) *syscall.Filetime {
		f := syscall.NsecToFiletime(time.Now().AddDate(0, 0, -days).UnixNano())
		return &f
	}
	if err := syscall.SetFileTime(h, ago(created), nil, ago(modified)); err != nil {
		t.Fatal(err)
	}
}

func TestIdleTemp(t *testing.T) {
	const temp = "AppData/Local/Temp/"
	home := t.TempDir()
	at := func(n string) string { return filepath.Join(home, filepath.FromSlash(temp+n)) }
	files := map[string]string{temp + "old.txt": "x", temp + "extracted.txt": "x", temp + "new.txt": "x",
		temp + "olddir/deep/x": "x", temp + "active/deep/x": "x"}
	writeFiles(t, home, files)
	for _, n := range []string{"old.txt", "olddir/deep/x", "olddir/deep", "olddir", "active/deep", "active"} {
		age(t, at(n), 30, 30)
	}
	age(t, at("extracted.txt"), 1, 900) // 剛解壓縮、但保留很舊的修改時間
	tr := scanHome(t, home, nil)
	if got := tr.partsOf(temp[:len(temp)-1]); !maps.Equal(got, map[string]uint32{temp + "old.txt": 1, temp + "olddir": 1}) {
		t.Errorf("閒置的部分 %v", got)
	}
	age(t, at("olddir/deep/x"), 30, 0)
	if got := tr.verify(temp[:len(temp)-1]); !slices.Equal(got, []string{temp + "old.txt"}) {
		t.Errorf("重新確認 %q", got)
	}
	for _, p := range Builtin(Deps{Env: longRunning{fakeEnv{home: home}}, Processes: fakeProcesses{}}) {
		found, err := p.Locations(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range found {
			if c.Title == "暫存檔" {
				t.Errorf("列出開機後才建立的檔案：%v", c.Parts)
			}
		}
	}
}

type longRunning struct{ fakeEnv }

func (longRunning) BootTime() time.Time { return time.Now().AddDate(0, 0, -60) }
