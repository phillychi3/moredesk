package toolkit

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"phillychi3/moredesk/internal/core"
)

var errChanged = errors.New("有新的變動")

func Everything(_ context.Context, path string) []core.Part {
	var out []core.Part
	for _, e := range children(path) {
		out = append(out, core.Part{Path: filepath.Join(path, e.Name())})
	}
	return out
}

func Idle(cutoff func() time.Time) PartsFunc {
	return func(ctx context.Context, path string) []core.Part {
		limit := cutoff()
		entries := children(path)
		idle := make([]bool, len(entries))
		slots := make(chan struct{}, 16)
		var running sync.WaitGroup
		for i, e := range entries {
			if !unchanged(e, limit) {
				continue
			}
			slots <- struct{}{}
			running.Go(func() {
				defer func() { <-slots }()
				idle[i] = unchangedTree(ctx, filepath.Join(path, e.Name()), limit)
			})
		}
		running.Wait()
		var out []core.Part
		for i, e := range entries {
			if idle[i] {
				out = append(out, core.Part{Path: filepath.Join(path, e.Name())})
			}
		}
		return out
	}
}

func children(path string) []fs.DirEntry {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil
	}
	var out []fs.DirEntry
	for _, e := range entries {
		if e.IsDir() || e.Type().IsRegular() {
			out = append(out, e)
		}
	}
	return out
}

func unchangedTree(ctx context.Context, path string, limit time.Time) bool {
	return filepath.WalkDir(path, func(_ string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !unchanged(e, limit) {
			return errChanged
		}
		return nil
	}) == nil
}

// unchanged 同時檢查建立時間：解壓縮出來的新檔案可能帶著很舊的修改時間。
func unchanged(e fs.DirEntry, limit time.Time) bool {
	info, err := e.Info()
	if err != nil || !info.ModTime().Before(limit) {
		return false
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && time.Unix(0, data.CreationTime.Nanoseconds()).Before(limit)
}
