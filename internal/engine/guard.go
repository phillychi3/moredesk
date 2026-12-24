package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Guard 是與 plugin 無關的最後一道防線：即使 plugin 有錯，
// 也不會刪到磁碟根目錄、受保護的資料夾或它們的上層。
type Guard struct {
	protected []string
	sealed    []string
}

func NewGuard(protected, sealed []string) *Guard {
	return &Guard{protected: cleanAll(protected), sealed: cleanAll(sealed)}
}

func cleanAll(paths []string) []string {
	var out []string
	for _, p := range paths {
		if p != "" {
			out = append(out, filepath.Clean(p))
		}
	}
	return out
}

func (g *Guard) Check(path string, allowFile bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("路徑不是正規化的絕對路徑：%q", path)
	}
	if filepath.Dir(path) == path {
		return fmt.Errorf("拒絕刪除磁碟根目錄：%s", path)
	}
	for _, p := range append(append([]string{}, g.protected...), g.sealed...) {
		if within(p, path) {
			return fmt.Errorf("拒絕刪除受保護的資料夾：%s", path)
		}
	}
	for _, p := range g.sealed {
		if within(path, p) {
			return fmt.Errorf("拒絕刪除系統資料夾內的項目：%s", path)
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	// 符號連結與 junction 的 IsDir 為 false。
	if !info.IsDir() && !(allowFile && info.Mode().IsRegular()) {
		return fmt.Errorf("不是一般的檔案或資料夾：%s", path)
	}
	return nil
}

func within(path, parent string) bool {
	path, parent = strings.ToLower(path), strings.ToLower(parent)
	if path == parent {
		return true
	}
	if !strings.HasSuffix(parent, string(filepath.Separator)) {
		parent += string(filepath.Separator)
	}
	return strings.HasPrefix(path, parent)
}
