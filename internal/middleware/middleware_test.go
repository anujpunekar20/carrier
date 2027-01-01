package middleware_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/gofiber/fiber/v3"
	"github.com/lib/pq"
	"go.akshayshah.org/attest"
)

func newApp() *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	middleware.Register(app, "http://localhost:5173")
	return app
}

// captureLog returns what is logged until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	output, flags := log.Writer(), log.Flags()
	log.SetOutput(&logged)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(output)
		log.SetFlags(flags)
	})
	return &logged
}

func TestLogError(t *testing.T) {
	const private = "invalid input syntax for type vector: private text"
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	for name, tc := range map[string]struct {
		ctx  context.Context
		err  error
		want string
	}{
		"SQLState": {
			ctx:  t.Context(),
			err:  fmt.Errorf("%s: %w", private, &pq.Error{Code: "22P02", Message: private}),
			want: "save resume: SQLSTATE 22P02\n",
		},
		"GoType": {
			ctx:  t.Context(),
			err:  fmt.Errorf("%s: %w", private, errors.New(private)),
			want: "save resume: *errors.errorString\n",
		},
		"Timeout": {
			ctx:  t.Context(),
			err:  context.DeadlineExceeded,
			want: "save resume: context.deadlineExceededError\n",
		},
		"ClientCancelled": {
			ctx: t.Context(),
			err: fmt.Errorf("query: %w", context.Canceled),
		},
		"ClientCancelledQuery": { // Postgres reports it as a query error
			ctx: cancelled,
			err: &pq.Error{Code: "57014"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			logged := captureLog(t)

			middleware.LogError(tc.ctx, "save resume", tc.err)

			attest.Equal(t, logged.String(), tc.want)
		})
	}
}

func TestErrorHandler(t *testing.T) {
	t.Run("fiber error maps to correct status and JSON body", func(t *testing.T) {
		app := newApp()
		app.Get("/teapot", func(_ fiber.Ctx) error {
			return fiber.NewError(fiber.StatusTeapot, "i am a teapot")
		})

		resp, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/teapot", nil))
		attest.Ok(t, err)
		defer resp.Body.Close() //nolint:errcheck
		attest.Equal(t, resp.StatusCode, http.StatusTeapot)
		attest.Equal(t, resp.Header.Get("Content-Type"), "application/json; charset=utf-8")
	})

	t.Run("generic error maps to 500", func(t *testing.T) {
		app := newApp()
		app.Get("/boom", func(_ fiber.Ctx) error {
			return errors.New("something went wrong")
		})

		resp, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/boom", nil))
		attest.Ok(t, err)
		defer resp.Body.Close() //nolint:errcheck
		attest.Equal(t, resp.StatusCode, http.StatusInternalServerError)
	})

	t.Run("Logs", func(t *testing.T) {
		for name, tc := range map[string]struct {
			handler fiber.Handler
			want    string
		}{
			"Error": {
				func(fiber.Ctx) error { return errors.New("private text") },
				"GET /jobs/:id: *errors.errorString\n",
			},
			"Database": {
				func(fiber.Ctx) error { return &pq.Error{Code: "22P02", Message: "private text"} },
				"GET /jobs/:id: SQLSTATE 22P02\n",
			},
			"Panic":       {func(fiber.Ctx) error { panic("private text") }, "GET /jobs/:id: *errors.errorString\n"},
			"FiberError":  {func(fiber.Ctx) error { return fiber.ErrTeapot }, ""},
			"VisitorLeft": {func(fiber.Ctx) error { return context.Canceled }, ""},
			"LoggedAlready": {
				func(c fiber.Ctx) error {
					middleware.LogError(c.Context(), "get job", errors.New("private text"))
					return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
				},
				"get job: *errors.errorString\n",
			},
		} {
			t.Run(name, func(t *testing.T) {
				app := newApp()
				app.Get("/jobs/:id", tc.handler)
				logged := captureLog(t)
				testutil.Do(t, app, http.MethodGet, "/jobs/private?q=private", nil)
				attest.Equal(t, logged.String(), tc.want)
			})
		}
	})
}

