package srun

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 期望值由独立实现（Python 版 srun 算法）生成，用于校验编码链路。
func TestInfoParamVector(t *testing.T) {
	cases := []struct {
		username, password, ip string
		acid                   int
		token                  string
		wantParam              string
		wantHmd5               string
		wantChksum             string
	}{
		{
			username: "2023000001", password: "Pa$$w0rd!", ip: "10.20.30.40", acid: 1,
			token:      "a1b2c3d4e5f60718293a4b5c6d7e8f90",
			wantParam:  "{SRBX1}mfq9qwLFs5mjOJj2/WEBZ7zo4CjmatdpXrsAP9jSVT0FU7hskPQ8o3MKeKv7Lj4fRv0w58N1PELtpVeOl4oBOKXXMi2zKpQayNBRh11iSvf6WC/4N61EKdpvYE4WtxPEGVhSHZ/NU5Y=",
			wantHmd5:   "c820c9195a5cfa3f69e8da452e86782b",
			wantChksum: "1d4f6dbfe54293b57236c2e7668e1d47e18bdb84",
		},
		{
			username: "student", password: "Test@123中文", ip: "192.168.1.23", acid: 12,
			token:      "0123456789abcdef0123456789abcdef01234567",
			wantParam:  "{SRBX1}LIM8Kxe19HBfcSEKowgXJaoxzqU24wi/c5vwNhxA0xyK5mFKtyWDlVGKMfBXDvSBeZ0x057CsY1coZMPWeQgv2dXLlqzxWvFgYG7sJYynCS9wMemn6uqx2lE14X9MfNcBOwC65inc1GJJg8j",
			wantHmd5:   "475d2aab89048229b5d8a817c567442f",
			wantChksum: "a57f5086e3f65caafbf798406623b28bcd77a300",
		},
	}

	for _, c := range cases {
		got := InfoParam(c.username, c.password, c.ip, c.acid, c.token)
		if got != c.wantParam {
			t.Fatalf("info 参数不匹配\n got: %s\nwant: %s", got, c.wantParam)
		}
		if got := hmacMD5Hex(c.token, c.password); got != c.wantHmd5 {
			t.Fatalf("hmd5 不匹配: got %s want %s", got, c.wantHmd5)
		}
		chk := sha1Hex(strings.Join([]string{
			"", c.username, c.wantHmd5, itoa(c.acid), c.ip, "200", "1", c.wantParam,
		}, c.token))
		if chk != c.wantChksum {
			t.Fatalf("chksum 不匹配: got %s want %s", chk, c.wantChksum)
		}
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

// TestLoginFlow 用一个模拟门户验证完整的登录交互。
func TestLoginFlow(t *testing.T) {
	const (
		user  = "2023000001"
		pass  = "Pa$$w0rd!"
		token = "a1b2c3d4e5f60718293a4b5c6d7e8f90"
		ip    = "10.20.30.40"
		acid  = 1
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path == "/cgi-bin/get_challenge" || r.URL.Path == "/cgi-bin/srun_portal" {
			if q.Get("callback") != "sdu" {
				t.Errorf("callback = %q", q.Get("callback"))
			}
		}
		switch r.URL.Path {
		case "/cgi-bin/get_challenge":
			// 模拟服务器识别客户端 IP
			w.Write([]byte(`sdu({"challenge":"` + token + `","client_ip":"` + ip + `","online_ip":"","ecode":0,"error_msg":"","res":"ok","srun_ver":"srun3k","st":1700000000})`))
		case "/cgi-bin/srun_portal":
			if q.Get("action") != "login" {
				t.Errorf("action = %q", q.Get("action"))
			}
			hmd5 := hmacMD5Hex(token, pass)
			if got := q.Get("password"); got != "{MD5}"+hmd5 {
				t.Errorf("password = %q", got)
			}
			info := InfoParam(user, pass, ip, acid, token)
			if got := q.Get("info"); got != info {
				t.Errorf("info 不一致")
			}
			chk := sha1Hex(strings.Join([]string{
				"", user, hmd5, "1", ip, "200", "1", info,
			}, token))
			if q.Get("chksum") != chk {
				t.Errorf("chksum 不一致: %q", q.Get("chksum"))
			}
			if q.Get("ac_id") != "1" || q.Get("n") != "200" || q.Get("type") != "1" {
				t.Errorf("ac_id/n/type 参数异常")
			}
			w.Write([]byte(`sdu({"access_token":"abc","error":"ok","ecode":0,"suc_msg":"登录成功","online_ip":"` + ip + `","username":"` + user + `"})`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := New(Options{Server: srv.URL, Username: user, Password: pass})
	res, err := c.Login()
	if err != nil {
		t.Fatalf("login error: %v", err)
	}
	if !res.OK {
		t.Fatalf("login failed: %+v", res)
	}
	if c.IP() != ip {
		t.Fatalf("自动识别的 IP = %q", c.IP())
	}
	if res.Message != "登录成功" {
		t.Fatalf("message = %q", res.Message)
	}
}

// TestLoginFailure 验证错误码到中文提示的映射。
func TestLoginFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "get_challenge") {
			w.Write([]byte(`sdu({"challenge":"tok","client_ip":"10.0.0.9","res":"ok"})`))
			return
		}
		w.Write([]byte(`sdu({"error":"login_error","error_msg":"账号或密码错误","ecode":"login_error","res":"fail"})`))
	}))
	defer srv.Close()

	c := New(Options{Server: srv.URL, Username: "u", Password: "p", RetryTimes: 1})
	res, err := c.Login()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.OK {
		t.Fatal("应当登录失败")
	}
	if res.Message != "账号或密码错误" {
		t.Fatalf("message = %q", res.Message)
	}
}

// TestAlreadyOnline 验证「IP 已在线」按成功处理。
func TestAlreadyOnline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "get_challenge") {
			w.Write([]byte(`sdu({"challenge":"tok","client_ip":"10.0.0.9","res":"ok"})`))
			return
		}
		w.Write([]byte(`sdu({"error":"ip_already_online_error","error_msg":"IP已经在线","ecode":"ok"})`))
	}))
	defer srv.Close()

	c := New(Options{Server: srv.URL, Username: "u", Password: "p", RetryTimes: 1})
	res, err := c.Login()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.OK || !res.AlreadyOnline {
		t.Fatalf("应判定为已在线: %+v", res)
	}
}
