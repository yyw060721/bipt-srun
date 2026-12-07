// Package srun 实现深澜（Srun）认证系统的登录 / 注销协议。
// 协议逻辑移植自 https://github.com/zu1k/srun (GPL-3.0)。
package srun

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	pathChallenge = "/cgi-bin/get_challenge"
	pathPortal    = "/cgi-bin/srun_portal"

	// DefaultServer 北京石油化工学院（BIPT）认证网关
	DefaultServer = "http://210.31.32.126"

	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
)

// Options 登录参数。
type Options struct {
	Server      string
	Username    string
	Password    string
	IP          string // 为空表示由认证服务器自动识别
	AcID        int    // <=0 表示自动探测
	N           int
	Type        int
	OS          string
	DeviceName  string
	DoubleStack bool
	RetryTimes  int
	RetryDelay  time.Duration
	Timeout     time.Duration
	StrictBind  bool // 是否把请求绑定到指定源 IP
}

func (o *Options) normalize() {
	if o.Server == "" {
		o.Server = DefaultServer
	}
	o.Server = strings.TrimRight(o.Server, "/")
	if !strings.HasPrefix(o.Server, "http://") && !strings.HasPrefix(o.Server, "https://") {
		o.Server = "http://" + o.Server
	}
	if o.N <= 0 {
		o.N = 200
	}
	if o.Type <= 0 {
		o.Type = 1
	}
	if o.OS == "" {
		o.OS = "Windows 10"
	}
	if o.DeviceName == "" {
		o.DeviceName = "Windows"
	}
	if o.RetryTimes <= 0 {
		o.RetryTimes = 3
	}
	if o.RetryDelay <= 0 {
		o.RetryDelay = 1200 * time.Millisecond
	}
	if o.Timeout <= 0 {
		o.Timeout = 10 * time.Second
	}
}

// Client 一次登录会话。
type Client struct {
	opts Options
	http *http.Client
	ip   string
}

