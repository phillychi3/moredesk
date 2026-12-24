package toolkit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"phillychi3/moredesk/internal/core"
)

type Rule func(d core.Dir) []core.Candidate

type Cache struct {
	Title string
	Path  string
	Risk  core.Risk
	Note  string
	Busy  []string
	Parts PartsFunc
}

type PartsFunc func(ctx context.Context, path string) []core.Part

type Toolchain struct {
	ID          string
	Name        string
	Description string
	Group       string
	Rules       []Rule
	Caches      []Cache
	Find        func() []Cache
	Busy        []string
	Processes   core.ProcessLister
}

func (t *Toolchain) Info() core.Info {
	return core.Info{ID: t.ID, Name: t.Name, Description: t.Description, Group: t.Group}
}

func (t *Toolchain) Inspect(d core.Dir) []core.Candidate {
	var out []core.Candidate
	for _, r := range t.Rules {
		out = append(out, r(d)...)
	}
	return out
}

func (t *Toolchain) caches() []Cache {
	if t.Find == nil {
		return t.Caches
	}
	return slices.Concat(t.Caches, t.Find())
}

func (t *Toolchain) Locations(ctx context.Context) ([]core.Candidate, error) {
	var out []core.Candidate
	for _, c := range t.caches() {
		if !filepath.IsAbs(c.Path) {
			continue
		}
		x := core.Candidate{Title: c.Title, Path: filepath.Clean(c.Path), Risk: c.Risk, Note: c.Note}
		if c.Parts != nil {
			if x.Parts = c.Parts(ctx, x.Path); len(x.Parts) == 0 {
				continue
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func (t *Toolchain) Verify(ctx context.Context, c core.Candidate) ([]string, error) {
	for _, x := range t.caches() {
		if strings.EqualFold(filepath.Clean(x.Path), c.Path) {
			busy := t.Busy
			if x.Busy != nil {
				busy = x.Busy
			}
			if err := t.checkBusy(ctx, busy); err != nil {
				return nil, err
			}
			if x.Parts == nil {
				return []string{c.Path}, nil
			}
			return current(x.Parts(ctx, c.Path), c)
		}
	}
	if err := t.checkBusy(ctx, t.Busy); err != nil {
		return nil, err
	}
	same := func(x core.Candidate) bool { return strings.EqualFold(x.Path, c.Path) }
	// 規則可能從資料夾本身、上一層，或上兩層 (vendor/bundle) 辨識出它。
	for dir, i := c.Path, 0; i < 3; dir, i = filepath.Dir(dir), i+1 {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(t.Inspect(core.NewDir(dir, entries)), same); i >= 0 {
			return []string{c.Path}, nil
		}
	}
	return nil, changed(c)
}

func changed(c core.Candidate) error {
	return fmt.Errorf("內容已改變，不再符合可清理的條件：%s", c.Path)
}

func current(now []core.Part, c core.Candidate) ([]string, error) {
	listed := map[string]bool{}
	for _, p := range c.Parts {
		listed[p.Path] = true
	}
	var out []string
	for _, p := range now {
		if listed[p.Path] && p.Users <= 1 {
			out = append(out, p.Path)
		}
	}
	if len(out) == 0 {
		return nil, changed(c)
	}
	return out, nil
}

func (t *Toolchain) checkBusy(ctx context.Context, busy []string) error {
	if len(busy) == 0 {
		return nil
	}
	running, err := t.Processes.Running(ctx)
	if err != nil {
		return fmt.Errorf("無法確認有哪些程式正在執行：%w", err)
	}
	for _, name := range running {
		if slices.ContainsFunc(busy, func(b string) bool { return strings.EqualFold(b, name) }) {
			return fmt.Errorf("%s 正在執行，請等它結束後再清理", strings.ToLower(name))
		}
	}
	return nil
}

type Folder struct {
	Name     string
	Beside   []string
	Contains string
	Risk     core.Risk
	Note     string
	Assess   func(path string, project core.Dir, c *core.Candidate) bool
}

func (f Folder) Rule() Rule {
	first, _, nested := strings.Cut(f.Name, "/")
	return func(d core.Dir) []core.Candidate {
		if !d.HasFolder(first) || !d.HasAnyFile(f.Beside...) {
			return nil
		}
		path := filepath.Join(d.Path, filepath.FromSlash(f.Name))
		if nested && !IsFolder(path) {
			return nil
		}
		if f.Contains != "" && !Exists(filepath.Join(path, f.Contains)) {
			return nil
		}
		c := core.Candidate{Title: ProjectName(d.Path), Path: path, Risk: f.Risk, Note: f.Note}
		if f.Assess != nil && !f.Assess(path, d, &c) {
			return nil
		}
		return []core.Candidate{c}
	}
}

func Folders(f Folder, names ...string) []Rule {
	out := make([]Rule, len(names))
	for i, n := range names {
		f.Name = n
		out[i] = f.Rule()
	}
	return out
}

func MarkForeign(c *core.Candidate, foreign []string) {
	if len(foreign) == 0 {
		return
	}
	c.Risk = core.RiskCaution
	c.Note = "含有不像工具產生的內容：" + strings.Join(foreign[:min(3, len(foreign))], "、")
	if len(foreign) > 3 {
		c.Note += fmt.Sprintf(" 等 %d 項", len(foreign))
	}
}

var genericNames = map[string]bool{
	"src-tauri": true, "app": true, "android": true, "frontend": true, "backend": true,
	"client": true, "server": true, "web": true, "api": true, "website": true, "docs": true,
}

func ProjectName(dir string) string {
	base := filepath.Base(dir)
	if genericNames[strings.ToLower(base)] {
		return filepath.Base(filepath.Dir(dir)) + "/" + base
	}
	return base
}

func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func IsFolder(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func EnvDir(env core.Environment, key, fallback string) string {
	if v := env.Getenv(key); filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return fallback
}

func Glob(c Cache, base, pattern string) []Cache {
	matches, _ := filepath.Glob(filepath.Join(base, pattern))
	var out []Cache
	for _, m := range matches {
		if rel, err := filepath.Rel(base, m); err == nil {
			x := c
			x.Title, x.Path = c.Title+" ("+strings.Split(rel, `\`)[0]+")", m
			out = append(out, x)
		}
	}
	return out
}
