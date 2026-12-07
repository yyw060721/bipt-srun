//go:build windows

package main

import (
	"os"
	"runtime"
	"strings"
	"syscall"

	"github.com/lxn/win"
)

func main() {
	// walk 的窗口必须固定在同一个 OS 线程上
	runtime.LockOSThread()
	// 声明 DPI 感知：避免 125%/150% 缩放下被系统整体拉伸而发虚
	setDPIAware()
	bootReset()
	bootf("main start args=%q", os.Args)

	silent := false
	for _, arg := range os.Args[1:] {
		switch strings.ToLower(strings.TrimLeft(arg, "-/")) {
		case "silent", "minimized", "tray", "autostart", "hide":
			silent = true
		case "version", "v":
			messageBox(appName+" v"+appVersion, win.MB_OK|win.MB_ICONINFORMATION)
			return
		}
	}

	app, err := NewApp()
	if err != nil {
		bootf("NewApp failed: %v", err)
		messageBox("初始化失败："+err.Error(), win.MB_OK|win.MB_ICONERROR)
		return
	}
	bootf("NewApp ok, silent=%v, configured=%v", silent, app.snapshot().Configured())

	// 首次运行（还没填账号）时始终显示窗口
	if !app.snapshot().Configured() {
		silent = false
	}

	if err := app.Run(silent); err != nil {
		bootf("Run failed: %v", err)
		messageBox("启动失败："+err.Error(), win.MB_OK|win.MB_ICONERROR)
	}
	bootf("main exit")
}

var procSetDPIAware = syscall.NewLazyDLL("user32.dll").NewProc("SetProcessDPIAware")

// setDPIAware 在创建任何窗口之前声明 DPI 感知。
func setDPIAware() {
	_, _, _ = procSetDPIAware.Call()
}

func messageBox(text string, flags uint32) {
	title, err := syscall.UTF16PtrFromString(appName)
	if err != nil {
		return
	}
	msg, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	win.MessageBox(0, msg, title, flags)
}
