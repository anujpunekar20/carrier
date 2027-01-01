package auth

import (
	"errors"
	"log"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/anujpunekar20/carrier/internal/ent"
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
// A leading "/" already rules out schemes like https: and javascript:. Control
// characters and invalid UTF-8 don't belong in an address unless encoded.
func safeReturnTo(s string) string {
	if !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return "/"
	}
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
	return h.signInStopped(c, path, "failed")
}

// loginBusy and callbackBusy answer for Login and Callback over their limit.
func (h *Handler) loginBusy(c fiber.Ctx) error {
	return h.signInStopped(c, safeReturnTo(c.Query("return_to")), "busy")
}

func (h *Handler) callbackBusy(c fiber.Ctx) error {
	h.clearCookie(c, stateCookie, "/api/v1/auth")
	return h.signInStopped(c, safeReturnTo(signInState(c).Get("r")), "busy")
}

// signInStopped sends the visitor back to path on the site, which shows why.
func (h *Handler) signInStopped(c fiber.Ctx, path, why string) error {
	path, fragment, hasFragment := strings.Cut(path, "#")
	if strings.Contains(path, "?") {
		path += "&signin=" + why
	} else {
		path += "?signin=" + why
	}
	if hasFragment {
		path += "#" + fragment
	}
	return c.Redirect().Status(fiber.StatusFound).To(h.appURL + path)
}

// signInState returns what Login put in the cookie, or nil if this callback
// doesn't belong to it.
func signInState(c fiber.Ctx) url.Values {
	cv, err := url.ParseQuery(c.Cookies(stateCookie))
	if err != nil || cv.Get("s") == "" || cv.Get("s") != c.Query("state") {
		return nil
	}
	return cv
}

// oauthErrors are all the codes OAuth has for a failed exchange (RFC 6749, 5.2).
var oauthErrors = []string{
	"invalid_request",
	"invalid_client",
	"invalid_grant",
	"unauthorized_client",
	"unsupported_grant_type",
	"invalid_scope",
}

// logExchange logs OAuth's code if Google sent one: it tells a wrong client
// secret from an expired sign-in. Anything else Google sent could be private.
func logExchange(c fiber.Ctx, err error) {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && slices.Contains(oauthErrors, re.ErrorCode) {
		log.Print("google exchange: " + re.ErrorCode)
		return
	}
	middleware.LogError(c.Context(), "google exchange", err)
}

func (h *Handler) Callback(c fiber.Ctx) error {
	h.clearCookie(c, stateCookie, "/api/v1/auth")

	cv := signInState(c)
	if cv == nil {
		log.Print("google callback: state missing, wrong or expired")
		return h.signInFailed(c, "/")
	}
	back := safeReturnTo(cv.Get("r"))

	switch c.Query("error") {
	case "":
	case "access_denied": // the visitor cancelled
		return c.Redirect().Status(fiber.StatusFound).To(h.appURL + back)
	default:
		log.Print("google callback: Google reported an error")
		return h.signInFailed(c, back)
	}

	claims, err := h.exchange(c.Context(), c.Query("code"), cv.Get("v"))
	if err != nil {
		logExchange(c, err)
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
	if ent.IsNotFound(err) { // deleted since the session was checked
		return signInRequired(c)
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": u.ID, "email": u.Email, "name": u.Name})
}

// DeleteMe deletes the account and everything in it. The page says which account
// it shows: another tab may have signed in to a different one since.
func (h *Handler) DeleteMe(c fiber.Ctx) error {
	id, _ := CurrentUserID(c)
	if fiber.Query[int](c, "id") != id {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "signed in with another account"})
	}
	if err := h.svc.DeleteUser(c.Context(), id); err != nil {
		return err
	}
	h.clearCookie(c, SessionCookie, "/")
	return c.SendStatus(fiber.StatusNoContent)
}
