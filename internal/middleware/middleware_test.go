package middleware_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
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
			var logged bytes.Buffer
			output, flags := log.Writer(), log.Flags()
			log.SetOutput(&logged)
			log.SetFlags(0)
			t.Cleanup(func() {
				log.SetOutput(output)
				log.SetFlags(flags)
			})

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
