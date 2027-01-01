package jobs

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/gofiber/fiber/v3"
)

const maxSearchChars = 200

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service}
}

func (h *Handler) ListJobs(c fiber.Ctx) error {
	params := ListJobsParams{
		Query:          c.Query("q"),
		Company:        c.Query("company"),
		Location:       c.Query("location"),
		EmploymentType: c.Query("employment_type"),
		Source:         c.Query("source"),
		Status:         c.Query("status"),
		Region:         c.Query("region"),
		HideSenior:     fiber.Query[bool](c, "hide_senior"),
		Page:           fiber.Query[int](c, "page", 1),
		Limit:          fiber.Query[int](c, "limit", 20),
		Sort:           c.Query("sort"),
	}

	for _, text := range []string{params.Query, params.Company, params.Location} {
		if utf8.RuneCountInString(text) > maxSearchChars {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": fmt.Sprintf("search text must be at most %d characters", maxSearchChars),
			})
		}
	}

	uid, signedIn := auth.CurrentUserID(c)
	if (params.Status != "" || params.Sort == "fit") && !signedIn {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "sign in required"})
	}

	result, err := h.service.ListJobs(c.Context(), uid, params)
	if err != nil {
		return internalError(c, "list jobs", err)
	}
	return c.JSON(result)
}

func (h *Handler) GetJob(c fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid id",
		})
	}

	uid, _ := auth.CurrentUserID(c)
	j, err := h.service.GetJob(c.Context(), uid, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "job not found",
			})
		}
		return internalError(c, "get job", err)
	}
	return c.JSON(j)
}

func (h *Handler) SaveApplication(c fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var in ApplicationInput
	if len(c.Body()) > 0 {
		if err := c.Bind().JSON(&in); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
		}
	}
	if in.Status != nil && application.StatusValidator(*in.Status) != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "status must be one of: saved, applied, interview, offer, rejected",
		})
	}

	uid, _ := auth.CurrentUserID(c) // routed behind RequireUser
	a, err := h.service.UpsertApplication(c.Context(), uid, id, in)
	if err != nil {
		switch {
		case ent.IsNotFound(err):
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "job not found"})
		case ent.IsValidationError(err):
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "notes must be at most 5000 characters"})
		case ent.IsConstraintError(err): // the account was deleted meanwhile
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "sign in required"})
		}
		return internalError(c, "save application", err)
	}
	return c.JSON(a)
}

func (h *Handler) DeleteApplication(c fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	uid, _ := auth.CurrentUserID(c) // routed behind RequireUser
	if err := h.service.DeleteApplication(c.Context(), uid, id); err != nil {
		if ent.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "application not found"})
		}
		return internalError(c, "delete application", err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// internalError logs err under op and answers 500 without its details.
func internalError(c fiber.Ctx, op string, err error) error {
	middleware.LogError(c.Context(), op, err)
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
}
