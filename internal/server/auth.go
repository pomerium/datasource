package server

import (
	"fmt"
	"net/http"
	runtimedebug "runtime/debug"
)

var userAgent = func() string {
	version := "(unknown)"
	if info, ok := runtimedebug.ReadBuildInfo(); ok {
		version = info.Main.Version
	}
	return "pomerium-datasource/" + version
}()

type transport struct {
	token string
	rt    http.RoundTripper
}

// RoundTrip executes a single HTTP transaction
func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", t.token))
	req.Header.Set("User-Agent", userAgent)
	return t.rt.RoundTrip(req)
}

func NewBearerTokenClient(base *http.Client, token string) *http.Client {
	client := *base
	tr := &transport{token, client.Transport}
	if tr.rt == nil {
		tr.rt = http.DefaultTransport
	}
	client.Transport = tr
	return &client
}
