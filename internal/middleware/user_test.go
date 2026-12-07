package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

func TestLocalUser(t *testing.T) {
	app := fiber.New()
	app.Use(middleware.LocalUser(42))
	app.Get("/", func(c fiber.Ctx) error {
		return c.JSON(fiber.Locals[int](c, "user_id"))
	})
	resp, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	attest.Ok(t, err)
	defer resp.Body.Close() //nolint:errcheck
	b, _ := io.ReadAll(resp.Body)
	attest.Equal(t, string(b), "42")
}
