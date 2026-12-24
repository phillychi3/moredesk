package view

import (
	"fmt"
	"strings"
	"time"
)

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	v, i := float64(n)/unit, 0
	units := []string{"KB", "MB", "GB", "TB"}
	for v >= unit && i < len(units)-1 {
		v /= unit
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func formatAge(t, now time.Time) string {
	switch days := int(now.Sub(t).Hours() / 24); {
	case t.IsZero():
		return ""
	case days <= 0:
		return "今天使用過"
	case days < 60:
		return fmt.Sprintf("%d 天前使用", days)
	case days < 730:
		return fmt.Sprintf("%d 個月前使用", days/30)
	default:
		return fmt.Sprintf("%d 年前使用", days/365)
	}
}

func shortPath(path, home string) string {
	if strings.EqualFold(path, home) {
		return "~"
	}
	if len(path) > len(home) && strings.EqualFold(path[:len(home)], home) && path[len(home)] == '\\' {
		return "~" + path[len(home):]
	}
	return path
}
