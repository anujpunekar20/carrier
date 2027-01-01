package auth

import "github.com/gofiber/fiber/v3"

// CurrentUserID returns the signed-in user's id; ok is false when anonymous.
func CurrentUserID(c fiber.Ctx) (int, bool) {
	id := fiber.Locals[int](c, "user_id")
	return id, id != 0
}

// Session sets the user_id local from the session cookie. It never rejects:
// a missing, unknown or expired cookie just leaves the request anonymous.
func Session(svc *Service) fiber.Handler {
	return func(c fiber.Ctx) error {
		if token := c.Cookies(SessionCookie); token != "" {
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
		return signInRequired(c)
	}
	return c.Next()
}

func signInRequired(c fiber.Ctx) error {
	return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "sign in required"})
}
