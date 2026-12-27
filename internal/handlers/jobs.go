package handlers

import (
	"strconv"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/gofiber/fiber/v3"
)

// currentUserID returns the signed-in user's id; ok is false when anonymous.
func currentUserID(c fiber.Ctx) (int, bool) {
	id := fiber.Locals[int](c, "user_id")
	return id, id != 0
}

type JobHandler struct {
	service *services.JobService
}

func NewJobHandler(service *services.JobService) *JobHandler {
	return &JobHandler{service}
}

func (h *JobHandler) ListJobs(c fiber.Ctx) error {
	params := services.ListJobsParams{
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
	}

	uid, signedIn := currentUserID(c)
	if params.Status != "" && !signedIn {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "sign in required"})
	}
	result, err := h.service.ListJobs(c.Context(), uid, params)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "internal server error",
		})
	}
	return c.JSON(result)
}

func (h *JobHandler) GetJob(c fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid id",
		})
	}

	uid, _ := currentUserID(c)
	j, err := h.service.GetJob(c.Context(), uid, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "job not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "internal server error",
		})
	}
	return c.JSON(j)
}

func (h *JobHandler) SaveApplication(c fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var in services.ApplicationInput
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

	uid, _ := currentUserID(c) // routed behind RequireUser
	a, err := h.service.UpsertApplication(c.Context(), uid, id, in)
	if err != nil {
		switch {
		case ent.IsNotFound(err):
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "job not found"})
		case ent.IsValidationError(err):
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "notes must be at most 5000 characters"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
	return c.JSON(a)
}

func (h *JobHandler) DeleteApplication(c fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	uid, _ := currentUserID(c) // routed behind RequireUser
	if err := h.service.DeleteApplication(c.Context(), uid, id); err != nil {
		if ent.IsNotFound(err) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "application not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
	return c.SendStatus(fiber.StatusNoContent)
}
