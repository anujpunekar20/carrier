package auth_test

import (
	"testing"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/testutil"
)

func TestAuthPostgres(t *testing.T) {
	t.Run("DeleteUser", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		testDeleteUser(t, auth.NewService(client), client)
	})
}
