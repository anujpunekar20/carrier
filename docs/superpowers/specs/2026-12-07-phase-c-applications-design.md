# Phase C: per-user applications: design

**Status:** approved approach, 2026-12-07. Sets up Phase D (Google OAuth), which adds real users on top of this shape.

## Intent

`status` and `notes` are columns on the shared `Job` row today. With more than one user, one person marking a job "applied"
would show it as applied for everyone. Phase C moves that state into a per-user `Application` row, so that when D adds sign-in
it only has to swap in the logged-in user. No data model change is needed then.

New behaviour: **every job starts untouched for every user.** A user saves a job, which creates their application with
`status=saved`. From there they move it through applied/interview/offer/rejected and keep notes. The job list gets a filter
to show only the user's own saved/tracked jobs.

## Goals / non-goals / anti-goals

- **Goal:** `User` and `Application` entities. `status`/`notes` removed from `Job`. Save/update/unsave API. A "my jobs" filter on the list. UI wired to it.
- **Goal:** one placeholder user, so everything works before sign-in exists.
- **Non-goal:** auth, sessions, signup, CORS lockdown (Phase D). Restricting `POST`/`DELETE /jobs` to admins (D).
- **Non-goal:** migrating existing `status`/`notes` data. The only data is in the dev DB (2 `applied` rows). The user said dropping it is fine.
- **Anti-goal:** a client-side cache of the user's applications that has to be kept in sync with the server. The server is the source of truth, every page loads fresh.
- **Anti-goal:** one user's application state leaking into another user's view.

## Approaches considered

| | Option | Verdict |
|---|---|---|
| Storage | **A. Join table `applications(user_id, job_id, status, notes)`** | **Picked.** Status/notes need a per-(user, job) row anyway. DB enforces uniqueness + FKs. "My jobs" is an indexed join that SQLite tests can run |
| | B. `saved_job_ids int[]` on User | Rejected: can't hold status/notes (would need parallel arrays). Ent stores it as JSON, so filtering needs Postgres-only SQL. Pruned jobs leave dead IDs |
| Users before D | **Minimal `User` table + one seeded local user** | **Picked.** D attaches Google identity to the same table and only replaces how the current user ID is resolved |
| | No user link until D | Rejected: D would then retrofit a required FK onto existing rows |
| Delivering state to the UI | **Embed the current user's application in job responses; "my jobs" is a list filter** | **Picked.** SvelteKit loads each page anyway. Search/filters/pagination work on the saved view for free |
| | Load all applications at login, cache on the client, push after each save | Rejected: lost on refresh, stale across tabs/devices. Cards would need ID cross-referencing. The saved view would need its own search/pagination |

## Design

### Schema (`internal/ent/schema/`)

- **`user.go`** (new): `email` (string, unique), `created_at` (time, default now). Edge `applications` (O2M → Application).
- **`application.go`** (new):
  - fields `status` (enum saved/applied/interview/offer/rejected, default `saved`), `notes` (text, optional, **max 5000 characters**), `created_at`, `updated_at` (default now, `UpdateDefault(time.Now)`).
  - The notes limit counts **characters, not bytes** (`utf8.RuneCountInString`), so Hindi and emoji notes get the same 5000. It's enforced with a schema `Validate` func so every write path is covered. Ent's `MaxLen` counts bytes, so it isn't used. The handler turns the validation error into **400**. The textarea gets `maxlength="5000"` and a counter so users see the limit before hitting it.
  - edges `user` (M2O, required, unique) and `job` (M2O, required, unique). Edge fields `user_id` and `job_id` are exposed, so filters and JSON carry them.
  - **unique index on `(user_id, job_id)`**.
  - Deleting a job **cascades** to its applications (`entsql.OnDelete(entsql.Cascade)` on the Job → applications edge).
- **`job.go`**: remove `status` and `notes`. Add edge `applications` (O2M → Application, cascade as above).
- Regenerate with `make gen`. Migration drops the two `jobs` columns (`WithDropColumn`), which is fine per the user.

### Placeholder user

- On startup, `cmd/api` ensures a user with email `local@carrier.local` exists (create if missing) and keeps its ID.
- New middleware sets `c.Locals("user_id", id)` for every request (e.g. `middleware.LocalUser(id)`). Handlers read the user ID
  **only** from `c.Locals("user_id")` (one small helper). **This is the one seam D replaces** with session-based auth.
