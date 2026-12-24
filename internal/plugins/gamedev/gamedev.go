package gamedev

import (
	"path/filepath"
	"slices"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

const group = "遊戲開發"

func Unity(env core.Environment, processes core.ProcessLister) core.Plugin {
	local := toolkit.EnvDir(env, "LOCALAPPDATA", filepath.Join(env.Home(), "AppData", "Local"))
	roaming := toolkit.EnvDir(env, "APPDATA", filepath.Join(env.Home(), "AppData", "Roaming"))
	low := filepath.Join(env.Home(), "AppData", "LocalLow")
	return &toolkit.Toolchain{
		ID: "unity", Name: "Unity", Description: "專案的 Library、Temp 與全域快取", Group: group,
		Busy: []string{"Unity.exe"}, Processes: processes,
		Rules: []toolkit.Rule{unityProject},
		Caches: []toolkit.Cache{
			{Title: "Unity 套件快取", Path: filepath.Join(local, "Unity", "cache"), Risk: core.RiskDownload, Note: "開啟專案時會重新下載套件"},
			{Title: "Unity 編譯快取", Path: filepath.Join(local, "Unity", "Caches"), Note: "會重新產生"},
			{Title: "Unity 光照快取", Path: filepath.Join(low, "Unity", "Caches", "GiCache"), Note: "下次烘焙光照時會重新計算"},
			{Title: "Asset Store 下載檔", Path: filepath.Join(roaming, "Unity", "Asset Store-5.x"), Risk: core.RiskCaution,
				Note: "買過的素材可以重新下載，但已下架的可能拿不回來"},
		},
	}
}

func unityProject(d core.Dir) []core.Candidate {
	if !d.HasFolder("Assets") || !d.HasFolder("ProjectSettings") ||
		!toolkit.Exists(filepath.Join(d.Path, "ProjectSettings", "ProjectVersion.txt")) {
		return nil
	}
	var out []core.Candidate
	add := func(name string, risk core.Risk, note string) {
		if d.HasFolder(name) {
			out = append(out, core.Candidate{Title: toolkit.ProjectName(d.Path), Path: filepath.Join(d.Path, name), Risk: risk, Note: note})
		}
	}
	add("Library", core.RiskDownload, "下次開啟專案會重新匯入所有素材，可能要很久，套件也會重新下載")
	add("Temp", core.RiskSafe, "Unity 開啟時才需要的暫存檔")
	add("Obj", core.RiskSafe, "會重新產生")
	add("Logs", core.RiskSafe, "只是記錄檔")
	return out
}

func Unreal(env core.Environment, processes core.ProcessLister) core.Plugin {
	local := toolkit.EnvDir(env, "LOCALAPPDATA", filepath.Join(env.Home(), "AppData", "Local"))
	engine := filepath.Join(local, "UnrealEngine")
	programData := toolkit.EnvDir(env, "ProgramData", `C:\ProgramData`)
	project := []string{"*.uproject"}
	const rebuild = "下次開啟專案或編譯時會重新產生，可能要很久"
	return &toolkit.Toolchain{
		ID: "unreal", Name: "Unreal Engine", Description: "Intermediate、DerivedDataCache 與打包暫存", Group: group,
		Busy: []string{"UnrealEditor.exe", "UE4Editor.exe", "zenserver.exe"}, Processes: processes,
		Rules: slices.Concat(
			toolkit.Folders(toolkit.Folder{Beside: []string{"*.uproject", "*.uplugin"}, Note: rebuild}, "Intermediate"),
			toolkit.Folders(toolkit.Folder{Beside: project, Note: rebuild}, "DerivedDataCache"),
			// Saved 裡有自動存檔、設定與截圖，只列出確定是產物的子資料夾。
			toolkit.Folders(toolkit.Folder{Beside: project, Note: "下次打包時會重新產生"},
				"Saved/Cooked", "Saved/StagedBuilds", "Saved/ShaderDebugInfo", "Saved/Shaders"),
			toolkit.Folders(toolkit.Folder{Beside: project, Note: "只是記錄檔"}, "Saved/Logs", "Saved/Crashes"),
		),
		Find: func() []toolkit.Cache {
			return toolkit.Glob(toolkit.Cache{Title: "衍生資料快取", Note: rebuild}, engine, `*\DerivedDataCache`)
		},
		Caches: []toolkit.Cache{
			{Title: "Zen 衍生資料快取", Path: filepath.Join(engine, "Common", "Zen", "Data"), Note: rebuild},
			{Title: "Epic 商城下載檔", Path: filepath.Join(programData, "Epic", "EpicGamesLauncher", "VaultCache"), Risk: core.RiskCaution,
				Note: "買過的素材可以重新下載，但已下架的可能拿不回來"},
		},
	}
}
