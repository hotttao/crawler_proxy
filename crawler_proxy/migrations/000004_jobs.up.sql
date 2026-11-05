CREATE TABLE jobs (
 id uuid PRIMARY KEY, owner_id text NOT NULL, credential_id uuid NOT NULL,
 platform text NOT NULL, operation text NOT NULL, params jsonb NOT NULL,
 status text NOT NULL CHECK (status IN ('queued','running','cancelling','succeeded','failed','cancelled','interrupted')),
 error_code text NOT NULL DEFAULT '', partial boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL, finished_at timestamptz
);
CREATE INDEX jobs_owner_created ON jobs(owner_id,created_at DESC);
CREATE INDEX jobs_queue ON jobs(created_at) WHERE status='queued';
CREATE TABLE job_results (job_id uuid NOT NULL REFERENCES jobs(id), item_index integer NOT NULL, kind text NOT NULL, payload jsonb NOT NULL, PRIMARY KEY(job_id,item_index));
