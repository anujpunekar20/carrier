package auth

import (
	"strings"

	"github.com/gofiber/fiber/v3"
)

// CurrentUserID returns the signed-in user's id; ok is false when anonymous.
func CurrentUserID(c fiber.Ctx) (int, bool) {
	id := fiber.Locals[int](c, "user_id")
	return id, id != 0
}

// Session sets the user_id local from the session cookie. It never rejects:
// a missing, unknown or expired cookie just leaves the request anonymous.
// Signing in with Google doesn't need it, and is a page of its own, where a
// database error would show as raw JSON.
func Session(svc *Service) fiber.Handler {
	return func(c fiber.Ctx) error {
		token := c.Cookies(SessionCookie)
		if token != "" && !strings.HasPrefix(c.Path(), "/api/v1/auth/google") {
			id, ok, err := svc.SessionUser(c.Context(), token)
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
