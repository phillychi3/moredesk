package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"phillychi3/moredesk/internal/core"
)

type Observer interface {
	Found(core.Item)
	Visiting(path string)
	Skipped(path string, err error)
	TooSmall(core.Item)
}

type Result struct {
	Item      core.Item
	Err       error
	Remaining *core.Item
}

type Options struct {
	Plugins  []core.Plugin
	Removers []core.Remover
	Sizer    core.Sizer
	Guard    *Guard
	Skip     SkipPolicy
	MinBytes int64
}

type Engine struct {
	plugins  []core.Plugin
	removers []core.Remover
	sizer    core.Sizer
	guard    *Guard
	skip     SkipPolicy
	minBytes int64
}

func New(o Options) (*Engine, error) {
	if len(o.Removers) == 0 {
		return nil, errors.New("engine: 至少需要一種刪除方式")
	}
	seen := map[string]bool{}
	for _, p := range o.Plugins {
		id := p.Info().ID
		if id == "" || seen[id] {
			return nil, fmt.Errorf("engine: plugin ID 空白或重複：%q", id)
		}
		seen[id] = true
	}
	return &Engine{plugins: o.Plugins, removers: o.Removers, sizer: o.Sizer,
		guard: o.Guard, skip: o.Skip, minBytes: o.MinBytes}, nil
}

func (e *Engine) Plugins() []core.Info {
	out := make([]core.Info, len(e.plugins))
	for i, p := range e.plugins {
		out[i] = p.Info()
	}
	return out
}

func (e *Engine) Removers() []core.RemoverInfo {
	out := make([]core.RemoverInfo, len(e.removers))
	for i, r := range e.removers {
		out[i] = r.Info()
	}
	return out
}

func (e *Engine) Scan(ctx context.Context, roots []string, obs Observer) error {
	run := &scanRun{ctx: ctx, engine: e, obs: obs,
		seen: map[string]bool{}, slots: make(chan struct{}, max(2, runtime.NumCPU()/2))}

	errs := make([]error, len(e.plugins))
	for i, p := range e.plugins {
		found, err := p.Locations(ctx)
		if err != nil {
			errs[i] = fmt.Errorf("%s：%w", p.Info().Name, err)
		}
		for _, c := range found {
			switch info, err := os.Lstat(c.Path); {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				run.skipped(c.Path, err)
			case info.IsDir():
				run.found(p.Info().ID, c)
			}
		}
	}

	w := &walker{run: run, slots: make(chan struct{}, maxWalkers)}
	for _, root := range normalizeRoots(roots) {
		w.walk(root)
	}
	w.running.Wait()
	run.measuring.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.Join(errs...)
}

type scanRun struct {
	ctx       context.Context
	engine    *Engine
	measuring sync.WaitGroup
	slots     chan struct{}

	mu   sync.Mutex
	obs  Observer
	seen map[string]bool
}

func (r *scanRun) visiting(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.obs.Visiting(path)
}

func (r *scanRun) skipped(path string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.obs.Skipped(path, err)
}

func (r *scanRun) claimed(path string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.seen[strings.ToLower(path)]
}

func (r *scanRun) found(pluginID string, c core.Candidate) {
	key := strings.ToLower(c.Path)
	r.mu.Lock()
	dup := r.seen[key]
	r.seen[key] = true
	r.mu.Unlock()
	if dup {
		return
	}
	r.measuring.Go(func() {
		select {
		case r.slots <- struct{}{}:
			defer func() { <-r.slots }()
		case <-r.ctx.Done():
			return
		}
		usage, err := r.engine.sizer.Measure(r.ctx, c.Contents())
		if err != nil {
			if r.ctx.Err() == nil {
				r.skipped(c.Path, err)
			}
			return
		}
		if usage.Files == 0 {
			return
		}
		item := core.Item{Candidate: c, PluginID: pluginID, Usage: usage}
		r.mu.Lock()
		defer r.mu.Unlock()
		if usage.Bytes() < r.engine.minBytes {
			r.obs.TooSmall(item)
			return
		}
		r.obs.Found(item)
	})
}

func (e *Engine) Clean(ctx context.Context, items []core.Item, removerID string, onResult func(Result)) error {
	i := slices.IndexFunc(e.removers, func(r core.Remover) bool { return r.Info().ID == removerID })
	if i < 0 {
		return fmt.Errorf("沒有這種刪除方式：%q", removerID)
	}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		onResult(e.cleanOne(ctx, item, e.removers[i]))
	}
	return nil
}

func (e *Engine) cleanOne(ctx context.Context, item core.Item, remover core.Remover) Result {
	fail := func(err error) Result { return Result{Item: item, Err: err} }
	i := slices.IndexFunc(e.plugins, func(p core.Plugin) bool { return p.Info().ID == item.PluginID })
	if i < 0 {
		return fail(fmt.Errorf("找不到 plugin：%q", item.PluginID))
	}
	for _, p := range item.Contents() {
		// 掃描之後消失的部分沒有關係，其他問題則整個項目都不刪。
		err := e.guard.Check(p.Path, len(item.Parts) > 0)
		if err != nil && !(len(item.Parts) > 0 && errors.Is(err, fs.ErrNotExist)) {
			return fail(err)
		}
	}
	paths, err := e.plugins[i].Verify(ctx, item.Candidate)
	if err != nil {
		return fail(err)
	}
	for _, path := range paths {
		if !slices.ContainsFunc(item.Contents(), func(p core.Part) bool { return p.Path == path }) {
			return fail(fmt.Errorf("拒絕刪除不屬於這個項目的路徑：%s", path))
		}
	}
	err = remover.Remove(ctx, paths)
	if err == nil {
		return Result{Item: item}
	}
	var left []core.Part
	for _, path := range paths {
		if _, statErr := os.Lstat(path); !errors.Is(statErr, fs.ErrNotExist) {
			left = append(left, core.Part{Path: path})
		}
	}
	if len(left) == 0 || len(left) == len(paths) {
		return fail(err)
	}
	usage, sizeErr := e.sizer.Measure(context.WithoutCancel(ctx), left)
	if sizeErr != nil {
		return fail(errors.Join(err, sizeErr))
	}
	rest := item
	rest.Parts, rest.Usage = left, usage
	return Result{Item: item, Remaining: &rest,
		Err: fmt.Errorf("已清理其他部分，%d 個檔案或資料夾刪除失敗，可能正在使用", len(left))}
}

func normalizeRoots(roots []string) []string {
	var abs []string
	for _, r := range roots {
		if p, err := filepath.Abs(r); err == nil && r != "" {
			abs = append(abs, p)
		}
	}
	slices.SortFunc(abs, func(a, b string) int { return len(a) - len(b) })
	var out []string
	for _, p := range abs {
		if !slices.ContainsFunc(out, func(parent string) bool { return within(p, parent) }) {
			out = append(out, p)
		}
	}
	return out
}