// The path is the visitor's own text: nothing in it may start a new line, or
// control a terminal. The query can hold a search, or Google's code and state.
func TestRequestLog(t *testing.T) {
	read, write, err := os.Pipe()
	attest.Ok(t, err)
	stdout := os.Stdout
	os.Stdout = write
	t.Cleanup(func() { os.Stdout = stdout })

	app := newApp()
	app.Get("/boom", func(fiber.Ctx) error { return errors.New("private text") })
	address := strings.TrimPrefix(testutil.Listen(t, app), "http://")
	send := func(target string) {
		t.Helper()
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
		attest.Ok(t, err)
		defer func() { _ = conn.Close() }()
		_, err = fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n", target)
		attest.Ok(t, err)
		_, err = io.Copy(io.Discard, conn)
		attest.Ok(t, err)
	}

	send("/boom?q=private&code=private&state=private")
	send("/a%0Ab%3Fc#d?q=private")
	send("http://host.test/other?q=private")
	send("/a\u0085b\u009bc\u2028d\xffe")
	for c := range byte(0x80) {
		if c < ' ' || c == 0x7f {
			send("/a" + string(c) + "fake")
		}
	}

	attest.Ok(t, write.Close())
	logged, err := io.ReadAll(read)
	attest.Ok(t, err)
	lines := strings.Split(strings.TrimSuffix(string(logged), "\n"), "\n")
	attest.Equal(t, len(lines), 4+33)
	for i, line := range lines {
		want := `\d{3} - .* GET /a?` // a bad address isn't logged, or only up to the \n
		if i < 4 {
			want = []string{
				`500 - .* GET /boom`,
				`404 - .* GET /a%0Ab%3Fc`,
				`404 - .* GET /other`,
				`404 - .* GET /a\\u0085b\\u009bc\\u2028d\\xffe`,
			}[i]
		}
		line, want := line, `^\[\d\d:\d\d:\d\d\] 127\.0\.0\.1 `+want+`$`
		attest.True(t, regexp.MustCompile(want).MatchString(line), attest.Sprintf("%q, want %s", line, want))
	}
}

