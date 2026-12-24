package view

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/engine"
	"phillychi3/moredesk/internal/reclaim"
	"phillychi3/moredesk/internal/settings"
)

type Engine interface {
	Plugins() []core.Info
	Removers() []core.RemoverInfo
	Scan(ctx context.Context, roots []string, obs engine.Observer) error
	Clean(ctx context.Context, items []core.Item, removerID string, onResult func(engine.Result)) error
}

type SettingsStore interface {
	Load() (settings.Settings, error)
	Save(settings.Settings) error
}

type Shell interface {
	PickFolders() ([]string, error)
	Reveal(path string)
	OpenURL(url string) error
}

type Window interface {
	Update(fn func())
	Minimize()
	ToggleMaximize()
	IsMaximized() bool
	Close()
}

type Volumes interface {
	Space(path string) (free, total uint64, err error)
}

type Deps struct {
	Engine    Engine
	Settings  SettingsStore
	Shell     Shell
	Volumes   Volumes
	Reporters []core.Reporter
	Home      string
}

type phase int

const (
	idle phase = iota
	scanning
	cleaning
)

type row struct {
	plugin core.Info
	item   *entry
}

type entry struct {
	core.Item
	bytes    int64
	alone    int64
	refs     []reclaim.Ref
	selected bool
	err      error
}

// App 的欄位只在主執行緒讀寫；背景工作透過 dispatch 回到主執行緒。
type App struct {
	deps     Deps
	window   Window
	dispatch func(func())

	phase       phase
	cancel      context.CancelFunc
	scanned     bool
	stoppableAt time.Time
	status      string
	skipped     int
	tooSmall    int
	done        int
	total       int

	entries []*entry
	rows    []row
	list    ui.ListState
	plugins []core.Info
	filter  string

	deleted      *reclaim.Deleted
	freeable     map[string]*reclaim.Tally
	counted      []*entry
	selectedSize int64

	reports []*report
	page    *report

	roots       []string
	removers    []core.RemoverInfo
	removerName string

	confirming  bool
	pendingNote string
	free, size  uint64
}

func New(deps Deps) *App {
	a := &App{deps: deps, removers: deps.Engine.Removers(), plugins: deps.Engine.Plugins()}
	a.recount()
	for _, r := range deps.Reporters {
		a.reports = append(a.reports, &report{reporter: r, info: r.Info()})
	}
	a.list.Key = func(i int) any {
		if e := a.rows[i].item; e != nil {
			return e.Path
		}
		return "plugin:" + a.rows[i].plugin.ID
	}
	a.list.KeepOffset = true
	s, err := deps.Settings.Load()
	if err != nil {
		a.pendingNote = "設定檔無法讀取，已使用預設值"
	}
	a.roots = s.Roots
	a.removerName = a.removers[0].Name
	for _, r := range a.removers {
		if r.ID == s.RemoverID {
			a.removerName = r.Name
		}
	}
	a.refreshSpace()
	return a
}

func (a *App) Attach(w Window) { a.window, a.dispatch = w, w.Update }

func (a *App) remover() core.RemoverInfo {
	i := slices.IndexFunc(a.removers, func(r core.RemoverInfo) bool { return r.Name == a.removerName })
	return a.removers[max(i, 0)]
}

func (a *App) refreshSpace() {
	if free, total, err := a.deps.Volumes.Space(a.deps.Home); err == nil {
		a.free, a.size = free, total
	}
}

func (a *App) save() {
	if err := a.deps.Settings.Save(settings.Settings{Roots: a.roots, RemoverID: a.remover().ID}); err != nil {
		a.pendingNote = "無法儲存設定：" + err.Error()
	}
}

func (a *App) addFolders() {
	go func() {
		paths, err := a.deps.Shell.PickFolders()
		a.dispatch(func() {
			if err != nil {
				a.pendingNote = "無法選擇資料夾：" + err.Error()
				return
			}
			for _, p := range paths {
				if !slices.ContainsFunc(a.roots, func(r string) bool { return strings.EqualFold(r, p) }) {
					a.roots = append(a.roots, p)
				}
			}
			if len(paths) > 0 {
				a.save()
			}
		})
	}()
}

func (a *App) openURL(url string) {
	if err := a.deps.Shell.OpenURL(url); err != nil {
		a.pendingNote = "無法開啟連結：" + err.Error()
	}
}

func (a *App) removeRoot(path string) {
	a.roots = slices.DeleteFunc(a.roots, func(r string) bool { return r == path })
	a.save()
}

