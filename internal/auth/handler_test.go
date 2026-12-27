package auth_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/user"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
	"golang.org/x/oauth2"
)

const testAppURL = "http://localhost:5173"

// setupApp mounts the auth routes with a fake Google exchange. The returned
// pointer records the PKCE verifier and call count the fake received.
type fakeExchange struct {
	verifier string
	calls    int
}

func setupApp(t *testing.T, appURL string, claims auth.GoogleClaims, exchErr error) (*fiber.App, *ent.Client, *fakeExchange) {
	t.Helper()
	client := testutil.NewClient(t)
	fx := &fakeExchange{}
	exch := func(_ context.Context, _, verifier string) (auth.GoogleClaims, error) {
		fx.calls++
		fx.verifier = verifier
		return claims, exchErr
	}
	cfg := &oauth2.Config{
		ClientID:    "cid",
		Endpoint:    oauth2.Endpoint{AuthURL: "https://accounts.example/auth", TokenURL: "https://accounts.example/token"},
		RedirectURL: "http://localhost:5173/api/v1/auth/google/callback",
		Scopes:      []string{"openid", "email", "profile"},
	}
	authSvc := auth.NewService(client)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Use(auth.Session(authSvc))
	auth.RegisterRoutes(app.Group("/api/v1"), auth.NewHandler(authSvc, cfg, exch, appURL))
	return app, client, fx
}

