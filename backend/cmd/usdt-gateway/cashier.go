package main

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/usdtgate"
)

var publicAsset = regexp.MustCompile(`^/checkout/official/assets/(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

func cashierAllowed(r *http.Request) bool {
	path := r.URL.Path
	if r.URL.IsAbs() || r.URL.EscapedPath() != path || strings.Contains(path, "..") {
		return false
	}
	if r.Method == http.MethodGet {
		id, checkout := strings.CutPrefix(path, "/pay/checkout/")
		return checkout && usdtgate.ValidTradeID(id) || publicAsset.MatchString(path)
	}
	return r.Method == http.MethodPost && path == "/api/v1/pay/info"
}

// Rebuild the request rather than forwarding Host, cookies, authorization,
// X-Forwarded-* or a noncanonical target to the management listener.
func cashier(w http.ResponseWriter, r *http.Request) {
	if !cashierAllowed(r) {
		http.NotFound(w, r)
		return
	}
	var body io.Reader
	if r.Method == http.MethodPost {
		body = http.MaxBytesReader(w, r.Body, 4096)
	}
	upstream, err := http.NewRequestWithContext(r.Context(), r.Method, usdtgate.PrivateOrigin+r.URL.Path, body)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	upstream.Header.Set("Content-Type", "application/json")
	resp, err := usdtgate.PrivateClient().Do(upstream)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		w.WriteHeader(502)
		return
	}
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = io.Copy(w, resp.Body)
}

func serveCashier() {
	server := &http.Server{Addr: ":8081", Handler: http.HandlerFunc(cashier), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second}
	_ = server.ListenAndServe()
}
