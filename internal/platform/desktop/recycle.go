package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/egoist/mygo"

	"phillychi3/moredesk/internal/core"
)

const recycleFlag = "--recycle-items"

// RecycleRemover 移到資源回收筒。放不進回收筒的項目會失敗，而不會被直接刪除。
//
// mygo 的 TrashItem 會佔住主執行緒，數萬個檔案的資料夾會讓視窗凍結，
// 所以交給同一個執行檔的輔助程序處理 (見 RunHelper)。
type RecycleRemover struct{ executable string }

func NewRecycleRemover() (*RecycleRemover, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &RecycleRemover{executable: exe}, nil
}

func (*RecycleRemover) Info() core.RemoverInfo {
	return core.RemoverInfo{ID: "recycle", Name: "移到資源回收筒"}
}

// Remove 不會因 ctx 取消而中斷進行中的搬移，以免只搬了一半。
// 路徑經由標準輸入交給輔助程序，數量不受命令列長度限制。
func (r *RecycleRemover) Remove(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var stderr strings.Builder
	cmd := exec.Command(r.executable, recycleFlag)
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\n"))
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return errors.New(msg)
		}
		return fmt.Errorf("無法移到資源回收筒：%w", err)
	}
	return nil
}

// RunHelper 在程式以輔助程序啟動時完成工作並結束程序；
// 一般啟動時立即返回。必須是 main 的第一個動作。
func RunHelper() {
	if len(os.Args) != 2 || os.Args[1] != recycleFlag {
		return
	}
	fail := func(err error) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		go func() {
			input, err := io.ReadAll(os.Stdin)
			if err != nil {
				fail(err)
			}
			var errs []error
			for _, path := range strings.Split(string(input), "\n") {
				if err := mygo.Shell.TrashItem(path); err != nil {
					errs = append(errs, fmt.Errorf("%s：%w", path, err))
				}
			}
			if err := errors.Join(errs...); err != nil {
				fail(err)
			}
			os.Exit(0)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fail(err)
	}
	fail(errors.New("輔助程序提前結束"))
}
