package languages

import (
	"path/filepath"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

func Node(env core.Environment) core.Plugin {
	project := []string{"package.json"}
	rules := []toolkit.Rule{
		toolkit.Folder{Name: "node_modules", Beside: project, Assess: assessNodeModules}.Rule(),
	}
	rules = append(rules, toolkit.Folders(toolkit.Folder{Beside: project, Note: "下次建置時會重新產生"},
		".next", ".nuxt", ".svelte-kit", ".turbo", ".parcel-cache", ".angular", ".vite", ".docusaurus")...)

	npm := toolkit.EnvDir(env, "npm_config_cache", localAppData(env, "npm-cache"))
	deno := toolkit.EnvDir(env, "DENO_DIR", localAppData(env, "deno"))
	return &toolkit.Toolchain{
		ID: "node", Name: "JavaScript", Description: "node_modules、框架快取與 npm、pnpm、yarn、bun 快取", Group: "程式語言",
		Rules: rules,
		Caches: []toolkit.Cache{
			{Title: "npm 快取", Path: filepath.Join(npm, "_cacache"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "npx 暫存套件", Path: filepath.Join(npm, "_npx"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "pnpm 套件庫", Path: localAppData(env, "pnpm", "store"), Risk: core.RiskDownload,
				Note: "與專案的 node_modules 共用檔案，一起清理才會完全釋放"},
			{Title: "pnpm 快取", Path: localAppData(env, "pnpm-cache"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Yarn 快取", Path: toolkit.EnvDir(env, "YARN_CACHE_FOLDER", localAppData(env, "Yarn", "Cache")), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Bun 快取", Path: toolkit.EnvDir(env, "BUN_INSTALL_CACHE_DIR", homeDir(env, ".bun", "install", "cache")), Risk: core.RiskDownload, Note: noteDownload},
			// deno 資料夾裡還有 localStorage 等使用者資料，只清理快取的部分。
			{Title: "Deno npm 快取", Path: filepath.Join(deno, "npm"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Deno 遠端模組", Path: filepath.Join(deno, "remote"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Deno 編譯快取", Path: filepath.Join(deno, "gen"), Note: "下次執行時會重新產生"},
			{Title: "node-gyp 標頭檔", Path: localAppData(env, "node-gyp", "Cache"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Electron 下載快取", Path: localAppData(env, "electron", "Cache"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "electron-builder 快取", Path: localAppData(env, "electron-builder", "Cache"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Playwright 瀏覽器", Path: toolkit.EnvDir(env, "PLAYWRIGHT_BROWSERS_PATH", localAppData(env, "ms-playwright")), Risk: core.RiskDownload,
				Note: "使用 Playwright 的工具會無法執行，直到重新執行 playwright install"},
		},
	}
}

var lockFiles = []string{"package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb"}

// assessNodeModules 沒有鎖定檔時要求留意：重裝的版本可能不同，
// 也可能根本不是專案，而是某個已安裝程式的一部分。
func assessNodeModules(_ string, project core.Dir, c *core.Candidate) bool {
	c.Risk, c.Note = core.RiskDownload, "需要重新安裝套件，例如 npm install"
	if project.HasAnyFile(lockFiles...) {
		return true
	}
	for dir, i := filepath.Dir(project.Path), 0; i < 4; dir, i = filepath.Dir(dir), i+1 {
		for _, f := range lockFiles {
			if toolkit.Exists(filepath.Join(dir, f)) {
				return true
			}
		}
	}
	c.Risk, c.Note = core.RiskCaution, "沒有鎖定檔：重裝的版本可能不同，也可能是某個程式的一部分"
	return true
}
