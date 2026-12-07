//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"github.com/lxn/win"

	"biptsrun/srun"
)

// uiScale 是当前系统 DPI 相对 96 的比例；布局尺寸统一乘上它，
// 这样在 125% / 150% 缩放的 Windows 上控件既清晰又不被裁切。
var uiScale = 1.0

// px 把设计尺寸换算成当前 DPI 下的像素。
func px(v int) int {
	if v == 0 || uiScale <= 0 {
		return v
	}
	return int(float64(v)*uiScale + 0.5)
}

// sz 生成按 DPI 缩放过的尺寸。
func sz(w, h int) declarative.Size {
	return declarative.Size{Width: px(w), Height: px(h)}
}

// detectScale 读取系统 DPI。
func detectScale() float64 {
	hdc := win.GetDC(0)
	if hdc == 0 {
		return 1.0
	}
	defer win.ReleaseDC(0, hdc)
	dpi := int(win.GetDeviceCaps(hdc, win.LOGPIXELSX))
	if dpi < 96 {
		dpi = 96
	}
	return float64(dpi) / 96.0
}

// loadIcons 释放并加载内嵌图标。
func (a *App) loadIcons() error {
	paths, err := extractAssets()
	if err != nil {
		return err
	}
	load := func(name string) *walk.Icon {
		if p, ok := paths[name]; ok {
			if ic, err := walk.NewIconFromFile(p); err == nil {
				return ic
			}
		}
		return nil
	}
	a.appIcon = load("app.ico")
	a.icons[StateOnline] = load("tray_online.ico")
	a.icons[StateOffline] = load("tray_offline.ico")
	a.icons[StateConnecting] = load("tray_connecting.ico")
	a.icons[StateError] = load("tray_error.ico")
	if a.appIcon == nil && a.icons[StateOffline] == nil {
		return fmt.Errorf("图标资源加载失败")
	}
	return nil
}

