package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/config"
	"go.akshayshah.org/attest"
)

func TestNewConfig(t *testing.T) {
	t.Run("Defaults", func(t *testing.T) {
		t.Setenv("DB_SSLMODE", "")
		t.Setenv("PORT", "")
		t.Setenv("WEB_DIR", "")

		cfg, err := config.NewConfig("")
		attest.Ok(t, err)
		attest.Equal(t, cfg.DBSSLMode, "verify-full")
		attest.Equal(t, cfg.Port, "3000")
		attest.Equal(t, cfg.WebDir, "")
	})
	t.Run("FromEnvironment", func(t *testing.T) {
		t.Setenv("DB_SSLMODE", "disable")
		t.Setenv("PORT", "8080")
		t.Setenv("WEB_DIR", "/web")

		cfg, err := config.NewConfig("")
		attest.Ok(t, err)
		attest.Equal(t, cfg.DBSSLMode, "disable")
		attest.Equal(t, cfg.Port, "8080")
		attest.Equal(t, cfg.WebDir, "/web")
	})
	// The parser quotes the offending text, which may be a secret.
	t.Run("BadEnvFileHidesContents", func(t *testing.T) {
		for name, contents := range map[string]string{
			"UnterminatedQuote": `DB_PASSWORD="hunter2SECRET`,
			"BadVariableName":   "BAD-NAME=1\nDB_PASSWORD=hunter2SECRET\n",
		} {
			t.Run(name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "test.env")
				attest.Ok(t, os.WriteFile(path, []byte(contents), 0o600))

				_, err := config.NewConfig(path)
				attest.Error(t, err)
				message := err.Error()
				attest.False(t, strings.Contains(message, "hunter2SECRET"), attest.Sprintf("%s", message))
				attest.True(t, strings.Contains(message, path), attest.Sprintf("%s", message))
				attest.True(t, strings.Contains(message, "invalid format"), attest.Sprintf("%s", message))
			})
		}
	})
}
