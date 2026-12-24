package core

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

type Risk int

const (
	RiskSafe Risk = iota
	RiskDownload
	RiskCaution
)

type Candidate struct {
	Title string
	Path  string
	Risk  Risk
	Note  string
	// Parts 不是空的時候，只清理列出的部分，不刪除 Path 本身；
	// 用在不能整個刪除的資料夾，或檔案分散在多處的項目。
	Parts []Part
}

type Part struct {
	Path string
	// Users 是共用它的項目數，包含這個項目；0 等於 1。
	// 還有其他使用者時不會刪除，要連同它們一起清理才會釋放空間。
	Users uint32
}

func (c Candidate) Contents() []Part {
	if len(c.Parts) > 0 {
		return c.Parts
	}
	return []Part{{Path: c.Path}}
}

type FileID struct {
	Volume uint32
	ID     [16]byte
}

type Link struct {
	File FileID
	Size int64
	// Count 是項目內的連結數，Total 是檔案的連結總數。
	// 只有全部連結都刪掉，檔案的空間才會釋放。
	Count, Total uint32
}

type Usage struct {
	Exclusive int64
	Shared    []Link
	Files     int
	Modified  time.Time
}

func (u Usage) Bytes() int64 {
	n := u.Exclusive
	for _, l := range u.Shared {
		n += l.Size
	}
	return n
}

type Item struct {
	Candidate
	PluginID string
	Usage    Usage
}

type Info struct {
	ID          string
	Name        string
	Description string
	Group       string
}

type Dir struct {
	Path    string
	Entries []fs.DirEntry
	byName  map[string]fs.DirEntry
}

func NewDir(path string, entries []fs.DirEntry) Dir {
	d := Dir{Path: path, Entries: entries, byName: make(map[string]fs.DirEntry, len(entries))}
	for _, e := range entries {
		d.byName[strings.ToLower(e.Name())] = e
	}
	return d
}

func (d Dir) HasFolder(name string) bool {
	e, ok := d.byName[strings.ToLower(name)]
	return ok && e.IsDir()
}

func (d Dir) HasFile(pattern string) bool {
	if ext, ok := strings.CutPrefix(pattern, "*"); ok {
		for _, e := range d.Entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ext) {
				return true
			}
		}
		return false
	}
	e, ok := d.byName[strings.ToLower(pattern)]
	return ok && !e.IsDir()
}

func (d Dir) HasAnyFile(patterns ...string) bool {
	for _, p := range patterns {
		if d.HasFile(p) {
			return true
		}
	}
	return false
}

type Plugin interface {
	Info() Info
	// Inspect 判斷 d 本身或其下的資料夾是否可以清理。
	// engine 對走訪到的每個資料夾呼叫一次，可能同時從多個 goroutine 呼叫。
	Inspect(d Dir) []Candidate
	Locations(ctx context.Context) ([]Candidate, error)
	// Verify 在刪除前一刻呼叫，重新確認項目仍是可清理的垃圾，
	// 並傳回現在可以刪除的路徑，只能從 c.Contents() 挑選。傳回錯誤就不會刪除。
	Verify(ctx context.Context, c Candidate) ([]string, error)
}

type RemoverInfo struct {
	ID        string
	Name      string
	Permanent bool
}

type Remover interface {
	Info() RemoverInfo
	Remove(ctx context.Context, paths []string) error
}

type Sizer interface {
	Measure(ctx context.Context, parts []Part) (Usage, error)
}

type Environment interface {
	Home() string
	Getenv(key string) string
	BootTime() time.Time
}

type ProcessLister interface {
	Running(ctx context.Context) ([]string, error)
}

type Report struct {
	Summary string
	Total   int64
	Rows    []ReportRow
	Advice  []Advice
}

type ReportRow struct {
	Name, Detail       string
	Bytes, Reclaimable int64
}

type Advice struct {
	Text, Command string
}

type Reporter interface {
	Info() Info
	Report(ctx context.Context) (Report, error)
}

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}
