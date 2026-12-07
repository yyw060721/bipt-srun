//go:build windows

package main

import (
	"github.com/lxn/walk"
)

// buildTray 创建托盘图标与右键菜单。
func (a *App) buildTray() error {
	ni, err := walk.NewNotifyIcon(a.mw)
	if err != nil {
		return err
	}
	a.ni = ni

	if icon := a.icons[StateOffline]; icon != nil {
		_ = ni.SetIcon(icon)
	}
	_ = ni.SetToolTip(appName + " · 未连接")

	// 左键点击托盘图标 => 打开设置窗口
	ni.MouseUp().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton {
			a.showWindow()
		}
	})

	menu := ni.ContextMenu()

	a.actStatus = walk.NewAction()
	a.actStatus.SetText("状态：未连接")
	a.actStatus.SetEnabled(false)
	_ = menu.Actions().Add(a.actStatus)

	a.actLogin = walk.NewAction()
	a.actLogin.SetText("立即登录 / 重连")
	a.actLogin.Triggered().Attach(func() {
		a.logger.Printf("手动触发认证")
		a.kickNow(true)
	})
	_ = menu.Actions().Add(a.actLogin)

	a.actLogout = walk.NewAction()
	a.actLogout.SetText("注销下线")
	a.actLogout.SetEnabled(false)
	a.actLogout.Triggered().Attach(func() {
		go a.doLogout()
	})
	_ = menu.Actions().Add(a.actLogout)

	_ = menu.Actions().Add(walk.NewSeparatorAction())

	a.actSettings = walk.NewAction()
	a.actSettings.SetText("设置…")
	a.actSettings.Triggered().Attach(func() { a.showWindow() })
	_ = menu.Actions().Add(a.actSettings)

	a.actAutoStart = walk.NewAction()
	a.actAutoStart.SetText("开机自动启动（静默）")
	a.actAutoStart.SetCheckable(true)
	a.actAutoStart.SetChecked(IsAutoStartEnabled())
	a.actAutoStart.Triggered().Attach(func() {
		enable := !a.actAutoStart.Checked()
		if err := SetAutoStart(enable); err != nil {
			walk.MsgBox(a.mw, "设置失败", err.Error(), walk.MsgBoxIconError)
			return
		}
		a.actAutoStart.SetChecked(enable)
		if a.cbAutoStart != nil {
			a.cbAutoStart.SetChecked(enable)
		}
		if enable {
			a.logger.Printf("已开启开机静默启动")
		} else {
			a.logger.Printf("已关闭开机自启")
		}
	})
	_ = menu.Actions().Add(a.actAutoStart)

	_ = menu.Actions().Add(walk.NewSeparatorAction())

	a.actExit = walk.NewAction()
	a.actExit.SetText("退出")
	a.actExit.Triggered().Attach(func() { a.quit() })
	_ = menu.Actions().Add(a.actExit)

	return ni.SetVisible(true)
}
