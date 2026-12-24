package windows

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"phillychi3/moredesk/internal/core"
)

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func one(path string) []core.Part { return []core.Part{{Path: path}} }

func TestMeasureAndRemove(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(base, "outside", "keep.txt")
	write(t, outside)
	dir := filepath.Join(base, "target")
	write(t, filepath.Join(dir, "marker"))
	readonly := filepath.Join(dir, "sub", "readonly.pack")
	write(t, readonly)
	if err := os.Chmod(readonly, 0o444); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, strings.Repeat("long-directory-name\\", 15), "deep"))
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(dir, "sub", "link"), filepath.Dir(outside)).CombinedOutput(); err != nil {
		t.Fatalf("mklink：%v %s", err, out)
	}

	u, err := NewSizer(4).Measure(context.Background(), one(dir))
	if err != nil || u.Files != 3 || u.Modified.IsZero() {
		t.Errorf("Measure = %+v, %v", u, err)
	}
	if err := (PermanentRemover{}).Remove(context.Background(), []string{dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("資料夾仍存在：%v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("junction 指向的檔案被刪除：%v", err)
	}
}

func TestRemoveKeepsMarkersWhenInUse(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "target")
	write(t, filepath.Join(dir, "marker"))
	exe := filepath.Join(dir, "debug", "busy.exe")
	data, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "PING.EXE"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, exe)
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-n", "30", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	if err := (PermanentRemover{}).Remove(context.Background(), []string{dir}); err == nil {
		t.Fatal("執行中的程式應該刪不掉")
	}
	if _, err := os.Stat(filepath.Join(dir, "marker")); err != nil {
		t.Errorf("標記檔遺失：%v", err)
	}
}

func TestSystemQueries(t *testing.T) {
	names, err := Processes{}.Running(context.Background())
	if err != nil || !slices.Contains(names, filepath.Base(os.Args[0])) {
		t.Errorf("程式清單沒有自己：%v", err)
	}
	free, total, err := Volumes{}.Space(t.TempDir())
	if err != nil || total == 0 || free > total {
		t.Errorf("Space = %d, %d, %v", free, total, err)
	}
}

func TestMeasureHardLinks(t *testing.T) {
	base := t.TempDir()
	at := func(p string) string { return filepath.Join(base, p) }
	for _, d := range []string{"store", "project"} {
		if err := os.MkdirAll(at(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{`store\shared`, `store\inner`, `project\own`} {
		if err := os.WriteFile(at(f), make([]byte, 1<<20), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for from, to := range map[string]string{`store\shared`: `project\shared`, `store\inner`: `store\inner2`} {
		if err := os.Link(at(from), at(to)); err != nil {
			t.Fatal(err)
		}
	}
	s := NewSizer(4)
	store, err := s.Measure(context.Background(), one(at("store")))
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.Measure(context.Background(), one(at("project")))
	if err != nil {
		t.Fatal(err)
	}
	if store.Exclusive != 1<<20 || store.Bytes() != 2<<20 || len(store.Shared) != 1 || store.Files != 3 {
		t.Errorf("store：%+v", store)
	}
	if project.Exclusive != 1<<20 || len(project.Shared) != 1 || project.Shared[0] != store.Shared[0] {
		t.Errorf("project：%+v", project)
	}
}

// 兩種查詢方式必須得到相同結果，因為舊版 Windows 只有第二種。
func TestStatMethodsAgree(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.WriteFile(a, make([]byte, 100_000), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	fast, err := statFile(a, false)
	if err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(extended(b))
	if err != nil {
		t.Fatal(err)
	}
	slow, err := statByHandle(name, false)
	if err != nil || fast != slow || fast.links != 2 || fast.size < 100_000 {
		t.Errorf("%+v 與 %+v，%v", fast, slow, err)
	}
}

func TestMeasureParts(t *testing.T) {
	dir := t.TempDir()
	own, blob := filepath.Join(dir, "own"), filepath.Join(dir, "blob")
	for _, f := range []string{own, blob} {
		if err := os.WriteFile(f, make([]byte, 1<<20), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := NewSizer(2)
	a, err := s.Measure(context.Background(), []core.Part{{Path: own}, {Path: blob, Users: 2}, {Path: filepath.Join(dir, "gone")}})
	if err != nil || a.Exclusive != 1<<20 || len(a.Shared) != 1 || a.Shared[0].Count != 1 || a.Shared[0].Total != 2 {
		t.Fatalf("%+v %v", a, err)
	}
	b, err := s.Measure(context.Background(), []core.Part{{Path: blob, Users: 2}})
	if err != nil || b.Exclusive != 0 || len(b.Shared) != 1 || b.Shared[0] != a.Shared[0] {
		t.Errorf("%+v %v", b, err)
	}
	if err := (PermanentRemover{}).Remove(context.Background(), []string{filepath.Join(dir, "gone"), own}); err == nil {
		t.Error("不存在的路徑應回報錯誤")
	}
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Error("前一個失敗後沒有繼續刪除")
	}
}
