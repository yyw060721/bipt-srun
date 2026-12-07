//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// 启动诊断日志：记录界面初始化各阶段与窗口显隐变化，便于排查现场问题。
var (
	bootMu   sync.Mutex
	bootFile = ""
)

func bootReset() {
	bootFile = filepath.Join(appDir(), "boot.log")
	_ = os.WriteFile(bootFile,
		[]byte(time.Now().Format("2006-01-02 15:04:05")+" ===== start =====\r\n"), 0o644)
}

func bootf(format string, args ...any) {
	if bootFile == "" {
		return
	}
	bootMu.Lock()
	defer bootMu.Unlock()
	f, err := os.OpenFile(bootFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s  %s\r\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}

func bootStack() string {
	buf := make([]byte, 1<<14)
	n := runtime.Stack(buf, false)
	return string(buf[:n])
}