func (a *App) scan() {
	if a.phase != idle {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.phase, a.cancel = scanning, cancel
	a.entries, a.skipped, a.tooSmall, a.status, a.filter = nil, 0, 0, "", ""
	a.page, a.deleted = nil, &reclaim.Deleted{}
	a.recount()
	a.rebuildRows()
	for _, r := range a.reports {
		a.check(r)
	}
	roots := slices.Clone(a.roots)
	go func() {
		err := a.deps.Engine.Scan(ctx, roots, &observer{app: a, index: reclaim.NewIndex()})
		a.dispatch(func() {
			cancel()
			a.phase, a.status = idle, ""
			a.scanned = true
			a.refreshSpace()
			switch {
			case errors.Is(err, context.Canceled):
				a.pendingNote = "已停止掃描，只列出目前找到的項目"
			case err != nil:
				a.pendingNote = "部分掃描失敗：" + err.Error()
			}
		})
	}()
}

type observer struct {
	app      *App
	index    *reclaim.Index
	lastPath time.Time
}

func (o *observer) Found(item core.Item) {
	e := &entry{Item: item, bytes: item.Usage.Bytes(), refs: o.index.Refs(item.Usage.Shared)}
	e.Usage.Shared = nil
	o.app.dispatch(func() {
		o.app.entries = append(o.app.entries, e)
		o.app.count(e)
		o.app.rebuildRows()
	})
}

func (o *observer) Visiting(path string) {
	if now := time.Now(); now.Sub(o.lastPath) >= 100*time.Millisecond {
		o.lastPath = now
		o.app.dispatch(func() { o.app.status = path })
	}
}

func (o *observer) Skipped(string, error) {
	o.app.dispatch(func() { o.app.skipped++ })
}

func (o *observer) TooSmall(core.Item) {
	o.app.dispatch(func() { o.app.tooSmall++ })
}

func (a *App) selected() ([]*entry, int64) {
	var chosen []*entry
	for _, e := range a.entries {
		if e.selected {
			chosen = append(chosen, e)
		}
	}
	if !slices.Equal(chosen, a.counted) {
		a.counted, a.selectedSize = chosen, a.freed(chosen)
	}
	return chosen, a.selectedSize
}

func (a *App) freed(entries []*entry) int64 {
	t := reclaim.NewTally(a.deleted)
	for _, e := range entries {
		t.Add(e.Usage.Exclusive, e.refs)
	}
	return t.Bytes()
}

func (a *App) count(e *entry) {
	e.alone = e.Usage.Exclusive + a.deleted.Alone(e.refs)
	for _, id := range []string{"", e.PluginID} {
		if a.freeable[id] == nil {
			a.freeable[id] = reclaim.NewTally(a.deleted)
		}
		a.freeable[id].Add(e.Usage.Exclusive, e.refs)
	}
}

func (a *App) recount() {
	a.freeable, a.counted, a.selectedSize = map[string]*reclaim.Tally{}, nil, 0
	for _, e := range a.entries {
		a.count(e)
	}
}

func (a *App) visible() []*entry { return a.of(a.filter) }

func (a *App) of(pluginID string) []*entry {
	if pluginID == "" {
		return a.entries
	}
	var out []*entry
	for _, e := range a.entries {
		if e.PluginID == pluginID {
			out = append(out, e)
		}
	}
	return out
}

func (a *App) setFilter(pluginID string) {
	a.filter, a.page = pluginID, nil
	a.rebuildRows()
}

func (a *App) clean() {
	chosen, _ := a.selected()
	if a.phase != idle || len(chosen) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.phase, a.cancel = cleaning, cancel
	a.done, a.total = 0, len(chosen)
	items := make([]core.Item, len(chosen))
	for i, e := range chosen {
		items[i] = e.Item
		e.err = nil
	}
	remover := a.remover()
	var cleaned []*entry
	var failed, partial int
	go func() {
		err := a.deps.Engine.Clean(ctx, items, remover.ID, func(r engine.Result) {
			a.dispatch(func() {
				a.done++
				if r.Remaining != nil {
					partial++
				} else if r.Err != nil {
					failed++
				}
				if e := a.applyResult(r); e != nil {
					cleaned = append(cleaned, e)
				}
			})
		})
		a.dispatch(func() {
			cancel()
			a.phase = idle
			a.refreshSpace()
			bytes := a.freed(cleaned)
			for _, e := range cleaned {
				a.deleted.Add(e.refs)
			}
			a.recount()
			note := fmt.Sprintf("已清理 %d 個項目，共 %s", len(cleaned), formatBytes(bytes))
			if len(cleaned) > 0 && !remover.Permanent {
				note += "。清空資源回收筒後才會釋放空間"
			}
			if partial > 0 {
				note += fmt.Sprintf("；其中 %d 個有部分檔案無法刪除", partial)
			}
			if failed > 0 {
				note += fmt.Sprintf("；%d 個失敗，原因列在項目下方", failed)
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				note = "清理失敗：" + err.Error()
			}
			a.pendingNote = note
		})
	}()
}

func (a *App) applyResult(r engine.Result) *entry {
	i := slices.IndexFunc(a.entries, func(e *entry) bool { return e.Path == r.Item.Path })
	if i < 0 {
		return nil
	}
	e := a.entries[i]
	if rest := r.Remaining; rest != nil {
		gone := &entry{Item: r.Item}
		gone.Usage.Exclusive = max(0, e.Usage.Exclusive-rest.Usage.Exclusive)
		*e = entry{Item: *rest, bytes: rest.Usage.Bytes(), err: r.Err}
		e.Usage.Shared = nil
		a.rebuildRows()
		return gone
	}
	if r.Err != nil {
		e.err = r.Err
		return nil
	}
	a.entries = slices.Delete(a.entries, i, i+1)
	a.rebuildRows()
	return e
}

func (a *App) stop() {
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *App) rebuildRows() {
	slices.SortFunc(a.entries, func(x, y *entry) int {
		return cmp.Or(cmp.Compare(y.bytes, x.bytes), strings.Compare(x.Path, y.Path))
	})
	a.rows = a.rows[:0]
	for _, p := range a.plugins {
		if a.filter != "" && a.filter != p.ID {
			continue
		}
		for i, e := range a.of(p.ID) {
			if i == 0 {
				a.rows = append(a.rows, row{plugin: p})
			}
			a.rows = append(a.rows, row{plugin: p, item: e})
		}
	}
}
