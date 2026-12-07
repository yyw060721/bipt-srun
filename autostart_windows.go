//go:build windows

package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue   = "BIPTSrun"
)

func executablePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}

// autoStartCommand 返回写入注册表 Run 键的命令行（静默启动）。
func autoStartCommand() string {
	return `"` + executablePath() + `" --silent`
}

// IsAutoStartEnabled 读取 HKCU Run 键判断是否已设置开机自启。
func IsAutoStartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runValue)
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(v), "biptsrun")
}

// SetAutoStart 启用 / 关闭开机自启（写 HKCU，无需管理员权限）。
func SetAutoStart(enable bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if enable {
		return k.SetStringValue(runValue, autoStartCommand())
	}
	if err := k.DeleteValue(runValue); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}
