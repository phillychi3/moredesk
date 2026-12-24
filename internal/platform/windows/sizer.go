package windows

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"phillychi3/moredesk/internal/core"
)

type Sizer struct{ slots chan struct{} }

func NewSizer(parallel int) *Sizer { return &Sizer{slots: make(chan struct{}, parallel)} }

func (s *Sizer) Measure(ctx context.Context, parts []core.Part) (core.Usage, error) {
	m := &measurement{ctx: ctx, slots: s.slots, links: map[core.FileID]*core.Link{}}
	var errs []error
	for _, p := range parts {
		if err := m.part(p); err != nil {
			errs = append(errs, err)
		}
	}
	m.running.Wait()
	if len(errs) == len(parts) {
		return core.Usage{}, errors.Join(errs...)
	}
	for _, l := range m.links {
		if l.Count >= l.Total {
			m.usage.Exclusive += l.Size
		} else {
			m.usage.Shared = append(m.usage.Shared, *l)
		}
	}
	return m.usage, ctx.Err()
}

type measurement struct {
	ctx     context.Context
	slots   chan struct{}
	running sync.WaitGroup

	mu    sync.Mutex
	usage core.Usage
	links map[core.FileID]*core.Link
}

func (m *measurement) part(p core.Part) error {
	info, err := os.Lstat(p.Path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		entries, err := os.ReadDir(p.Path)
		if err != nil {
			return err
		}
		m.add(p.Path, entries, p.Users)
	} else {
		m.add(filepath.Dir(p.Path), []os.DirEntry{fs.FileInfoToDirEntry(info)}, p.Users)
	}
	return nil
}

func (m *measurement) add(dir string, entries []os.DirEntry, users uint32) {
	var single int64
	var files int
	var modified time.Time
	var linked []fileStat
	for _, e := range entries {
		if e.IsDir() {
			child := filepath.Join(dir, e.Name())
			select {
			case m.slots <- struct{}{}:
				m.running.Go(func() {
					defer func() { <-m.slots }()
					m.walk(child, users)
				})
			default:
				m.walk(child, users)
			}
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		if m.ctx.Err() != nil {
			return
		}
		st, err := statFile(filepath.Join(dir, e.Name()), users > 1)
		if err != nil {
			continue
		}
		files++
		if users > 1 {
			st.links += users - 1
		}
		if st.links > 1 {
			linked = append(linked, st)
		} else {
			single += st.size
		}
		if info, err := e.Info(); err == nil && info.ModTime().After(modified) {
			modified = info.ModTime()
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.usage.Exclusive += single
	m.usage.Files += files
	if modified.After(m.usage.Modified) {
		m.usage.Modified = modified
	}
	for _, st := range linked {
		if l := m.links[st.id]; l != nil {
			l.Count++
		} else {
			m.links[st.id] = &core.Link{File: st.id, Size: st.size, Count: 1, Total: st.links}
		}
	}
}

func (m *measurement) walk(dir string, users uint32) {
	if m.ctx.Err() != nil {
		return
	}
	if entries, err := os.ReadDir(dir); err == nil {
		m.add(dir, entries, users)
	}
}

type fileStat struct {
	id    core.FileID
	size  int64
	links uint32
}

type fileStatBasic struct {
	FileID               int64
	Times                [4]int64
	AllocationSize       int64
	EndOfFile            int64
	Attributes           uint32
	ReparseTag           uint32
	NumberOfLinks        uint32
	DeviceType           uint32
	DeviceCharacteristic uint32
	Reserved             uint32
	VolumeSerialNumber   int64
	FileID128            [16]byte
}

const fileStatBasicByNameInfo = 3

var procStatByName = windows.NewLazySystemDLL("api-ms-win-core-file-l2-1-4.dll").NewProc("GetFileInformationByName")

// statFile 優先使用 Windows 11 24H2 起提供的 API，不必開啟檔案，速度快很多。
// 只有連結數大於 1 或 needID 時才保證有 id。
func statFile(path string, needID bool) (fileStat, error) {
	name, err := windows.UTF16PtrFromString(extended(path))
	if err != nil {
		return fileStat{}, err
	}
	if procStatByName.Find() == nil {
		var b fileStatBasic
		ok, _, _ := procStatByName.Call(uintptr(unsafe.Pointer(name)), fileStatBasicByNameInfo,
			uintptr(unsafe.Pointer(&b)), unsafe.Sizeof(b))
		if ok != 0 {
			return fileStat{
				id:    core.FileID{Volume: uint32(b.VolumeSerialNumber), ID: b.FileID128},
				size:  b.AllocationSize,
				links: b.NumberOfLinks,
			}, nil
		}
	}
	return statByHandle(name, needID)
}

type fileStandardInfo struct {
	AllocationSize int64
	EndOfFile      int64
	NumberOfLinks  uint32
	DeletePending  bool
	Directory      bool
}

func statByHandle(name *uint16, needID bool) (fileStat, error) {
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fileStat{}, err
	}
	defer windows.CloseHandle(h)
	var std fileStandardInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileStandardInfo,
		(*byte)(unsafe.Pointer(&std)), uint32(unsafe.Sizeof(std))); err != nil {
		return fileStat{}, err
	}
	st := fileStat{size: std.AllocationSize, links: std.NumberOfLinks}
	if st.links > 1 || needID {
		var info windows.ByHandleFileInformation
		if err := windows.GetFileInformationByHandle(h, &info); err != nil {
			return fileStat{}, err
		}
		st.id.Volume = info.VolumeSerialNumber
		binary.LittleEndian.PutUint32(st.id.ID[0:], info.FileIndexLow)
		binary.LittleEndian.PutUint32(st.id.ID[4:], info.FileIndexHigh)
	}
	return st, nil
}

// extended 加上長路徑前綴，直接呼叫 Windows API 時才能超過 260 字元。
func extended(path string) string {
	switch {
	case strings.HasPrefix(path, `\\?\`):
		return path
	case strings.HasPrefix(path, `\\`):
		return `\\?\UNC\` + path[2:]
	}
	return `\\?\` + path
}