- `cmd/scraper` doesn't need users.

### Service layer

- Service methods that touch per-user state take `userID int` explicitly. They never read globals.
- `ListJobs(ctx, userID, p)` and `GetJob(ctx, userID, id)` eager-load **only this user's** application:
  `WithApplications(func(q){ q.Where(application.UserID(userID)) })`. That's one extra query per page, not one per job.
- `ListJobsParams.Status string`:
  - `""`: all jobs (current behaviour)
  - `any`: jobs this user has an application for
  - `saved|applied|interview|offer|rejected`: jobs where this user's application has that status

  Implemented with `job.HasApplicationsWith(application.UserID(userID), ...)`.
- `UpsertApplication(ctx, userID, jobID, input{Status *Status, Notes *string})`:
  - Creates the row if missing. Status defaults to `saved` when nil.
  - Otherwise updates only the non-nil fields.
  - Returns the application.
  - Unknown job → not-found error.
- `UpsertApplication` uses Ent `OnConflict` on `(user_id, job_id)`, so repeated or concurrent saves both return 200 with the same row (no 409/500 race).
- `DeleteApplication(ctx, userID, jobID)`: **hard-deletes** the user's application, notes included (user's decision). Not found → not-found error.
- `DeleteStale`: the condition `status == saved` becomes **"no applications exist"** (`job.Not(job.HasApplications())`).
  A job anyone has saved is kept even after the source drops it.
- `UpdateJobInput` / `UpdateJob` are removed.

### API

| Method | Path | Change |
|---|---|---|
| GET | `/api/v1/jobs/list` | Adds the `status` param (above). Each job includes `edges.applications`: `[]` or one element for the current user |
| GET | `/api/v1/jobs/:id` | Includes `edges.applications` the same way |
| PUT | `/api/v1/jobs/:id/application` | **New.** Body `{status?, notes?}`. Save or update. 200 with the application. 400 on a bad status, 404 on an unknown job |
| DELETE | `/api/v1/jobs/:id/application` | **New.** Unsave. 204, or 404 if there's no application |
| PATCH | `/api/v1/jobs/:id` | **Removed** |

Ent's generated JSON puts loaded edges under `edges`, so the frontend reads `job.edges?.applications?.[0]`. This needs no hand-written DTO.

### Frontend (`web/app/src/`)

- `types.ts`:
  - `Job` loses `status`/`notes` and gains `edges?: { applications?: Application[] }`.
  - New `Application` type.
  - `ListJobsParams.status`.
- `api.ts`: `updateJob` is replaced by `saveApplication(id, {status?, notes?})` and `deleteApplication(id)`.
- Job card: a save/unsave toggle. `StatusBadge` shows only when an application exists.
- Detail page:
  - **Save** button when there's no application.
  - Once saved: `StatusSelect`, `NotesEditor`, and **Remove from my jobs**.
  - Removing asks for confirmation first ("Remove from my jobs? Your notes will be lost"). This applies on the card toggle too, when the application has notes.
  - After each successful call, update local state from the response. No refetch, no global store.
- `FilterBar`: a "My jobs" select (All jobs / Any tracked / Saved / Applied / Interview / Offer / Rejected) that drives `?status=`.

### Tests

Following the existing `testutil.NewClient` + one-top-level-test-per-area style:

- **Service:**
  - Upsert creates with default `saved` and then updates partially.
  - Delete works.
  - `status` filter values.
  - **Two users: one's application never shows up in the other's list or detail.**
  - `DeleteStale` keeps a job with an application.
  - `DeleteJob` cascades to its applications.
- **Handler:**
  - PUT/DELETE status codes (200/204/400/404). This includes 400 for notes of 5001 characters, and 200 for exactly 5000 multi-byte characters.
  - `PATCH` is gone (404/405).
  - List/detail responses carry the edge.
- **Runner:**
  - Existing prune tests are updated to the "has applications" rule.

## Left to the builder

- Exact component split for the save toggle, and the "My jobs" labels.
- Whether `created_at`/`updated_at` are returned in JSON (harmless either way).
- Updating CLAUDE.md's API and schema tables, and the NOTES.md phase log, at the end.
