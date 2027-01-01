package auth_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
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
	h := auth.NewHandler(authSvc, cfg, exch, appURL)
	auth.RegisterSignIn(app.Group("/api/v1"), h)
	auth.RegisterRoutes(app.Group("/api/v1", auth.Session(authSvc)), h)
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

// mePath is where the user is deleted.
func mePath(userID int) string { return fmt.Sprintf("/api/v1/auth/me?id=%d", userID) }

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

// signInFailed checks that the visitor is sent to want on the site, signed out.
func signInFailed(t *testing.T, resp *http.Response, want string) {
	t.Helper()
	attest.Equal(t, resp.StatusCode, http.StatusFound)
	attest.Equal(t, resp.Header.Get("Location"), testAppURL+want)
	attest.Equal(t, setCookie(resp, "session"), "")
	cleared(t, setCookie(resp, "oauth_state"))
}

// captureLog returns what is logged until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	flags := log.Flags()
	log.SetOutput(&logged)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		log.SetFlags(flags)
	})
	return &logged
}

type failingMutator struct{}

func (failingMutator) Mutate(context.Context, ent.Mutation) (ent.Value, error) {
	return nil, errors.New("private text")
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

		// Someone else's address must not decide where the visitor lands, so these go to "/".
		for name, tc := range map[string]struct{ cookie, query string }{
			"StateMismatch":    {"", "code=c&state=wrong"},
			"StateMissing":     {"", "code=c"},
			"NoStateCookie":    {"other=1", "code=c&state=x"},
			"BrokenCookie":     {"oauth_state=%zz", "code=c&state=x"},
			"CancelledNoState": {"other=1", "error=access_denied&state=x"},
		} {
			t.Run(name, func(t *testing.T) {
				app, _, fx := setupApp(t, testAppURL, okClaims, nil)
				sc, _ := startLogin(t, app, "/jobs/3")
				if tc.cookie != "" {
					sc = tc.cookie
				}
				logged := captureLog(t)
				signInFailed(t, callback(t, app, sc, tc.query), "/?signin=failed")
				attest.Equal(t, fx.calls, 0)
				attest.Equal(t, logged.String(), "google callback: state missing, wrong or expired\n")
			})
		}

		t.Run("OtherGoogleError", func(t *testing.T) {
			app, _, fx := setupApp(t, testAppURL, okClaims, nil)
			sc, state := startLogin(t, app, "/jobs/3")
			resp := callback(t, app, sc, "error=server_error&state="+url.QueryEscape(state))
			signInFailed(t, resp, "/jobs/3?signin=failed")
			attest.Equal(t, fx.calls, 0)
		})

		t.Run("UserCancelled", func(t *testing.T) {
			app, _, fx := setupApp(t, testAppURL, okClaims, nil)
			sc, state := startLogin(t, app, "/jobs/3")
			resp := callback(t, app, sc, "error=access_denied&state="+url.QueryEscape(state))
			attest.Equal(t, resp.StatusCode, http.StatusFound)
			attest.Equal(t, resp.Header.Get("Location"), testAppURL+"/jobs/3")
			attest.Equal(t, setCookie(resp, "session"), "")
			cleared(t, setCookie(resp, "oauth_state"))
			attest.Equal(t, fx.calls, 0)
		})

		t.Run("EmailNotVerified", func(t *testing.T) {
			c := okClaims
			c.EmailVerified = false
			app, client, _ := setupApp(t, testAppURL, c, nil)
			sc, state := startLogin(t, app, "/")
			logged := captureLog(t)
			signInFailed(t, callback(t, app, sc, "code=c&state="+url.QueryEscape(state)), "/?signin=failed")
			attest.Equal(t, logged.String(), "google callback: email not verified\n")
			attest.Equal(t, client.User.Query().CountX(t.Context()), 0)
		})

		t.Run("ExchangeError", func(t *testing.T) {
			for i, tc := range []struct{ from, want string }{
				{"/", "/?signin=failed"},
				{"/jobs/3", "/jobs/3?signin=failed"},
				{"/?q=a%20b&page=2", "/?q=a%20b&page=2&signin=failed"},
				{"/jobs/3#notes", "/jobs/3?signin=failed#notes"},
				{"/?q=c%23#top?x", "/?q=c%23&signin=failed#top?x"},
				{"//evil.com/?q=go", "/?signin=failed"},
				{"/?signin=failed", "/?signin=failed&signin=failed"}, // the site removes both
				{"/?q=100%&status=x", "/?q=100%&status=x&signin=failed"},
			} {
				t.Run(fmt.Sprintf("case%d", i), func(t *testing.T) {
					app, _, _ := setupApp(t, testAppURL, auth.GoogleClaims{}, errors.New("boom"))
					sc, state := startLogin(t, app, tc.from)
					signInFailed(t, callback(t, app, sc, "code=c&state="+url.QueryEscape(state)), tc.want)
				})
			}
		})

		// Google's answers can hold a token or an email address, so only OAuth's own
		// codes are logged.
		t.Run("ErrorTextNotLogged", func(t *testing.T) {
			for code, want := range map[string]string{
				"invalid_client":    "invalid_client",
				"invalid_grant":     "invalid_grant",
				"private text":      "*oauth2.RetrieveError",
				"invalid_grant a@x": "*oauth2.RetrieveError",
				"":                  "*oauth2.RetrieveError",
			} {
				app, _, _ := setupApp(t, testAppURL, auth.GoogleClaims{}, fmt.Errorf("private text: %w", &oauth2.RetrieveError{
					Response:         &http.Response{Status: "400 Bad Request"},
					Body:             []byte("private text"),
					ErrorCode:        code,
					ErrorDescription: "private text",
				}))
				logged := captureLog(t)
				sc, state := startLogin(t, app, "/")
				signInFailed(t, callback(t, app, sc, "code=c&state="+url.QueryEscape(state)), "/?signin=failed")
				attest.Equal(t, logged.String(), "google exchange: "+want+"\n")
			}
			app, _, _ := setupApp(t, testAppURL, okClaims, nil)
			logged := captureLog(t)
			sc, state := startLogin(t, app, "/")
			signInFailed(t, callback(t, app, sc, "error=private+text&state="+url.QueryEscape(state)), "/?signin=failed")
			attest.Equal(t, logged.String(), "google callback: Google reported an error\n")
		})

		t.Run("AccountDeletedMeanwhile", func(t *testing.T) {
			app, client, _ := setupApp(t, testAppURL, okClaims, nil)
			client.Session.Use(func(next ent.Mutator) ent.Mutator {
				return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
					client.User.Delete().ExecX(ctx)
					return next.Mutate(ctx, m)
				})
			})
			sc, state := startLogin(t, app, "/")
			signInFailed(t, callback(t, app, sc, "code=c&state="+url.QueryEscape(state)), "/?signin=failed")
			attest.Equal(t, client.User.Query().CountX(t.Context())+client.Session.Query().CountX(t.Context()), 0)
		})

		t.Run("DatabaseError", func(t *testing.T) {
			for name, fail := range map[string]func(*ent.Client){
				"User": func(c *ent.Client) {
					c.User.Use(func(ent.Mutator) ent.Mutator { return failingMutator{} })
				},
				"Session": func(c *ent.Client) {
					c.Session.Use(func(ent.Mutator) ent.Mutator { return failingMutator{} })
				},
				// With an old session cookie the middleware would ask the database first.
				"OldSession": func(c *ent.Client) { _ = c.Close() },
			} {
				t.Run(name, func(t *testing.T) {
					app, client, _ := setupApp(t, testAppURL, okClaims, nil)
					_, session := login(t, client, "old")
					sc, state := startLogin(t, app, "/jobs/3")
					fail(client)

					logged := captureLog(t)
					resp := callback(t, app, sc+"; "+session, "code=c&state="+url.QueryEscape(state))

					signInFailed(t, resp, "/jobs/3?signin=failed")
					attest.True(t, strings.Contains(logged.String(), "sign in: "))
					attest.False(t, strings.Contains(logged.String(), "private"))
				})
			}
		})
	})

	// Login and callback are pages, so over their limit they lead back to the site.
	t.Run("TooMany", func(t *testing.T) {
		const login, callback = "/api/v1/auth/google", "/api/v1/auth/google/callback"
		// use sends as many requests to path as are allowed.
		use := func(t *testing.T, app *fiber.App, path string) {
			t.Helper()
			for range 20 {
				resp := testutil.Do(t, app, http.MethodGet, path, nil)
				attest.Equal(t, resp.StatusCode, http.StatusFound)
				attest.False(t, strings.Contains(resp.Header.Get("Location"), "signin=busy"))
			}
		}
		for i, tc := range []struct{ query, want string }{
			{"", "/?signin=busy"},
			{"?return_to=/jobs/3", "/jobs/3?signin=busy"},
			{"?return_to=%2F%3Fq%3Dgo%23top", "/?q=go&signin=busy#top"},
			{"?return_to=//evil.com", "/?signin=busy"},
			{"?return_to=https%3A%2F%2Fevil.com/", "/?signin=busy"},
		} {
			t.Run(fmt.Sprintf("Login/case%d", i), func(t *testing.T) {
				app, _, _ := setupApp(t, testAppURL, okClaims, nil)
				use(t, app, login)
				resp := testutil.Do(t, app, http.MethodGet, login+tc.query, nil)
				attest.Equal(t, resp.StatusCode, http.StatusFound)
				attest.Equal(t, resp.Header.Get("Location"), testAppURL+tc.want)
				attest.Equal(t, setCookie(resp, "oauth_state"), "")
			})
		}
		t.Run("LoginOddAddress", func(t *testing.T) {
			app, _, _ := setupApp(t, testAppURL, okClaims, nil)
			use(t, app, "/API/v1/auth/google/")
			resp := testutil.Do(t, app, http.MethodGet, login, nil)
			attest.Equal(t, resp.Header.Get("Location"), testAppURL+"/?signin=busy")
		})
		for name, tc := range map[string]struct{ state, want string }{
			"Callback":           {"", "/jobs/3?signin=busy"},
			"CallbackWrongState": {"wrong", "/?signin=busy"},
		} {
			t.Run(name, func(t *testing.T) {
				app, client, fx := setupApp(t, testAppURL, okClaims, nil)
				sc, state := startLogin(t, app, "/jobs/3")
				use(t, app, callback)
				resp := testutil.DoAs(t, app, sc, http.MethodGet, callback+"?code=c&return_to=/jobs/9&state="+url.QueryEscape(cmp.Or(tc.state, state)), nil)
				signInFailed(t, resp, tc.want)
				attest.Equal(t, fx.calls, 0)
				attest.Equal(t, client.User.Query().CountX(t.Context()), 0)
			})
		}
		t.Run("CountedSeparately", func(t *testing.T) {
			app, _, fx := setupApp(t, testAppURL, okClaims, nil)
			sc, state := startLogin(t, app, "/jobs/3")
			for range 19 {
				testutil.Do(t, app, http.MethodGet, login, nil)
			}
			resp := testutil.DoAs(t, app, sc, http.MethodGet, callback+"?code=c&state="+url.QueryEscape(state), nil)
			attest.Equal(t, resp.Header.Get("Location"), testAppURL+"/jobs/3")
			attest.Equal(t, fx.calls, 1)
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
			{"/\x00x", "/"},
			{"/jobs/1\r\nX: y", "/"},
			{"/\t/evil.com", "/"},
			{"/?q=\x7f", "/"},
			{"/?q=\u0085", "/"},
			{"/?q=\xff", "/"},
			{"/?q=%00%FF", "/?q=%00%FF"}, // encoded, so safe in an address
			{"/?q=%E8%AA%9E", "/?q=%E8%AA%9E"},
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
		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			app, _, _ := setupApp(t, testAppURL, okClaims, nil)
			resp := testutil.Do(t, app, method, "/api/v1/auth/me", nil)
			attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("Me/DeletedMeanwhile401", func(t *testing.T) {
		app, client, _ := setupApp(t, testAppURL, okClaims, nil)
		_, cookie := login(t, client, "a")
		client.User.Intercept(ent.InterceptFunc(func(next ent.Querier) ent.Querier {
			return ent.QuerierFunc(func(ctx context.Context, q ent.Query) (ent.Value, error) {
				client.User.Delete().ExecX(ctx)
				return next.Query(ctx, q)
			})
		}))
		resp := testutil.DoAs(t, app, cookie, http.MethodGet, "/api/v1/auth/me", nil)
		attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
	})

	t.Run("DeleteMe", func(t *testing.T) {
		app, client, _ := setupApp(t, testAppURL, okClaims, nil)
		uid, cookie := login(t, client, "a")
		token, err := auth.NewService(client).CreateSession(t.Context(), uid)
		attest.Ok(t, err)
		device := auth.SessionCookie + "=" + token
		_, other := login(t, client, "b")

		resp := testutil.DoAs(t, app, cookie, http.MethodDelete, mePath(uid), nil)
		attest.Equal(t, resp.StatusCode, http.StatusNoContent)
		cleared(t, setCookie(resp, "session"))

		for cookie, want := range map[string]int{
			cookie: http.StatusUnauthorized,
			device: http.StatusUnauthorized,
			other:  http.StatusOK,
		} {
			resp := testutil.DoAs(t, app, cookie, http.MethodGet, "/api/v1/auth/me", nil)
			attest.Equal(t, resp.StatusCode, want)
		}
		again := testutil.DoAs(t, app, cookie, http.MethodDelete, mePath(uid), nil)
		attest.Equal(t, again.StatusCode, http.StatusUnauthorized)
	})

	// The page shows one account, but another tab has signed in to a second one.
	t.Run("DeleteMe/NotTheAccountShown", func(t *testing.T) {
		app, client, _ := setupApp(t, testAppURL, okClaims, nil)
		shown, _ := login(t, client, "a")
		signedIn, cookie := login(t, client, "b")
		for _, query := range []string{
			fmt.Sprintf("?id=%d", shown),
			fmt.Sprintf("?id=%dx", signedIn),
			"?id=",
			"?id=0",
			"",
		} {
			resp := testutil.DoAs(t, app, cookie, http.MethodDelete, "/api/v1/auth/me"+query, nil)
			attest.Equal(t, resp.StatusCode, http.StatusConflict, attest.Sprint(query))
			var answer struct{ Error string }
			testutil.Decode(t, resp, &answer)
			attest.Equal(t, answer.Error, "signed in with another account")
			attest.Equal(t, setCookie(resp, "session"), "")
			attest.Equal(t, client.User.Query().CountX(t.Context()), 2)
		}
	})

	// Nothing is deleted, so the visitor stays signed in.
	t.Run("DeleteMe/Fails", func(t *testing.T) {
		app, client, _ := setupApp(t, testAppURL, okClaims, nil)
		uid, cookie := login(t, client, "a")
		client.User.Use(func(ent.Mutator) ent.Mutator { return failingMutator{} })
		logged := captureLog(t)
		resp := testutil.DoAs(t, app, cookie, http.MethodDelete, mePath(uid), nil)
		attest.Equal(t, resp.StatusCode, http.StatusInternalServerError)
		attest.Equal(t, setCookie(resp, "session"), "")
		attest.Equal(t, logged.String(), "DELETE /api/v1/auth/me: *errors.errorString\n")
		resp = testutil.DoAs(t, app, cookie, http.MethodGet, "/api/v1/auth/me", nil)
		attest.Equal(t, resp.StatusCode, http.StatusOK)
	})
}
