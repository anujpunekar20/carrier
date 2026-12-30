package middleware

import (
	"context"
	"errors"
	"log"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

// ErrorHandler is a Fiber ErrorHandler that always returns JSON.
func ErrorHandler(c fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	msg := "internal server error"

	var fe *fiber.Error
	if errors.As(err, &fe) {
		code = fe.Code
		msg = fe.Message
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

// Register attaches global middleware to app in order: recover → logger → cors.
func Register(app *fiber.App, appURL string) {
	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{AllowOrigins: []string{appURL}, AllowCredentials: true}))
}
