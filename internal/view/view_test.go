package view

import (
	"context"
	"errors"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/engine"
	"phillychi3/moredesk/internal/settings"
)

type fakeEngine struct {
	items   []core.Item
	fail    string
	cleaned []string
	remover string
}

func (*fakeEngine) Plugins() []core.Info {
	return []core.Info{{ID: "rust", Name: "Rust", Description: "target 與 cargo、rustup 快取", Group: "程式語言"}, {ID: "node", Name: "JavaScript", Description: "node_modules"},
		{ID: "python", Name: "Python"}, {ID: "go", Name: "Go"}, {ID: "java", Name: "Java / Kotlin"}, {ID: "others", Name: "Zig / Haskell / Elixir"}}
}
func (*fakeEngine) Removers() []core.RemoverInfo {
	return []core.RemoverInfo{{ID: "recycle", Name: "移到資源回收筒"}, {ID: "permanent", Name: "永久刪除", Permanent: true}}
}
func (e *fakeEngine) Scan(_ context.Context, _ []string, obs engine.Observer) error {
	for _, i := range e.items {
		obs.Found(i)
	}
	return nil
}
func (e *fakeEngine) Clean(_ context.Context, items []core.Item, id string, on func(engine.Result)) error {
	e.remover = id
	for _, i := range items {
		var err error
		if i.Title == e.fail {
			err = errors.New("檔案使用中")
		} else {
			e.cleaned = append(e.cleaned, i.Title)
		}
		on(engine.Result{Item: i, Err: err})
	}
	return nil
}

type memStore struct{ s settings.Settings }

func (m *memStore) Load() (settings.Settings, error) { return m.s, nil }
func (m *memStore) Save(s settings.Settings) error   { m.s = s; return nil }

type fakeShell struct{ opened *[]string }

func (fakeShell) PickFolders() ([]string, error) { return []string{`D:\work`}, nil }
func (fakeShell) Reveal(string)                  {}
func (s fakeShell) OpenURL(url string) error {
	*s.opened = append(*s.opened, url)
	return nil
}

func TestGitHubLinks(t *testing.T) {
	h := start(t, &fakeEngine{}, &memStore{})
	var opened []string
	h.app.deps.Shell = fakeShell{opened: &opened}
	h.snapshot("links")
	h.Tester = ui.NewTester(h.app.View, 760, 520) // 視窗的最小尺寸
	h.snapshot("links-min")
	h.click("作者 GitHub")
	h.click("MyGo GitHub")
	if want := []string{"https://github.com/phillychi3", "https://github.com/egoist/mygo"}; !slices.Equal(opened, want) {
		t.Fatalf("開啟了 %q，應為 %q", opened, want)
	}
}

type fakeVolumes struct{}

func (fakeVolumes) Space(string) (uint64, uint64, error) { return 100 << 30, 500 << 30, nil }

type fakeReporter struct{}

func (fakeReporter) Info() core.Info {
	return core.Info{ID: "docker", Name: "Docker", Description: "映像、容器、磁碟區與建置快取", Group: "空間檢查"}
}
func (fakeReporter) Report(context.Context) (core.Report, error) {
	return core.Report{Summary: "以下是 Docker 回報的用量。", Total: 55 << 30,
		Rows: []core.ReportRow{{Name: "虛擬磁碟檔", Detail: `C:\docker_data.vhdx`, Bytes: 55 << 30, Reclaimable: -1},
			{Name: "映像", Detail: "共 5 個，使用中 2 個", Bytes: 20 << 30, Reclaimable: 9 << 30}},
		Advice: []core.Advice{{Text: "清除建置快取", Command: "docker builder prune"}}}, nil
}

type harness struct {
	*ui.Tester
	t     *testing.T
	app   *App
	queue chan func()
	win   *fakeWindow
}

type fakeWindow struct {
	queue             chan func()
	maximized         bool
	minimized, closed int
}

func (w *fakeWindow) Update(fn func())  { w.queue <- fn }
func (w *fakeWindow) Minimize()         { w.minimized++ }
func (w *fakeWindow) ToggleMaximize()   { w.maximized = !w.maximized }
func (w *fakeWindow) IsMaximized() bool { return w.maximized }
func (w *fakeWindow) Close()            { w.closed++ }

