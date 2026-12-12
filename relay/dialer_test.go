package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef"

// echoTLS starts an HTTPS target that echoes request bodies, and an http.Client
// that reaches it only through relay, verifying the target's certificate.
func echoTLS(t *testing.T) (*httptest.Server, *http.Client, *Dialer) {
	t.Helper()
	// Read the whole body before replying: HTTP/1 servers may cut the request
	// body once the response starts.
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write(body)
	}))
	target.Config.ErrorLog = log.New(io.Discard, "", 0) // idle conns cut at shutdown
	target.StartTLS()
	t.Cleanup(target.Close)
	host := strings.TrimPrefix(target.URL, "https://")
	relay := newFakeRelay(t, secret, map[string]bool{host: true})
	d := &Dialer{URL: relay.URL, Secret: secret}
	pool := x509.NewCertPool()
	pool.AddCert(target.Certificate())
	client := &http.Client{Transport: &http.Transport{
		DialContext:     d.DialContext,
		TLSClientConfig: &tls.Config{RootCAs: pool},
	}}
	return target, client, d
}

func post(t *testing.T, c *http.Client, url string, body []byte) []byte {
	t.Helper()
	resp, err := c.Post(url, "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return got
}

func TestHTTPSThroughRelay(t *testing.T) {
	target, client, _ := echoTLS(t)
	if got := post(t, client, target.URL, []byte("hello")); string(got) != "hello" {
		t.Fatalf("body = %q", got)
	}
}

func TestLargeBodies(t *testing.T) {
	target, client, _ := echoTLS(t)
	body := make([]byte, 1<<20)
	_, _ = rand.Read(body)
	if got := post(t, client, target.URL, body); !bytes.Equal(got, body) {
		t.Fatalf("1 MiB body changed in transit (got %d bytes)", len(got))
	}
}

func TestParallelRequests(t *testing.T) {
	target, client, _ := echoTLS(t)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			want := fmt.Sprintf("request-%d-%s", i, strings.Repeat("x", i*1000))
			resp, err := client.Post(target.URL, "text/plain", strings.NewReader(want))
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			got, _ := io.ReadAll(resp.Body)
			if string(got) != want {
				errs <- fmt.Errorf("request %d got %d bytes", i, len(got))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestConnSurvivesDialCtxCancel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = io.Copy(c, c)
	}()
	relay := newFakeRelay(t, secret, map[string]bool{ln.Addr().String(): true})
	d := &Dialer{URL: relay.URL, Secret: secret}

	ctx, cancel := context.WithCancel(context.Background())
	conn, err := d.DialContext(ctx, "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cancel()
	time.Sleep(20 * time.Millisecond)

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write after dial ctx cancel: %v", err)
	}
	buf := make([]byte, 4)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("read after dial ctx cancel: %q, %v", buf, err)
	}
}

func TestTargetCloseGivesEOF(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		_, _ = c.Write([]byte("hi"))
		c.Close()
	}()
	relay := newFakeRelay(t, secret, map[string]bool{ln.Addr().String(): true})
	conn, err := (&Dialer{URL: relay.URL, Secret: secret}).DialContext(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	got, err := io.ReadAll(conn)
	if string(got) != "hi" || err != nil {
		t.Fatalf("got %q, err %v; want \"hi\" then EOF", got, err)
	}
}

func TestErrors(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	open := ln.Addr().String()
	defer ln.Close()
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedAddr := closed.Addr().String()
	closed.Close()
	relay := newFakeRelay(t, secret, map[string]bool{open: true, closedAddr: true})

	cases := []struct {
		name   string
		d      *Dialer
		addr   string
		want   error
		status int
	}{
		{"wrong secret", &Dialer{URL: relay.URL, Secret: "wrong-secret-wrong-secret-wrong-secret"}, open, ErrUnauthorized, 401},
		{"target not allowed", &Dialer{URL: relay.URL, Secret: secret}, "127.0.0.1:1", ErrForbiddenTarget, 403},
		{"target refuses", &Dialer{URL: relay.URL, Secret: secret}, closedAddr, ErrConnectFailed, 502},
		{"relay not configured", &Dialer{URL: fixedStatusRelay(t, 503, "relay_not_configured").URL, Secret: secret}, open, ErrNotConfigured, 503},
		{"bad target", &Dialer{URL: fixedStatusRelay(t, 400, "bad_target").URL, Secret: secret}, open, ErrBadTarget, 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := tc.d.DialContext(context.Background(), "tcp", tc.addr)
			if err == nil {
				conn.Close()
				t.Fatal("expected an error")
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			var re *Error
			if !errors.As(err, &re) || re.Status != tc.status {
				t.Fatalf("err = %#v, want *Error with status %d", err, tc.status)
			}
			if strings.Contains(err.Error(), tc.d.Secret) {
				t.Fatal("error message leaks the secret")
			}
		})
	}
}

func TestUnparseableErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("<html>nope</html>"))
	}))
	defer srv.Close()
	_, err := (&Dialer{URL: srv.URL, Secret: secret}).DialContext(context.Background(), "tcp", "a.example:443")
	var re *Error
	if !errors.As(err, &re) || re.Status != http.StatusTeapot || re.Code != "" {
		t.Fatalf("err = %#v", err)
	}
}

func TestRejectsNonTCP(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	for _, network := range []string{"udp", "unix", ""} {
		if _, err := (&Dialer{URL: srv.URL, Secret: secret}).DialContext(context.Background(), network, "a.example:443"); err == nil {
			t.Errorf("network %q: expected an error", network)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("relay was contacted %d times", hits.Load())
	}
}

func TestURLSchemes(t *testing.T) {
	for _, u := range []string{"ftp://relay.example", "relay.example", "://"} {
		if _, err := (&Dialer{URL: u, Secret: secret}).DialContext(context.Background(), "tcp", "a.example:443"); err == nil {
			t.Errorf("URL %q: expected an error", u)
		}
	}
}

func TestDialURLShape(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RequestURI()
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	_, _ = (&Dialer{URL: srv.URL + "/base/", Secret: secret}).DialContext(context.Background(), "tcp", "[::1]:8443")
	if want := "/base/v1/connect?host=%3A%3A1&port=8443"; got != want {
		t.Fatalf("request URI = %q, want %q", got, want)
	}
}

func TestDialCtxCancelledDuringHandshake(t *testing.T) {
	stall := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stall }))
	defer srv.Close()
	defer close(stall)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := (&Dialer{URL: srv.URL, Secret: secret}).DialContext(ctx, "tcp", "a.example:443")
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("dial did not honour the context")
	}
}

func TestSecretWithSurroundingWhitespace(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	relay := newFakeRelay(t, secret, map[string]bool{ln.Addr().String(): true})
	// Secrets read from files, k8s secrets or .env often end with a newline.
	conn, err := (&Dialer{URL: relay.URL, Secret: " " + secret + "\n"}).DialContext(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn.Close()
}
