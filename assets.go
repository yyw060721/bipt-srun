package main

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed assets/*.ico
var assetsFS embed.FS

// extractAssets 把内嵌图标释放到数据目录，返回 名称 -> 路径。
func extractAssets() (map[string]string, error) {
	dir := filepath.Join(appDir(), "icons")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(assetsFS, "assets")
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := assetsFS.ReadFile("assets/" + e.Name())
		if err != nil {
			continue
		}
		dst := filepath.Join(dir, e.Name())
		// 已存在且大小一致则跳过写入
		if info, err := os.Stat(dst); err == nil && info.Size() == int64(len(data)) {
			out[e.Name()] = dst
			continue
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			continue
		}
		out[e.Name()] = dst
	}
	return out, nil
}
