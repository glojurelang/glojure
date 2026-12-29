//go:build !glj_aot_runtime

package glj

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCoreSlurpHTTPURL(t *testing.T) {
	originalClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("network io: " + request.URL.String())),
			Request:    request,
		}, nil
	})}
	defer func() { http.DefaultClient = originalClient }()

	for _, rawURL := range []string{"https://example.com/data", "x://host:99/test", "x:///test?mode=read"} {
		want := "network io: " + rawURL
		if got := Var("clojure.core", "slurp").Invoke(rawURL); got != want {
			t.Fatalf("slurp(%q) returned %v, want %q", rawURL, got, want)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}
