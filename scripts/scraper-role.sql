-- Creates carrier_scraper, the login the scraper workflow uses, or sets its
-- password and rights again. Run it as the owner of the tables, after the API has
-- started once (the API creates the tables):
--
--   read -rs SCRAPER_PASSWORD && export SCRAPER_PASSWORD
--   psql "host=<host> dbname=<database> user=<owner> sslmode=verify-full sslrootcert=/etc/ssl/cert.pem" -f scripts/scraper-role.sql
--
-- psql then asks for the owner's password. Create the role only here: one made in a
-- provider's console can get more rights, and this script refuses it.
\set ON_ERROR_STOP on
-- From the environment, so the password isn't on psql's command line.
\set password `printenv SCRAPER_PASSWORD`
SELECT :'password' = '' AS no_password \gset
\if :no_password
DO $$ BEGIN RAISE 'SCRAPER_PASSWORD is not set'; END $$;
\endif

BEGIN;

SELECT 'CREATE ROLE carrier_scraper'
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'carrier_scraper') \gexec
ALTER ROLE carrier_scraper LOGIN PASSWORD :'password';

-- Rights from an earlier version of this script go first.
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM carrier_scraper;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM carrier_scraper;

GRANT SELECT, INSERT, UPDATE, DELETE ON jobs, job_embeddings TO carrier_scraper;
GRANT USAGE ON SEQUENCE jobs_id_seq, job_embeddings_id_seq TO carrier_scraper;
-- Pruning keeps the jobs that somebody saved.
GRANT SELECT (job_id) ON applications TO carrier_scraper;

-- The database keeps them too. These don't bind the tables' owner, which is who the
-- API signs in as. They name no role, so a backup restores where this one is missing.
ALTER TABLE jobs ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS jobs_all ON jobs;
CREATE POLICY jobs_all ON jobs USING (true) WITH CHECK (true);
DROP POLICY IF EXISTS jobs_keep_saved ON jobs;
CREATE POLICY jobs_keep_saved ON jobs AS RESTRICTIVE FOR DELETE
    USING (NOT EXISTS (SELECT FROM applications a WHERE a.job_id = jobs.id));

DO $$
BEGIN
    IF EXISTS (
        SELECT FROM pg_roles
        WHERE rolname = 'carrier_scraper'
            AND (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
    ) OR EXISTS (
        SELECT FROM pg_auth_members WHERE member = 'carrier_scraper'::regrole
    ) THEN
        RAISE 'carrier_scraper has rights from elsewhere: run DROP OWNED BY carrier_scraper, then DROP ROLE carrier_scraper, then this again';
    END IF;
END $$;

COMMIT;
