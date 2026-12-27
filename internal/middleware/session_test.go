package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

func TestSession(t *testing.T) {
	// get sends GET /me with an optional session cookie and returns status and body.
	get := func(t *testing.T, app *fiber.App, cookie string) (int, string) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/me", nil)
		if cookie != "" {
			req.Header.Set("Cookie", services.SessionCookie+"="+cookie)
		}
		resp, err := app.Test(req)
		attest.Ok(t, err)
		defer resp.Body.Close() //nolint:errcheck
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	build := func(t *testing.T) (*fiber.App, *services.AuthService, int) {
		t.Helper()
		client := testutil.NewClient(t)
		auth := services.NewAuthService(client)
		u, err := auth.UpsertGoogleUser(t.Context(), "sub", "a@x.com", "A")
		attest.Ok(t, err)
		app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
		app.Use(middleware.Session(auth))
		echo := func(c fiber.Ctx) error { return c.SendString(strconv.Itoa(fiber.Locals[int](c, "user_id"))) }
		app.Get("/me", echo)
		app.Get("/protected", middleware.RequireUser, echo)
		return app, auth, u.ID
	}

	t.Run("NoCookie", func(t *testing.T) {
		app, _, _ := build(t)
		_, body := get(t, app, "")
		attest.Equal(t, body, "0")
	})
	t.Run("ValidCookie", func(t *testing.T) {
		app, auth, uid := build(t)
		tok, err := auth.CreateSession(t.Context(), uid)
		attest.Ok(t, err)
		_, body := get(t, app, tok)
		attest.Equal(t, body, strconv.Itoa(uid))
	})
	t.Run("UnknownCookie", func(t *testing.T) {
		app, _, _ := build(t)
		_, body := get(t, app, "bogus")
		attest.Equal(t, body, "0")
	})
	t.Run("ExpiredCookie", func(t *testing.T) {
		client := testutil.NewClient(t)
		auth := services.NewAuthService(client)
		u, err := auth.UpsertGoogleUser(t.Context(), "sub", "a@x.com", "A")
		attest.Ok(t, err)
		tok, err := auth.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)
		client.Session.Update().SetExpiresAt(time.Now().Add(-time.Hour)).ExecX(t.Context())
		app := fiber.New()
		app.Use(middleware.Session(auth))
		app.Get("/me", func(c fiber.Ctx) error { return c.SendString(strconv.Itoa(fiber.Locals[int](c, "user_id"))) })
		_, body := get(t, app, tok)
		attest.Equal(t, body, "0")
	})
	t.Run("RequireUser/Anonymous", func(t *testing.T) {
		app, _, _ := build(t)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/protected", nil)
		resp, err := app.Test(req)
		attest.Ok(t, err)
		defer resp.Body.Close() //nolint:errcheck
		b, _ := io.ReadAll(resp.Body)
		attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
		attest.Equal(t, string(b), `{"error":"sign in required"}`)
	})
	t.Run("RequireUser/SignedIn", func(t *testing.T) {
		app, auth, uid := build(t)
		tok, err := auth.CreateSession(t.Context(), uid)
		attest.Ok(t, err)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/protected", nil)
		req.Header.Set("Cookie", services.SessionCookie+"="+tok)
		resp, err := app.Test(req)
		attest.Ok(t, err)
		defer resp.Body.Close() //nolint:errcheck
		attest.Equal(t, resp.StatusCode, http.StatusOK)
	})
}
