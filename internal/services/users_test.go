package services_test

import (
	"testing"

	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

func TestUserService(t *testing.T) {
	t.Run("EnsureUser/Idempotent", func(t *testing.T) {
		svc := services.NewUserService(testutil.NewClient(t))
		a, err := svc.EnsureUser(t.Context(), "local@carrier.local")
		attest.Ok(t, err)
		b, err := svc.EnsureUser(t.Context(), "local@carrier.local")
		attest.Ok(t, err)
		attest.Equal(t, a.ID, b.ID)
	})
}
