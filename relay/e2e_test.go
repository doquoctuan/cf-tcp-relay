//go:build e2e

package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// These tests run against a real Worker in workerd (scripts/e2e.sh starts `wrangler dev`
// with ALLOW=127.0.0.1:18443,127.0.0.1:18080). They catch runtime behaviour the Node
// fakes can't, such as message types and close codes.

const (
	e2eTLSAddr  = "127.0.0.1:18443"
	e2eEchoAddr = "127.0.0.1:18080"
)

func e2eDialer(t *testing.T) *Dialer {
	t.Helper()
	u, s := os.Getenv("RELAY_E2E_URL"), os.Getenv("RELAY_E2E_SECRET")
	if u == "" || s == "" {
		t.Skip("RELAY_E2E_URL / RELAY_E2E_SECRET not set; run scripts/e2e.sh")
	}
	return &Dialer{URL: u, Secret: s}
}

func e2eTLSClient(t *testing.T, d *Dialer) (*http.Client, string) {
	t.Helper()
	ln, err := net.Listen("tcp", e2eTLSAddr)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = w.Write(body)
	}))
	srv.Listener.Close()
	srv.Listener = ln
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DialContext:     d.DialContext,
		TLSClientConfig: &tls.Config{RootCAs: pool},
	}}, srv.URL
}

func TestE2ELargeBody(t *testing.T) {
	client, url := e2eTLSClient(t, e2eDialer(t))
	body := make([]byte, 1<<20)
	_, _ = rand.Read(body)
	resp, err := client.Post(url, "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if !bytes.Equal(got, body) {
		t.Fatalf("1 MiB body changed in transit (got %d bytes)", len(got))
	}
}

func TestE2EParallel(t *testing.T) {
	client, url := e2eTLSClient(t, e2eDialer(t))
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			want := fmt.Sprintf("req-%d-%s", i, strings.Repeat("y", i*5000))
			resp, err := client.Post(url, "text/plain", strings.NewReader(want))
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			if got, _ := io.ReadAll(resp.Body); string(got) != want {
				errs <- fmt.Errorf("request %d: got %d bytes", i, len(got))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestE2ERawEchoAndClose(t *testing.T) {
	d := e2eDialer(t)
	ln, err := net.Listen("tcp", e2eEchoAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		buf := make([]byte, 4)
		_, _ = io.ReadFull(c, buf)
		_, _ = c.Write(buf)
		c.Close()
	}()
	ctx, cancel := context.WithCancel(context.Background())
	conn, err := d.DialContext(ctx, "tcp", e2eEchoAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cancel() // the connection must outlive the dial context
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	got, err := io.ReadAll(conn)
	if string(got) != "ping" || err != nil {
		t.Fatalf("got %q, %v; want \"ping\" then EOF", got, err)
	}
}

func TestE2ERefusals(t *testing.T) {
	d := e2eDialer(t)
	if _, err := (&Dialer{URL: d.URL, Secret: strings.Repeat("w", 40)}).DialContext(context.Background(), "tcp", e2eEchoAddr); !errorsIs(err, ErrUnauthorized) {
		t.Errorf("wrong secret: %v", err)
	}
	if _, err := d.DialContext(context.Background(), "tcp", "127.0.0.1:18081"); !errorsIs(err, ErrForbiddenTarget) {
		t.Errorf("not allowed: %v", err)
	}
	if _, err := d.DialContext(context.Background(), "tcp", e2eEchoAddr); !errorsIs(err, ErrConnectFailed) {
		t.Errorf("nothing listening: %v", err)
	}
}

func errorsIs(err, target error) bool {
	re, ok := err.(*Error)
	return ok && re.Is(target)
}
