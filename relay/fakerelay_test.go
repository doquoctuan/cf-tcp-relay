package relay

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// newFakeRelay serves the v1 protocol subset the client depends on: auth (401),
// allowlist (403), target dial (502), then a websocket piped to the target.
func newFakeRelay(t *testing.T, secret string, allow map[string]bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail := func(status int, code string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
		}
		if r.URL.Path != "/v1/connect" {
			fail(http.StatusNotFound, "not_found")
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+secret {
			fail(http.StatusUnauthorized, "unauthorized")
			return
		}
		addr := net.JoinHostPort(r.URL.Query().Get("host"), r.URL.Query().Get("port"))
		if !allow[addr] {
			fail(http.StatusForbidden, "forbidden_target")
			return
		}
		target, err := net.Dial("tcp", addr)
		if err != nil {
			fail(http.StatusBadGateway, "connect_failed")
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			target.Close()
			return
		}
		c.SetReadLimit(-1)
		ws := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
		go func() {
			_, _ = io.Copy(target, ws)
			target.Close()
		}()
		// Like the Worker: target EOF ends the relay with close code 1000.
		_, _ = io.Copy(ws, target)
		target.Close()
		_ = c.Close(websocket.StatusNormalClosure, "")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// fixedStatusRelay answers every request with one error status and code.
func fixedStatusRelay(t *testing.T, status int, code string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.Copy(w, strings.NewReader(`{"error":"`+code+`"}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}
