//go:build windows

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"biptsrun/srun"
)

const (
	appName    = "BIPT 校园网助手"
	appVersion = "1.0.0"
)

// State 表示当前联网 / 认证状态。
type State int

const (
	StateUnknown State = iota
	StateOffline
	StateConnecting
	StateOnline
	StateError
)

func (s State) String() string {
	switch s {
	case StateOnline:
		return "已连接"
	case StateConnecting:
		return "认证中"
	case StateError:
		return "异常"
	case StateOffline:
		return "未连接"
	default:
		return "未知"
	}
}

// App 是程序主体：持有配置、界面句柄与后台监控循环。
type App struct {
	mu        sync.Mutex
	cfg       *Config
	cfgPath   string
	state     State
	stateText string
	failCount int

	stop     chan struct{}
	stopOnce sync.Once
	kick     chan kickSignal

	logger   *Logger
	listener net.Listener
	running  int32

	// 界面
	mw      *walk.MainWindow
	ni      *walk.NotifyIcon
	appIcon *walk.Icon
	icons   map[State]*walk.Icon

	leServer, leUser, lePass        *walk.LineEdit
	cmbIP                           *walk.ComboBox
	neAcid, neInterval              *walk.NumberEdit
	cbAutoStart, cbReconn, cbNotify *walk.CheckBox
	lblStatus                       *walk.Label
	teLog                           *walk.TextEdit

	actStatus, actLogin, actLogout, actSettings, actAutoStart, actExit *walk.Action
}

// NewApp 载入配置并初始化日志。
func NewApp() (*App, error) {
	dir := appDir()
	logDir := filepath.Join(dir, "logs")
	_ = os.MkdirAll(logDir, 0o755)
	a := &App{
		cfgPath: configPath(),
		stop:    make(chan struct{}),
		kick:    make(chan kickSignal, 1),
		icons:   make(map[State]*walk.Icon),
		logger:  NewLogger(logDir),
	}
	cfg, err := loadConfig(a.cfgPath)
	a.cfg = cfg
	if err != nil {
		a.logger.Printf("配置文件读取异常，已使用默认配置：%v", err)
	}
	return a, nil
}

// Run 启动界面、托盘与后台监控。
func (a *App) Run(silent bool) error {
	bootf("Run: buildUI begin (silent=%v)", silent)
	if err := a.buildUI(silent); err != nil {
		bootf("Run: buildUI error: %v", err)
		return err
	}
	bootf("Run: buildUI ok, visible=%v", a.mw.Visible())

	ln, ok := acquireInstance(silent)
	bootf("Run: acquireInstance ok=%v", ok)
	if !ok {
		// 已有实例在运行，通知它显示窗口后退出
		return nil
	}
	a.listener = ln
	go a.serveIPC(ln)

	a.logger.Printf("启动 %s v%s，配置文件：%s", appName, appVersion, a.cfgPath)
	go a.monitor()
	bootf("Run: enter message loop, visible=%v", a.mw.Visible())
	a.mw.Run()
	bootf("Run: message loop exited")
	a.shutdown()
	return nil
}

func (a *App) shutdown() {
	a.stopOnce.Do(func() { close(a.stop) })
	if a.listener != nil {
		_ = a.listener.Close()
	}
	if a.ni != nil {
		_ = a.ni.Dispose()
	}
	a.logger.Close()
}

func (a *App) quit() {
	a.shutdown()
	walk.App().Exit(0)
}

// snapshot 返回配置副本。
func (a *App) snapshot() *Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.clone()
}

// applyConfig 保存并生效新配置。
func (a *App) applyConfig(cfg *Config) error {
	cfg.normalize()
	a.mu.Lock()
	a.cfg = cfg
	a.mu.Unlock()
	if err := saveConfig(a.cfgPath, cfg); err != nil {
		return err
	}
	return nil
}

func (a *App) currentState() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

// setState 更新状态、写日志、刷新界面，必要时弹通知。
func (a *App) setState(s State, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)

	a.mu.Lock()
	prev := a.state
	prevText := a.stateText
	a.state, a.stateText = s, msg
	a.mu.Unlock()

	changed := prev != s
	if changed || prevText != msg {
		a.logger.Printf("[%s] %s", s, msg)
	}
	a.sync(func() { a.refreshUI() })
	if !changed {
		return
	}

	cfg := a.snapshot()
	if !cfg.Notify || a.ni == nil {
		return
	}
	switch {
	case s == StateOnline:
		_ = a.ni.ShowInfo(appName, "认证成功，已连接校园网")
	case prev == StateOnline && (s == StateOffline || s == StateError):
		_ = a.ni.ShowWarning(appName, "网络已断开："+msg)
	case s == StateError && a.failCount == 1:
		_ = a.ni.ShowWarning(appName, "认证失败："+msg)
	}
}

func (a *App) sync(f func()) {
	mw := a.mw
	if mw == nil {
		return
	}
	mw.Synchronize(f)
	// Synchronize 只是把函数放进队列，需要一条消息唤醒消息循环才会执行
	win.PostMessage(win.HWND(mw.Handle()), win.WM_NULL, 0, 0)
}

