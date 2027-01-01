package jobs

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
	"github.com/anujpunekar20/carrier/internal/ent/job"
)

// maxSearchWords bounds the query a search builds; later words are ignored.
const maxSearchWords = 10

// The list doesn't show descriptions, so they never leave the database.
var listColumns = slices.DeleteFunc(slices.Clone(job.Columns), func(column string) bool {
	return column == job.FieldDescription || column == job.FieldDescriptionHTML
})

type Service struct {
	db *ent.Client
}

func NewService(db *ent.Client) *Service {
	return &Service{db}
}

type ListJobsParams struct {
	Query          string
	Company        string
	Location       string
	EmploymentType string
	Source         string
	Region         string // "india", "remote" or "india_remote"
	Status         string // "" all, "any" (has an application for this user) or a status value
	HideSenior     bool
	Sort           string // "fit" ranks by resume similarity; anything else is newest first
	Page           int
	Limit          int
}

type ListJobsResult struct {
	Jobs  []*ent.Job `json:"jobs"`
	Total int        `json:"total"`
	Page  int        `json:"page"`
	Limit int        `json:"limit"`
	Sort  string     `json:"sort"` // "fit" when applied
}

type CreateJobInput struct {
	Title          string     `json:"title"`
	Company        string     `json:"company"`
	URL            string     `json:"url"`
	Source         string     `json:"source"`
	ScrapedAt      time.Time  `json:"scraped_at"`
	Location       *string    `json:"location"`
	Salary         *string    `json:"salary"`
	EmploymentType *string    `json:"employment_type"`
	Description    *string    `json:"description"`
	PostedOn       *time.Time `json:"posted_on"`
	// DescriptionHTML is only set by the scraper (after sanitizing).
	// json:"-" keeps it out of the public POST body: accepting raw HTML from
	// clients would be a stored-XSS hole since the frontend renders it.
	DescriptionHTML *string `json:"-"`
	// Region and Senior are derived by the scraper from location and title.
	Region string `json:"-"`
	Senior bool   `json:"-"`
}

func (s *Service) ListJobs(ctx context.Context, userID int, p ListJobsParams) (*ListJobsResult, error) {
	if p.Limit <= 0 || p.Limit > 50 {
		p.Limit = 20
	}
	if p.Page <= 0 {
		p.Page = 1
	}

	q := s.db.Job.Query()

	// Every word must appear somewhere, in any order.
	words := strings.Fields(p.Query)
	for _, w := range words[:min(len(words), maxSearchWords)] {
		q = q.Where(job.Or(
			job.TitleContainsFold(w),
			job.CompanyContainsFold(w),
			job.DescriptionContainsFold(w),
		))
	}
	if p.Company != "" {
		q = q.Where(job.CompanyContainsFold(p.Company))
	}
	if p.Location != "" {
		q = q.Where(job.LocationContainsFold(p.Location))
	}
	if p.EmploymentType != "" {
		q = q.Where(job.EmploymentTypeEqualFold(p.EmploymentType))
	}
	if p.Source != "" {
		q = q.Where(job.SourceEqualFold(p.Source))
	}
	switch p.Region {
	case "india", "remote":
		q = q.Where(job.Region(p.Region))
	case "india_remote":
		q = q.Where(job.RegionIn("india", "remote"))
	}
	if p.HideSenior {
		q = q.Where(job.Senior(false))
	}
	switch {
	case p.Status == "any":
		q = q.Where(job.HasApplicationsWith(application.UserID(userID)))
	case application.StatusValidator(application.Status(p.Status)) == nil:
		q = q.Where(job.HasApplicationsWith(
			application.UserID(userID),
			application.StatusEQ(application.Status(p.Status)),
		))
	}

	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, err
	}

	order, sort, err := s.jobOrder(ctx, userID, p.Sort)
	if err != nil {
		return nil, err
	}

	// Any page after the last one is empty; min keeps a huge one from overflowing.
	q = q.Order(order).
		Offset(min(p.Page-1, total) * p.Limit).
		Limit(p.Limit)
	if userID != 0 {
		q = q.WithApplications(forUser(userID))
	}
	jobs, err := q.Select(listColumns...).All(ctx)
	if err != nil {
		return nil, err
	}

	return &ListJobsResult{
		Jobs:  jobs,
		Total: total,
		Page:  p.Page,
		Limit: p.Limit,
		Sort:  sort,
	}, nil
}

