package auth

import (
	"errors"
	"time"

	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/gofiber/fiber/v3"
)

// RegisterSignIn mounts Google sign-in under api/auth/google. Both routes are
// full pages, where an error would show as raw JSON, so mount them before the
// API's own middleware. They don't need the session.
func RegisterSignIn(api fiber.Router, h *Handler) {
	g := api.Group("/auth/google")
	// Fiber would add HEAD on its own, but after that middleware.
	methods := []string{fiber.MethodGet, fiber.MethodHead}
	g.Add(methods, "", tooMany(h.loginBusy), signInLimit(), h.Login)
	g.Add(methods, "/callback", tooMany(h.callbackBusy), signInLimit(), h.Callback)
}

// RegisterRoutes mounts the other sign-in routes under api/auth.
func RegisterRoutes(api fiber.Router, h *Handler) {
	g := api.Group("/auth")
	g.Post("/logout", h.Logout)
	g.Get("/me", RequireUser, h.Me)
	g.Delete("/me", RequireUser, h.DeleteMe)
}

func signInLimit() fiber.Handler {
	return middleware.Limit(20, 10*time.Minute, middleware.IPKey)
}

// tooMany answers with busy when the limit after it is reached.
func tooMany(busy fiber.Handler) fiber.Handler {
	return func(c fiber.Ctx) error {
		if err := c.Next(); !errors.Is(err, middleware.ErrTooMany) {
			return err
		}
		return busy(c)
	}
}
