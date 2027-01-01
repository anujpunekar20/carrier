package main

import (
	"bufio"
	"bytes"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

const (
	visitor = "X-Visitor" // the header a proxy puts the visitor's address in
	tooMany = `{"error":"Too many requests. Please try again in a few minutes."}`
)

func login(t *testing.T, client *ent.Client, email string) string {
	t.Helper()
	u := client.User.Create().SetEmail(email).SaveX(t.Context())
	token, err := auth.NewService(client).CreateSession(t.Context(), u.ID)
	attest.Ok(t, err)
	return auth.SessionCookie + "=" + token
}

// serve listens on 127.0.0.1, where a proxy would connect from. Redirects are
// not followed: they lead to Google.
func serve(t *testing.T, ipHeader string) (send func(method, path, body string, headers ...string) *http.Response, client *ent.Client) {
	t.Helper()
	client = testutil.NewClient(t)
	base := testutil.Listen(t, newApp(config.Config{
		AppURL:         "http://app.test",
		GoogleClientID: "id",
		WebDir:         site(t),
		ClientIPHeader: ipHeader,
	}, client))
	browser := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(method, path, body string, headers ...string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, base+path, strings.NewReader(body))
		attest.Ok(t, err)
		for i := 0; i < len(headers); i += 2 {
			req.Header.Add(headers[i], headers[i+1])
		}
		resp, err := browser.Do(req)
		attest.Ok(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}, client
}

func TestLimits(t *testing.T) {
	const unknown = "/api/nope" // the cheapest API address
	t.Run("API", func(t *testing.T) {
		send, client := serve(t, visitor)
		attest.Ok(t, client.Close())
		for range 60 {
			resp := send(http.MethodGet, unknown, "", visitor, "203.0.113.1")
			attest.Equal(t, resp.StatusCode, http.StatusNotFound)
			resp = send(http.MethodGet, "/api/v1/jobs/list", "", visitor, "203.0.113.1", "Cookie", "session=x")
			attest.Equal(t, resp.StatusCode, http.StatusInternalServerError)
		}
		for _, path := range []string{unknown, "/api/v1/jobs/list", "/API/v1/resume/", "/api"} {
			// The session would be a 500: the database is closed.
			resp := send(http.MethodGet, path, "", visitor, "203.0.113.1", "Cookie", "session=x", "Origin", "http://app.test")
			attest.Equal(t, resp.StatusCode, http.StatusTooManyRequests, attest.Sprint(path))
			attest.Equal(t, body(t, resp), tooMany)
			attest.NotEqual(t, resp.Header.Get("Retry-After"), "")
			attest.Equal(t, resp.Header.Get("Access-Control-Allow-Origin"), "http://app.test")
		}
		attest.Equal(t, send(http.MethodHead, unknown, "", visitor, "203.0.113.1").StatusCode, http.StatusTooManyRequests)

		attest.Equal(t, send(http.MethodGet, unknown, "", visitor, "203.0.113.2").StatusCode, http.StatusNotFound)
		for range 130 {
			for _, path := range []string{"/healthz", "/jobs/1", "/apiary"} {
				resp := send(http.MethodGet, path, "", visitor, "203.0.113.1")
				attest.Equal(t, resp.StatusCode, http.StatusOK, attest.Sprint(path))
			}
		}
		// Full pages, never JSON.
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			for _, path := range []string{"/api/v1/auth/google", "/api/v1/auth/google/callback", "/API/v1/auth/google/"} {
				resp := send(method, path, "", visitor, "203.0.113.1", "Cookie", "session=x")
				attest.Equal(t, resp.StatusCode, http.StatusFound, attest.Sprint(method, path))
				attest.False(t, strings.Contains(resp.Header.Get("Location"), "busy"))
			}
		}
	})
	t.Run("VisitorAddress", func(t *testing.T) {
		for name, tc := range map[string]struct {
			ipHeader, header string
			first, second    string
			together         bool
		}{
			"Different":        {visitor, visitor, "203.0.113.1", "203.0.113.2", false},
			"SameIPv6Network":  {visitor, visitor, "2001:db8::1", "2001:db8::2", true},
			"OtherIPv6Network": {visitor, visitor, "2001:db8:0:1::1", "2001:db8:0:2::1", false},
			"ForwardedFor":     {visitor, "X-Forwarded-For", "203.0.113.1", "203.0.113.2", true},
			"NoSetting":        {"", visitor, "203.0.113.1", "203.0.113.2", true},
		} {
			t.Run(name, func(t *testing.T) {
				send, _ := serve(t, tc.ipHeader)
				for range 120 {
					attest.Equal(t, send(http.MethodGet, unknown, "", tc.header, tc.first).StatusCode, http.StatusNotFound)
				}
				want := http.StatusNotFound
				if tc.together {
					want = http.StatusTooManyRequests
				}
				attest.Equal(t, send(http.MethodGet, unknown, "", tc.header, tc.second).StatusCode, want)
			})
		}
	})
	t.Run("SignIn", func(t *testing.T) {
		send, _ := serve(t, visitor)
		for path, want := range map[string]string{
			"/api/v1/auth/google?return_to=/jobs/3": "http://app.test/jobs/3?signin=busy",
			"/api/v1/auth/google/callback":          "http://app.test/?signin=busy",
		} {
			for range 20 {
				attest.NotEqual(t, send(http.MethodGet, path, "", visitor, "203.0.113.1").Header.Get("Location"), want)
			}
			resp := send(http.MethodGet, path, "", visitor, "203.0.113.1")
			attest.Equal(t, resp.StatusCode, http.StatusFound)
			attest.Equal(t, resp.Header.Get("Location"), want)
			attest.NotEqual(t, send(http.MethodGet, path, "", visitor, "203.0.113.2").Header.Get("Location"), want)
		}
	})
	t.Run("ResumeByUser", func(t *testing.T) {
		send, client := serve(t, visitor)
		save := func(cookie string) *http.Response {
			return send(http.MethodPut, "/api/v1/resume", `{"text":"x"}`, "Cookie", cookie, "Content-Type", "application/json")
		}
		a, b := login(t, client, "a@x.com"), login(t, client, "b@x.com")
		for range 11 {
			attest.Equal(t, save("session=x").StatusCode, http.StatusUnauthorized)
		}
		for range 10 {
			attest.Equal(t, save(a).StatusCode, http.StatusServiceUnavailable) // no Voyage key
		}
		resp := save(a)
		attest.Equal(t, resp.StatusCode, http.StatusTooManyRequests)
		attest.Equal(t, body(t, resp), tooMany)
		attest.NotEqual(t, resp.Header.Get("Retry-After"), "")
		attest.Equal(t, save(b).StatusCode, http.StatusServiceUnavailable)
		attest.Equal(t, send(http.MethodGet, "/api/v1/resume", "", "Cookie", a).StatusCode, http.StatusNotFound)
		attest.Equal(t, client.DailyUsage.Query().CountX(t.Context()), 0) // nothing reached Voyage
	})
	t.Run("BodySize", func(t *testing.T) {
		client := testutil.NewClient(t)
		base := testutil.Listen(t, newApp(config.Config{AppURL: "http://app.test"}, client))
		cookie := login(t, client, "a@x.com")
		for size, want := range map[int]int{
			512 * 1024:   http.StatusBadRequest, // too long for a resume
			512*1024 + 1: http.StatusRequestEntityTooLarge,
		} {
			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(base, "http://"))
			attest.Ok(t, err)
			t.Cleanup(func() { _ = conn.Close() })
			_, err = fmt.Fprintf(conn, "PUT /api/v1/resume HTTP/1.1\r\nHost: x\r\nCookie: %s\r\nContent-Length: %d\r\n\r\n", cookie, size)
			attest.Ok(t, err)
			if want == http.StatusBadRequest { // the other is refused before its body is read
				_, err = fmt.Fprintf(conn, `{"text":"%s"}`, strings.Repeat("a", size-len(`{"text":""}`)))
				attest.Ok(t, err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			attest.Ok(t, err)
			attest.Ok(t, resp.Body.Close())
			attest.Equal(t, resp.StatusCode, want)
			attest.True(t, isJSON(resp))
		}
	})
	t.Run("LongestSearch", func(t *testing.T) {
		send, _ := serve(t, "")
		text := url.QueryEscape(strings.Repeat("語", 200))
		search := "/?q=" + text + "&company=" + text
		const page = "http://app.test"

		list := send(http.MethodGet, "/api/v1/jobs/list"+search[1:], "", "Referer", page+search)
		attest.Equal(t, list.StatusCode, http.StatusOK)

		start := send(http.MethodGet, "/api/v1/auth/google?return_to="+url.QueryEscape(search), "", "Referer", page+search)
		attest.Equal(t, start.StatusCode, http.StatusFound)
		google, err := start.Location()
		attest.Ok(t, err)
		cookie, _, _ := strings.Cut(start.Header.Get("Set-Cookie"), ";")
		back := send(http.MethodGet, "/api/v1/auth/google/callback?error=access_denied&state="+google.Query().Get("state"), "", "Cookie", cookie)
		attest.Equal(t, back.StatusCode, http.StatusFound)
		attest.Equal(t, back.Header.Get("Location"), page+search)
	})
	t.Run("SharedLimitWarning", func(t *testing.T) {
		for name, tc := range map[string]struct {
			cfg  config.Config
			want bool
		}{
			"HTTPS":           {config.Config{AppURL: "https://app.test"}, true},
			"HTTPSWithHeader": {config.Config{AppURL: "https://app.test", ClientIPHeader: visitor}, false},
			"Local":           {config.Config{AppURL: "http://app.test"}, false},
		} {
			t.Run(name, func(t *testing.T) {
				var logged bytes.Buffer
				output := log.Writer()
				log.SetOutput(&logged)
				t.Cleanup(func() { log.SetOutput(output) })
				newApp(tc.cfg, testutil.NewClient(t))
				attest.Equal(t, strings.Contains(logged.String(), "CLIENT_IP_HEADER"), tc.want)
			})
		}
	})
}

// Postgres refuses these characters; SQLite doesn't.
func TestInvalidCharacters(t *testing.T) {
	const invalid = `{"error":"invalid characters"}`
	// Without a Voyage key, a resume that got as far as Voyage is a 503.
	setup := func(t *testing.T) (send func(method, path, text string) (int, string), jobID int) {
		t.Helper()
		client := testutil.NewPostgres(t)
		app := newApp(config.Config{AppURL: "http://app.test"}, client)
		cookie := login(t, client, "a@x.com")
		j := client.Job.Create().
			SetTitle("Go Dev").
			SetCompany("Acme").
			SetURL("https://example.com/1").
			SetSource("x").
			SetScrapedAt(time.Now()).
			SaveX(t.Context())
		return func(method, path, text string) (int, string) {
			t.Helper()
			req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(text))
			req.Header.Set("Cookie", cookie)
			req.Header.Set("Content-Type", "application/json")
			resp, err := app.Test(req)
			attest.Ok(t, err)
			defer resp.Body.Close() //nolint:errcheck
			return resp.StatusCode, body(t, resp)
		}, j.ID
	}

	t.Run("List", func(t *testing.T) {
		send, _ := setup(t)
		for _, field := range []string{"q", "company", "location", "employment_type", "source", "region", "status", "sort", "page"} {
			for _, value := range []string{"%00", "a%00b", "%ff", "%ed%a0%80", "%00&" + field + "=ok"} {
				status, got := send(http.MethodGet, "/api/v1/jobs/list?"+field+"="+value, "")
				attest.Equal(t, status, http.StatusBadRequest, attest.Sprint(field, value))
				attest.Equal(t, got, invalid)
			}
		}
		for _, value := range []string{url.QueryEscape("日本 é 😀"), "%5Cu0000", "%250", "100%"} {
			status, got := send(http.MethodGet, "/api/v1/jobs/list?q="+value, "")
			attest.Equal(t, status, http.StatusOK, attest.Sprint(value, got))
		}
	})
	t.Run("Body", func(t *testing.T) {
		send, jobID := setup(t)
		for name, tc := range map[string]struct {
			path, field string
			valid       int
		}{
			"Notes":  {fmt.Sprintf("/api/v1/jobs/%d/application", jobID), "notes", http.StatusOK},
			"Resume": {"/api/v1/resume", "text", http.StatusServiceUnavailable},
		} {
			for text, ok := range map[string]bool{
				`\u0000`:                       false,
				`a\u0000b`:                     false,
				`\\\u0000`:                     false, // a backslash, then NUL
				`\\\\\u0000`:                   false,
				`\n\u0000`:                     false,
				`\\u0000`:                      true, // the six characters
				`C:\\\\u0000`:                  true,
				`\\u0000 \u0001`:               true,
				`\ud800`:                       true, // read as U+FFFD
				strings.Repeat(`\u0000`, 5000): false,
				strings.Repeat(`\\`, 5000):     true,
				"\xff":                         true,
			} {
				status, got := send(http.MethodPut, tc.path, `{"other":1e999,"`+tc.field+`":"`+text+`"}`)
				if ok {
					attest.Equal(t, status, tc.valid, attest.Sprint(name, text, got))
					continue
				}
				attest.Equal(t, status, http.StatusBadRequest, attest.Sprint(name, text))
				attest.Equal(t, got, invalid)
			}
		}
	})
}
