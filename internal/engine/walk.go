package engine

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"phillychi3/moredesk/internal/core"
)

const maxWalkers = 16

// SkipPolicy 決定走訪時不進入哪些資料夾。這些地方放的是已安裝的程式，
// 裡面的 node_modules 或 venv 是程式的一部分，不是專案的垃圾。
type SkipPolicy struct {
	Home  string
	Paths []string
}

var skipNames = map[string]bool{
	".git": true, "node_modules": true, "site-packages": true,
	"$recycle.bin": true, "system volume information": true,
	"windows": true, "windows.old": true, "programdata": true,
	"program files": true, "program files (x86)": true,
	"steamapps": true, "windowsapps": true,
}

func (s SkipPolicy) skips(parent, name string) bool {
	if skipNames[strings.ToLower(name)] {
		return true
	}
	if strings.HasPrefix(name, ".") && s.Home != "" && strings.EqualFold(parent, s.Home) {
		return true
	}
	path := filepath.Join(parent, name)
	for _, p := range s.Paths {
		if p != "" && strings.EqualFold(filepath.Clean(p), path) {
			return true
		}
	}
	return false
}

type walker struct {
	run     *scanRun
	slots   chan struct{}
	running sync.WaitGroup
}

func (w *walker) walk(path string) {
	if w.run.ctx.Err() != nil || w.run.claimed(path) {
		return
	}
	w.run.visiting(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		w.run.skipped(path, err)
		return
	}
	dir := core.NewDir(path, entries)
	for _, p := range w.run.engine.plugins {
		for _, c := range p.Inspect(dir) {
			w.run.found(p.Info().ID, c)
		}
	}
	if w.run.claimed(path) {
		return
	}
	for _, e := range entries {
		// 符號連結與 junction 的 IsDir 為 false，因此不會跟隨，也不會繞圈。
		if !e.IsDir() || w.run.engine.skip.skips(path, e.Name()) {
			continue
		}
		child := filepath.Join(path, e.Name())
		// 有空位就交給新的 goroutine，否則自己走，因此不會互相等待而卡死。
		select {
		case w.slots <- struct{}{}:
			w.running.Go(func() {
				defer func() { <-w.slots }()
				w.walk(child)
			})
		default:
			w.walk(child)
		}
	}
}
