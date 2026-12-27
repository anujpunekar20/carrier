package handlers

import (
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/oauth2"
)

const stateCookie = "oauth_state"
const stateTTL = 10 * time.Minute

type AuthHandler struct {
	svc      *services.AuthService
	oauth    *oauth2.Config
	exchange services.ExchangeFunc
	appURL   string
}

func NewAuthHandler(svc *services.AuthService, oauth *oauth2.Config, exchange services.ExchangeFunc, appURL string) *AuthHandler {
	return &AuthHandler{svc: svc, oauth: oauth, exchange: exchange, appURL: appURL}
}

// safeReturnTo keeps only same-site relative paths; anything else becomes "/".
// A leading "/" already rules out schemes like https: and javascript:.
func safeReturnTo(s string) string {
	if len(s) == 0 || s[0] != '/' || (len(s) > 1 && (s[1] == '/' || s[1] == '\\')) {
		return "/"
	}
	return s
}

func (h *AuthHandler) secure() bool { return strings.HasPrefix(h.appURL, "https://") }

func (h *AuthHandler) clearCookie(c fiber.Ctx, name, path string) {
	c.Cookie(&fiber.Cookie{
		Name: name, Path: path, HTTPOnly: true, SameSite: "Lax", Secure: h.secure(),
		Expires: time.Unix(0, 0), MaxAge: -1,
	})
}

// Login starts the OAuth flow: state + PKCE verifier live in a short-lived cookie.
func (h *AuthHandler) Login(c fiber.Ctx) error {
	state, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	c.Cookie(&fiber.Cookie{
		Name: stateCookie, Path: "/api/v1/auth", HTTPOnly: true, SameSite: "Lax", Secure: h.secure(),
		MaxAge: int(stateTTL.Seconds()),
		Value:  url.Values{"s": {state}, "v": {verifier}, "r": {safeReturnTo(c.Query("return_to"))}}.Encode(),
	})
	return c.Redirect().Status(fiber.StatusFound).To(h.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)))
}

func (h *AuthHandler) Callback(c fiber.Ctx) error {
	bad := func(code int, msg string) error { return c.Status(code).JSON(fiber.Map{"error": msg}) }

	cv, err := url.ParseQuery(c.Cookies(stateCookie))
	if err != nil || cv.Get("s") == "" || cv.Get("s") != c.Query("state") {
		return bad(fiber.StatusBadRequest, "invalid oauth state")
	}
	h.clearCookie(c, stateCookie, "/api/v1/auth")
	back := h.appURL + safeReturnTo(cv.Get("r"))

	if c.Query("error") != "" {
		return c.Redirect().Status(fiber.StatusFound).To(back)
	}
	claims, err := h.exchange(c.Context(), c.Query("code"), cv.Get("v"))
	if err != nil {
		log.Printf("google exchange: %v", err)
		return bad(fiber.StatusBadRequest, "google sign-in failed")
	}
	if !claims.EmailVerified {
		return bad(fiber.StatusForbidden, "google account email not verified")
	}
	u, err := h.svc.UpsertGoogleUser(c.Context(), claims.Sub, claims.Email, claims.Name)
	if err != nil {
		return err
	}
	token, err := h.svc.CreateSession(c.Context(), u.ID)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name: services.SessionCookie, Value: token, Path: "/", HTTPOnly: true, SameSite: "Lax",
		Secure: h.secure(), MaxAge: int(services.SessionTTL.Seconds()),
	})
	return c.Redirect().Status(fiber.StatusFound).To(back)
}

func (h *AuthHandler) Logout(c fiber.Ctx) error {
	if token := c.Cookies(services.SessionCookie); token != "" {
		if err := h.svc.DeleteSession(c.Context(), token); err != nil {
			return err
		}
		h.clearCookie(c, services.SessionCookie, "/")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *AuthHandler) Me(c fiber.Ctx) error {
	id, _ := currentUserID(c)
	u, err := h.svc.GetUser(c.Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": u.ID, "email": u.Email, "name": u.Name})
}
