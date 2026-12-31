// Package web serves the built website.
package web

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
)

// Register serves the website in dir, and its page (200.html) for every address
// that isn't a file, so reloading /jobs/1 works. It does nothing if dir is
// empty, and panics if dir has no page: a broken image must not start.
//
// Register it last. It is one GET route because Fiber adds the HEAD routes after
// everything else, so middleware here would answer HEAD for other routes.
func Register(app *fiber.App, dir string) {
	if dir == "" {
		return
	}
	page, err := os.ReadFile(filepath.Join(filepath.Clean(dir), "200.html"))
	if err != nil {
		panic("web: " + err.Error())
	}

	files := static.New(dir, static.Config{
		// static decodes again and reads \ as /, so such an address could name
		// another file than under() sees. No built file has either character.
		Next: func(c fiber.Ctx) bool {
			return bytes.ContainsAny(c.RequestCtx().Path(), "%\\")
		},
		ModifyResponse: func(c fiber.Ctx) error {
			// Only these files have their content's hash in their name.
			if c.Response().StatusCode() < fiber.StatusBadRequest && under(c, "/_app/immutable/") {
				c.Set(fiber.HeaderCacheControl, "public, max-age=31536000, immutable")
			} else {
				c.Set(fiber.HeaderCacheControl, "no-cache")
			}
			return nil
		},
	})

	app.Get("/*", files, func(c fiber.Ctx) error {
		// A missing script or style is an error, not the page. A proxy must not
		// keep that answer: a later deployment may have the file.
		if under(c, "/_app/") {
			c.Set(fiber.HeaderCacheControl, "no-store")
			return fiber.ErrNotFound
		}
		// An API address written so that no /api route matched, such as //api/v1/nope.
		if under(c, "/api/") {
			return fiber.ErrNotFound
		}
		c.Set(fiber.HeaderCacheControl, "no-cache")
		c.Type("html", "utf-8")
		return c.Send(page)
	})
}

// under reports whether the address is inside prefix, after one decoding and
// cleaning; c.Path() is as typed. It names the file served only because static
// isn't asked for paths it would decode further.
func under(c fiber.Ctx, prefix string) bool {
	return bytes.HasPrefix(c.RequestCtx().Path(), []byte(prefix))
}
