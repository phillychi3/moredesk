package languages

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

const cacheTag = "CACHEDIR.TAG"

func Rust(env core.Environment, processes core.ProcessLister) core.Plugin {
	cargo := toolkit.EnvDir(env, "CARGO_HOME", homeDir(env, ".cargo"))
	rustup := toolkit.EnvDir(env, "RUSTUP_HOME", homeDir(env, ".rustup"))
	return &toolkit.Toolchain{
		ID: "rust", Name: "Rust", Description: "target 與 cargo、rustup 快取", Group: "程式語言",
		Busy: []string{"cargo.exe", "rustc.exe"}, Processes: processes,
		Rules: []toolkit.Rule{cargoTarget},
		Caches: []toolkit.Cache{
			{Title: "cargo 套件原始碼", Path: filepath.Join(cargo, "registry", "src"), Note: "會從套件壓縮檔重新解開"},
			{Title: "cargo 套件壓縮檔", Path: filepath.Join(cargo, "registry", "cache"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "cargo Git 工作目錄", Path: filepath.Join(cargo, "git", "checkouts"), Note: "會從 Git 儲存庫重新取出"},
			{Title: "cargo Git 儲存庫", Path: filepath.Join(cargo, "git", "db"), Risk: core.RiskDownload, Note: noteDownload},
			{Title: "rustup 下載暫存", Path: filepath.Join(rustup, "downloads"), Note: "安裝工具鏈時留下的暫存檔"},
			{Title: "rustup 暫存檔", Path: filepath.Join(rustup, "tmp"), Note: "安裝工具鏈時留下的暫存檔"},
		},
	}
}

// cargoTarget 看的是 cargo 寫入的標記檔而不是資料夾名稱，
// 所以也找得到用 --target-dir 改過名字的輸出資料夾。
func cargoTarget(d core.Dir) []core.Candidate {
	if !d.HasFile(cacheTag) || !d.HasFile(".rustc_info.json") || !taggedByCargo(d.Path) {
		return nil
	}
	c := core.Candidate{Title: filepath.Base(d.Path), Path: d.Path, Note: noteRebuild}
	if strings.EqualFold(c.Title, "target") {
		c.Title = toolkit.ProjectName(filepath.Dir(d.Path))
	}
	toolkit.MarkForeign(&c, foreignInTarget(d))
	return []core.Candidate{c}
}

func taggedByCargo(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, cacheTag))
	return err == nil && strings.Contains(string(data), "created by cargo")
}

var cargoDirs = regexp.MustCompile(`^(debug|release|doc|package|tmp|build|rust-analyzer|flycheck\d+)$`)

func foreignInTarget(d core.Dir) []string {
	var out []string
	for _, e := range d.Entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == cacheTag || cargoDirs.MatchString(name) {
			continue
		}
		path := filepath.Join(d.Path, name)
		if e.IsDir() && (toolkit.IsFolder(filepath.Join(path, ".fingerprint")) || taggedByCargo(path)) {
			continue
		}
		out = append(out, name)
	}
	return out
}
