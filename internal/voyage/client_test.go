package voyage_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/voyage"
	"go.akshayshah.org/attest"
)

var _ voyage.EmbedFunc = (*voyage.Client)(nil).Embed

type item struct {
	Embedding []float32 `json:"embedding"`
	Index     int       `json:"index"`
}

// vec returns a full-size vector whose first element identifies it.
func vec(first float32) []float32 {
	v := make([]float32, voyage.Dimensions)
	v[0] = first
	return v
}

func body(t *testing.T, items ...item) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"data": items})
	attest.Ok(t, err)
	return string(b)
}

// serve starts a server running h and returns a client for it and a request counter.
func serve(t *testing.T, h func(w http.ResponseWriter, r *http.Request, n int32)) (*voyage.Client, *atomic.Int32) {
	t.Helper()
	calls := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h(w, r, calls.Add(1))
	}))
	t.Cleanup(srv.Close)
	c := voyage.New("test-key")
	c.URL = srv.URL
	c.Backoff = time.Millisecond
	return c, calls
}

func reply(w http.ResponseWriter, status int, s string) {
	w.WriteHeader(status)
	_, _ = io.WriteString(w, s)
}

func TestClient(t *testing.T) {
	t.Run("SendsRequest", func(t *testing.T) {
		ok := body(t, item{vec(1), 0}, item{vec(2), 1})
		var method, auth, contentType, sent string
		c, _ := serve(t, func(w http.ResponseWriter, r *http.Request, _ int32) {
			b, _ := io.ReadAll(r.Body)
			method, auth, contentType, sent = r.Method, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(b)
			reply(w, http.StatusOK, ok)
		})
		_, err := c.Embed(context.Background(), voyage.Document, []string{"a", "b"})
		attest.Ok(t, err)
		attest.Equal(t, method, http.MethodPost)
		attest.Equal(t, auth, "Bearer test-key")
		attest.Equal(t, contentType, "application/json")
		attest.Equal(t, sent, `{"input":["a","b"],"model":"voyage-4","input_type":"document","output_dimension":1024}`)
	})

	t.Run("RestoresOrder", func(t *testing.T) {
		ok := body(t, item{vec(2), 1}, item{vec(1), 0})
		c, _ := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
			reply(w, http.StatusOK, ok)
		})
		got, err := c.Embed(context.Background(), voyage.Query, []string{"a", "b"})
		attest.Ok(t, err)
		attest.Equal(t, got, [][]float32{vec(1), vec(2)})
	})

	t.Run("RetriesThenSucceeds", func(t *testing.T) {
		ok := body(t, item{vec(1), 0})
		var bodies [3]string
		c, calls := serve(t, func(w http.ResponseWriter, r *http.Request, n int32) {
			b, _ := io.ReadAll(r.Body)
			bodies[n-1] = string(b)
			switch n {
			case 1:
				reply(w, http.StatusTooManyRequests, "")
			case 2:
				reply(w, http.StatusServiceUnavailable, "")
			default:
				reply(w, http.StatusOK, ok)
			}
		})
		_, err := c.Embed(context.Background(), voyage.Query, []string{"a"})
		attest.Ok(t, err)
		attest.Equal(t, calls.Load(), int32(3))
		attest.Equal(t, bodies[2], bodies[0])
	})

	t.Run("RetriesTransportError", func(t *testing.T) {
		ok := body(t, item{vec(1), 0})
		c, calls := serve(t, func(w http.ResponseWriter, _ *http.Request, n int32) {
			if n == 1 {
				panic(http.ErrAbortHandler) // drops the connection
			}
			reply(w, http.StatusOK, ok)
		})
		_, err := c.Embed(context.Background(), voyage.Query, []string{"a"})
		attest.Ok(t, err)
		attest.Equal(t, calls.Load(), int32(2))
	})

	t.Run("GivesUp", func(t *testing.T) {
		c, calls := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
			reply(w, http.StatusInternalServerError, "")
		})
		_, err := c.Embed(context.Background(), voyage.Query, []string{"a"})
		attest.Error(t, err)
		attest.True(t, strings.Contains(err.Error(), "500"))
		attest.Equal(t, calls.Load(), int32(4))
	})

	t.Run("DoesNotRetryBadRequest", func(t *testing.T) {
		c, calls := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
			reply(w, http.StatusBadRequest, "response-secret")
		})
		_, err := c.Embed(context.Background(), voyage.Query, []string{"resume-secret"})
		attest.Error(t, err)
		attest.Equal(t, calls.Load(), int32(1))
		attest.True(t, strings.Contains(err.Error(), "400"))
		for _, secret := range []string{"resume-secret", "response-secret", "test-key"} {
			attest.False(t, strings.Contains(err.Error(), secret))
		}
	})

	t.Run("RejectsBadResponse", func(t *testing.T) {
		short := item{make([]float32, voyage.Dimensions-1), 1}
		cases := map[string]string{
			"TooFew":         body(t, item{vec(1), 0}),
			"TooMany":        body(t, item{vec(1), 0}, item{vec(2), 1}, item{vec(3), 2}),
			"DuplicateIndex": body(t, item{vec(1), 0}, item{vec(2), 0}),
			"NegativeIndex":  body(t, item{vec(1), 0}, item{vec(2), -1}),
			"IndexTooLarge":  body(t, item{vec(1), 0}, item{vec(2), 2}),
			"WrongLength":    body(t, item{vec(1), 0}, short),
			// encoding/json would quote the number literal in its error.
			"BadJSON": `{"data":[{"embedding":[987654321e99],"index":0}]}`,
		}
		for name, resp := range cases {
			t.Run(name, func(t *testing.T) {
				c, calls := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
					reply(w, http.StatusOK, resp)
				})
				got, err := c.Embed(context.Background(), voyage.Query, []string{"a", "b"})
				attest.Error(t, err)
				attest.Zero(t, got)
				attest.False(t, strings.Contains(err.Error(), "987654321"))
				attest.Equal(t, calls.Load(), int32(1))
			})
		}
	})

	t.Run("StopsWhenCancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		c, calls := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
			reply(w, http.StatusInternalServerError, "")
			time.AfterFunc(50*time.Millisecond, cancel) // lands during the backoff
		})
		c.Backoff = time.Hour
		start := time.Now()
		_, err := c.Embed(ctx, voyage.Query, []string{"a"})
		attest.ErrorIs(t, err, context.Canceled)
		attest.True(t, time.Since(start) < 5*time.Second)
		attest.Equal(t, calls.Load(), int32(1))
	})

	t.Run("NoKey", func(t *testing.T) {
		c, calls := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
			reply(w, http.StatusOK, "{}")
		})
		keyless := voyage.New("")
		keyless.URL = c.URL
		_, err := keyless.Embed(context.Background(), voyage.Query, []string{"a"})
		attest.ErrorIs(t, err, voyage.ErrNotConfigured)
		attest.Equal(t, calls.Load(), int32(0))
	})
}
