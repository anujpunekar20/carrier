package auth

import (
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/oauth2"
)

const stateCookie = "oauth_state"
const stateTTL = 10 * time.Minute

type Handler struct {
	svc      *Service
	oauth    *oauth2.Config
	exchange ExchangeFunc
	appURL   string
}

func NewHandler(svc *Service, oauth *oauth2.Config, exchange ExchangeFunc, appURL string) *Handler {
	return &Handler{svc: svc, oauth: oauth, exchange: exchange, appURL: appURL}
}

// safeReturnTo keeps only same-site relative paths; anything else becomes "/".
// A leading "/" already rules out schemes like https: and javascript:.
func safeReturnTo(s string) string {
	if len(s) == 0 || s[0] != '/' || (len(s) > 1 && (s[1] == '/' || s[1] == '\\')) {
		return "/"
	}
	return s
}

func (h *Handler) secure() bool { return strings.HasPrefix(h.appURL, "https://") }

func (h *Handler) clearCookie(c fiber.Ctx, name, path string) {
	c.Cookie(&fiber.Cookie{
		Name:     name,
		Path:     path,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   h.secure(),
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

// Login starts the OAuth flow: state + PKCE verifier live in a short-lived cookie.
func (h *Handler) Login(c fiber.Ctx) error {
	state, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	c.Cookie(&fiber.Cookie{
		Name:     stateCookie,
		Path:     "/api/v1/auth",
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   h.secure(),
		MaxAge:   int(stateTTL.Seconds()),
		Value: url.Values{
			"s": {state},
			"v": {verifier},
			"r": {safeReturnTo(c.Query("return_to"))},
		}.Encode(),
	})
	return c.Redirect().Status(fiber.StatusFound).To(h.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)))
}

// signInFailed sends the visitor back to path on the site, which says that
// sign-in didn't work. The cause is only logged.
func (h *Handler) signInFailed(c fiber.Ctx, path string) error {
	path, fragment, hasFragment := strings.Cut(path, "#")
	if strings.Contains(path, "?") {
		path += "&signin=failed"
	} else {
		path += "?signin=failed"
	}
	if hasFragment {
		path += "#" + fragment
	}
	return c.Redirect().Status(fiber.StatusFound).To(h.appURL + path)
}

func (h *Handler) Callback(c fiber.Ctx) error {
	h.clearCookie(c, stateCookie, "/api/v1/auth")

	cv, err := url.ParseQuery(c.Cookies(stateCookie))
	if err != nil || cv.Get("s") == "" || cv.Get("s") != c.Query("state") {
		log.Print("google callback: state missing, wrong or expired")
		return h.signInFailed(c, "/")
	}
	back := safeReturnTo(cv.Get("r"))

	switch reason := c.Query("error"); reason {
	case "":
	case "access_denied": // the visitor cancelled
		return c.Redirect().Status(fiber.StatusFound).To(h.appURL + back)
	default:
		log.Printf("google callback: %q", reason)
		return h.signInFailed(c, back)
	}

	claims, err := h.exchange(c.Context(), c.Query("code"), cv.Get("v"))
	if err != nil {
		log.Printf("google exchange: %v", err)
		return h.signInFailed(c, back)
	}
	if !claims.EmailVerified {
		log.Print("google callback: email not verified")
		return h.signInFailed(c, back)
	}

	u, err := h.svc.UpsertGoogleUser(c.Context(), claims.Sub, claims.Email, claims.Name)
	if err != nil {
		middleware.LogError(c.Context(), "sign in: save user", err)
		return h.signInFailed(c, back)
	}

	token, err := h.svc.CreateSession(c.Context(), u.ID)
	if err != nil {
		middleware.LogError(c.Context(), "sign in: create session", err)
		return h.signInFailed(c, back)
	}

	c.Cookie(&fiber.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   h.secure(),
		MaxAge:   int(SessionTTL.Seconds()),
	})
	return c.Redirect().Status(fiber.StatusFound).To(h.appURL + back)
}

func (h *Handler) Logout(c fiber.Ctx) error {
	if token := c.Cookies(SessionCookie); token != "" {
		if err := h.svc.DeleteSession(c.Context(), token); err != nil {
			return err
		}
		h.clearCookie(c, SessionCookie, "/")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) Me(c fiber.Ctx) error {
	id, _ := CurrentUserID(c)
	u, err := h.svc.GetUser(c.Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": u.ID, "email": u.Email, "name": u.Name})
}