func TestValidText(t *testing.T) {
	// send answers 200 with the body if ValidText accepts the request.
	send := func(t *testing.T, method, text string, encodings ...string) *http.Response {
		t.Helper()
		app := newApp()
		app.Use(middleware.ValidText, func(c fiber.Ctx) error { return c.Send(c.Body()) })
		req := httptest.NewRequestWithContext(t.Context(), method, "/", strings.NewReader(text))
		req.Header["Content-Encoding"] = encodings
		resp, err := app.Test(req)
		attest.Ok(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}

	t.Run("BodyEncoding", func(t *testing.T) {
		for name, encodings := range map[string][]string{
			"Gzip":      {"gzip"},
			"Identity":  {"identity"},
			"Unknown":   {"x"},
			"Empty":     {""},
			"List":      {"gzip, br"},
			"Repeated":  {"identity", "gzip"},
			"EmptyThen": {"", "gzip"},
		} {
			t.Run(name, func(t *testing.T) {
				for _, text := range []string{"{}", ""} {
					resp := send(t, http.MethodPut, text, encodings...)
					attest.Equal(t, resp.StatusCode, http.StatusUnsupportedMediaType, attest.Sprint(text))
					b, err := io.ReadAll(resp.Body)
					attest.Ok(t, err)
					attest.Equal(t, string(b), `{"error":"Unsupported Media Type"}`)
				}
			})
		}
	})
	t.Run("PlainBody", func(t *testing.T) {
		resp := send(t, http.MethodPut, "{}")
		attest.Equal(t, resp.StatusCode, http.StatusOK)
	})
	t.Run("EscapedNUL", func(t *testing.T) {
		const size = 512 * 1024
		for name, tc := range map[string]struct {
			text string
			want int
		}{
			"AtTheStart":      {`\u0000`, http.StatusBadRequest},
			"AfterText":       {`"a\u0000"`, http.StatusBadRequest},
			"AfterVisible":    {`"\\u0000\u0000"`, http.StatusBadRequest},
			"Visible":         {`"\\u0000"`, http.StatusOK},
			"OtherEscape":     {`"\u0001"`, http.StatusOK},
			"CutShort":        {`"\u000`, http.StatusOK},
			"OnlyNUL":         {strings.Repeat(`\u0000`, size/6), http.StatusBadRequest},
			"OnlyVisible":     {strings.Repeat(`\\u0000`, size/7), http.StatusOK},
			"OnlyBackslashes": {strings.Repeat(`\`, size), http.StatusOK},
			"BackslashesThenNUL": {
				strings.Repeat(`\`, size-6) + `\u0000`,
				http.StatusBadRequest,
			},
			"BackslashesThenVisible": {
				strings.Repeat(`\`, size-7) + `\u0000`,
				http.StatusOK,
			},
		} {
			t.Run(name, func(t *testing.T) {
				attest.Equal(t, send(t, http.MethodPut, tc.text).StatusCode, tc.want)
			})
		}
	})
}

func TestRecoverMiddleware(t *testing.T) {
	app := newApp()
	app.Get("/panic", func(_ fiber.Ctx) error {
		panic("unexpected panic")
	})

	resp, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/panic", nil))
	attest.Ok(t, err)
	defer resp.Body.Close() //nolint:errcheck
	attest.Equal(t, resp.StatusCode, http.StatusInternalServerError)
}

func TestSecurityHeaders(t *testing.T) {
	get := func(t *testing.T, appURL, path string) http.Header {
		t.Helper()
		app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
		middleware.Register(app, appURL)
		app.Get("/ok", func(c fiber.Ctx) error { return c.SendString("ok") })
		app.Get("/error", func(fiber.Ctx) error { return errors.New("something went wrong") })
		app.Get("/panic", func(fiber.Ctx) error { panic("unexpected panic") })
		app.Get("/unchanged", func(c fiber.Ctx) error { // as the website answers for a file
			c.RequestCtx().NotModified()
			return nil
		})
		resp := testutil.Do(t, app, http.MethodGet, path, nil)
		for name, want := range map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"X-Frame-Options":         "DENY",
			"Referrer-Policy":         "strict-origin-when-cross-origin",
			"Content-Security-Policy": "frame-ancestors 'none'",
		} {
			attest.Equal(t, resp.Header.Values(name), []string{want}, attest.Sprint(name))
		}
		return resp.Header
	}

	for _, path := range []string{"/ok", "/error", "/panic", "/unchanged", "/missing"} {
		t.Run(path[1:], func(t *testing.T) {
			header := get(t, "https://app.test", path)
			attest.Equal(t, header.Get("Strict-Transport-Security"), "max-age=31536000")
		})
	}
	t.Run("PlainHTTP", func(t *testing.T) {
		header := get(t, "http://localhost:5173", "/ok")
		attest.Equal(t, header.Values("Strict-Transport-Security"), nil)
	})
}

func TestCORSMiddleware(t *testing.T) {
	origin := func(t *testing.T, o string) *http.Response {
		t.Helper()
		app := newApp()
		app.Get("/ping", func(c fiber.Ctx) error { return c.SendString("pong") })
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ping", nil)
		req.Header.Set("Origin", o)
		resp, err := app.Test(req)
		attest.Ok(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}

	t.Run("AllowedOrigin", func(t *testing.T) {
		resp := origin(t, "http://localhost:5173")
		attest.Equal(t, resp.StatusCode, http.StatusOK)
		attest.Equal(t, resp.Header.Get("Access-Control-Allow-Origin"), "http://localhost:5173")
		attest.Equal(t, resp.Header.Get("Access-Control-Allow-Credentials"), "true")
	})
	t.Run("OtherOrigin", func(t *testing.T) {
		resp := origin(t, "https://evil.com")
		attest.Equal(t, resp.Header.Get("Access-Control-Allow-Origin"), "")
	})
}
