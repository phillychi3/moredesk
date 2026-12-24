# MoreDesk

清理 Windows 儲存空間的桌面程式，以 Go 與 [MyGo](https://github.com/egoist/mygo) 原生 UI 開發。

- 程式語言的編譯產物與快取：Rust、JavaScript、Python、Go、Java / Kotlin、.NET、C / C++、Dart / Flutter、PHP、Ruby、Zig、Haskell、Elixir
- 遊戲引擎的專案產物與快取：Unity、Unreal Engine
- 應用程式快取：VRChat (含 VCC、VRCX)、VS Code (含 Cursor 等衍生版本)
- AI 模型：Hugging Face、Ollama、LM Studio 逐一列出，另有 PyTorch Hub、Whisper、ModelScope
- 系統：顯示卡著色器快取與驅動程式安裝檔、程式更新殘留、閒置的暫存檔、當機傾印。不處理需要系統管理員權限的 `C:\Windows`
- 空間檢查：Docker，只顯示用量，不會刪除



## 開發

```sh
go tool mygo dev
go test ./...
go tool mygo build
```




## 新增 plugin

語言工具鏈用 `toolkit` 宣告即可，例如：

```go
func Elm(env core.Environment) core.Plugin {
	return &toolkit.Toolchain{
		ID: "elm", Name: "Elm", Description: "elm-stuff", Group: "程式語言",
		Rules: []toolkit.Rule{
			toolkit.Folder{Name: "elm-stuff", Beside: []string{"elm.json"}, Note: "下次編譯時會重新產生"}.Rule(),
		},
	}
}
```

然後在 `internal/plugins/plugins.go` 的 `Builtin` 加上一行。其他種類的垃圾直接實作 `core.Plugin`：

- `Inspect` 判斷走訪到的資料夾；磁碟只走訪一次，由所有 plugin 共用
- `Locations` 傳回位置固定的項目
- `Verify` 在刪除前一刻重新確認，並傳回現在可以刪除的路徑；傳回錯誤就不會刪除

項目預設是一整個資料夾。只能清理其中一部分時使用 `Candidate.Parts`，`toolkit` 提供 `Cache.Parts`：
`Everything` 逐一處理內容，略過使用中的檔案；`Idle` 只列出閒置的內容。檔案由多個項目共用時設定 `Part.Users`。

風險分三級：`RiskSafe` 可在本機重新產生、`RiskDownload` 需要重新下載、`RiskCaution` 可能無法完全還原。
新增刪除方式則是實作 `core.Remover`，並加到 `main.go` 的 `removers`。

只檢查、不清理的項目實作 `core.Reporter`，並加到 `plugins.go` 的 `Reporters`。

## 授權

內嵌字型[俐方體 11 號](https://github.com/ACh-K/Cubic-11)採用 SIL Open Font License，見 `internal/view/assets/OFL.txt`。
