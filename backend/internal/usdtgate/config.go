// Package usdtgate contains the private, pinned BEpusdt integration. No URL,
// login, or token used for administration comes from an HTTP request.
package usdtgate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/sha3"
)

const (
	PrivateOrigin = "http://bepusdt:8080"
	SecretPath    = "/run/usdt/credentials.json"
	ConfigPrefix  = "managed-usdt-v1:"
	CallbackPath  = "/api/v1/payment/webhook/bepusdt"
	ResultPath    = "/payment/result"
)

var ErrUnavailable = errors.New("托管网关未就绪，请检查专用容器、密钥和钱包配置")
var ErrPending = errors.New("仍有未完成的网关订单，请等待结算或过期")

type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Secure   string `json:"secure"`
	Token    string `json:"token"`
}

func ReadCredentials(path string) (Credentials, error) {
	var c Credentials
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2048 {
		return c, ErrUnavailable
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &c) != nil || !strings.HasPrefix(c.Secure, "/") {
		return Credentials{}, ErrUnavailable
	}
	for _, v := range []string{c.Username, c.Password, c.Secure[1:], c.Token} {
		if _, err := hex.DecodeString(v); err != nil || len(v) != 64 {
			return Credentials{}, ErrUnavailable
		}
	}
	return c, nil
}

var domain = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// Origin returns a canonical absolute HTTPS origin, or the empty string.
func Origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#\\%") || (u.Path != "" && u.Path != "/") || strings.HasSuffix(u.Host, ":") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if len(host) > 253 || !domain.MatchString(host) || net.ParseIP(host) != nil || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return ""
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return ""
		}
		if n != 443 {
			host += ":" + port
		}
	}
	return "https://" + host
}

// ReturnURL deliberately ignores forwarded headers, the request host and referrer.
func ReturnURL(cfg map[string]string, raw string) (string, error) {
	main := strings.TrimSuffix(cfg["notifyUrl"], CallbackPath)
	if raw == "" {
		raw = main + ResultPath
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.EscapedPath() != ResultPath || strings.ContainsAny(raw, "#\\") {
		return "", ErrUnavailable
	}
	origin := Origin("https://" + u.Host)
	if origin == "" || (origin != main && !slices.Contains(strings.Split(cfg["returnOrigins"], ","), origin)) {
		return "", ErrUnavailable
	}
	return origin + ResultPath, nil
}

// The pinned gateway generates exactly 18 alphanumeric characters per trade.
var tradeID = regexp.MustCompile(`^[A-Za-z0-9]{18}$`)

func ValidTradeID(id string) bool { return tradeID.MatchString(id) }

func ValidAddress(network, address string) bool {
	switch network {
	case "trc20":
		if len(address) != 34 || address[0] != 'T' {
			return false
		}
		var value big.Int
		for _, c := range address {
			i := strings.IndexRune("123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz", c)
			if i < 0 {
				return false
			}
			value.Mul(&value, big.NewInt(58)).Add(&value, big.NewInt(int64(i)))
		}
		raw := value.Bytes()
		if len(raw) != 25 || raw[0] != 0x41 || bytes.Equal(raw[1:21], make([]byte, 20)) {
			return false
		}
		first := sha256.Sum256(raw[:21])
		checksum := sha256.Sum256(first[:])
		return bytes.Equal(raw[21:], checksum[:4])
	case "erc20", "bep20":
		if len(address) != 42 || !strings.HasPrefix(address, "0x") {
			return false
		}
		body := address[2:]
		if _, err := hex.DecodeString(body); err != nil || strings.Trim(body, "0") == "" {
			return false
		}
		lower := strings.ToLower(body)
		if lower == body || strings.ToUpper(body) == body {
			return true
		}
		h := sha3.NewLegacyKeccak256()
		h.Write([]byte(lower))
		sum := hex.EncodeToString(h.Sum(nil))
		for i, c := range lower {
			if c >= 'a' && (sum[i] >= '8') != (body[i] < 'a') {
				return false
			}
		}
		return true
	}
	return false
}
