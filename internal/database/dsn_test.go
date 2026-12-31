package database_test

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/database"
	"github.com/lib/pq"
	"go.akshayshah.org/attest"
)

func TestDSN(t *testing.T) {
	t.Run("EscapesPassword", func(t *testing.T) {
		cfg := config.Config{
			DBHost:     "db.example.com",
			DBPort:     "6543",
			DBUser:     "anuj",
			DBPassword: "p@ss/w:rd?#%",
			DBName:     "carrier",
			DBSSLMode:  "require",
		}

		u, err := url.Parse(database.DSN(cfg))
		attest.Ok(t, err)
		password, _ := u.User.Password()
		attest.Equal(t, password, cfg.DBPassword)
		attest.Equal(t, u.Hostname(), cfg.DBHost)
		attest.Equal(t, u.Port(), cfg.DBPort)
		attest.Equal(t, u.Query().Get("sslmode"), cfg.DBSSLMode)
	})
	// What the driver reads back, for values that need escaping or are absent.
	t.Run("DriverReadsValues", func(t *testing.T) {
		t.Setenv("PGPASSWORD", "")
		for name, cfg := range map[string]config.Config{
			"SpecialCharacters": {
				DBHost:     "db.example.com",
				DBPort:     "6543",
				DBUser:     `us@er:/?#% '\`,
				DBPassword: `p '\ &=+`,
				DBName:     `na/me?#% '\`,
			},
			"IPv6EmptyPassword": {
				DBHost: "2001:db8::1",
				DBPort: "6543",
				DBUser: "anuj",
				DBName: "carrier",
			},
			"EmptyPort": {
				DBHost: "db.example.com",
				DBUser: "anuj",
				DBName: "carrier",
			},
		} {
			t.Run(name, func(t *testing.T) {
				cfg.DBSSLMode = "verify-full"
				got, err := pq.NewConfig(database.DSN(cfg))
				attest.Ok(t, err)
				wantPort := uint16(6543)
				if cfg.DBPort == "" {
					wantPort = 5432
				}
				attest.Equal(t, got.Host, cfg.DBHost)
				attest.Equal(t, got.Port, wantPort)
				attest.Equal(t, got.User, cfg.DBUser)
				attest.Equal(t, got.Password, cfg.DBPassword)
				attest.Equal(t, got.Database, cfg.DBName)
				attest.Equal(t, string(got.SSLMode), "verify-full")
			})
		}
	})
}

func TestOpen(t *testing.T) {
	t.Run("RequiresTLSByDefault", testRequiresTLSByDefault)

	// The driver's parse errors quote the whole DSN, and both binaries log them.
	for name, tc := range map[string]struct {
		host string
		port string
		want string
	}{
		"PortNotNumeric":    {"db.invalid", "54x", "invalid port"},
		"PortTrailingSpace": {"db.invalid", "1 ", "invalid"},
		"HostTrailingSpace": {"db.invalid ", "1", "invalid"},
		"HostWithPort":      {"db.invalid:1", "1", "invalid"},
		"HostIsURL":         {"https://db.invalid", "1", "invalid"},
		"BracketedIPv6":     {"[::1]", "1", "invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			password := `hunter2 p@:/?#%"SECRET`
			escaped := strings.TrimPrefix(url.UserPassword("", password).String(), ":")
			cfg := config.Config{
				DBHost:     tc.host,
				DBPort:     tc.port,
				DBUser:     "anuj",
				DBPassword: password,
				DBName:     "carrier",
				DBSSLMode:  "verify-full",
			}

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			_, err := database.Open(ctx, database.DSN(cfg))
			attest.Error(t, err)
			message := err.Error()
			attest.False(t, strings.Contains(message, password), attest.Sprintf("%s", message))
			attest.False(t, strings.Contains(message, escaped), attest.Sprintf("%s", message))
			attest.True(t, strings.Contains(message, tc.want), attest.Sprintf("%s", message))
			t.Log(message)
		})
	}
}

// A server without TLS must get nothing after the SSLRequest: no startup packet,
// no password.
func testRequiresTLSByDefault(t *testing.T) {
	var listen net.ListenConfig
	listener, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	attest.Ok(t, err)
	defer func() { _ = listener.Close() }()

	after := make(chan []byte, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		request := make([]byte, 8)
		if _, err := io.ReadFull(conn, request); err != nil || binary.BigEndian.Uint32(request[4:]) != 80877103 {
			after <- request // not an SSLRequest
			return
		}
		_, _ = conn.Write([]byte("N"))
		rest, _ := io.ReadAll(conn)
		after <- rest
	}()

	t.Setenv("DB_SSLMODE", "")
	cfg, err := config.NewConfig("")
	attest.Ok(t, err)
	cfg.DBHost, cfg.DBPort, err = net.SplitHostPort(listener.Addr().String())
	attest.Ok(t, err)
	cfg.DBUser, cfg.DBPassword, cfg.DBName = "anuj", "secret", "carrier"

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = database.Open(ctx, database.DSN(*cfg))
	attest.ErrorIs(t, err, pq.ErrSSLNotSupported)
	attest.Equal(t, len(<-after), 0)
}
