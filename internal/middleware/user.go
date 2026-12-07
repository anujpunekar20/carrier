package middleware

import "github.com/gofiber/fiber/v3"

// LocalUser pins every request to one user id. Phase D replaces it with session auth.
func LocalUser(id int) fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Locals("user_id", id)
		return c.Next()
	}
}
