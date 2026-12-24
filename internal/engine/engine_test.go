package engine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"phillychi3/moredesk/internal/core"
)

type fakePlugin struct {
	id        string
	locations []string
	junk      string
	err       error
	verify    error
	extra     []string
}

func (p fakePlugin) Info() core.Info { return core.Info{ID: p.id, Name: p.id} }
func (p fakePlugin) Inspect(d core.Dir) []core.Candidate {
	if p.junk != "" && d.HasFolder(p.junk) {
		return []core.Candidate{{Path: filepath.Join(d.Path, p.junk)}}
	}
	return nil
}
func (p fakePlugin) Locations(context.Context) (out []core.Candidate, err error) {
	for _, path := range p.locations {
		out = append(out, core.Candidate{Path: path})
	}
	return out, p.err
}
func (p fakePlugin) Verify(_ context.Context, c core.Candidate) (out []string, err error) {
	for _, x := range c.Contents() {
		out = append(out, x.Path)
	}
	return append(out, p.extra...), p.verify
}

type fakeSizer struct{}

func (fakeSizer) Measure(_ context.Context, parts []core.Part) (core.Usage, error) {
	path := parts[0].Path
	if filepath.Base(path) == "empty" {
		return core.Usage{}, nil
	}
	if filepath.Base(path) == "tiny" {
		return core.Usage{Exclusive: 1, Files: 1}, nil
	}
	return core.Usage{Exclusive: 100, Files: 1}, nil
}

type fakeRemover struct {
	mu      sync.Mutex
	removed []string
}

func (*fakeRemover) Info() core.RemoverInfo { return core.RemoverInfo{ID: "fake"} }
func (r *fakeRemover) Remove(_ context.Context, paths []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.removed = append(r.removed, paths...)
	return nil
}

type recorder struct {
	paths []string
	small int
}

func (r *recorder) Found(i core.Item)   { r.paths = append(r.paths, i.Path) }
func (r *recorder) TooSmall(core.Item)  { r.small++ }
func (*recorder) Visiting(string)       {}
func (*recorder) Skipped(string, error) {}

