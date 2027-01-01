package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

func TestSecurityHeaders(t *testing.T) {
	check := func(t *testing.T, resp *http.Response, status int) {
		t.Helper()
		attest.Equal(t, resp.StatusCode, status)
		for name, want := range map[string]string{
			"X-Content-Type-Options":    "nosniff",
			"X-Frame-Options":           "DENY",
			"Referrer-Policy":           "strict-origin-when-cross-origin",
			"Content-Security-Policy":   "frame-ancestors 'none'", // the page has its own, so this must not add rules
			"Strict-Transport-Security": "max-age=31536000",
		} {
			attest.Equal(t, resp.Header.Values(name), []string{want}, attest.Sprint(name))
		}
	}
	// send writes a request as is, for those that no HTTP client would send.
	send := func(t *testing.T, request string) *http.Response {
		t.Helper()
		base := testutil.Listen(t, newApp(config.Config{
			AppURL:         "https://app.test",
			GoogleClientID: "id",
			WebDir:         site(t),
			ClientIPHeader: "X-Visitor",
		}, testutil.NewClient(t)))
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(base, "http://"))
		attest.Ok(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		_, err = io.WriteString(conn, request)
		attest.Ok(t, err)
		method, _, _ := strings.Cut(request, " ")
		resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
		attest.Ok(t, err)
		attest.Ok(t, resp.Body.Close())
		return resp
	}

	const end = " HTTP/1.1\r\nHost: x\r\n"
	for name, tc := range map[string]struct {
		request string
		want    int
	}{
		"Healthz":         {"GET /healthz" + end, http.StatusOK},
		"Page":            {"GET /jobs/1" + end, http.StatusOK},
		"PageHead":        {"HEAD /jobs/1" + end, http.StatusOK},
		"File":            {"GET /200.html" + end, http.StatusOK},
		"UnchangedFile":   {"GET /200.html" + end + "If-Modified-Since: Fri, 01 Jan 2100 00:00:00 GMT\r\n", http.StatusNotModified},
		"MissingFile":     {"GET /_app/gone.js" + end, http.StatusNotFound},
		"PostToPage":      {"POST /jobs/1" + end + "Content-Length: 0\r\n", http.StatusMethodNotAllowed},
		"API":             {"GET /api/v1/jobs/list" + end, http.StatusOK},
		"SignedOut":       {"GET /api/v1/auth/me" + end, http.StatusUnauthorized},
		"UnknownAPI":      {"GET /api/v1/nope" + end, http.StatusNotFound},
		"Preflight":       {"OPTIONS /api/v1/jobs/list" + end + "Origin: https://app.test\r\nAccess-Control-Request-Method: GET\r\n", http.StatusNoContent},
		"SignIn":          {"GET /api/v1/auth/google" + end, http.StatusFound},
		"SignInFailed":    {"GET /api/v1/auth/google/callback" + end, http.StatusFound},
		"BodyTooLarge":    {"PUT /api/v1/resume" + end + "Content-Length: 524289\r\n", http.StatusRequestEntityTooLarge},
		"HeadersTooLarge": {"GET /" + end + "X: " + strings.Repeat("a", 17*1024) + "\r\n", http.StatusRequestHeaderFieldsTooLarge},
		"Malformed":       {"GET /" + end + "Content-Length: x\r\n", http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			check(t, send(t, tc.request+"\r\n"), tc.want)
		})
	}
	t.Run("TooManyRequests", func(t *testing.T) {
		app := newApp(config.Config{AppURL: "https://app.test"}, testutil.NewClient(t))
		for range 120 {
			testutil.Do(t, app, http.MethodGet, "/api/v1/nope", nil)
		}
		check(t, testutil.Do(t, app, http.MethodGet, "/api/v1/nope", nil), http.StatusTooManyRequests)
	})
}