// login creates a user with a session and returns its id and cookie header value.
func login(t *testing.T, client *ent.Client, sub string) (int, string) {
	t.Helper()
	u := client.User.Create().SetEmail(sub + "@x.com").SetGoogleSub(sub).SaveX(t.Context())
	token, err := auth.NewService(client).CreateSession(t.Context(), u.ID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return u.ID, auth.SessionCookie + "=" + token
}

func setCookie(resp *http.Response, name string) string {
	for _, h := range resp.Header.Values("Set-Cookie") {
		if strings.HasPrefix(h, name+"=") {
			return h
		}
	}
	return ""
}

func cleared(t *testing.T, header string) {
	t.Helper()
	if header == "" {
		t.Fatal("expected Set-Cookie header, none sent")
	}
	for _, c := range (&http.Response{Header: http.Header{"Set-Cookie": {header}}}).Cookies() {
		if c.MaxAge > 0 || (c.MaxAge == 0 && (c.Expires.IsZero() || c.Expires.After(time.Now()))) {
			t.Fatalf("cookie not cleared: %s", header)
		}
	}
}

func startLogin(t *testing.T, app *fiber.App, returnTo string) (string, string) {
	t.Helper()
	resp := testutil.Do(t, app, http.MethodGet, "/api/v1/auth/google?return_to="+url.QueryEscape(returnTo), nil)
	attest.Equal(t, resp.StatusCode, http.StatusFound)
	loc := resp.Header.Get("Location")
	if !strings.HasPrefix(loc, "https://accounts.example/auth") {
		t.Fatalf("bad location %s", loc)
	}
	u, err := url.Parse(loc)
	attest.Ok(t, err)
	q := u.Query()
	attest.Equal(t, q.Get("code_challenge_method"), "S256")
	attest.Equal(t, q.Get("scope"), "openid email profile")
	h := setCookie(resp, "oauth_state")
	for _, want := range []string{"httponly", "samesite=lax", "path=/api/v1/auth"} {
		if !strings.Contains(strings.ToLower(h), want) {
			t.Fatalf("oauth_state cookie missing %s: %s", want, h)
		}
	}
	return strings.SplitN(h, ";", 2)[0], q.Get("state")
}

func callback(t *testing.T, app *fiber.App, cookie, query string) *http.Response {
	t.Helper()
	return testutil.DoAs(t, app, cookie, http.MethodGet, "/api/v1/auth/google/callback?"+query, nil)
}

var okClaims = auth.GoogleClaims{Sub: "g1", Email: "a@x.com", Name: "A", EmailVerified: true}

func TestAuthHandlers(t *testing.T) {
	t.Run("Callback", func(t *testing.T) {
		t.Run("Success", func(t *testing.T) {
			app, client, fx := setupApp(t, testAppURL, okClaims, nil)
			sc, state := startLogin(t, app, "/jobs/12?x=1")
			resp := callback(t, app, sc, "code=c&state="+url.QueryEscape(state))

			attest.Equal(t, resp.StatusCode, http.StatusFound)
			attest.Equal(t, resp.Header.Get("Location"), "http://localhost:5173/jobs/12?x=1")
			sess := setCookie(resp, "session")
			for _, want := range []string{"httponly", "samesite=lax", "path=/;"} {
				if !strings.Contains(strings.ToLower(sess)+";", want) {
					t.Fatalf("session cookie missing %s: %s", want, sess)
				}
			}
			if strings.Contains(strings.ToLower(sess), "secure") {
				t.Fatalf("session cookie must not be Secure over http: %s", sess)
			}
			cleared(t, setCookie(resp, "oauth_state"))
			attest.True(t, client.User.Query().Where(user.GoogleSub("g1")).ExistX(t.Context()))
			if fx.verifier == "" {
				t.Fatal("verifier not passed to exchange")
			}

			me := testutil.DoAs(t, app, strings.SplitN(sess, ";", 2)[0], http.MethodGet, "/api/v1/auth/me", nil)
			attest.Equal(t, me.StatusCode, http.StatusOK)
			var body struct {
				ID    int
				Email string
				Name  string
			}
			testutil.Decode(t, me, &body)
			attest.Equal(t, body.Email, "a@x.com")
			attest.Equal(t, body.Name, "A")
			attest.True(t, body.ID != 0)
		})

		t.Run("SecureWhenHTTPS", func(t *testing.T) {
			app, _, _ := setupApp(t, "https://carrier.app", okClaims, nil)
			sc, state := startLogin(t, app, "/")
			resp := callback(t, app, sc, "code=c&state="+url.QueryEscape(state))
			attest.Equal(t, resp.StatusCode, http.StatusFound)
			if !strings.Contains(strings.ToLower(setCookie(resp, "session")), "secure") {
				t.Fatal("session cookie should be Secure")
			}
		})

		t.Run("StateMismatch", func(t *testing.T) {
			app, _, fx := setupApp(t, testAppURL, okClaims, nil)
			sc, _ := startLogin(t, app, "/")
			resp := callback(t, app, sc, "code=c&state=wrong")
			attest.Equal(t, resp.StatusCode, http.StatusBadRequest)
			attest.Equal(t, setCookie(resp, "session"), "")
			attest.Equal(t, fx.calls, 0)
		})

		t.Run("MissingStateCookie", func(t *testing.T) {
			app, _, _ := setupApp(t, testAppURL, okClaims, nil)
			_, state := startLogin(t, app, "/")
			resp := callback(t, app, "", "code=c&state="+url.QueryEscape(state))
			attest.Equal(t, resp.StatusCode, http.StatusBadRequest)
			attest.Equal(t, setCookie(resp, "session"), "")
		})

		t.Run("UserCancelled", func(t *testing.T) {
			app, _, fx := setupApp(t, testAppURL, okClaims, nil)
			sc, state := startLogin(t, app, "/jobs/3")
			resp := callback(t, app, sc, "error=access_denied&state="+url.QueryEscape(state))
			attest.Equal(t, resp.StatusCode, http.StatusFound)
			attest.Equal(t, resp.Header.Get("Location"), testAppURL+"/jobs/3")
			attest.Equal(t, setCookie(resp, "session"), "")
			attest.Equal(t, fx.calls, 0)
		})

		t.Run("EmailNotVerified", func(t *testing.T) {
			c := okClaims
			c.EmailVerified = false
			app, client, _ := setupApp(t, testAppURL, c, nil)
			sc, state := startLogin(t, app, "/")
			resp := callback(t, app, sc, "code=c&state="+url.QueryEscape(state))
			attest.Equal(t, resp.StatusCode, http.StatusForbidden)
			attest.Equal(t, setCookie(resp, "session"), "")
			attest.Equal(t, client.User.Query().CountX(t.Context()), 0)
		})

		t.Run("ExchangeError", func(t *testing.T) {
			app, _, _ := setupApp(t, testAppURL, auth.GoogleClaims{}, errors.New("boom"))
			sc, state := startLogin(t, app, "/")
			resp := callback(t, app, sc, "code=c&state="+url.QueryEscape(state))
			attest.Equal(t, resp.StatusCode, http.StatusBadRequest)
			attest.Equal(t, setCookie(resp, "session"), "")
		})
	})

	t.Run("SafeReturnTo", func(t *testing.T) {
		cases := []struct{ in, want string }{
			{"/jobs/1", "/jobs/1"},
			{"/?status=any", "/?status=any"},
			{"", "/"},
			{"//evil.com", "/"},
			{"https://evil.com", "/"},
			{"javascript:alert(1)", "/"},
			{"/\\evil.com", "/"},
		}
		for i, tc := range cases {
			t.Run(fmt.Sprintf("case%d", i), func(t *testing.T) {
				app, _, _ := setupApp(t, testAppURL, okClaims, nil)
				sc, state := startLogin(t, app, tc.in)
				resp := callback(t, app, sc, "code=c&state="+url.QueryEscape(state))
				attest.Equal(t, resp.Header.Get("Location"), testAppURL+tc.want)
			})
		}
	})

	t.Run("Logout", func(t *testing.T) {
		app, client, _ := setupApp(t, testAppURL, okClaims, nil)
		_, cookie := login(t, client, "g2")

		resp := testutil.DoAs(t, app, cookie, http.MethodPost, "/api/v1/auth/logout", nil)
		attest.Equal(t, resp.StatusCode, http.StatusNoContent)
		cleared(t, setCookie(resp, "session"))

		me := testutil.DoAs(t, app, cookie, http.MethodGet, "/api/v1/auth/me", nil)
		attest.Equal(t, me.StatusCode, http.StatusUnauthorized)

		again := testutil.Do(t, app, http.MethodPost, "/api/v1/auth/logout", nil)
		attest.Equal(t, again.StatusCode, http.StatusNoContent)
	})

	t.Run("Logout/NoCookieSetsNoCookie", func(t *testing.T) {
		app, _, _ := setupApp(t, testAppURL, okClaims, nil)
		resp := testutil.Do(t, app, http.MethodPost, "/api/v1/auth/logout", nil)
		attest.Equal(t, resp.StatusCode, http.StatusNoContent)
		attest.Equal(t, setCookie(resp, "session"), "")
	})

	t.Run("Me/Anonymous401", func(t *testing.T) {
		app, _, _ := setupApp(t, testAppURL, okClaims, nil)
		resp := testutil.Do(t, app, http.MethodGet, "/api/v1/auth/me", nil)
		attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
	})
}