// kickSignal 通知监控循环立刻检查一次；force 表示跳过连通性探测直接认证。
type kickSignal struct{ force bool }

func (a *App) kickNow(force bool) {
	select {
	case a.kick <- kickSignal{force: force}:
	default:
		if !force {
			return
		}
		// 队列中已有信号时，用强制信号替换
		select {
		case <-a.kick:
		default:
		}
		select {
		case a.kick <- kickSignal{force: true}:
		default:
		}
	}
}

// monitor 后台循环：断线检测 + 自动重连。
func (a *App) monitor() {
	var wait time.Duration
	force := false
	for {
		if wait > 0 {
			select {
			case <-a.stop:
				return
			case sig := <-a.kick:
				force = sig.force
			case <-time.After(wait):
			}
		}
		select {
		case <-a.stop:
			return
		default:
		}
		wait = a.step(force)
		force = false
		bootf("monitor: step done, state=%v visible=%v wait=%v",
			a.currentState(), a.uiVisible(), wait)
	}
}

// uiVisible 仅用于诊断日志。
func (a *App) uiVisible() bool {
	if a.mw == nil {
		return false
	}
	return a.mw.Visible()
}

// step 执行一次状态检查，返回下次检查的等待时间。
func (a *App) step(force bool) time.Duration {
	cfg := a.snapshot()
	interval := time.Duration(cfg.CheckInterval) * time.Second
	if interval < 5*time.Second {
		interval = 15 * time.Second
	}

	if !cfg.Configured() {
		a.setState(StateOffline, "尚未填写账号密码")
		return 20 * time.Second
	}

	if !force && srun.Probe(6*time.Second) {
		a.failCount = 0
		a.setState(StateOnline, "网络已连通")
		return interval
	}

	if !cfg.AutoReconnect && !force {
		a.setState(StateOffline, "网络未连接（自动重连已关闭）")
		return interval
	}

	a.setState(StateConnecting, "正在认证 %s", cfg.Username)
	res, err := a.doLogin(cfg)
	if err != nil {
		return a.failBackoff(err.Error())
	}
	if res != nil && res.OK {
		a.failCount = 0
		msg := res.Message
		if msg == "" {
			msg = "登录成功"
		}
		a.setState(StateOnline, "%s（%s）", msg, res.OnlineIP)
		return interval
	}
	if res != nil {
		return a.failBackoff(res.Message)
	}
	return a.failBackoff("未知错误")
}

func (a *App) failBackoff(msg string) time.Duration {
	a.failCount++
	a.setState(StateError, "%s", msg)
	wait := 5
	for i := 1; i < a.failCount && i < 4; i++ {
		wait *= 2
	}
	if wait > 60 {
		wait = 60
	}
	return time.Duration(wait) * time.Second
}

func (a *App) doLogin(cfg *Config) (*srun.LoginResult, error) {
	if !atomic.CompareAndSwapInt32(&a.running, 0, 1) {
		return nil, nil
	}
	defer atomic.StoreInt32(&a.running, 0)

	client := srun.New(srun.Options{
		Server:      cfg.Server,
		Username:    cfg.Username,
		Password:    cfg.Password(),
		IP:          cfg.IP,
		AcID:        cfg.AcID,
		OS:          "Windows 10",
		DeviceName:  "Windows",
		DoubleStack: cfg.DoubleStack,
		RetryTimes:  cfg.RetryTimes,
		RetryDelay:  1200 * time.Millisecond,
		Timeout:     12 * time.Second,
	})
	res, err := client.Login()
	if err != nil {
		a.logger.Printf("认证请求失败：%v", err)
		return nil, err
	}
	status := "失败"
	if res.OK {
		status = "成功"
	}
	a.logger.Printf("认证%s：%s（IP %s）", status, res.Message, res.OnlineIP)
	return res, nil
}

// doLogout 主动下线。
func (a *App) doLogout() {
	cfg := a.snapshot()
	client := srun.New(srun.Options{
		Server:   cfg.Server,
		Username: cfg.Username,
		Password: cfg.Password(),
		IP:       cfg.IP,
		AcID:     cfg.AcID,
	})
	if err := client.Logout(); err != nil {
		a.logger.Printf("注销失败：%v", err)
		_ = a.ni.ShowWarning(appName, "注销失败："+err.Error())
		return
	}
	a.logger.Printf("已注销当前在线会话")
	a.setState(StateOffline, "已手动下线")
	a.kickNow(false)
}

func (a *App) showWindow() {
	a.sync(func() {
		if a.mw == nil {
			return
		}
		a.mw.Show()
		a.mw.SetVisible(true)
		a.mw.Activate()
	})
}

func (a *App) hideWindow() {
	a.sync(func() {
		if a.mw != nil {
			a.mw.SetVisible(false)
		}
	})
}

func (a *App) logf(format string, args ...any) {
	a.logger.Printf(format, args...)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
