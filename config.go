package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"biptsrun/srun"
)

// Config 保存到 %APPDATA%\BIPTSrun\config.json
type Config struct {
	Server        string `json:"server"`
	Username      string `json:"username"`
	PasswordEnc   string `json:"password_enc,omitempty"`   // DPAPI 加密后的 base64
	PasswordPlain string `json:"password_plain,omitempty"` // 加密失败时的兜底明文
	IP            string `json:"ip,omitempty"`             // 空 = 自动识别
	AcID          int    `json:"ac_id"`
	CheckInterval int    `json:"check_interval_sec"`
	AutoReconnect bool   `json:"auto_reconnect"`
	Notify        bool   `json:"notify"`
	DoubleStack   bool   `json:"double_stack"`
	RetryTimes    int    `json:"retry_times"`
}

// DefaultConfig 返回默认配置。
func DefaultConfig() *Config {
	return &Config{
		Server:        srun.DefaultServer,
		AcID:          1,
		CheckInterval: 15,
		AutoReconnect: true,
		Notify:        true,
		RetryTimes:    3,
	}
}

func (c *Config) normalize() {
	if c.Server == "" {
		c.Server = srun.DefaultServer
	}
	if c.CheckInterval < 5 {
		c.CheckInterval = 15
	}
	if c.RetryTimes < 1 || c.RetryTimes > 10 {
		c.RetryTimes = 3
	}
	if c.AcID < 0 {
		c.AcID = 1
	}
}

// SetPassword 加密保存密码。
func (c *Config) SetPassword(p string) {
	if p == "" {
		c.PasswordEnc, c.PasswordPlain = "", ""
		return
	}
	if enc, err := protectString(p); err == nil && enc != "" {
		c.PasswordEnc, c.PasswordPlain = enc, ""
		return
	}
	c.PasswordEnc, c.PasswordPlain = "", p
}

// Password 取出明文密码。
func (c *Config) Password() string {
	if c.PasswordEnc != "" {
		if p, err := unprotectString(c.PasswordEnc); err == nil {
			return p
		}
	}
	return c.PasswordPlain
}

// Configured 是否已填写账号。
func (c *Config) Configured() bool {
	return c.Username != "" && c.Password() != ""
}

func (c *Config) clone() *Config {
	cp := *c
	return &cp
}

// appDir 返回程序数据目录，并确保存在。
func appDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.Getenv("APPDATA")
	}
	if base == "" {
		base = "."
	}
	dir := filepath.Join(base, "BIPTSrun")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func configPath() string { return filepath.Join(appDir(), "config.json") }

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return nil, err
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return DefaultConfig(), err
	}
	cfg.normalize()
	return cfg, nil
}

func saveConfig(path string, cfg *Config) error {
	cfg.normalize()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
