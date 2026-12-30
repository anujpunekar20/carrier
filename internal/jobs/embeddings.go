package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"unicode/utf8"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/job"
	"github.com/anujpunekar20/carrier/internal/ent/jobembedding"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/pgvector/pgvector-go"
)

const (
	embedPageSize = 500
	maxBatchJobs  = 100
	maxBatchRunes = 300_000
	maxInputRunes = 24_000
)

// EmbedPending embeds every job that has no embedding or whose content changed
// since it was embedded. Each batch is stored before the next is requested.
// It returns the number of jobs saved, also on error.
func (s *Service) EmbedPending(ctx context.Context, embed voyage.EmbedFunc) (int, error) {
	var (
		saved int
		runes int
		texts []string
		rows  []*ent.JobEmbeddingCreate
	)
	flush := func() error {
		if len(texts) == 0 {
			return nil
		}
		vectors, err := embed(ctx, voyage.Document, texts)
		if err != nil {
			return fmt.Errorf("embed jobs: %w", err)
		}
		for i, row := range rows {
			row.SetEmbedding(pgvector.NewVector(vectors[i]))
		}
		if err := s.db.JobEmbedding.CreateBulk(rows...).
			OnConflictColumns(jobembedding.FieldJobID).
			UpdateNewValues().
			Exec(ctx); err != nil {
			return fmt.Errorf("store embeddings: %w", err)
		}
		saved += len(rows)
		runes, texts, rows = 0, nil, nil
		return nil
	}

	for lastID := 0; ; {
		page, err := s.db.Job.Query().
			Where(job.IDGT(lastID)).
			Order(job.ByID()).
			Limit(embedPageSize).
			WithEmbedding(func(q *ent.JobEmbeddingQuery) { q.Select(jobembedding.FieldContentHash) }).
			Select(job.FieldTitle, job.FieldCompany, job.FieldDescription).
			All(ctx)
		if err != nil {
			return saved, fmt.Errorf("list jobs to embed: %w", err)
		}
		for _, j := range page {
			lastID = j.ID
			text, n := embeddingInput(j)
			sum := sha256.Sum256([]byte(voyage.Model + "\n" + text))
			hash := hex.EncodeToString(sum[:])
			if e := j.Edges.Embedding; e != nil && e.ContentHash == hash {
				continue
			}
			if len(texts) == maxBatchJobs || runes+n > maxBatchRunes {
				if err := flush(); err != nil {
					return saved, err
				}
			}
			runes += n
			texts = append(texts, text)
			rows = append(rows, s.db.JobEmbedding.Create().
				SetJobID(j.ID).
				SetContentHash(hash))
		}
		if len(page) < embedPageSize {
			break
		}
	}
	err := flush()
	return saved, err
}

// embeddingInput is the text embedded for a job, cut to maxInputRunes, and its
// length in runes.
func embeddingInput(j *ent.Job) (string, int) {
	text := j.Title + "\n" + j.Company + "\n\n" + j.Description
	n := utf8.RuneCountInString(text)
	if n <= maxInputRunes {
		return text, n
	}
	return string([]rune(text)[:maxInputRunes]), maxInputRunes
}
