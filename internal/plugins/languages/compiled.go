package languages

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

func Go(env core.Environment, processes core.ProcessLister) core.Plugin {
	gopath := homeDir(env, "go")
	if list := filepath.SplitList(env.Getenv("GOPATH")); len(list) > 0 && filepath.IsAbs(list[0]) {
		gopath = list[0]
	}
	return &toolkit.Toolchain{
		ID: "go", Name: "Go", Description: "編譯快取與模組快取", Group: "程式語言",
		Busy: []string{"go.exe"}, Processes: processes,
		Caches: []toolkit.Cache{
			{Title: "Go 編譯快取", Path: toolkit.EnvDir(env, "GOCACHE", localAppData(env, "go-build")), Note: noteRebuild},
			{Title: "Go 模組快取", Path: toolkit.EnvDir(env, "GOMODCACHE", filepath.Join(gopath, "pkg", "mod")), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "gopls 快取", Path: localAppData(env, "gopls"), Note: "編輯器會重新建立索引"},
			{Title: "golangci-lint 快取", Path: toolkit.EnvDir(env, "GOLANGCI_LINT_CACHE", localAppData(env, "golangci-lint")), Note: "下次檢查時會重新產生"},
		},
	}
}

func Java(env core.Environment, processes core.ProcessLister) core.Plugin {
	gradle := toolkit.EnvDir(env, "GRADLE_USER_HOME", homeDir(env, ".gradle"))
	module := []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}
	return &toolkit.Toolchain{
		ID: "java", Name: "Java / Kotlin", Description: "Gradle、Maven 的建置產物與快取", Group: "程式語言",
		Busy: []string{"java.exe"}, Processes: processes,
		Rules: []toolkit.Rule{
			toolkit.Folder{Name: "build", Beside: module, Note: noteRebuild}.Rule(),
			toolkit.Folder{Name: ".gradle", Beside: module, Risk: core.RiskDownload, Note: "會重新產生，部分外掛需要重新下載檔案"}.Rule(),
			toolkit.Folder{Name: "target", Beside: []string{"pom.xml"}, Note: noteRebuild}.Rule(),
		},
		Caches: []toolkit.Cache{
			{Title: "Gradle 快取", Path: filepath.Join(gradle, "caches"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Gradle 各版本程式", Path: filepath.Join(gradle, "wrapper", "dists"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Gradle 常駐程式記錄", Path: filepath.Join(gradle, "daemon"), Note: "只是記錄檔"},
			{Title: "Maven 套件庫", Path: homeDir(env, ".m2", "repository"), Risk: core.RiskCaution,
				Note: "大多可以重新下載，但用 mvn install 裝進本機的套件會消失"},
		},
	}
}

var dotnetOutputs = regexp.MustCompile(`(?i)^(debug|release|x64|x86|arm64|any ?cpu)$`)

func DotNet(env core.Environment, processes core.ProcessLister) core.Plugin {
	project := []string{"*.csproj", "*.fsproj", "*.vbproj"}
	return &toolkit.Toolchain{
		ID: "dotnet", Name: ".NET", Description: "bin、obj 與 NuGet 快取", Group: "程式語言",
		Busy: []string{"msbuild.exe"}, Processes: processes,
		Rules: []toolkit.Rule{
			toolkit.Folder{Name: "obj", Beside: project, Note: noteRebuild}.Rule(),
			toolkit.Folder{Name: "bin", Beside: project, Note: noteRebuild,
				Assess: func(path string, _ core.Dir, c *core.Candidate) bool {
					entries, err := os.ReadDir(path)
					if err != nil {
						return false
					}
					var foreign []string
					for _, e := range entries {
						if !e.IsDir() || !dotnetOutputs.MatchString(e.Name()) {
							foreign = append(foreign, e.Name())
						}
					}
					toolkit.MarkForeign(c, foreign)
					return true
				}}.Rule(),
		},
		Caches: []toolkit.Cache{
			{Title: "NuGet 套件", Path: toolkit.EnvDir(env, "NUGET_PACKAGES", homeDir(env, ".nuget", "packages")), Risk: core.RiskDownload, Note: "需要執行 dotnet restore 重新下載"},
			{Title: "NuGet 網路快取", Path: localAppData(env, "NuGet", "v3-cache"), Risk: core.RiskDownload, Note: noteDownload},
		},
	}
}

func Cpp(env core.Environment, processes core.ProcessLister) core.Plugin {
	return &toolkit.Toolchain{
		ID: "cpp", Name: "C / C++", Description: "CMake 建置資料夾與 vcpkg、ccache 快取", Group: "程式語言",
		Busy: []string{"cmake.exe", "ninja.exe", "msbuild.exe"}, Processes: processes,
		Rules: []toolkit.Rule{cmakeBuild},
		Caches: []toolkit.Cache{
			{Title: "vcpkg 編譯快取", Path: toolkit.EnvDir(env, "VCPKG_DEFAULT_BINARY_CACHE", localAppData(env, "vcpkg", "archives")), Note: "需要時會重新編譯，可能要很久"},
			{Title: "ccache 快取", Path: toolkit.EnvDir(env, "CCACHE_DIR", localAppData(env, "ccache")), Note: noteRebuild},
		},
	}
}

// cmakeBuild 辨識 CMake 的建置資料夾。原始碼就在裡面的 (in-source build) 絕不列出。
func cmakeBuild(d core.Dir) []core.Candidate {
	if !d.HasFile("CMakeCache.txt") || !d.HasFolder("CMakeFiles") || d.HasFile("CMakeLists.txt") {
		return nil
	}
	source := cmakeSource(filepath.Join(d.Path, "CMakeCache.txt"))
	if source == "" || contains(d.Path, source) {
		return nil
	}
	return []core.Candidate{{Title: toolkit.ProjectName(source), Path: d.Path,
		Note: "需要重新執行 cmake，手動指定過的 -D 選項要再給一次"}}
}

func cmakeSource(cache string) string {
	f, err := os.Open(cache)
	if err != nil {
		return ""
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		if v, ok := strings.CutPrefix(s.Text(), "CMAKE_HOME_DIRECTORY:INTERNAL="); ok {
			return filepath.Clean(filepath.FromSlash(strings.TrimSpace(v)))
		}
	}
	return ""
}

func contains(parent, path string) bool {
	split := func(p string) []string { return strings.Split(strings.ToLower(filepath.Clean(p)), `\`) }
	a, b := split(parent), split(path)
	return len(b) >= len(a) && slices.Equal(a, b[:len(a)])
}