func start(t *testing.T, e Engine, store *memStore) *harness {
	h := &harness{t: t, queue: make(chan func(), 100)}
	h.app = New(Deps{Engine: e, Settings: store, Shell: fakeShell{}, Volumes: fakeVolumes{}, Reporters: []core.Reporter{fakeReporter{}}, Home: `C:\Users\me`})
	h.win = &fakeWindow{queue: h.queue}
	h.app.Attach(h.win)
	h.Tester = ui.NewTester(h.app.View, 980, 720)
	return h
}

func (h *harness) click(label string) {
	h.t.Helper()
	if err := h.Click(label); err != nil {
		h.t.Fatalf("%v；畫面：%q", err, h.Texts())
	}
}

func (h *harness) until(ok func() bool) {
	h.t.Helper()
	timeout := time.After(5 * time.Second)
	for !ok() {
		select {
		case fn := <-h.queue:
			fn()
			h.Frame()
		case <-timeout:
			h.t.Fatalf("逾時；畫面：%q", h.Texts())
		}
	}
}

func (h *harness) idle() { h.t.Helper(); h.until(func() bool { return h.app.phase == idle }) }

func (h *harness) snapshot(name string) {
	dir := os.Getenv("MOREDESK_SNAPSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(dir + "/" + name + ".png")
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, h.Image()); err != nil {
		h.t.Fatal(err)
	}
}

