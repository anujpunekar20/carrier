package resume

import (
	"context"
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/gofiber/fiber/v3"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service}
}

// response is the only shape that carries resume text, and only to its owner.
type response struct {
	Text      string    `json:"text"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (h *Handler) Get(c fiber.Ctx) error {
	uid, _ := auth.CurrentUserID(c) // routed behind RequireUser
	r, err := h.service.Get(c.Context(), uid)
	if err != nil {
		return fail(c, "get resume", err)
	}
	return c.JSON(response{
		Text:      r.Text,
		UpdatedAt: r.UpdatedAt,
	})
}

func (h *Handler) Save(c fiber.Ctx) error {
	var in struct {
		Text string `json:"text"`
	}
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	uid, _ := auth.CurrentUserID(c) // routed behind RequireUser
	r, err := h.service.Save(c.Context(), uid, in.Text)
	if err != nil {
		return fail(c, "save resume", err)
	}
	return c.JSON(response{
		Text:      r.Text,
		UpdatedAt: r.UpdatedAt,
	})
}

func (h *Handler) Delete(c fiber.Ctx) error {
	uid, _ := auth.CurrentUserID(c) // routed behind RequireUser
	if err := h.service.Delete(c.Context(), uid); err != nil {
		return fail(c, "delete resume", err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// fail maps a service error to a fixed message; the error itself is never sent.
// Unexpected errors are logged under op.
func fail(c fiber.Ctx, op string, err error) error {
	var input InputError
	var limit limitError
	code, msg := fiber.StatusInternalServerError, "internal server error"
	switch {
	case errors.As(err, &input):
		code, msg = fiber.StatusBadRequest, input.Error()
	case errors.As(err, &limit):
		c.Set(fiber.HeaderRetryAfter, strconv.Itoa(limit.retryAfter))
		code, msg = fiber.StatusTooManyRequests, "You've reached today's limit for saving resumes. Please try again tomorrow."
		if errors.Is(err, ErrSiteLimit) {
			msg = "Resume matching has reached today's limit. Please try again tomorrow."
		}
	case errors.Is(err, voyage.ErrNotConfigured):
		code, msg = fiber.StatusServiceUnavailable, "resume matching is not configured"
	case errors.Is(err, ErrEmbedding):
		// Safe to log: voyage errors carry a status or transport detail, never input.
		if !errors.Is(err, context.Canceled) { // the client went away
			log.Printf("resume embedding: %v", err)
		}
		code, msg = fiber.StatusBadGateway, "matching service unavailable, please try again"
	case errors.Is(err, ErrSuperseded):
		code, msg = fiber.StatusConflict, "Your resume changed while this was saving. Please try again."
	case ent.IsNotFound(err):
		code, msg = fiber.StatusNotFound, "resume not found"
	default:
		middleware.LogError(c.Context(), op, err)
	}
	return c.Status(code).JSON(fiber.Map{"error": msg})
}
