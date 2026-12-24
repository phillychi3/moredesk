package desktop

import "github.com/egoist/mygo"

type Shell struct{}

// PickFolders 會等到使用者選完，不可在主執行緒呼叫。取消時傳回 nil。
func (Shell) PickFolders() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "選擇要掃描的資料夾", Directory: true, Multiple: true})
}

func (Shell) Reveal(path string) { mygo.Shell.ShowItemInFolder(path) }

func (Shell) OpenURL(url string) error { return mygo.Shell.OpenExternal(url) }
