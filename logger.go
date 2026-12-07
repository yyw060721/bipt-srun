package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Logger 同时写入内存缓冲、日志文件，并回调界面。
type Logger struct {
	mu    sync.Mutex
	lines []string
	max   int
	dir   string
	day   string
	file  *os.File
	sink  func(string)
}

// NewLogger 创建日志器，日志目录按天切分，保留 7 天。
func NewLogger(dir string) *Logger {
	l := &Logger{max: 500, dir: dir}
	l.cleanup()
	return l
}

func (l *Logger) cleanup() {
	if l.dir == "" {
		return
	}
	files, err := filepath.Glob(filepath.Join(l.dir, "app-*.log"))
	if err != nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -7)
	for _, f := range files {
		if info, err := os.Stat(f); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(f)
		}
	}
}

// SetSink 注册界面回调（每产生一行调用一次）。
func (l *Logger) SetSink(f func(string)) {
	l.mu.Lock()
	l.sink = f
	l.mu.Unlock()
}

// Printf 写入一行日志。
func (l *Logger) Printf(format string, args ...any) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	l.mu.Lock()
	l.lines = append(l.lines, line)
	if len(l.lines) > l.max {
		l.lines = l.lines[len(l.lines)-l.max:]
	}
	sink := l.sink
	l.writeFile(line)
	l.mu.Unlock()
	if sink != nil {
		sink(line)
	}
}

func (l *Logger) writeFile(line string) {
	if l.dir == "" {
		return
	}
	day := time.Now().Format("2006-01-02")
	if l.file == nil || l.day != day {
		_ = os.MkdirAll(l.dir, 0o755)
		if l.file != nil {
			_ = l.file.Close()
			l.file = nil
		}
		f, err := os.OpenFile(filepath.Join(l.dir, "app-"+day+".log"),
			os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return
		}
		l.file, l.day = f, day
	}
	_, _ = l.file.WriteString(time.Now().Format("2006-01-02 ") + line + "\r\n")
}

// Snapshot 返回当前缓冲的日志文本。
func (l *Logger) Snapshot() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\r\n")
}

// Close 关闭文件句柄。
func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}
