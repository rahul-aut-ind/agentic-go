CREATE TABLE IF NOT EXISTS documents (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    file text NOT NULL UNIQUE,
    title text NOT NULL,
    effective_from date NOT NULL,
    sha256 text NOT NULL,
    ingested_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS chunks (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_id bigint NOT NULL REFERENCES documents ON DELETE CASCADE,
    section text NOT NULL,
    content text NOT NULL,
    search tsvector GENERATED ALWAYS AS (to_tsvector('english', section || ' ' || content)) STORED
);

CREATE INDEX IF NOT EXISTS chunks_search ON chunks USING gin (search);

CREATE TABLE IF NOT EXISTS embeddings (
    chunk_id bigint NOT NULL REFERENCES chunks ON DELETE CASCADE,
    model text NOT NULL,
    embedding vector(768) NOT NULL,
    PRIMARY KEY (chunk_id, model)
);

CREATE TABLE IF NOT EXISTS cached_answers (
    words text NOT NULL,
    plus boolean NOT NULL,
    prompt text NOT NULL,
    knowledge text NOT NULL,
    day date NOT NULL DEFAULT current_date,
    question text NOT NULL,
    answer text NOT NULL,
    sources jsonb NOT NULL,
    trace_ids text[] NOT NULL,
    PRIMARY KEY (words, plus, prompt, knowledge, day)
);
