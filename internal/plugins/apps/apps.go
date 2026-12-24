package apps

import (
	"encoding/json"
	"os"
	"path/filepath"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

const group = "應用程式"

func VRChat(env core.Environment, processes core.ProcessLister) core.Plugin {
	local := toolkit.EnvDir(env, "LOCALAPPDATA", filepath.Join(env.Home(), "AppData", "Local"))
	roaming := toolkit.EnvDir(env, "APPDATA", filepath.Join(env.Home(), "AppData", "Roaming"))
	low := filepath.Join(env.Home(), "AppData", "LocalLow")
	game := filepath.Join(low, "VRChat", "VRChat")
	const again = "再次遇到時會重新下載"
	vcc := []string{"CreatorCompanion.exe", "ALCOM.exe"}
	return &toolkit.Toolchain{
		ID: "vrchat", Name: "VRChat", Description: "遊戲快取、本機測試檔與 VCC 備份", Group: group,
		Busy: []string{"VRChat.exe"}, Processes: processes,
		Caches: []toolkit.Cache{
			{Title: "世界與角色快取", Path: vrchatCache(game), Risk: core.RiskDownload, Note: again},
			{Title: "圖片快取", Path: filepath.Join(game, "TextureCache-WindowsPlayer"), Risk: core.RiskDownload, Note: again},
			{Title: "圖片磁碟快取", Path: filepath.Join(game, "TextureDiskCache-WindowsPlayer"), Risk: core.RiskDownload, Note: again},
			{Title: "網路快取", Path: filepath.Join(game, "HTTPCache-WindowsPlayer"), Risk: core.RiskDownload, Note: again},
			{Title: "Unity 下載快取", Path: filepath.Join(low, "Unity", "VRChat_VRChat"), Risk: core.RiskDownload, Note: again},
			{Title: "本機測試角色", Path: filepath.Join(game, "Avatars"), Risk: core.RiskCaution, Note: "用 SDK 的 Build & Test 產生的角色，清掉後要重新建置"},
			{Title: "本機測試世界", Path: filepath.Join(game, "Worlds"), Risk: core.RiskCaution, Note: "用 SDK 的 Build & Test 產生的世界，清掉後要重新建置"},
			{Title: "VCC 專案備份", Path: filepath.Join(local, "VRChatCreatorCompanion", "ProjectBackups"), Risk: core.RiskCaution,
				Note: "這是你的專案備份，刪掉就無法還原", Busy: vcc},
			{Title: "VRCX 圖片快取", Path: filepath.Join(roaming, "VRCX", "ImageCache"), Risk: core.RiskDownload, Note: again, Busy: []string{"VRCX.exe"}},
		},
	}
}

func vrchatCache(game string) string {
	const name = "Cache-WindowsPlayer"
	var config struct {
		CacheDirectory string `json:"cache_directory"`
	}
	if data, err := os.ReadFile(filepath.Join(game, "config.json")); err == nil {
		if json.Unmarshal(data, &config) == nil && filepath.IsAbs(config.CacheDirectory) {
			return filepath.Join(config.CacheDirectory, name)
		}
	}
	return filepath.Join(game, name)
}

func VSCode(env core.Environment, processes core.ProcessLister) core.Plugin {
	local := toolkit.EnvDir(env, "LOCALAPPDATA", filepath.Join(env.Home(), "AppData", "Local"))
	roaming := toolkit.EnvDir(env, "APPDATA", filepath.Join(env.Home(), "AppData", "Roaming"))
	editors := []struct{ name, folder, exe string }{
		{"VS Code", "Code", "Code.exe"},
		{"VS Code Insiders", "Code - Insiders", "Code - Insiders.exe"},
		{"VSCodium", "VSCodium", "VSCodium.exe"},
		{"Cursor", "Cursor", "Cursor.exe"},
		{"Windsurf", "Windsurf", "Windsurf.exe"},
	}
	parts := []struct {
		title, path, note string
		risk              core.Risk
	}{
		{"擴充套件安裝檔", "CachedExtensionVSIXs", "擴充套件已經安裝好，只是保留的安裝檔", core.RiskDownload},
		{"程式碼快取", "CachedData", "下次啟動時會重新產生", core.RiskSafe},
		{"網頁快取", "Cache", "會重新產生", core.RiskSafe},
		{"網頁程式碼快取", "Code Cache", "會重新產生", core.RiskSafe},
		{"繪圖快取", "GPUCache", "會重新產生", core.RiskSafe},
		{"繪圖快取 (Graphite)", "DawnGraphiteCache", "會重新產生", core.RiskSafe},
		{"繪圖快取 (WebGPU)", "DawnWebGPUCache", "會重新產生", core.RiskSafe},
		{"Service Worker 程式", `Service Worker\ScriptCache`, "會重新產生", core.RiskSafe},
		{"Service Worker 快取", `Service Worker\CacheStorage`, "會重新產生", core.RiskSafe},
		{"記錄檔", "logs", "只是記錄檔", core.RiskSafe},
		{"當機報告", "Crashpad", "只是當機時留下的報告", core.RiskSafe},
	}
	var caches []toolkit.Cache
	for _, e := range editors {
		for _, p := range parts {
			caches = append(caches, toolkit.Cache{Title: e.name + " " + p.title, Path: filepath.Join(roaming, e.folder, p.path),
				Risk: p.risk, Note: p.note, Busy: []string{e.exe}})
		}
	}
	caches = append(caches, toolkit.Cache{Title: "C/C++ 擴充套件索引", Path: filepath.Join(local, "Microsoft", "vscode-cpptools"),
		Note: "開啟專案時會重新建立索引", Busy: []string{"Code.exe"}})
	return &toolkit.Toolchain{
		ID: "vscode", Name: "VS Code", Description: "編輯器快取，含 Cursor 等衍生版本", Group: group,
		Processes: processes, Caches: caches,
	}
}