func newEngine(t *testing.T, r core.Remover, g *Guard, plugins ...core.Plugin) *Engine {
	t.Helper()
	e, err := New(Options{Plugins: plugins, Removers: []core.Remover{r}, Sizer: fakeSizer{}, Guard: g, MinBytes: 10})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func mkdirs(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Join(root, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanMergesPlugins(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "x", "y", "empty", "tiny")
	at := func(n string) string { return filepath.Join(root, n) }
	boom := errors.New("boom")
	e := newEngine(t, &fakeRemover{}, NewGuard(nil, nil),
		fakePlugin{id: "a", locations: []string{at("x"), at("empty"), at("tiny"), at("missing")}},
		fakePlugin{id: "b", locations: []string{at("X"), at("y")}, err: boom})
	var rec recorder
	err := e.Scan(context.Background(), nil, &rec)
	if !errors.Is(err, boom) {
		t.Errorf("錯誤遺失：%v", err)
	}
	if len(rec.paths) != 2 || rec.small != 1 {
		t.Errorf("應去除重複、空的、太小的與不存在的：%q，太小 %d", rec.paths, rec.small)
	}
}

func TestScanWalk(t *testing.T) {
	home := t.TempDir()
	mkdirs(t, home, `code\p\junk\junk`, `.vscode\ext\junk`, `code\.hidden\junk`, `skipped\junk`, `code\p\.git\junk`)
	e, err := New(Options{Plugins: []core.Plugin{fakePlugin{id: "a", junk: "junk"}, fakePlugin{id: "b", junk: "junk"}},
		Removers: []core.Remover{&fakeRemover{}}, Sizer: fakeSizer{}, Guard: NewGuard(nil, nil),
		Skip: SkipPolicy{Home: home, Paths: []string{filepath.Join(home, "skipped")}}})
	if err != nil {
		t.Fatal(err)
	}
	var rec recorder
	if err := e.Scan(context.Background(), []string{home}, &rec); err != nil {
		t.Fatal(err)
	}
	slices.Sort(rec.paths)
	want := []string{filepath.Join(home, `code\.hidden\junk`), filepath.Join(home, `code\p\junk`)}
	if !slices.Equal(rec.paths, want) {
		t.Errorf("得到 %q", rec.paths)
	}
}

func TestNewRejectsDuplicateID(t *testing.T) {
	if _, err := New(Options{Plugins: []core.Plugin{fakePlugin{id: "a"}, fakePlugin{id: "a"}}, Removers: []core.Remover{&fakeRemover{}}}); err == nil {
		t.Error("接受了重複的 plugin ID")
	}
}

func clean(t *testing.T, e *Engine, path string) error {
	t.Helper()
	var got error
	err := e.Clean(context.Background(), []core.Item{{PluginID: "p", Candidate: core.Candidate{Path: path}}}, "fake",
		func(r Result) { got = r.Err })
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCleanSafety(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "junk")
	sealed := filepath.Join(home, "system")
	inSealed := filepath.Join(sealed, "x")
	for _, d := range []string{dir, inSealed} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, "link")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, dir).CombinedOutput(); err != nil {
		t.Fatalf("mklink：%v %s", err, out)
	}
	file := filepath.Join(home, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := &fakeRemover{}
	guard := NewGuard([]string{home}, []string{sealed})
	e := newEngine(t, r, guard, fakePlugin{id: "p"})
	for name, path := range map[string]string{
		"磁碟根目錄": filepath.VolumeName(home) + `\`, "home": home, "home 上層": filepath.Dir(home),
		"系統資料夾內": inSealed, "junction": link, "檔案": file, "不存在": filepath.Join(home, "none"),
		"相對路徑": "junk", "未正規化": dir + `\..\junk`,
	} {
		if clean(t, e, path) == nil {
			t.Errorf("%s 沒有被拒絕：%s", name, path)
		}
	}
	if len(r.removed) > 0 {
		t.Fatalf("不該刪除：%q", r.removed)
	}
	if err := clean(t, newEngine(t, r, guard, fakePlugin{id: "p", verify: errors.New("no")}), dir); err == nil || len(r.removed) > 0 {
		t.Error("Verify 失敗仍刪除")
	}
	if err := clean(t, e, dir); err != nil || !slices.Equal(r.removed, []string{dir}) {
		t.Errorf("正常項目：%v %q", err, r.removed)
	}
}

func TestNormalizeRoots(t *testing.T) {
	got := normalizeRoots([]string{`C:\a\b`, `C:\a`, `c:\A`, `C:\ab`, ``, `D:\`})
	if !slices.Equal(got, []string{`D:\`, `C:\a`, `C:\ab`}) {
		t.Errorf("得到 %q", got)
	}
}

type realRemover struct{ busy string }

func (realRemover) Info() core.RemoverInfo { return core.RemoverInfo{ID: "fake"} }
func (r realRemover) Remove(_ context.Context, paths []string) (err error) {
	for _, p := range paths {
		if p == r.busy {
			err = errors.New("使用中")
		} else if e := os.RemoveAll(p); e != nil {
			err = e
		}
	}
	return err
}

func TestCleanParts(t *testing.T) {
	home := t.TempDir()
	at := func(n string) string { return filepath.Join(home, n) }
	mkdirs(t, home, "temp/a", "temp/busy", "temp/keep", "other")
	if err := os.WriteFile(at("temp/file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	item := core.Item{PluginID: "p", Candidate: core.Candidate{Path: at("temp"),
		Parts: []core.Part{{Path: at("temp/a")}, {Path: at("temp/busy")}, {Path: at("temp/file")}, {Path: at("temp/gone")}}}}
	run := func(p fakePlugin, item core.Item) (got Result) {
		e := newEngine(t, realRemover{busy: at("temp/busy")}, NewGuard([]string{home}, nil), p)
		if err := e.Clean(context.Background(), []core.Item{item}, "fake", func(r Result) { got = r }); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if r := run(fakePlugin{id: "p", extra: []string{at("other")}}, item); r.Err == nil || r.Remaining != nil {
		t.Errorf("越界的路徑：%+v", r)
	}
	bad := item
	bad.Parts = []core.Part{{Path: at("temp/a")}, {Path: home}}
	if r := run(fakePlugin{id: "p"}, bad); r.Err == nil {
		t.Error("受保護的部分沒有被拒絕")
	}
	if _, err := os.Stat(at("temp/a")); err != nil {
		t.Fatal("被拒絕的項目仍刪了檔案")
	}
	r := run(fakePlugin{id: "p"}, item)
	if r.Err == nil || r.Remaining == nil || len(r.Remaining.Parts) != 1 || r.Remaining.Parts[0].Path != at("temp/busy") {
		t.Fatalf("部分失敗：%+v", r)
	}
	for name, exists := range map[string]bool{"temp/a": false, "temp/file": false, "temp/busy": true, "temp/keep": true, "other": true} {
		if _, err := os.Stat(at(name)); (err == nil) != exists {
			t.Errorf("%s 是否存在應為 %v", name, exists)
		}
	}
}
