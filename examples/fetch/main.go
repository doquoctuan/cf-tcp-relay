// Command fetch GETs a URL through a cf-tcp-relay Worker and prints the status and
// the start of the body. It is meant as a smoke test after deploying.
//
//	RELAY_URL=https://<name>.workers.dev RELAY_SECRET=... go run ./examples/fetch https://httpbin.org/headers
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/doquoctuan/cf-tcp-relay/relay"
)

func main() {
	if len(os.Args) != 2 || os.Getenv("RELAY_URL") == "" || os.Getenv("RELAY_SECRET") == "" {
		fmt.Fprintln(os.Stderr, "usage: RELAY_URL=... RELAY_SECRET=... fetch <url>")
		os.Exit(2)
	}
	d := &relay.Dialer{URL: os.Getenv("RELAY_URL"), Secret: os.Getenv("RELAY_SECRET")}
	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true},
	}
	resp, err := client.Get(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	fmt.Println(resp.Status)
	fmt.Println(string(body))
}
