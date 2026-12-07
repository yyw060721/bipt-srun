package srun

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
)

// srun 门户前端使用的自定义 Base64 字母表
const b64Alphabet = "LVoJPiCN2R8G90yg+hmFHuacZ1OWMnrsSTXkYpUq/3dlbfKwv6xztjI7DeBE45QA"

var srunBase64 = base64.NewEncoding(b64Alphabet)

// mix 把字节流按小端序切成 uint32 数组。
// appendSize 为 true 时在末尾追加原始字节长度（srun 的约定）。
func mix(buf []byte, appendSize bool) []uint32 {
	n := (len(buf) + 3) / 4
	res := make([]uint32, 0, n+1)
	for i := 0; i < n; i++ {
		var w [4]byte
		copy(w[:], buf[i*4:])
		res = append(res, uint32(w[0])|uint32(w[1])<<8|uint32(w[2])<<16|uint32(w[3])<<24)
	}
	if appendSize {
		res = append(res, uint32(len(buf)))
	}
	return res
}

// splitWords 把 uint32 数组按小端序展开成字节流。
// 注意：与门户前端 JS 的 splite(buf, false) 一致，不做截断，
// 尾部保留补零和长度字，服务端解码时会自行按长度字裁剪。
func splitWords(buf []uint32) []byte {
	out := make([]byte, 0, len(buf)*4)
	for _, v := range buf {
		out = append(out, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	}
	return out
}

// xEncode srun 的 XXTEA 变种加密。
func xEncode(msg, key string) []byte {
	if msg == "" {
		return nil
	}
	v := mix([]byte(msg), true)
	k := mix([]byte(key), false)
	// key 至少补足 4 个字，避免索引越界
	for len(k) < 4 {
		k = append(k, 0)
	}

	length := len(v)
	last := length - 1
	right := v[last]
	const delta uint32 = 0x9e3779b9
	var d uint32

	count := 6 + 52/length
	for i := 0; i < count; i++ {
		d += delta
		e := (d >> 2) & 3
		for p := 0; p <= last; p++ {
			left := v[(p+1)%length]
			right = ((right >> 5) ^ (left << 2)) +
				((left>>3 ^ right<<4) ^ (d ^ left)) +
				(k[(p&3)^int(e)] ^ right) +
				v[p]
			v[p] = right
		}
	}
	return splitWords(v)
}

// InfoParam 生成 login 请求中的 info 参数，形如 {SRBX1}xxxx。
// 明文为正序排列的 JSON 字段：username / password / ip / acid / enc_ver。
func InfoParam(username, password, ip string, acid int, token string) string {
	raw, err := marshalNoEscape(infoPayload{
		Username: username,
		Password: password,
		IP:       ip,
		Acid:     acid,
		EncVer:   "srun_bx1",
	})
	if err != nil {
		return ""
	}
	return "{SRBX1}" + srunBase64.EncodeToString(xEncode(raw, token))
}

type infoPayload struct {
	Username string `json:"username"`
	Password string `json:"password"`
	IP       string `json:"ip"`
	Acid     int    `json:"acid"`
	EncVer   string `json:"enc_ver"`
}

// marshalNoEscape 与 serde_json 的行为保持一致：不转义 HTML 字符，保留 UTF-8。
func marshalNoEscape(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return string(bytes.TrimRight(buf.Bytes(), "\n")), nil
}
