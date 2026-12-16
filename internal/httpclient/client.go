package httpclient

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var (
	bypassSuffixes = []string{".tongji.edu.cn", ".local"}
	bypassHosts    = map[string]bool{
		"localhost": true,
		"127.0.0.1": true,
		"::1":       true,
	}
)

// ShouldBypassProxy checks if a target URL must bypass system proxies and force IPv4.
func ShouldBypassProxy(rawURL string) bool {
	if strings.TrimSpace(os.Getenv("THESISLOOM_BYPASS_PROXY")) == "1" {
		return true
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return false
	}
	if bypassHosts[host] {
		return true
	}
	for _, s := range bypassSuffixes {
		bare := strings.TrimPrefix(s, ".")
		if host == bare || strings.HasSuffix(host, s) {
			return true
		}
	}
	return false
}

// NewClient creates an HTTP client that bypasses proxies and forces IPv4 dialing for campus/local hosts.
func NewClient(rawURL string, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	baseDialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if ShouldBypassProxy(rawURL) {
		tr.Proxy = nil
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return baseDialer.DialContext(ctx, "tcp4", addr)
		}
	} else {
		tr.Proxy = http.ProxyFromEnvironment
		tr.DialContext = baseDialer.DialContext
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
}

func NormalizeV1BaseURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return ""
	}
	lower := strings.ToLower(base)
	for _, suffix := range []string{"/chat/completions", "/embeddings", "/rerank", "/models"} {
		if strings.HasSuffix(lower, suffix) {
			base = base[:len(base)-len(suffix)]
			lower = strings.ToLower(base)
			break
		}
	}
	if strings.HasSuffix(lower, "/v1") {
		return base
	}
	return base + "/v1"
}

func AuthHeader(apiKey string) string {
	token := strings.TrimSpace(apiKey)
	if token == "" {
		return ""
	}
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		return token
	}
	return "Bearer " + token
}
