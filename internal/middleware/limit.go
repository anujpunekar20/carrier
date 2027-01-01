package middleware

import (
	"net/netip"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// ErrTooMany is what Limit returns for a request over the limit.
var ErrTooMany = fiber.NewError(
	fiber.StatusTooManyRequests,
	"Too many requests. Please try again in a few minutes.",
)

// Limit allows each key maxRequests per window and sets Retry-After on the rest.
// The counts are in memory: every handler has its own, and a restart clears them.
func Limit(maxRequests int, window time.Duration, key func(fiber.Ctx) string) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          maxRequests,
		Expiration:   window,
		KeyGenerator: key,
		LimitReached: func(fiber.Ctx) error { return ErrTooMany },
	})
}

// IPKey is the visitor's network: one IPv4 address, or an IPv6 /64, because one
// visitor can own all of it. Requests without a usable address share one key.
func IPKey(c fiber.Ctx) string {
	addr, err := netip.ParseAddr(c.IP())
	if err != nil {
		return ""
	}
	addr = addr.Unmap() // IPv4 written as IPv6
	return netip.PrefixFrom(addr, min(addr.BitLen(), 64)).Masked().String()
}
