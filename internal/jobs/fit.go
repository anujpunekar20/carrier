package jobs

import (
	"context"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/job"
	"github.com/anujpunekar20/carrier/internal/ent/jobembedding"
	"github.com/anujpunekar20/carrier/internal/ent/resume"
	"github.com/pgvector/pgvector-go"
)

// jobOrder returns the list order for sort and the sort actually applied:
// "fit" for a user with a resume, otherwise "" (newest first).
func (s *Service) jobOrder(ctx context.Context, userID int, sort string) (job.OrderOption, string, error) {
	if sort != "fit" {
		return newest, "", nil
	}
	// Select only the vector: the resume text is never needed here.
	r, err := s.db.Resume.Query().
		Where(resume.UserID(userID)).
		Select(resume.FieldEmbedding).
		Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return newest, "", nil
	case err != nil:
		return nil, "", err
	}
	return byFit(r.Embedding), "fit", nil
}

// newest orders jobs by posting date, latest first. Jobs without a date come
// last (Postgres would put them first); ties break on ID so pages stay stable.
func newest(s *entsql.Selector) {
	job.ByPostedOn(entsql.OrderDesc(), entsql.OrderNullsLast())(s)
	job.ByID(entsql.OrderDesc())(s)
}

// byFit orders jobs by cosine distance to vec, nearest first. Jobs without an
// embedding come last; they and ties follow newest.
func byFit(vec pgvector.Vector) job.OrderOption {
	return func(s *entsql.Selector) {
		e := entsql.Table(jobembedding.Table)
		s.LeftJoin(e).On(s.C(job.FieldID), e.C(jobembedding.FieldJobID))
		s.OrderExpr(entsql.ExprFunc(func(b *entsql.Builder) {
			b.Ident(e.C(jobembedding.FieldEmbedding)).WriteString(" <=> ").Arg(vec).WriteString(" NULLS LAST")
		}))
		newest(s)
	}
}
