package middleware

import (
	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/gofiber/fiber/v3"
)

// Session sets the user_id local from the session cookie. It never rejects:
// a missing, unknown or expired cookie just leaves the request anonymous.
func Session(auth *services.AuthService) fiber.Handler {
	return func(c fiber.Ctx) error {
		if token := c.Cookies(services.SessionCookie); token != "" {
			id, ok, err := auth.SessionUser(c.Context(), token)
			if err != nil {
				return err
			}
			if ok {
				c.Locals("user_id", id)
			}
		}
		return c.Next()
	}
}

// RequireUser rejects anonymous requests with 401.
func RequireUser(c fiber.Ctx) error {
	if fiber.Locals[int](c, "user_id") == 0 {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "sign in required"})
	}
	return c.Next()
}
