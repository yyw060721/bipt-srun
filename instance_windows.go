//go:build windows

package main

import (
	"bufio"
	"net"
	"strings"
	"time"
)

const ipcAddr = "127.0.0.1:58931"

// acquireInstance 保证只运行一个实例。
// 已存在实例时，向它发送 show 指令并返回 false。
func acquireInstance(silent bool) (net.Listener, bool) {
	ln, err := net.Listen("tcp", ipcAddr)
	if err == nil {
		return ln, true
	}
	// 静默启动（开机自启）遇到已有实例时直接退出，不打扰用户
	if silent {
		return nil, false
	}
	// 已有实例：通知它显示窗口
	if conn, err := net.DialTimeout("tcp", ipcAddr, 2*time.Second); err == nil {
		_, _ = conn.Write([]byte("show\n"))
		_ = conn.Close()
	}
	return nil, false
}

// serveIPC 处理来自后续启动实例的指令。
func (a *App) serveIPC(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
			line, _ := bufio.NewReader(c).ReadString('\n')
			switch strings.TrimSpace(line) {
			case "show":
				a.showWindow()
			case "login":
				a.kickNow(true)
			}
		}(conn)
	}
}
