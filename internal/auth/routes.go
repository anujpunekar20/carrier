package auth

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the sign-in routes under api/auth.
func RegisterRoutes(api fiber.Router, h *Handler) {
	g := api.Group("/auth")
	g.Get("/google", h.Login)
	g.Get("/google/callback", h.Callback)
	g.Post("/logout", h.Logout)
	g.Get("/me", RequireUser, h.Me)
}