// New 创建客户端。
func New(opts Options) *Client {
	opts.normalize()

	dialer := &net.Dialer{Timeout: 8 * time.Second}
	tr := &http.Transport{
		Proxy:                 nil, // 校园网门户不走系统代理
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
		ResponseHeaderTimeout: opts.Timeout,
		DisableKeepAlives:     false,
		MaxIdleConnsPerHost:   4,
	}
	if opts.StrictBind && opts.IP != "" {
		if ipAddr := net.ParseIP(opts.IP); ipAddr != nil {
			dialer.LocalAddr = &net.TCPAddr{IP: ipAddr}
		}
	}
	return &Client{
		opts: opts,
		ip:   opts.IP,
		http: &http.Client{
			Transport: tr,
			Timeout:   opts.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// IP 返回本次使用的客户端 IP（自动识别后会被填充）。
func (c *Client) IP() string { return c.ip }

// LoginResult 登录结果。
type LoginResult struct {
	OK            bool
	AlreadyOnline bool
	Message       string
	OnlineIP      string
	Username      string
	Balance       float64
	Raw           string
}

// Login 执行登录。
func (c *Client) Login() (*LoginResult, error) {
	if c.opts.Username == "" {
		return nil, errors.New("用户名不能为空")
	}
	if c.opts.Password == "" {
		return nil, errors.New("密码不能为空")
	}

	ch, err := c.challenge()
	if err != nil {
		return nil, err
	}
	if c.ip == "" {
		c.ip = firstNonEmpty(ch.OnlineIP, ch.ClientIP)
		if c.ip == "" {
			return nil, errors.New("认证服务器未返回本机 IP，请手动指定")
		}
		// 用识别到的 IP 重新获取 token
		if ch, err = c.challenge(); err != nil {
			return nil, err
		}
	}
	token := ch.Challenge
	if token == "" {
		return nil, fmt.Errorf("认证服务器未返回 challenge（%s）", strings.TrimSpace(ch.ErrorMsg))
	}

	acid := c.opts.AcID
	if acid <= 0 {
		acid = c.DetectAcID()
	}

	hmd5 := hmacMD5Hex(token, c.opts.Password)
	info := InfoParam(c.opts.Username, c.opts.Password, c.ip, acid, token)

	chkParts := []string{
		"",
		c.opts.Username,
		hmd5,
		strconv.Itoa(acid),
		c.ip,
		strconv.Itoa(c.opts.N),
		strconv.Itoa(c.opts.Type),
		info,
	}
	chksum := sha1Hex(strings.Join(chkParts, token))

	var last *portalResp
	var lastRaw string
	for try := 1; try <= c.opts.RetryTimes; try++ {
		v := url.Values{}
		v.Set("callback", "sdu")
		v.Set("action", "login")
		v.Set("username", c.opts.Username)
		v.Set("password", "{MD5}"+hmd5)
		v.Set("ip", c.ip)
		v.Set("ac_id", strconv.Itoa(acid))
		v.Set("n", strconv.Itoa(c.opts.N))
		v.Set("type", strconv.Itoa(c.opts.Type))
		v.Set("os", c.opts.OS)
		v.Set("name", c.opts.DeviceName)
		if c.opts.DoubleStack {
			v.Set("double_stack", "1")
		} else {
			v.Set("double_stack", "0")
		}
		v.Set("info", info)
		v.Set("chksum", chksum)
		v.Set("_", strconv.FormatInt(time.Now().Unix()-2, 10))

		raw, err := c.get(pathPortal, v)
		lastRaw = raw
		if err != nil {
			if try < c.opts.RetryTimes {
				time.Sleep(c.opts.RetryDelay)
				continue
			}
			return nil, fmt.Errorf("请求认证接口失败：%w", err)
		}
		resp := &portalResp{}
		if err := json.Unmarshal(stripJSONP([]byte(raw)), resp); err != nil {
			if try < c.opts.RetryTimes {
				time.Sleep(c.opts.RetryDelay)
				continue
			}
			return nil, fmt.Errorf("认证响应解析失败：%w", err)
		}
		last = resp
		if resp.AccessToken != "" {
			return &LoginResult{
				OK:       true,
				Message:  firstNonEmpty(resp.SucMsg, "登录成功"),
				OnlineIP: firstNonEmpty(resp.OnlineIP, resp.ClientIP, c.ip),
				Username: firstNonEmpty(resp.Username, c.opts.Username),
				Balance:  resp.WalletBalance,
				Raw:      raw,
			}, nil
		}
		// IP 已在线，等价于登录成功
		if isAlreadyOnline(resp.Error) {
			return &LoginResult{
				OK:            true,
				AlreadyOnline: true,
				Message:       firstNonEmpty(resp.ErrorMsg, "该 IP 已在线"),
				OnlineIP:      firstNonEmpty(resp.OnlineIP, c.ip),
				Username:      c.opts.Username,
				Raw:           raw,
			}, nil
		}
		if try < c.opts.RetryTimes {
			time.Sleep(c.opts.RetryDelay)
		}
	}
	if last == nil {
		return nil, errors.New("登录失败：认证服务器无响应")
	}
	return &LoginResult{
		OK:       false,
		Message:  describeFailure(last),
		OnlineIP: firstNonEmpty(last.OnlineIP, c.ip),
		Raw:      lastRaw,
	}, nil
}

// Logout 注销当前 IP 的在线会话。
func (c *Client) Logout() error {
	if c.ip == "" {
		ch, err := c.challenge()
		if err != nil {
			return err
		}
		c.ip = firstNonEmpty(ch.OnlineIP, ch.ClientIP)
		if c.ip == "" {
			return errors.New("无法获取本机 IP")
		}
	}
	acid := c.opts.AcID
	if acid <= 0 {
		acid = c.DetectAcID()
	}
	v := url.Values{}
	v.Set("callback", "sdu")
	v.Set("action", "logout")
	v.Set("username", c.opts.Username)
	v.Set("ip", c.ip)
	v.Set("ac_id", strconv.Itoa(acid))
	v.Set("_", strconv.FormatInt(time.Now().Unix()-2, 10))

	raw, err := c.get(pathPortal, v)
	if err != nil {
		return err
	}
	resp := &portalResp{}
	if err := json.Unmarshal(stripJSONP([]byte(raw)), resp); err != nil {
		return fmt.Errorf("注销响应解析失败：%w", err)
	}
	if resp.AccessToken == "" && resp.Error != "" && !strings.EqualFold(resp.Error, "ok") {
		return errors.New(describeFailure(resp))
	}
	return nil
}

// ProbeServer 检测认证网关是否可达，返回识别到的 ac_id 与服务器版本。
func (c *Client) ProbeServer() (int, string, error) {
	ch, err := c.challenge()
	if err != nil {
		return 0, "", err
	}
	if strings.TrimSpace(ch.Challenge) == "" {
		return 0, ch.SrunVer, fmt.Errorf("服务器响应异常：%s",
			firstNonEmpty(ch.ErrorMsg, ch.Res, "未返回 challenge"))
	}
	return c.DetectAcID(), ch.SrunVer, nil
}

func (c *Client) challenge() (*challengeResp, error) {
	v := url.Values{}
	v.Set("callback", "sdu")
	v.Set("username", c.opts.Username)
	v.Set("ip", c.ip)
	v.Set("_", strconv.FormatInt(time.Now().Unix()-2, 10))

	raw, err := c.get(pathChallenge, v)
	if err != nil {
		return nil, fmt.Errorf("连接认证服务器失败：%w", err)
	}
	ch := &challengeResp{}
	if err := json.Unmarshal(stripJSONP([]byte(raw)), ch); err != nil {
		return nil, fmt.Errorf("challenge 响应解析失败：%w", err)
	}
	return ch, nil
}

func (c *Client) get(path string, v url.Values) (string, error) {
	u := c.opts.Server + path + "?" + v.Encode()
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return string(body), fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return string(body), nil
}

// DetectAcID 尝试从门户页面中提取 ac_id，失败时回退为 1。
func (c *Client) DetectAcID() int {
	if c.opts.AcID > 0 {
		return c.opts.AcID
	}
	candidates := []string{c.opts.Server + "/", c.opts.Server + "/srun_portal_pc?theme=pro"}
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`ac_id=([0-9]{1,4})`),
		regexp.MustCompile(`"ac_id"\s*:\s*"?([0-9]{1,4})`),
		regexp.MustCompile(`ac_id['"]?\s*[:=]\s*['"]?([0-9]{1,4})`),
	}
	for _, u := range candidates {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := c.http.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		resp.Body.Close()
		for _, p := range patterns {
			if m := p.FindSubmatch(body); len(m) == 2 {
				if n, err := strconv.Atoi(string(m[1])); err == nil && n > 0 {
					return n
				}
			}
		}
	}
	return 1
}

// Probe 探测外网是否已经可用。
// 返回 true 表示可直接访问互联网（无需认证）。
func Probe(timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:             nil,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	endpoints := []string{
		"http://connect.rom.miui.com/generate_204",
		"http://www.baidu.com/",
	}
	for _, u := range endpoints {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if resp.StatusCode == http.StatusNoContent {
			return true
		}
		if resp.StatusCode == http.StatusOK && strings.Contains(u, "baidu.com") {
			return true
		}
	}
	return false
}

// LocalIPv4s 返回本机可用的 IPv4 地址（用于界面下拉框）。
func LocalIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, ip4.String())
		}
	}
	return out
}

