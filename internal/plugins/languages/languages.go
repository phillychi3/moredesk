// Package languages 宣告各程式語言會留下的垃圾。每個語言一個函式，彼此獨立。
//
// 收錄原則：只列工具自己會重建的資料夾。dist、out 這類常被拿來放
// 成品、又沒有標記可以確認來源的資料夾不收錄。
package languages

import (
	"path/filepath"
	"slices"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

const (
	noteRebuild  = "下次編譯時會重新產生"
	noteDownload = "需要時會重新下載"
)

func localAppData(env core.Environment, elem ...string) string {
	base := toolkit.EnvDir(env, "LOCALAPPDATA", filepath.Join(env.Home(), "AppData", "Local"))
	return filepath.Join(append([]string{base}, elem...)...)
}

func homeDir(env core.Environment, elem ...string) string {
	return filepath.Join(append([]string{env.Home()}, elem...)...)
}

func Dart(env core.Environment) core.Plugin {
	pub := toolkit.EnvDir(env, "PUB_CACHE", localAppData(env, "Pub", "Cache"))
	project := []string{"pubspec.yaml"}
	return &toolkit.Toolchain{
		ID: "dart", Name: "Dart / Flutter", Description: "build、.dart_tool 與 pub 快取", Group: "程式語言",
		Rules: []toolkit.Rule{
			toolkit.Folder{Name: "build", Beside: project, Note: noteRebuild}.Rule(),
			toolkit.Folder{Name: ".dart_tool", Beside: project, Note: "執行 pub get 會重新產生"}.Rule(),
		},
		// Pub\Cache\bin 是全域安裝的指令，不清理。
		Caches: []toolkit.Cache{
			{Title: "pub 套件", Path: filepath.Join(pub, "hosted"), Risk: core.RiskDownload, Note: "需要執行 pub get 重新下載"},
			{Title: "pub 的 Git 套件", Path: filepath.Join(pub, "git"), Risk: core.RiskDownload, Note: "需要執行 pub get 重新下載"},
		},
	}
}

func PHP(env core.Environment) core.Plugin {
	return &toolkit.Toolchain{
		ID: "php", Name: "PHP", Description: "vendor 與 Composer 快取", Group: "程式語言",
		Rules: []toolkit.Rule{
			toolkit.Folder{Name: "vendor", Beside: []string{"composer.json"}, Contains: "autoload.php",
				Risk: core.RiskDownload, Note: "需要執行 composer install 重新安裝"}.Rule(),
		},
		Caches: []toolkit.Cache{
			{Title: "Composer 套件", Path: filepath.Join(toolkit.EnvDir(env, "COMPOSER_CACHE_DIR", localAppData(env, "Composer")), "files"),
				Risk: core.RiskDownload, Note: noteDownload},
		},
	}
}

func Ruby(env core.Environment) core.Plugin {
	return &toolkit.Toolchain{
		ID: "ruby", Name: "Ruby", Description: "vendor/bundle 與 Bundler 快取", Group: "程式語言",
		Rules: []toolkit.Rule{
			toolkit.Folder{Name: "vendor/bundle", Beside: []string{"Gemfile"},
				Risk: core.RiskDownload, Note: "需要執行 bundle install 重新安裝"}.Rule(),
		},
		Caches: []toolkit.Cache{
			{Title: "Bundler 快取", Path: homeDir(env, ".bundle", "cache"), Risk: core.RiskDownload, Note: noteDownload},
		},
	}
}

func Others(env core.Environment) core.Plugin {
	return &toolkit.Toolchain{
		ID: "others", Name: "Zig / Haskell / Elixir", Description: "編譯產物與快取", Group: "程式語言",
		Rules: slices.Concat(
			toolkit.Folders(toolkit.Folder{Beside: []string{"build.zig"}, Note: noteRebuild}, ".zig-cache", "zig-cache", "zig-out"),
			toolkit.Folders(toolkit.Folder{Beside: []string{"stack.yaml"}, Note: noteRebuild}, ".stack-work"),
			toolkit.Folders(toolkit.Folder{Beside: []string{"*.cabal", "cabal.project"}, Note: noteRebuild}, "dist-newstyle"),
			toolkit.Folders(toolkit.Folder{Beside: []string{"mix.exs"}, Note: noteRebuild}, "_build"),
			toolkit.Folders(toolkit.Folder{Beside: []string{"mix.exs"}, Risk: core.RiskDownload, Note: "需要執行 mix deps.get 重新下載"}, "deps"),
		),
		Caches: []toolkit.Cache{
			{Title: "Zig 全域快取", Path: toolkit.EnvDir(env, "ZIG_GLOBAL_CACHE_DIR", localAppData(env, "zig")), Risk: core.RiskDownload, Note: noteDownload},
		},
	}
}
