package middleware_test

import (
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

func TestLimit(t *testing.T) {
	setup := func(limit int) *fiber.App {
		app := newApp()
		key := func(c fiber.Ctx) string { return c.Get("Key") }
		app.Get("/", middleware.Limit(limit, time.Minute, key), func(c fiber.Ctx) error {
			return c.SendString("ok")
		})
		return app
	}

	t.Run("Reached", func(t *testing.T) {
		app := setup(2)
		for range 2 {
			resp := testutil.Do(t, app, http.MethodGet, "/", nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)
			attest.Equal(t, resp.Header.Get("Retry-After"), "")
		}
		resp := testutil.Do(t, app, http.MethodGet, "/", nil)
		attest.Equal(t, resp.StatusCode, http.StatusTooManyRequests)
		b, err := io.ReadAll(resp.Body)
		attest.Ok(t, err)
		attest.Equal(t, string(b), `{"error":"Too many requests. Please try again in a few minutes."}`)
		seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
		attest.Ok(t, err)
		attest.True(t, seconds > 0 && seconds <= 60, attest.Sprint(seconds))
	})
	t.Run("AtTheSameMoment", func(t *testing.T) {
		app := setup(10)
		base := testutil.Listen(t, app)
		var allowed atomic.Int32
		var wg sync.WaitGroup
		for range 30 {
			wg.Go(func() {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base, http.NoBody)
				if err != nil {
					return
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					return
				}
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					allowed.Add(1)
				}
			})
		}
		wg.Wait()
		attest.Equal(t, allowed.Load(), 10)
	})
}

func TestIPKey(t *testing.T) {
	const header = "X-Visitor"
	app := fiber.New(fiber.Config{
		ProxyHeader:        header,
		TrustProxy:         true,
		TrustProxyConfig:   fiber.TrustProxyConfig{Loopback: true},
		EnableIPValidation: true,
	})
	app.Get("/", func(c fiber.Ctx) error { return c.SendString(middleware.IPKey(c)) })
	base := testutil.Listen(t, app)

	for name, tc := range map[string]struct {
		sent []string
		want string
	}{
		"IPv4":             {[]string{"203.0.113.7"}, "203.0.113.7/32"},
		"IPv6":             {[]string{"2001:db8:1:2:3:4:5:6"}, "2001:db8:1:2::/64"},
		"IPv6SameNetwork":  {[]string{"2001:DB8:1:2::9"}, "2001:db8:1:2::/64"},
		"IPv6OtherNetwork": {[]string{"2001:db8:1:3::9"}, "2001:db8:1:3::/64"},
		"IPv4AsIPv6":       {[]string{"::ffff:cb00:7107"}, "203.0.113.7/32"},
		// A proxy that overwrites the header sends one address, so the first is as good as any.
		"List":     {[]string{"203.0.113.7, 198.51.100.1"}, "203.0.113.7/32"},
		"Repeated": {[]string{"203.0.113.7", "198.51.100.1"}, "203.0.113.7/32"},
		// The rest say nothing certain about the visitor: the connection counts.
		"None":      {nil, "127.0.0.1/32"},
		"Empty":     {[]string{""}, "127.0.0.1/32"},
		"Malformed": {[]string{"203.0.113.7:80"}, "127.0.0.1/32"},
		"Text":      {[]string{"' or 1=1"}, "127.0.0.1/32"},
		"Dotted":    {[]string{"::ffff:203.0.113.7"}, "127.0.0.1/32"}, // Fiber doesn't read this form
		"Zone":      {[]string{"fe80::1%eth0"}, "127.0.0.1/32"},
	} {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base, http.NoBody)
			attest.Ok(t, err)
			req.Header[header] = tc.sent
			resp, err := http.DefaultClient.Do(req)
			attest.Ok(t, err)
			defer resp.Body.Close() //nolint:errcheck
			b, err := io.ReadAll(resp.Body)
			attest.Ok(t, err)
			attest.Equal(t, string(b), tc.want)
		})
	}
	t.Run("NoAddress", func(t *testing.T) {
		app := fiber.New(fiber.Config{
			ProxyHeader:      header,
			TrustProxy:       true,
			TrustProxyConfig: fiber.TrustProxyConfig{Proxies: []string{"0.0.0.0"}},
		})
		app.Get("/", func(c fiber.Ctx) error { return c.SendString(middleware.IPKey(c)) })
		resp := testutil.Do(t, app, http.MethodGet, "/", nil)
		attest.Equal(t, resp.StatusCode, http.StatusOK)
		b, err := io.ReadAll(resp.Body)
		attest.Ok(t, err)
		attest.Equal(t, string(b), "")
	})
}