// forUser restricts eager-loaded applications to one user's.
func forUser(userID int) func(*ent.ApplicationQuery) {
	return func(q *ent.ApplicationQuery) { q.Where(application.UserID(userID)) }
}

// GetJob loads a job; userID 0 means anonymous (no applications edge).
func (s *Service) GetJob(ctx context.Context, userID, id int) (*ent.Job, error) {
	q := s.db.Job.Query().Where(job.ID(id))
	if userID != 0 {
		q = q.WithApplications(forUser(userID))
	}
	return q.Only(ctx)
}

func (s *Service) CreateJob(ctx context.Context, input CreateJobInput) (*ent.Job, error) {
	return s.jobCreate(input).Save(ctx)
}

// UpsertScrapedJobs inserts jobs, or refreshes the scraped columns of the existing
// rows with the same URLs. One statement saves them all, or none on an error. If a
// URL comes twice, the last one counts. User-owned data lives in Application rows,
// which are never touched, so re-scraping can't wipe someone's tracking data.
// It returns how many rows are new.
func (s *Service) UpsertScrapedJobs(ctx context.Context, inputs []CreateJobInput) (created int, err error) {
	if len(inputs) == 0 {
		return 0, nil
	}
	urls := make([]string, 0, len(inputs))
	rows := make([]*ent.JobCreate, 0, len(inputs))
	// Postgres can't update a row twice in one statement.
	index := make(map[string]int, len(inputs))
	for i := range inputs {
		url, row := inputs[i].URL, s.jobCreate(inputs[i])
		if first, ok := index[url]; ok {
			rows[first] = row
			continue
		}
		index[url] = len(rows)
		urls = append(urls, url)
		rows = append(rows, row)
	}

	known, err := s.db.Job.Query().
		Where(job.URLIn(urls...)).
		Count(ctx)
	if err != nil {
		return 0, err
	}

	if err := s.db.Job.CreateBulk(rows...).
		OnConflictColumns(job.FieldURL).
		Update(func(u *ent.JobUpsert) {
			u.UpdateTitle()
			u.UpdateCompany()
			u.UpdateSource()
			u.UpdateScrapedAt()
			u.UpdateLocation()
			u.UpdateSalary()
			u.UpdateEmploymentType()
			u.UpdateDescription()
			u.UpdateDescriptionHTML()
			u.UpdatePostedOn()
			u.UpdateRegion()
			u.UpdateSenior()
		}).
		Exec(ctx); err != nil {
		return 0, err
	}
	return len(rows) - known, nil
}

func (s *Service) jobCreate(input CreateJobInput) *ent.JobCreate {
	c := s.db.Job.Create().
		SetTitle(input.Title).
		SetCompany(input.Company).
		SetURL(input.URL).
		SetSource(input.Source).
		SetScrapedAt(input.ScrapedAt).
		SetSenior(input.Senior)

	if input.Region != "" {
		c = c.SetRegion(input.Region)
	}

	if input.Location != nil {
		c = c.SetLocation(*input.Location)
	}
	if input.Salary != nil {
		c = c.SetSalary(*input.Salary)
	}
	if input.EmploymentType != nil {
		c = c.SetEmploymentType(*input.EmploymentType)
	}
	if input.Description != nil {
		c = c.SetDescription(*input.Description)
	}
	if input.PostedOn != nil {
		c = c.SetPostedOn(*input.PostedOn)
	}
	if input.DescriptionHTML != nil {
		c = c.SetDescriptionHTML(*input.DescriptionHTML)
	}
	return c
}

// DeleteStale removes a source's jobs not seen since before, i.e. postings the
// source no longer lists. Jobs anyone has an application for are kept.
func (s *Service) DeleteStale(ctx context.Context, source string, before time.Time) (int, error) {
	return s.db.Job.Delete().
		Where(job.Source(source), job.ScrapedAtLT(before), job.Not(job.HasApplications())).
		Exec(ctx)
}
