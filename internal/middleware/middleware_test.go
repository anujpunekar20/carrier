package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

func newApp() *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	middleware.Register(app, "http://localhost:5173")
	return app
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