func (a *App) buildUI(silent bool) error {
	if err := a.loadIcons(); err != nil {
		return err
	}

	uiScale = detectScale()
	bootf("ui: dpi scale=%.3f", uiScale)

	ips := append([]string{"自动识别"}, srun.LocalIPv4s()...)

	// 一行 = 固定宽度标签 + 自适应控件
	row := func(label string, w declarative.Widget) declarative.Composite {
		return declarative.Composite{
			Layout: declarative.HBox{},
			Children: []declarative.Widget{
				declarative.Label{Text: label, MinSize: sz(84, 0), Alignment: declarative.AlignHNearVCenter},
				w,
			},
		}
	}
	// 让控件保持自身宽度、右侧留白
	narrow := func(w declarative.Widget) declarative.Composite {
		return declarative.Composite{
			Layout:   declarative.HBox{},
			Children: []declarative.Widget{w, declarative.HSpacer{}},
		}
	}

	var mw *walk.MainWindow
	window := declarative.MainWindow{
		AssignTo: &mw,
		Title:    fmt.Sprintf("%s v%s", appName, appVersion),
		Size:     sz(600, 680),
		MinSize:  sz(560, 620),
		Layout:   declarative.VBox{},
		Children: []declarative.Widget{
			declarative.GroupBox{
				Title:  "账号",
				Layout: declarative.VBox{},
				Children: []declarative.Widget{
					row("用户名", declarative.LineEdit{AssignTo: &a.leUser, MinSize: sz(300, 0)}),
					row("密码", declarative.LineEdit{AssignTo: &a.lePass, PasswordMode: true, MinSize: sz(300, 0)}),
				},
			},
			declarative.GroupBox{
				Title:  "认证网关",
				Layout: declarative.VBox{},
				Children: []declarative.Widget{
					row("服务器地址", declarative.LineEdit{AssignTo: &a.leServer, MinSize: sz(300, 0)}),
					row("本机 IP", declarative.ComboBox{AssignTo: &a.cmbIP, Model: ips, CurrentIndex: 0,
						MinSize: sz(300, 0)}),
					row("ac_id", narrow(declarative.NumberEdit{AssignTo: &a.neAcid,
						MinValue: 0, MaxValue: 9999, MinSize: sz(100, 0)})),
				},
			},
			declarative.GroupBox{
				Title:  "运行",
				Layout: declarative.VBox{},
				Children: []declarative.Widget{
					declarative.CheckBox{AssignTo: &a.cbAutoStart, Text: "开机自动启动（静默到托盘）",
						Alignment: declarative.AlignHNearVCenter},
					declarative.Composite{
						Layout: declarative.HBox{},
						Children: []declarative.Widget{
							declarative.CheckBox{AssignTo: &a.cbReconn, Text: "断线自动重连",
								Alignment: declarative.AlignHNearVCenter},
							declarative.CheckBox{AssignTo: &a.cbNotify, Text: "状态变化时弹出通知",
								Alignment: declarative.AlignHNearVCenter},
							declarative.HSpacer{},
						},
					},
					row("检测间隔（秒）", narrow(declarative.NumberEdit{AssignTo: &a.neInterval,
						MinValue: 5, MaxValue: 600, MinSize: sz(100, 0)})),
				},
			},
			declarative.Composite{
				Layout: declarative.HBox{},
				Children: []declarative.Widget{
					declarative.PushButton{Text: "保存并登录", OnClicked: func() { a.onSaveAndLogin() }},
					declarative.PushButton{Text: "测试连接", OnClicked: func() { a.onTest() }},
					declarative.PushButton{Text: "打开日志", OnClicked: func() { a.onOpenLog() }},
					declarative.PushButton{Text: "关于", OnClicked: func() { a.onAbout() }},
					declarative.HSpacer{},
				},
			},
			declarative.Label{AssignTo: &a.lblStatus, Text: "状态：未连接", Alignment: declarative.AlignHNearVCenter},
			declarative.TextEdit{
				AssignTo: &a.teLog,
				ReadOnly: true,
				VScroll:  true,
				MinSize:  sz(0, 80),
			},
		},
	}

	if err := window.Create(); err != nil {
		bootf("ui: window.Create error: %v", err)
		return err
	}
	a.mw = mw
	bootf("ui: window created, visible=%v", mw.Visible())
	if a.appIcon != nil {
		_ = mw.SetIcon(a.appIcon)
	}

	// 诊断：显隐变化只记一行（排障时有用，不刷屏）
	mw.VisibleChanged().Attach(func() {
		bootf("ui: VisibleChanged -> %v", mw.Visible())
	})
	walk.App().Panicking().Attach(func(err error) {
		bootf("ui: PANIC %v\n%s", err, bootStack())
	})

	// 关闭窗口 => 收缩到托盘
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		bootf("ui: Closing reason=%v", reason)
		if reason == walk.CloseReasonUnknown || reason == walk.CloseReasonUser {
			*canceled = true
			mw.SetVisible(false)
		}
	})

	bootf("ui: building tray")
	if err := a.buildTray(); err != nil {
		bootf("ui: buildTray error: %v", err)
		return err
	}
	bootf("ui: tray ok")

	a.teLog.SetMaxLength(0)
	a.loadConfigToUI()
	a.teLog.SetText(a.logger.Snapshot())
	a.logger.SetSink(func(line string) {
		a.sync(func() { a.appendLog(line) })
	})
	a.refreshUI()

	if silent {
		bootf("ui: silent mode, hide window")
		mw.SetVisible(false)
	} else {
		bootf("ui: show window")
		mw.Show()
		mw.Activate()
	}
	bootf("ui: window size=%v", mw.Size())
	if cb := mw.ClientBounds(); true {
		bootf("ui: client bounds=%v", cb)
	}
	bootf("ui: bounds user=%v pass=%v server=%v acid=%v log=%v lbl=%v",
		a.leUser.Bounds(), a.lePass.Bounds(), a.leServer.Bounds(), a.neAcid.Bounds(),
		a.teLog.Bounds(), a.lblStatus.Bounds())
	bootf("ui: buildUI finished, visible=%v", mw.Visible())
	return nil
}

// loadConfigToUI 把配置回填到控件。
func (a *App) loadConfigToUI() {
	cfg := a.snapshot()
	a.leServer.SetText(cfg.Server)
	a.leUser.SetText(cfg.Username)
	a.lePass.SetText(cfg.Password())
	a.neAcid.SetValue(float64(cfg.AcID))
	a.neInterval.SetValue(float64(cfg.CheckInterval))
	a.cbReconn.SetChecked(cfg.AutoReconnect)
	a.cbNotify.SetChecked(cfg.Notify)
	a.cbAutoStart.SetChecked(IsAutoStartEnabled())
	if cfg.IP != "" {
		model, _ := a.cmbIP.Model().([]string)
		for i, ip := range model {
			if ip == cfg.IP {
				a.cmbIP.SetCurrentIndex(i)
				break
			}
		}
	}
}

func (a *App) appendLog(line string) {
	if a.teLog == nil {
		return
	}
	if a.teLog.TextLength() > 150000 {
		a.teLog.SetText("")
	}
	a.teLog.AppendText(line + "\r\n")
	end := a.teLog.TextLength()
	a.teLog.SetTextSelection(end, end)
	a.teLog.ScrollToCaret()
}

