package docker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type env struct{ home string }

func (e env) Home() string       { return e.home }
func (env) BootTime() time.Time  { return time.Now() }
func (env) Getenv(string) string { return "" }

type runner struct {
	out string
	err error
}

func (r runner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	if cmd := name + " " + strings.Join(args, " "); cmd != "docker system df --format json" {
		return nil, errors.New("不該執行：" + cmd)
	}
	return []byte(r.out), r.err
}

func TestReport(t *testing.T) {
	home := t.TempDir()
	vhdx := filepath.Join(home, "AppData", "Local", "Docker", "wsl", "disk", "docker_data.vhdx")
	if err := os.MkdirAll(filepath.Dir(vhdx), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vhdx, make([]byte, 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	stopped, err := New(env{home}, runner{err: errors.New("error during connect")}).Report(context.Background())
	if err != nil || len(stopped.Rows) != 1 || stopped.Rows[0].Bytes != 1000 || !strings.Contains(stopped.Summary, "沒有執行") {
		t.Errorf("未啟動：%+v %v", stopped, err)
	}
	running, err := New(env{home}, runner{out: `{"Active":"2","Reclaimable":"1.5GB (60%)","Size":"2.5GB","TotalCount":"5","Type":"Images"}
{"Active":"0","Reclaimable":"0B","Size":"0B","TotalCount":"0","Type":"Build Cache"}
`}).Report(context.Background())
	if err != nil || len(running.Rows) != 3 {
		t.Fatalf("執行中：%+v %v", running, err)
	}
	if r := running.Rows[1]; r.Name != "映像" || r.Bytes != 2_500_000_000 || r.Reclaimable != 1_500_000_000 {
		t.Errorf("映像：%+v", r)
	}
	if _, err := New(env{home}, runner{out: "oops"}).Report(context.Background()); err == nil {
		t.Error("輸出看不懂時應回報錯誤")
	}
	none, err := New(env{t.TempDir()}, runner{err: errors.New("not found")}).Report(context.Background())
	if err != nil || len(none.Rows) != 0 {
		t.Errorf("未安裝：%+v %v", none, err)
	}
}
