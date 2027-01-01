package middleware

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

// ErrorHandler is a Fiber ErrorHandler that always returns JSON. Errors nobody
// expected are logged here; a handler that logs one itself answers it too.
func ErrorHandler(c fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	msg := "internal server error"

	var fe *fiber.Error
	if errors.As(err, &fe) {
		code = fe.Code
		msg = fe.Message
	} else {
		LogError(c.Context(), c.Method()+" "+c.Route().Path, err)
	}

	return c.Status(code).JSON(fiber.Map{"error": msg})
}

// LogError logs a failed operation by its SQLSTATE, or by the type of the
// innermost error. It never logs the error's text: Postgres messages can quote
// the resume or vector in the query. A client that went away is not a failure.
func LogError(ctx context.Context, op string, err error) {
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return
	}
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) {
		log.Printf("%s: SQLSTATE %s", op, pg.SQLState())
		return
	}
	for inner := err; inner != nil; inner = errors.Unwrap(inner) {
		err = inner
	}
	log.Printf("%s: %T", op, err)
}

// hasNUL reports whether JSON contains \u0000, the only way to write a NUL in
// it. After an odd number of backslashes, \u0000 is visible text.
func hasNUL(json []byte) bool {
	escape := []byte(`\u0000`)
	for {
		i := bytes.Index(json, escape)
		if i < 0 {
			return false
		}
		before := i - len(bytes.TrimRight(json[:i], `\`))
		if before%2 == 0 {
			return true
		}
		json = json[i+len(escape):]
	}
}

// ValidText rejects text that Postgres can't store or compare: NUL characters,
// and query values that aren't UTF-8. JSON bodies are always read as UTF-8.
// It also refuses encoded bodies, which the website never sends, so handlers
// only ever read a body as it arrived.
func ValidText(c fiber.Ctx) error {
	if len(c.Request().Header.PeekAll(fiber.HeaderContentEncoding)) > 0 {
		return fiber.ErrUnsupportedMediaType
	}
	valid := !hasNUL(c.BodyRaw())
	for _, value := range c.Request().URI().QueryArgs().All() {
		valid = valid && utf8.Valid(value) && !bytes.Contains(value, []byte{0})
	}
	if !valid {
		return fiber.NewError(fiber.StatusBadRequest, "invalid characters")
	}
	return c.Next()
}

// securityHeaders sets them last, because answering 304 for a file clears the
// headers set before. hsts tells browsers to always use HTTPS for this address.
func securityHeaders(hsts bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		err := c.Next()
		c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
		c.Set(fiber.HeaderXFrameOptions, "DENY")
		c.Set(fiber.HeaderReferrerPolicy, "strict-origin-when-cross-origin")
		// The page itself holds the rest of the policy (web/app/vite.config.ts). Browsers
		// apply both, so a rule for scripts here would block the page's own.
		c.Set(fiber.HeaderContentSecurityPolicy, "frame-ancestors 'none'")
		if hsts {
			c.Set(fiber.HeaderStrictTransportSecurity, "max-age=31536000")
		}
		return err
	}
}

// Register attaches global middleware to app in order: security headers →
// recover → logger → cors. The headers come first so that a panic has them too.
func Register(app *fiber.App, appURL string) {
	app.Use(securityHeaders(strings.HasPrefix(appURL, "https://")))
	app.Use(recover.New())
	app.Use(logger.New(logger.Config{
		Stream: os.Stdout,
		// Without a terminal, colours are cut out of each line, which then arrives in
		// pieces: lines of requests at the same time would mix.
		DisableColors: true,
		// No ${error}: its text can quote personal data, see LogError. ${path} comes
		// without the query.
		Format: "[${time}] ${ip} ${status} - ${latency} ${method} ${path}\n",
		CustomTags: map[string]logger.LogFunc{
			// Escaped, because fasthttp refuses only ASCII control characters.
			logger.TagPath: func(out logger.Buffer, c fiber.Ctx, _ *logger.Data, _ string) (int, error) {
				quoted := strconv.Quote(c.Path())
				return out.WriteString(quoted[1 : len(quoted)-1])
			},
		},
	}))
	app.Use(cors.New(cors.Config{AllowOrigins: []string{appURL}, AllowCredentials: true}))
}