func (a *App) refreshUI() {
	a.mu.Lock()
	st, txt := a.state, a.stateText
	a.mu.Unlock()

	if a.ni != nil {
		if icon := a.icons[st]; icon != nil {
			_ = a.ni.SetIcon(icon)
		}
		tip := fmt.Sprintf("%s · %s", appName, st.String())
		if txt != "" {
			tip += "\r\n" + txt
		}
		_ = a.ni.SetToolTip(tip)
	}
	if a.actStatus != nil {
		a.actStatus.SetText(fmt.Sprintf("状态：%s（%s）", st.String(), truncate(txt, 26)))
	}
	if a.actLogout != nil {
		a.actLogout.SetEnabled(st == StateOnline)
	}
	if a.lblStatus != nil {
		a.lblStatus.SetText(fmt.Sprintf("状态：%s　%s", st.String(), txt))
	}
}

func (a *App) onSaveAndLogin() {
	cfg := a.snapshot()
	cfg.Server = strings.TrimSpace(a.leServer.Text())
	cfg.Username = strings.TrimSpace(a.leUser.Text())
	cfg.AcID = int(a.neAcid.Value())
	cfg.CheckInterval = int(a.neInterval.Value())
	cfg.AutoReconnect = a.cbReconn.Checked()
	cfg.Notify = a.cbNotify.Checked()
	if idx := a.cmbIP.CurrentIndex(); idx <= 0 {
		cfg.IP = ""
	} else if model, ok := a.cmbIP.Model().([]string); ok && idx < len(model) {
		cfg.IP = model[idx]
	} else {
		cfg.IP = ""
	}
	if pw := a.lePass.Text(); pw != "" {
		cfg.SetPassword(pw)
	}

	if cfg.Username == "" {
		walk.MsgBox(a.mw, "缺少信息", "请填写用户名（学号）。", walk.MsgBoxIconWarning)
		return
	}
	if cfg.Password() == "" {
		walk.MsgBox(a.mw, "缺少信息", "请填写密码。", walk.MsgBoxIconWarning)
		return
	}
	if err := a.applyConfig(cfg); err != nil {
		walk.MsgBox(a.mw, "保存失败", err.Error(), walk.MsgBoxIconError)
		return
	}
	if auto := a.cbAutoStart.Checked(); auto != IsAutoStartEnabled() {
		if err := SetAutoStart(auto); err != nil {
			a.logger.Printf("设置开机自启失败：%v", err)
		}
	}
	a.logger.Printf("配置已保存：%s @ %s（ac_id=%d，IP=%s）",
		cfg.Username, cfg.Server, cfg.AcID, orAuto(cfg.IP))
	a.kickNow(true)
}

func (a *App) onTest() {
	server := strings.TrimSpace(a.leServer.Text())
	a.logger.Printf("开始测试认证服务器 %s …", server)
	go func() {
		client := srun.New(srun.Options{
			Server:     server,
			Username:   "probe",
			Password:   "probe",
			AcID:       0,
			RetryTimes: 1,
			Timeout:    10 * time.Second,
		})
		acid, ver, err := client.ProbeServer()
		if err != nil {
			a.logger.Printf("测试失败：%v", err)
			a.sync(func() {
				walk.MsgBox(a.mw, "测试结果",
					"无法连接认证服务器：\n"+err.Error()+
						"\n\n请确认已连接校园网（有线 / 无线），或检查服务器地址。",
					walk.MsgBoxIconError)
			})
			return
		}
		online := srun.Probe(6 * time.Second)
		msg := fmt.Sprintf("认证服务器可达。\n\n识别到的 ac_id：%d\n服务器版本：%s\n当前网络：%s",
			acid, orDash(ver), netText(online))
		a.logger.Printf("测试通过：ac_id=%d，版本=%s，在线=%v", acid, ver, online)
		a.sync(func() {
			walk.MsgBox(a.mw, "测试结果", msg, walk.MsgBoxIconInformation)
		})
	}()
}

func (a *App) onOpenLog() {
	dir := filepath.Join(appDir(), "logs")
	_ = os.MkdirAll(dir, 0o755)
	_ = exec.Command("explorer.exe", dir).Start()
}

func (a *App) onAbout() {
	msg := fmt.Sprintf("%s v%s\n\n"+
		"适用于北京石油化工学院（BIPT）深澜认证网关 %s 的图形化登录客户端。\n\n"+
		"功能：托盘常驻、开机静默启动、断线自动重连、密码本机加密保存。\n"+
		"协议实现移植自 zu1k/srun（GPL-3.0）。\n\n"+
		"配置文件：%s", appName, appVersion, srun.DefaultServer, a.cfgPath)
	walk.MsgBox(a.mw, "关于", msg, walk.MsgBoxIconInformation)
}

func orAuto(ip string) string {
	if ip == "" {
		return "自动识别"
	}
	return ip
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func netText(online bool) string {
	if online {
		return "可正常上网"
	}
	return "需要认证"
}
