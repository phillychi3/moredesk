package windows

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"phillychi3/moredesk/internal/core"
)

type Environment struct{ home string }

func NewEnvironment() (*Environment, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return &Environment{home: filepath.Clean(home)}, nil
}

func (e *Environment) Home() string           { return e.home }
func (*Environment) Getenv(key string) string { return os.Getenv(key) }
func (*Environment) BootTime() time.Time      { return time.Now().Add(-windows.DurationSinceBoot()) }

type Processes struct{}

func (Processes) Running(context.Context) ([]string, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var names []string
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		names = append(names, windows.UTF16ToString(entry.ExeFile[:]))
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return names, nil
}

type Volumes struct{}

func (Volumes) Space(path string) (free, total uint64, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	err = windows.GetDiskFreeSpaceEx(p, &free, &total, nil)
	return free, total, err
}

type PermanentRemover struct{}

func (PermanentRemover) Info() core.RemoverInfo {
	return core.RemoverInfo{ID: "permanent", Name: "永久刪除", Permanent: true}
}

func (PermanentRemover) Remove(ctx context.Context, paths []string) error {
	var errs []error
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		errs = append(errs, remove(ctx, path))
	}
	return errors.Join(errs...)
}

// remove 先刪子資料夾，全部成功才刪最上層的檔案與資料夾本身。
// 檔案使用中而失敗時，最上層的標記檔會留著，下次掃描仍找得到剩下的部分。
func remove(ctx context.Context, path string) error {
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		return errors.Join(err, os.Remove(path))
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		errs = append(errs, os.RemoveAll(filepath.Join(path, e.Name())))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return os.RemoveAll(path)
}