func item(plugin, title string, risk core.Risk, bytes int64, note string) core.Item {
	return core.Item{PluginID: plugin,
		Candidate: core.Candidate{Title: title, Path: `C:\Users\me\code\` + title + `\target`, Risk: risk, Note: note},
		Usage:     core.Usage{Exclusive: bytes, Files: 1, Modified: time.Now().Add(-72 * time.Hour)}}
}

func sample() *fakeEngine {
	return &fakeEngine{items: []core.Item{
		item("node", "website", core.RiskDownload, 20<<30, "需要重新安裝套件，例如 npm install"),
		item("rust", "small", core.RiskSafe, 1<<20, "下次編譯時會重新產生"),
		item("rust", "big", core.RiskSafe, 9<<30, "下次編譯時會重新產生"),
		item("rust", "risky", core.RiskCaution, 5<<30, "含有不像工具產生的內容：chrome-profile"),
	}}
}

func TestMain(m *testing.M) {
	if err := LoadFonts(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func titles(entries []*entry) (out []string) {
	for _, e := range entries {
		out = append(out, e.Title)
	}
	return out
}

func TestFilterAndGroupSelection(t *testing.T) {
	h := start(t, sample(), &memStore{})
	h.click("開始掃描")
	h.idle()
	h.click("選取全部 Rust")
	if chosen, _ := h.app.selected(); !slices.Equal(titles(chosen), []string{"big", "risky", "small"}) {
		t.Errorf("群組選取 %q", titles(chosen))
	}
	h.click("連同需重新下載的")
	if chosen, _ := h.app.selected(); !slices.Equal(titles(chosen), []string{"website", "big", "small"}) {
		t.Errorf("連同下載 %q", titles(chosen))
	}
	h.click("JavaScript")
	if h.HasText("big") || !h.HasText("website") {
		t.Errorf("篩選後 %q", h.Texts())
	}
	h.click("全選")
	if chosen, _ := h.app.selected(); !slices.Equal(titles(chosen), []string{"big", "small"}) {
		t.Errorf("取消全選後 %q", titles(chosen))
	}
	h.click("Python")
	if !h.HasText("這個分類很乾淨") {
		t.Errorf("空分類 %q", h.Texts())
	}
}

func TestScanSelectClean(t *testing.T) {
	e := sample()
	e.fail = "small"
	h := start(t, e, &memStore{})
	h.snapshot("empty")
	h.click("開始掃描")
	h.idle()
	if got := titles(h.app.entries); !slices.Equal(got, []string{"website", "big", "risky", "small"}) {
		t.Errorf("順序 %q", got)
	}
	if n, _ := h.app.selected(); len(n) != 0 {
		t.Error("掃描後不應預先選取")
	}
	h.click("只選可重新產生的")
	h.snapshot("results")
	h.click("清理所選項目")
	h.snapshot("confirm")
	if len(e.cleaned) != 0 {
		t.Fatal("確認前就開始清理")
	}
	h.click("取消")
	if h.app.phase != idle || len(e.cleaned) != 0 {
		t.Fatal("取消後仍清理")
	}
	h.click("清理所選項目")
	h.Key(0, ui.KeyEnter)
	h.idle()
	h.snapshot("done")
	if !slices.Equal(e.cleaned, []string{"big"}) || e.remover != "recycle" {
		t.Errorf("清理了 %q，方式 %s", e.cleaned, e.remover)
	}
	if !h.HasText("清理失敗：檔案使用中") || h.HasText("big") {
		t.Errorf("畫面 %q", h.Texts())
	}
}

func TestPermanentIsRememberedAndNotDefault(t *testing.T) {
	e := sample()
	h := start(t, e, &memStore{s: settings.Settings{RemoverID: "permanent"}})
	h.click("開始掃描")
	h.idle()
	h.click("全選")
	h.click("清理所選項目")
	h.Key(0, ui.KeyEnter)
	if h.app.phase != idle || len(e.cleaned) != 0 {
		t.Error("永久刪除不應是 Enter 的預設動作")
	}
}

func TestFolders(t *testing.T) {
	store := &memStore{s: settings.Settings{Roots: []string{`C:\Users\me`}}}
	h := start(t, sample(), store)
	h.click("加入資料夾…")
	h.until(func() bool { return len(store.s.Roots) == 2 })
	h.click(`移除 C:\Users\me`)
	if !slices.Equal(store.s.Roots, []string{`D:\work`}) {
		t.Errorf("儲存的位置 %q", store.s.Roots)
	}
}

func TestControlsHaveNames(t *testing.T) {
	h := start(t, sample(), &memStore{})
	h.click("開始掃描")
	h.idle()
	for _, a := range h.AccessAll() {
		if (a.Role == ui.RoleButton || a.Role == ui.RoleCheckBox) && a.Name == "" {
			t.Errorf("%v 的控制項沒有名稱", a.Bounds)
		}
	}
}

func TestTitleBar(t *testing.T) {
	h := start(t, sample(), &memStore{})
	h.click("最小化")
	h.click("最大化")
	h.Frame()
	h.snapshot("maximized")
	if h.win.minimized != 1 || !h.win.maximized {
		t.Fatalf("視窗狀態 %+v", h.win)
	}
	h.click("還原")
	h.click("關閉視窗")
	if h.win.maximized || h.win.closed != 1 {
		t.Fatalf("視窗狀態 %+v", h.win)
	}
}

func TestFormat(t *testing.T) {
	if got := formatBytes(1536); got != "1.5 KB" {
		t.Error(got)
	}
	if got := shortPath(`C:\Users\meow\x`, `C:\Users\me`); got != `C:\Users\meow\x` {
		t.Error(got)
	}
}

type blockingEngine struct {
	fakeEngine
	cancelled chan struct{}
}

func (e *blockingEngine) Scan(ctx context.Context, _ []string, _ engine.Observer) error {
	<-ctx.Done()
	close(e.cancelled)
	return ctx.Err()
}

func startBlocking(t *testing.T) (*harness, *blockingEngine) {
	e := &blockingEngine{cancelled: make(chan struct{})}
	h := &harness{t: t, queue: make(chan func(), 100)}
	h.app = New(Deps{Engine: e, Settings: &memStore{}, Shell: fakeShell{}, Volumes: fakeVolumes{}, Reporters: []core.Reporter{fakeReporter{}}, Home: `C:\Users\me`})
	h.win = &fakeWindow{queue: h.queue}
	h.app.Attach(h.win)
	h.Tester = ui.NewTester(h.app.View, 980, 720)
	return h, e
}

func (e *blockingEngine) stopped() bool {
	select {
	case <-e.cancelled:
		return true
	case <-time.After(100 * time.Millisecond):
		return false
	}
}

func TestStartIsNotStoppedByTheSameClick(t *testing.T) {
	h, e := startBlocking(t)
	h.click("開始掃描")
	if e.stopped() {
		t.Fatal("按一下開始就停止了")
	}
}

func TestDoubleClickOnStartKeepsScanning(t *testing.T) {
	h, e := startBlocking(t)
	r, ok := h.Find("開始掃描")
	if !ok {
		t.Fatal("沒有開始按鈕")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	h.ClickAt(x, y)
	h.Advance(150 * time.Millisecond)
	h.ClickAt(x, y)
	if e.stopped() {
		t.Fatal("連按兩下會立刻停止掃描")
	}
	h.Advance(time.Second)
	h.click("停止掃描")
	if !e.stopped() {
		t.Fatal("停止按鈕沒有作用")
	}
}

func TestReportPage(t *testing.T) {
	h := start(t, sample(), &memStore{})
	h.click("Docker")
	h.until(func() bool { return h.app.reports[0].loaded })
	h.snapshot("docker")
	if !h.HasText("可清除 9.0 GB") || !h.HasText("docker builder prune") {
		t.Errorf("畫面 %q", h.Texts())
	}
	h.click("全部")
	if !h.HasText("還沒掃描") {
		t.Errorf("回到清單 %q", h.Texts())
	}
}

func TestSharedSpace(t *testing.T) {
	shared := func(plugin, title string, own int64) core.Item {
		i := item(plugin, title, core.RiskDownload, own, "")
		i.Usage.Shared = []core.Link{{File: core.FileID{Volume: 1}, Size: 10 << 30, Count: 1, Total: 2}}
		return i
	}
	h := start(t, &fakeEngine{items: []core.Item{shared("node", "store", 1<<30), shared("rust", "project", 2<<30)}}, &memStore{})
	h.click("開始掃描")
	h.idle()
	h.snapshot("shared")
	if !h.HasText("2 個，可釋放 13.0 GB") || !h.HasText("單獨清理釋放 1.0 GB") {
		t.Errorf("合計 %q", h.Texts())
	}
	h.click("選取全部 JavaScript")
	if !h.HasText("已選 1 個，可釋放 1.0 GB") {
		t.Errorf("只選快取 %q", h.Texts())
	}
	h.click("清理所選項目")
	h.Key(0, ui.KeyEnter)
	h.idle()
	if !h.HasText("1 個，可釋放 12.0 GB") || h.HasText("單獨清理釋放 2.0 GB") {
		t.Errorf("清理後 %q", h.Texts())
	}
}

func TestPartialClean(t *testing.T) {
	h := start(t, &partialEngine{fakeEngine{items: []core.Item{item("rust", "cache", core.RiskSafe, 10<<30, "")}}}, &memStore{})
	h.click("開始掃描")
	h.idle()
	h.click("選取全部 Rust")
	h.click("清理所選項目")
	h.Key(0, ui.KeyEnter)
	h.idle()
	if !h.HasText("1 個，可釋放 3.0 GB") || !h.HasText("已清理其他部分") {
		t.Errorf("畫面 %q", h.Texts())
	}
	if note := h.app.pendingNote + strings.Join(h.Texts(), " "); !strings.Contains(note, "共 7.0 GB") {
		t.Errorf("通知 %q", note)
	}
}

type partialEngine struct{ fakeEngine }

func (e *partialEngine) Clean(_ context.Context, items []core.Item, _ string, on func(engine.Result)) error {
	rest := items[0]
	rest.Usage.Exclusive = 3 << 30
	on(engine.Result{Item: items[0], Remaining: &rest, Err: errors.New("已清理其他部分")})
	return nil
}

func TestOnlyCategoriesScroll(t *testing.T) {
	h := start(t, sample(), &memStore{})
	h.Tester = ui.NewTester(h.app.View, 760, 360)
	h.Frame()
	y := func(name string) float32 {
		t.Helper()
		a, ok := h.Access(name)
		if !ok {
			t.Fatalf("找不到 %q", name)
		}
		return a.Bounds.Y
	}
	button, title, category := y("開始掃描"), y("分類"), y("Rust")
	h.Scroll(80, title+40, 0, 40) // 標題下方的分類清單
	h.Frame()
	h.snapshot("scrolled")
	if y("開始掃描") != button || y("分類") != title {
		t.Error("掃描按鈕或標題跟著捲動")
	}
	if y("Rust") >= category {
		t.Error("分類沒有捲動")
	}
}