func hmacMD5Hex(key, data string) string {
	mac := hmac.New(md5.New, []byte(key))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))
}

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func stripJSONP(b []byte) []byte {
	s := strings.TrimSpace(string(b))
	if s == "" {
		return []byte(s)
	}
	if s[0] == '{' {
		return []byte(s)
	}
	if i := strings.IndexByte(s, '('); i >= 0 {
		if j := strings.LastIndexByte(s, ')'); j > i {
			return []byte(strings.TrimSpace(s[i+1 : j]))
		}
	}
	return []byte(s)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func isAlreadyOnline(errCode string) bool {
	e := strings.ToLower(strings.TrimSpace(errCode))
	return e == "ip_already_online_error" || e == "ip_already_online" || e == "already_online"
}

func describeFailure(r *portalResp) string {
	msg := firstNonEmpty(r.ErrorMsg, r.SucMsg, r.Error)
	switch strings.ToLower(r.Error) {
	case "login_error", "password_error", "auth_failed":
		if msg == "" || msg == r.Error {
			msg = "账号或密码错误"
		}
	case "user_blocked", "account_locked":
		if msg == "" {
			msg = "账号已被封禁或锁定"
		}
	case "user_not_found":
		msg = "账号不存在"
	case "ip_already_online_error":
		return "该 IP 已在线"
	}
	if msg == "" {
		msg = fmt.Sprintf("登录失败（ecode=%s）", r.Ecode.String())
	}
	return msg
}

// ---------- 响应结构 ----------

type challengeResp struct {
	Challenge string `json:"challenge"`
	ClientIP  string `json:"client_ip"`
	OnlineIP  string `json:"online_ip"`
	Ecode     flexString
	ErrorMsg  string `json:"error_msg"`
	Res       string `json:"res"`
	SrunVer   string `json:"srun_ver"`
	ST        int64  `json:"st"`
}

type portalResp struct {
	AccessToken   string  `json:"access_token"`
	ClientIP      string  `json:"client_ip"`
	OnlineIP      string  `json:"online_ip"`
	Ecode         flexString
	Error         string  `json:"error"`
	ErrorMsg      string  `json:"error_msg"`
	SucMsg        string  `json:"suc_msg"`
	Res           string  `json:"res"`
	Username      string  `json:"username"`
	RealName      string  `json:"real_name"`
	RemainFlux    float64 `json:"remain_flux"`
	RemainTimes   int     `json:"remain_times"`
	WalletBalance float64 `json:"wallet_balance"`
	SrunVer       string  `json:"srun_ver"`
	ST            int64   `json:"st"`
}

// flexString 兼容 ecode 返回数字或字符串两种形式。
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == "" {
		*f = ""
		return nil
	}
	if s[0] == '"' {
		var out string
		if err := json.Unmarshal(b, &out); err != nil {
			return err
		}
		*f = flexString(out)
		return nil
	}
	*f = flexString(s)
	return nil
}

func (f flexString) String() string {
	if f == "" {
		return "-"
	}
	return string(f)
}
