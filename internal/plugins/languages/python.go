package languages

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

func Python(env core.Environment) core.Plugin {
	poetry := toolkit.EnvDir(env, "POETRY_CACHE_DIR", localAppData(env, "pypoetry", "Cache"))
	return &toolkit.Toolchain{
		ID: "python", Name: "Python", Description: "venv、__pycache__、檢查工具快取與 pip、uv 快取", Group: "程式語言",
		Rules: []toolkit.Rule{virtualEnv, pythonCaches},
		Caches: []toolkit.Cache{
			{Title: "pip 快取", Path: toolkit.EnvDir(env, "PIP_CACHE_DIR", localAppData(env, "pip", "cache")), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "uv 快取", Path: toolkit.EnvDir(env, "UV_CACHE_DIR", localAppData(env, "uv", "cache")), Risk: core.RiskDownload,
				Note: "與 venv 共用檔案，一起清理才會完全釋放"},
			// 同一層的 virtualenvs 是使用中的環境，不清理。
			{Title: "Poetry 快取", Path: filepath.Join(poetry, "cache"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "Poetry 套件檔", Path: filepath.Join(poetry, "artifacts"), Risk: core.RiskDownload, Note: noteDownload},
		},
	}
}

func virtualEnv(d core.Dir) []core.Candidate {
	if !d.HasFile("pyvenv.cfg") || !d.HasFolder("Lib") || !d.HasFolder("Scripts") {
		return nil
	}
	project := filepath.Dir(d.Path)
	c := core.Candidate{Title: toolkit.ProjectName(project), Path: d.Path,
		Risk: core.RiskCaution, Note: "找不到相依清單，刪除後可能無法還原相同的環境"}
	if entries, err := os.ReadDir(project); err == nil && slices.ContainsFunc(entries, listsDependencies) {
		c.Risk, c.Note = core.RiskDownload, "需要重新建立環境並安裝套件"
	}
	return []core.Candidate{c}
}

func listsDependencies(e os.DirEntry) bool {
	switch name := strings.ToLower(e.Name()); name {
	case "pyproject.toml", "uv.lock", "poetry.lock", "pipfile", "pipfile.lock", "setup.py", "setup.cfg":
		return true
	default:
		return strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt")
	}
}

func pythonCaches(d core.Dir) []core.Candidate {
	var out []core.Candidate
	add := func(name string, risk core.Risk, note string) {
		out = append(out, core.Candidate{Title: toolkit.ProjectName(d.Path), Path: filepath.Join(d.Path, name), Risk: risk, Note: note})
	}
	if d.HasFolder("__pycache__") && d.HasFile("*.py") {
		add("__pycache__", core.RiskSafe, "下次執行時會重新產生")
	}
	for _, name := range []string{".mypy_cache", ".pytest_cache", ".ruff_cache"} {
		if d.HasFolder(name) {
			add(name, core.RiskSafe, "下次檢查時會重新產生")
		}
	}
	if d.HasFolder(".tox") && d.HasAnyFile("tox.ini", "pyproject.toml", "setup.cfg") {
		add(".tox", core.RiskDownload, "下次執行 tox 時會重新安裝")
	}
	if d.HasFolder(".nox") && d.HasFile("noxfile.py") {
		add(".nox", core.RiskDownload, "下次執行 nox 時會重新安裝")
	}
	return out
}
