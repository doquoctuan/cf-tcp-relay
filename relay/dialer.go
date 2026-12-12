// Package relay dials TCP connections through a cf-tcp-relay Worker.
//
// The connection is a WebSocket to the Worker, which opens raw TCP to the target.
// Do TLS on top as usual (http.Transport does this for https URLs), so the relay
// only ever sees ciphertext.
package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/coder/websocket"
)

// Dialer opens TCP connections through the relay at URL. It is safe for concurrent use.
type Dialer struct {
	// URL is the relay's base URL, e.g. "https://relay-xyz.workers.dev".
	// https maps to wss and http to ws; "/v1/connect" is appended to its path.
	URL string
	// Secret is one of the relay's SECRETS.
	Secret string
	// HTTPClient is used for the WebSocket handshake; nil means http.DefaultClient.
	HTTPClient *http.Client
}

// DialContext connects to addr ("host:port") through the relay. ctx bounds only the
// handshake; the returned connection lives until it is closed.
// It has the signature of net.Dialer.DialContext, so it plugs into http.Transport.
func (d *Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	switch network {
	case "tcp", "tcp4", "tcp6":
	default:
		return nil, fmt.Errorf("relay: unsupported network %q", network)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("relay: bad address: %w", err)
	}
	u, err := d.connectURL(host, port)
	if err != nil {
		return nil, err
	}

	c, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{
		HTTPClient: d.HTTPClient,
		HTTPHeader: http.Header{"Authorization": {"Bearer " + strings.TrimSpace(d.Secret)}},
	})
	if err != nil {
		if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
			return nil, refusal(resp)
		}
		return nil, fmt.Errorf("relay: dial: %w", err)
	}
	// The Worker sends up to 64 KiB per message; the default limit is 32 KiB.
	c.SetReadLimit(-1)
	// Not ctx: the dial context must not end the connection's life.
	return websocket.NetConn(context.Background(), c, websocket.MessageBinary), nil
}

func (d *Dialer) connectURL(host, port string) (string, error) {
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		return "", errors.New("relay: URL must be an absolute http(s) URL")
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("relay: unsupported URL scheme %q", u.Scheme)
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + "/v1/connect"
	u.RawQuery = url.Values{"host": {host}, "port": {port}}.Encode()
	return u.String(), nil
}

func refusal(resp *http.Response) error {
	e := &Error{Status: resp.StatusCode}
	if resp.Body != nil {
		var body struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&body) == nil {
			e.Code = body.Error
		}
		resp.Body.Close()
	}
	return e
}
