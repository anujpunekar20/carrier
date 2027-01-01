package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"go.akshayshah.org/attest"
)

// Only the database may fail the run, and its error text must stay out of the log.
func TestEmbedJobs(t *testing.T) {
	none := func(context.Context, voyage.InputType, []string) ([][]float32, error) {
		return nil, nil
	}
	for name, tc := range map[string]struct {
		embed   voyage.EmbedFunc
		closed  bool
		want    bool
		wantLog string
	}{
		"NoKey":    {voyage.New("").Embed, false, true, "embedding skipped"},
		"NoVoyage": {failing(errors.New("voyage: unexpected status 401")), false, true, "after 0 jobs: voyage: unexpected status 401"},
		"Database": {none, true, false, "embedding failed after 0 jobs: "},
	} {
		t.Run(name, func(t *testing.T) {
			client := testutil.NewClient(t)
			client.Job.
				Create().
				SetTitle("Engineer").
				SetCompany("Acme").
				SetURL("https://example.com/1").
				SetSource("test").
				SetScrapedAt(time.Now()).
				SaveX(t.Context())
			if tc.closed {
				attest.Ok(t, client.Close())
			}
			var out bytes.Buffer
			log.SetOutput(&out)
			t.Cleanup(func() { log.SetOutput(os.Stderr) })

			attest.Equal(t, embedJobs(jobs.NewService(client), tc.embed), tc.want)
			attest.True(t, strings.Contains(out.String(), tc.wantLog), attest.Sprintf("log: %s", out.String()))
			attest.False(t, strings.Contains(out.String(), "database is closed"))
		})
	}
}

func failing(err error) voyage.EmbedFunc {
	return func(context.Context, voyage.InputType, []string) ([][]float32, error) {
		return nil, err
	}
}
