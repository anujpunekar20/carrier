# Phase C: Per-user Applications Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move `status`/`notes` off the shared `Job` row into a per-user `Application(user, job, status, notes)` entity. There is one placeholder user until Phase D adds sign-in.

**Architecture:**
- **Data model:** new Ent entities `User` and `Application`. `Application` has M2O edges to `User` and `Job`, a unique `(user_id, job_id)`, and is cascade-deleted with its `Job`.
- **Current user:** a middleware puts the user ID in `c.Locals("user_id")`. That middleware is the only seam Phase D replaces.
- **Responses:** job list and detail eager-load only the current user's application under `edges.applications`. A `status` list param drives the "my jobs" view.

**Tech Stack:** Go 1.25, Fiber v3, Ent (sql/upsert feature on), SQLite tests via `testutil.NewClient`, SvelteKit 5 + Tailwind v4.

**Spec:** `docs/superpowers/specs/2026-12-07-phase-c-applications-design.md`

## Global Constraints

- Work on branch `feature/phase-c-applications` created from `main` (PR #22 is separate and stays untouched).
- **Never `git commit` / `git push`**. Stage changes and stop. The user approves commits. Run `make check` before asking.
- Notes limit: **5000 characters counted with `utf8.RuneCountInString`**. Don't use Ent `MaxLen`, which counts bytes.
- Status values: `saved, applied, interview, offer, rejected`. The default is `saved`.
- Placeholder user email: `local@carrier.local`.
- Handlers read the user only via `c.Locals("user_id")`. No handler or service reads a global user.
- Tests: one top-level `Test…` per area with `t.Run` subtests. Each subtest builds its own DB (`testutil.NewClient` / existing `setup(t)`). Assertions use the existing `attest` package.
- `internal/ent/` (except `schema/`) is generated. Edit the schema, then run `make gen`.

## Review Focus

1. **Cross-user leakage:** user B must never see user A's application in list, detail, or the `status` filter. Tests are in Task 1 (`ListJobs/OnlyOwnApplication`) and Task 2 (`ListJobs/edge only for current user`).
2. **Re-saving must not wipe notes:** a PUT with only `status` must not clear existing notes, and a PUT with only `notes` must not reset `status`. Tested in Task 1 (`UpsertApplication/PartialUpdateKeepsOtherField`).
3. **Notes limit with multi-byte text:** exactly 5000 `"é"`/emoji characters is accepted, 5001 ASCII is rejected with 400. This includes the update-on-conflict path. Tested in Task 1 (`UpsertApplication/NotesLimit`) and Task 2.
4. **Saving an unknown or pruned job** returns 404, not 500 (FK error). Tested in Task 1 (`UpsertApplication/UnknownJob`) and Task 2.
5. **Re-scrape keeps applications:** the upsert refreshes the job and the application survives. Pruning keeps any job with an application from any user. Tested in Task 1 (runner tests).

---

### Task 1: Data model + service layer

**Files:**
- Create: `internal/ent/schema/user.go`, `internal/ent/schema/application.go`, `internal/services/users.go`, `internal/services/users_test.go`, `internal/services/applications.go`
- Modify:
  - `internal/ent/schema/job.go`: drop `status`, `notes`. Add edge.
  - `internal/services/jobs.go`: `ListJobs`, `GetJob`, `DeleteStale`. Delete `UpdateJobInput`/`UpdateJob`.
  - `internal/services/jobs_test.go`
  - `internal/scraper/runner_test.go`
  - `internal/handlers/jobs.go`: temporarily pass a user ID so it compiles. Delete `UpdateJob`.
  - `internal/handlers/jobs_test.go`: delete the `UpdateJob` subtests.
  - `internal/routes/routes.go`: drop the PATCH route.
- Regenerated: `internal/ent/...` via `make gen`.

**Interfaces:**
- Produces (schema):
  - `User`: `email` (string, unique), `created_at` (default `time.Now`, immutable). Edge `applications` (To Application).
  - `Application`:
    - `status` enum (values above, default `saved`).
    - `notes` Text, optional, `.Validate(maxNotes)` where `maxNotes` returns an error if `utf8.RuneCountInString(s) > 5000`.
    - `created_at` (default now, immutable), `updated_at` (default now, `UpdateDefault(time.Now)`).
    - `user_id` int, `job_id` int (edge fields, required).
    - Edges `user` (From User.applications, Field `user_id`, Unique, Required) and `job` (From Job.applications, Field `job_id`, Unique, Required).
    - Index `index.Fields("user_id", "job_id").Unique()`.
  - `Job` edge `applications` (To Application) with `entsql.OnDelete(entsql.Cascade)` annotation.
- Produces (services):
  - `type UserService struct`, `NewUserService(db *ent.Client) *UserService`
  - `(*UserService) EnsureUser(ctx, email string) (*ent.User, error)`: find-or-create by email, idempotent. Phase D reuses it for Google logins.
  - `ListJobsParams.Status string`: `""` all, `"any"` has an application for this user, or one of the five status values.
  - `(*JobService) ListJobs(ctx, userID int, p ListJobsParams) (*ListJobsResult, error)`
  - `(*JobService) GetJob(ctx, userID, id int) (*ent.Job, error)`
    - Both eager-load `WithApplications(func(q *ent.ApplicationQuery){ q.Where(application.UserID(userID)) })`.
  - `type ApplicationInput struct { Status *application.Status \`json:"status"\`; Notes *string \`json:"notes"\` }`
  - `(*JobService) UpsertApplication(ctx, userID, jobID int, in ApplicationInput) (*ent.Application, error)`
  - `(*JobService) DeleteApplication(ctx, userID, jobID int) error`: returns an `*ent.NotFoundError` (check with `ent.IsNotFound`) when absent.
  - `DeleteStale` keeps the same signature. The condition becomes `job.Not(job.HasApplications())`.

- [ ] **Step 1: Branch.** `git checkout main && git pull --ff-only && git checkout -b feature/phase-c-applications`

- [ ] **Step 2: Write the schema files and edit `job.go`, then `make gen`.** Expected: generation succeeds, and `go build ./...` fails only in `services`/`handlers`/`scraper` tests that reference `Status`/`Notes`/`UpdateJob`.

- [ ] **Step 3: Write failing service tests.**

  `users_test.go` → `TestUserService/EnsureUser/Idempotent`:
  ```go
  a, _ := svc.EnsureUser(ctx, "local@carrier.local")
  b, _ := svc.EnsureUser(ctx, "local@carrier.local")
  attest.Equal(t, a.ID, b.ID)
  ```

  In `jobs_test.go`, replace the `UpdateJob/*` subtests with:

  - `UpsertApplication/CreatesWithDefaultSaved`: `in{}` → `app.Status == application.StatusSaved`, `app.UserID == u.ID`, `app.JobID == j.ID`.
  - `UpsertApplication/PartialUpdateKeepsOtherField`: upsert `{Notes:"n1"}`, then `{Status:applied}`. The result has `Status==applied, Notes=="n1"`. Then upsert `{Notes:"n2"}`, and the result has `Status==applied`. Then upsert `{}` (both nil) and assert no error, still `applied`/`"n2"`. Count applications == 1.
  - `UpsertApplication/NotesLimit`:
    - `strings.Repeat("é", 5000)` → ok.
    - `strings.Repeat("a", 5001)` → `ent.IsValidationError(err)` on create.
    - Again on an **existing** row (create first with no notes, then upsert 5001), also a validation error.
  - `UpsertApplication/UnknownJob`: jobID 9999 → `ent.IsNotFound(err)`.
  - `DeleteApplication`: removes it. A second call gives `ent.IsNotFound(err)`.
  - `ListJobs/OnlyOwnApplication`:
    - Users A and B, jobs j1 and j2. A saves j1 as `applied`.
    - `ListJobs(A, {})` → j1 has `len(Edges.Applications)==1`, j2 has 0.
    - `ListJobs(B, {})` → both have 0.
    - `ListJobs(B, {Status:"any"}).Total == 0`.
    - `GetJob(B, j1)` has 0 applications.
  - `ListJobs/StatusFilter`:
    - A saves j1 as `saved` and j2 as `applied`, j3 untouched.
    - `"any"` → 2, `"saved"` → [j1], `"applied"` → [j2], `""` → 3.
    - An unknown value like `"bogus"` → 3 (ignored, like the unknown `region` behaviour).
  - `DeleteJob/CascadesApplications`: after `DeleteJob`, `client.Application.Query().CountX == 0`. The setup must expose the client; extend `setup` to return it if it doesn't already.

  In `runner_test.go`:
  - `TestRunner_RefreshesScrapedFieldsButPreservesUserEdits`: create a user and an application (`applied`, `"called them"`) instead of setting job fields. After the re-scrape, assert the application still exists with the same status/notes and the job title is refreshed.
  - `TestRunner_Filtering`: the `stale` helper takes `withApp bool` instead of a status. `PrunesStaleOnCleanRun` asserts that the stale job with an application is kept and the one without is deleted.

- [ ] **Step 4: Run and confirm failure.** `go test ./internal/services/ ./internal/scraper/` → FAIL (undefined `UpsertApplication`, `EnsureUser`, etc.).

- [ ] **Step 5: Implement.**
  - `UpsertApplication`:
    1. `s.db.Job.Get(ctx, jobID)` first, so an unknown job gives NotFound instead of an FK error.
    2. Create the builder with status (default `saved`) and notes when non-nil, so the create-time validator checks notes on both the insert and the conflict path.
    3. `.OnConflictColumns(application.FieldUserID, application.FieldJobID).Update(func(u *ent.ApplicationUpsert){ …set only non-nil fields…; u.UpdateUpdatedAt() }).ID(ctx)`
    4. Return `s.db.Application.Get(ctx, id)`.

    **Check:** confirm that `ApplicationCreate.check()` runs the notes validator before the upsert executes (read the generated `application_create.go`). If it doesn't, call `application.NotesValidator(*in.Notes)` explicitly first.
  - `DeleteApplication`: `Delete().Where(UserID, JobID).Exec`. If `n == 0`, return `&ent.NotFoundError{}`. If the generated type has unexported fields, construct it via `ent.NewNotFoundError("application")` if generated; otherwise do a `Query().Only(ctx)` first and delete that ID.
  - Handlers/routes: the minimal change needed to compile. Delete `UpdateJob` + its route + its tests. Call the service with `0` as a stand-in user, which Task 2 replaces.

- [ ] **Step 6: Verify.** `go test ./...` → PASS. `make lint` → 0 issues.

- [ ] **Step 7: Stage.** `git add -A internal/` and report to the controller. Don't commit.

---

### Task 2: Current user, application API, wiring

**Files:**
- Create: `internal/middleware/user.go`, `internal/middleware/user_test.go`
- Modify: `internal/handlers/jobs.go`, `internal/handlers/jobs_test.go`, `internal/routes/routes.go`, `cmd/api/main.go`

**Interfaces:**
- Consumes: everything Task 1 produces.
- Produces:
  - `middleware.LocalUser(id int) fiber.Handler`: sets `c.Locals("user_id", id)` and calls `c.Next()`.
  - `handlers.currentUserID(c fiber.Ctx) int` → `fiber.Locals[int](c, "user_id")`. Unexported. It's the single read point.
  - `(*JobHandler) SaveApplication(c fiber.Ctx) error`: `PUT /api/v1/jobs/:id/application`.
  - `(*JobHandler) DeleteApplication(c fiber.Ctx) error`: `DELETE /api/v1/jobs/:id/application`.
  - `ListJobs` reads the `status` query param into `ListJobsParams.Status`.
  - `cmd/api/main.go`: after migrations, `u, err := services.NewUserService(client).EnsureUser(ctx, "local@carrier.local")` (fatal on error), then `app.Use(middleware.LocalUser(u.ID))` after `middleware.Register(app)` and before `routes.Register`. Comment: `// Phase D replaces this with session auth`.

- [ ] **Step 1: Write failing tests.**

  `middleware/user_test.go` → `TestLocalUser`: a route returning `fiber.Locals[int](c,"user_id")` responds with `42` for `LocalUser(42)`.

  Handler `setup(t)`: create a user via `EnsureUser`, then `app.Use(middleware.LocalUser(u.ID))` before routes. Return the user ID too if a test needs it.

  Add `t.Run("SaveApplication", …)`:
  - `PUT {}` → 200, body `status=="saved"`.
  - `PUT {"status":"applied","notes":"hi"}` → 200.
  - `PUT {"status":"nope"}` → 400, error `"status must be one of: saved, applied, interview, offer, rejected"`.
  - Notes of `strings.Repeat("a",5001)` → 400, error `"notes must be at most 5000 characters"`.
  - Notes of `strings.Repeat("é",5000)` → 200.
  - Unknown job id → 404 `"job not found"`.
  - Invalid id → 400.

  Add `t.Run("DeleteApplication", …)`: after a save → 204. Again → 404 `"application not found"`.

  `ListJobs` subtests:
  - `"status param"`: save one of two jobs. `?status=any` → total 1.
  - `"edge only for current user"`: create a second user and an application for them directly via the client. The list response JSON for that job has no `edges.applications` entries.

  `GetJob` subtest `"includes application"`: after a save, decode `edges.applications[0].status == "saved"`.

  Remove the old `UpdateJob` tests if Task 1 left any. Add `"PATCH removed"`: `PATCH /api/v1/jobs/1` → 404 or 405 (assert `!= 200`).

- [ ] **Step 2: Run, confirm failure.** `go test ./internal/handlers/ ./internal/middleware/` → FAIL.

- [ ] **Step 3: Implement.**
  - Map `ent.IsValidationError` on notes → 400 with the exact message above.
  - Validate status with `application.StatusValidator` before calling the service.
  - Replace Task 1's stand-in `0` with `currentUserID(c)`.

- [ ] **Step 4: Verify.** `go test ./...` → PASS, then `make lint`.

- [ ] **Step 5: Smoke against the dev DB.**
  1. `make up` (rebuilds the API). Migration drops `jobs.status`/`jobs.notes`.
  2. `curl -s -XPUT localhost:3000/api/v1/jobs/<id>/application -d '{"status":"applied"}' -H 'Content-Type: application/json'` → 200.
  3. `curl -s 'localhost:3000/api/v1/jobs/list?status=any' | jq .total` → 1.
  4. `docker compose exec -T db psql -U anuj -d carrier -c '\d jobs'` shows no `status`/`notes` column.

- [ ] **Step 6: Stage.** Don't commit.

---

### Task 3: Frontend

**Files:**
- Modify:
  - `web/app/src/lib/types.ts`
  - `web/app/src/lib/api.ts`
  - `web/app/src/lib/components/JobCard.svelte`, `StatusBadge.svelte`, `StatusSelect.svelte`, `NotesEditor.svelte`, `FilterBar.svelte`
  - `web/app/src/routes/+page.ts`, `web/app/src/routes/+page.svelte` (if it passes filters)
  - `web/app/src/routes/jobs/[id]/+page.svelte`
- Create: `web/app/src/lib/components/SaveToggle.svelte`

**Interfaces:**
- Consumes: the Task 2 HTTP API. A job's JSON has `edges: { applications?: Application[] }`. The `applications` key is omitted when empty, so treat a missing key as none.
- Produces (TS):
  - `type AppStatus = 'saved'|'applied'|'interview'|'offer'|'rejected'`
  - `interface Application { id: number; status: AppStatus; notes?: string; user_id: number; job_id: number }`
  - `Job` loses `status`/`notes` and gains `edges?: { applications?: Application[] }`.
  - `ListJobsParams.status?: '' | 'any' | AppStatus`
  - `export const applicationOf = (j: Job) => j.edges?.applications?.[0]` (in `types.ts` or `api.ts`)
  - `saveApplication(id: number, body: { status?: AppStatus; notes?: string }): Promise<Application>`: PUT `/jobs/${id}/application`
  - `deleteApplication(id: number): Promise<void>`
  - `updateJob` is removed.

- [ ] **Step 1: Types + api.ts.** Run `cd web/app && npm run check`. Expected: errors only in the components still using `job.status`/`updateJob`. Use that as the to-do list.

- [ ] **Step 2: `SaveToggle.svelte`.**
  - Props: `{ job: Job; application?: Application; onchange: (a?: Application) => void }`.
  - Unsaved → a "Save" button calls `saveApplication(job.id, {})`.
  - Saved → a "Saved ✓" button removes the application. If it has notes, it first asks `confirm('Remove from my jobs? Your notes will be lost.')`.
  - Calls `onchange` with the result (or `undefined` after a delete).

- [ ] **Step 3: `JobCard`.**
  - Restructure so the toggle isn't inside the `<a>` (a button nested in a link is invalid HTML). For example, the card is a `div`, and the title area is the link.
  - Keep local `let app = $state(applicationOf(job))` and update it from `onchange`.
  - `StatusBadge` renders only when `app` exists and takes `status: AppStatus`.

- [ ] **Step 4: Detail page.** Use `let app = $state(applicationOf(data.job))`.
  - No `app`: show a "Save to my jobs" button (`saveApplication(id, {})` → set `app`).
  - With `app`:
    - `StatusSelect` and `NotesEditor` both take `{ jobId, application, onchange }` and call `saveApplication` with only their own field.
    - A "Remove from my jobs" button always confirms with `'Remove from my jobs? Your notes will be lost.'`.
  - `NotesEditor`: `<textarea maxlength="5000">` plus a counter `{[...notes].length}/5000`. Spreading counts characters, not UTF-16 units, so it matches the server.
  - The existing job `DeleteButton` stays as is.

- [ ] **Step 5: FilterBar "My jobs" select.**
  - Options: `''` All jobs, `any` Any tracked, `saved` Saved, `applied` Applied, `interview` Interview, `offer` Offer, `rejected` Rejected.
  - It drives the `?status=` URL param exactly like `source`/`region`. `+page.ts` passes `status` through to `listJobs`.

- [ ] **Step 6: Verify.**
  1. `make fmt && make lint` → 0 issues.
  2. `cd web/app && npm run check` → 0 errors.
  3. `make dev`, then in the browser:
     - Save a job from the list. The badge appears and survives a refresh.
     - Choose "My jobs → Any tracked". Only that job shows.
     - On the detail page, set status and notes. A refresh keeps them.
     - Paste more than 5000 characters into notes. The input stops at 5000.
     - Remove a job that has notes. The confirm appears. Cancel keeps it, OK removes it.

- [ ] **Step 7: Stage.** Don't commit.

---

### Task 4: Docs + final gate

**Files:** `CLAUDE.md` (gitignored, local), `NOTES.md` (local), memory `project_roadmap_notes.md`

- [ ] **Step 1: Update docs.**
  - `CLAUDE.md`:
    - API table: add PUT/DELETE `/jobs/:id/application` and the `status` list param, remove PATCH.
    - Schema table: remove status/notes, add the User/Application tables.
    - Mark Phase C done in "What's Planned". Update the `DeleteStale` wording in the scraper rules.
  - `NOTES.md`: a Phase C log entry (why, decisions from the spec's Approaches table, the notes limit, the placeholder-user seam). The roadmap row is ✅, and D becomes **next**.

- [ ] **Step 2: Gate.** `make check` → 0 lint issues, all tests pass. Also stage the spec and the plan: `git add docs/superpowers/specs/2026-12-07-phase-c-applications-design.md docs/superpowers/plans/2026-12-07-phase-c-applications.md`.

- [ ] **Step 3: Report to the user** with a summary and the staged diff stat. Wait for approval before `git commit`, `git push` and opening the PR.
