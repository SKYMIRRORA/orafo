-- Public, explicit GET snapshots. Untrusted pages never become Takes or authority.
CREATE TABLE sandbox_web_reads (
 run_id text PRIMARY KEY REFERENCES runtime_runs(id),
 operation_id text NOT NULL UNIQUE,
 request_hash text NOT NULL CHECK(length(request_hash)=64),
 request jsonb NOT NULL,
 profile_digest text NOT NULL CHECK(length(profile_digest)=64),
 exec_hash text NOT NULL DEFAULT '',
 dispatch_count integer NOT NULL DEFAULT 0 CHECK(dispatch_count IN (0,1)),
 state text NOT NULL DEFAULT 'queued', error_code text NOT NULL DEFAULT '',
 termination_proven boolean NOT NULL DEFAULT false,
 pages jsonb NOT NULL DEFAULT '[]',
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sandbox_web_reads_stopping ON sandbox_web_reads(updated_at) WHERE state='stopping';
CREATE TABLE sandbox_web_read_artifacts (
 run_id text NOT NULL REFERENCES sandbox_web_reads(run_id),
 output_slot text NOT NULL CHECK(output_slot='report' OR output_slot ~ '^page-[0-3]-(html|dom|text|png)$'),
 media_type text NOT NULL CHECK(media_type IN ('application/json','text/html; charset=utf-8','text/plain; charset=utf-8','image/png')),
 sha256 text NOT NULL CHECK(length(sha256)=64),
 size integer NOT NULL CHECK(size>=0 AND size<=2097152), data bytea NOT NULL,
 CHECK(octet_length(data)=size),
 PRIMARY KEY(run_id,output_slot)
);
