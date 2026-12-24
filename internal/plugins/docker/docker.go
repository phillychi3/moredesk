package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

type Reporter struct {
	env      core.Environment
	commands core.CommandRunner
}

func New(env core.Environment, commands core.CommandRunner) *Reporter {
	return &Reporter{env: env, commands: commands}
}

func (*Reporter) Info() core.Info {
	return core.Info{ID: "docker", Name: "Docker", Description: "映像、容器、磁碟區與建置快取", Group: "空間檢查"}
}

func (r *Reporter) Report(ctx context.Context) (core.Report, error) {
	var rep core.Report
	disks := r.disks()
	for _, d := range disks {
		rep.Rows = append(rep.Rows, core.ReportRow{Name: "虛擬磁碟檔", Detail: d.path, Bytes: d.size, Reclaimable: -1})
		rep.Total += d.size
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := r.commands.Run(ctx, "docker", "system", "df", "--format", "json")
	if err != nil {
		if len(disks) == 0 {
			rep.Summary = "沒有找到 Docker 的資料，或 Docker 沒有安裝。"
			return rep, nil
		}
		rep.Summary = "Docker 目前沒有執行，只能看到虛擬磁碟檔的大小。啟動 Docker Desktop 後再檢查一次，就能看到各項用量。"
		return rep, nil
	}
	rows, err := parseUsage(out)
	if err != nil {
		return rep, err
	}
	rep.Rows = append(rep.Rows, rows...)
	if len(disks) == 0 {
		for _, row := range rows {
			rep.Total += row.Bytes
		}
	}
	rep.Summary = "以下是 Docker 回報的用量。這裡只檢查，不會刪除；需要清理時可以自行執行下面的指令。"
	rep.Advice = []core.Advice{
		{Text: "清除建置快取", Command: "docker builder prune"},
		{Text: "清除沒有名稱的映像", Command: "docker image prune"},
		{Text: "清除所有沒有容器在用的映像，之後需要重新下載", Command: "docker image prune -a"},
	}
	if len(disks) > 0 {
		rep.Advice = append(rep.Advice, core.Advice{Text: "清除之後虛擬磁碟檔不一定會立刻縮小。磁碟區可能存有資料庫等資料，刪除前請先確認。"})
	}
	return rep, nil
}

type disk struct {
	path string
	size int64
}

func (r *Reporter) disks() []disk {
	local := toolkit.EnvDir(r.env, "LOCALAPPDATA", filepath.Join(r.env.Home(), "AppData", "Local"))
	roots := []string{filepath.Join(local, "Docker", "wsl")}
	if custom := r.customDir(); custom != "" {
		roots = append(roots, custom, filepath.Join(custom, "DockerDesktopWSL"))
	}
	var out []disk
	seen := map[string]bool{}
	for _, root := range roots {
		for _, name := range []string{`disk\docker_data.vhdx`, `data\ext4.vhdx`, `main\ext4.vhdx`, `distro\ext4.vhdx`} {
			path := filepath.Join(root, name)
			if info, err := os.Stat(path); err == nil && !seen[strings.ToLower(path)] {
				seen[strings.ToLower(path)] = true
				out = append(out, disk{path, info.Size()})
			}
		}
	}
	return out
}

func (r *Reporter) customDir() string {
	roaming := toolkit.EnvDir(r.env, "APPDATA", filepath.Join(r.env.Home(), "AppData", "Roaming"))
	data, err := os.ReadFile(filepath.Join(roaming, "Docker", "settings-store.json"))
	if err != nil {
		return ""
	}
	var s struct{ CustomWslDistroDir string }
	if json.Unmarshal(data, &s) != nil || !filepath.IsAbs(s.CustomWslDistroDir) {
		return ""
	}
	return s.CustomWslDistroDir
}

var typeNames = map[string]string{
	"Images": "映像", "Containers": "容器", "Local Volumes": "磁碟區", "Build Cache": "建置快取",
}

func parseUsage(out []byte) ([]core.ReportRow, error) {
	var rows []core.ReportRow
	for s := bufio.NewScanner(bytes.NewReader(out)); s.Scan(); {
		if len(bytes.TrimSpace(s.Bytes())) == 0 {
			continue
		}
		var v struct{ Type, TotalCount, Active, Size, Reclaimable string }
		if err := json.Unmarshal(s.Bytes(), &v); err != nil {
			return nil, fmt.Errorf("看不懂 docker 的輸出：%w", err)
		}
		size, err := parseSize(v.Size)
		if err != nil {
			return nil, err
		}
		reclaimable, err := parseSize(v.Reclaimable)
		if err != nil {
			return nil, err
		}
		name := typeNames[v.Type]
		if name == "" {
			name = v.Type
		}
		rows = append(rows, core.ReportRow{Name: name, Detail: fmt.Sprintf("共 %s 個，使用中 %s 個", v.TotalCount, v.Active),
			Bytes: size, Reclaimable: reclaimable})
	}
	return rows, nil
}

func parseSize(s string) (int64, error) {
	s, _, _ = strings.Cut(s, " ")
	for _, u := range []struct {
		suffix string
		scale  float64
	}{{"TB", 1e12}, {"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"B", 1}} {
		if n, ok := strings.CutSuffix(s, u.suffix); ok {
			v, err := strconv.ParseFloat(n, 64)
			if err != nil {
				return 0, fmt.Errorf("看不懂 docker 回報的大小：%q", s)
			}
			return int64(v * u.scale), nil
		}
	}
	return 0, fmt.Errorf("看不懂 docker 回報的大小：%q", s)
}
