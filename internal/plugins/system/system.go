package system

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

const group = "系統"

type folders struct{ local, low, roaming, programData, drive string }

func locate(env core.Environment) folders {
	appData := filepath.Join(env.Home(), "AppData")
	drive := env.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	return folders{
		local:       toolkit.EnvDir(env, "LOCALAPPDATA", filepath.Join(appData, "Local")),
		low:         filepath.Join(appData, "LocalLow"),
		roaming:     toolkit.EnvDir(env, "APPDATA", filepath.Join(appData, "Roaming")),
		programData: toolkit.EnvDir(env, "ProgramData", `C:\ProgramData`),
		drive:       drive + `\`,
	}
}

// Graphics 逐檔清理，因為執行中的程式會鎖住它正在使用的著色器快取。
func Graphics(env core.Environment) core.Plugin {
	at := locate(env)
	const shader = "遊戲和程式下次啟動時會重新編譯，第一次會比較慢"
	const driver = "已下載的驅動程式安裝檔，需要時會重新下載"
	nvidia := filepath.Join(at.programData, "NVIDIA Corporation")
	caches := []toolkit.Cache{
		{Title: "DirectX 著色器快取", Path: filepath.Join(at.local, "D3DSCache"), Note: shader},
		{Title: "NVIDIA DirectX 快取", Path: filepath.Join(at.local, "NVIDIA", "DXCache"), Note: shader},
		{Title: "NVIDIA DirectX 快取 (低權限程式)", Path: filepath.Join(at.low, "NVIDIA", "DXCache"), Note: shader},
		{Title: "NVIDIA DirectX 快取 (依驅動版本)", Path: filepath.Join(at.low, "NVIDIA", "PerDriverVersion", "DXCache"), Note: shader},
		{Title: "NVIDIA OpenGL / Vulkan 快取", Path: filepath.Join(at.local, "NVIDIA", "GLCache"), Note: shader},
		{Title: "NVIDIA OptiX 快取", Path: filepath.Join(at.local, "NVIDIA", "OptixCache"), Note: shader},
		{Title: "NVIDIA CUDA 快取", Path: filepath.Join(at.roaming, "NVIDIA", "ComputeCache"), Note: shader},
		{Title: "NVIDIA 舊版快取", Path: filepath.Join(nvidia, "NV_Cache"), Note: shader},
		{Title: "NVIDIA App 更新檔", Path: filepath.Join(nvidia, "NVIDIA app", "UpdateFramework", "ota-artifacts"), Risk: core.RiskDownload, Note: driver},
		{Title: "GeForce Experience 更新檔", Path: filepath.Join(nvidia, "Downloader"), Risk: core.RiskDownload, Note: driver},
		{Title: "NVIDIA 驅動程式解壓縮檔", Path: filepath.Join(at.drive, "NVIDIA", "DisplayDriver"), Risk: core.RiskDownload, Note: driver},
		{Title: "Intel 著色器快取", Path: filepath.Join(at.low, "Intel", "ShaderCache"), Note: shader},
	}
	for _, name := range []string{"DxCache", "DxcCache", "Dx9Cache", "OglCache", "GLCache", "VkCache"} {
		caches = append(caches,
			toolkit.Cache{Title: "AMD " + name, Path: filepath.Join(at.local, "AMD", name), Note: shader},
			toolkit.Cache{Title: "AMD " + name + " (低權限程式)", Path: filepath.Join(at.low, "AMD", name), Note: shader})
	}
	for i := range caches {
		caches[i].Parts = toolkit.Everything
	}
	return &toolkit.Toolchain{ID: "graphics", Name: "顯示卡快取", Description: "著色器快取與驅動程式安裝檔", Group: group, Caches: caches}
}

var updaterFile = regexp.MustCompile(`(?i)^(installer\.exe|package\.7z|pending|current\.blockmap|update-info\.json|release-notes\.json|\..+\.update-\d+)$`)

func Updates(env core.Environment) core.Plugin {
	at := locate(env)
	return &toolkit.Toolchain{
		ID: "updates", Name: "程式更新殘留", Description: "自動更新留下的安裝檔", Group: group,
		Find: func() []toolkit.Cache {
			matches, _ := filepath.Glob(filepath.Join(at.local, "*-updater"))
			var out []toolkit.Cache
			for _, path := range matches {
				entries, err := os.ReadDir(path)
				if err != nil {
					continue
				}
				d := core.NewDir(path, entries)
				if !d.HasAnyFile("installer.exe", "package.7z") && !d.HasFolder("pending") {
					continue
				}
				var foreign []string
				for _, e := range entries {
					if !updaterFile.MatchString(e.Name()) {
						foreign = append(foreign, e.Name())
					}
				}
				c := core.Candidate{Risk: core.RiskDownload, Note: "程式本身不受影響，下次更新時會下載完整的安裝檔"}
				toolkit.MarkForeign(&c, foreign)
				out = append(out, toolkit.Cache{Title: strings.TrimSuffix(filepath.Base(path), "-updater"), Path: path, Risk: c.Risk, Note: c.Note})
			}
			return out
		},
	}
}

const tempIdleDays = 7

func Windows(env core.Environment) core.Plugin {
	at := locate(env)
	reports := filepath.Join(at.local, "Microsoft", "Windows", "WER")
	const report = "程式當機時留下的紀錄，只有回報或除錯時才需要"
	// 開機後才出現的檔案可能屬於還在執行的程式，不論多久都保留。
	cutoff := func() time.Time {
		limit := time.Now().AddDate(0, 0, -tempIdleDays)
		if boot := env.BootTime(); boot.Before(limit) {
			return boot
		}
		return limit
	}
	return &toolkit.Toolchain{
		ID: "windows", Name: "暫存與當機報告", Description: "閒置的暫存檔與當機傾印", Group: group,
		Caches: []toolkit.Cache{
			{Title: "暫存檔", Path: filepath.Join(at.local, "Temp"), Risk: core.RiskCaution, Parts: toolkit.Idle(cutoff),
				Note: "只清理超過 7 天沒有變動、而且這次開機前就存在的部分"},
			{Title: "當機傾印", Path: filepath.Join(at.local, "CrashDumps"), Parts: toolkit.Everything, Note: report},
			{Title: "已送出的錯誤報告", Path: filepath.Join(reports, "ReportArchive"), Parts: toolkit.Everything, Note: report},
			{Title: "待送出的錯誤報告", Path: filepath.Join(reports, "ReportQueue"), Parts: toolkit.Everything, Note: report},
		},
	}
}
