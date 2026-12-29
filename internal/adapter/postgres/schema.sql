CREATE TABLE IF NOT EXISTS customers (
    id text PRIMARY KEY,
    name text NOT NULL,
    plus boolean NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
    id bigint PRIMARY KEY,
    customer_id text NOT NULL REFERENCES customers,
    item text NOT NULL,
    category text NOT NULL,
    final_sale boolean NOT NULL DEFAULT false,
    price_cents int NOT NULL,
    shipping_cents int NOT NULL,
    status text NOT NULL,
    ordered_on date NOT NULL,
    delivered_on date,
    tracking_updated_on date
);

CREATE TABLE IF NOT EXISTS refunds (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders,
    customer_id text NOT NULL REFERENCES customers,
    amount_cents int NOT NULL,
    status text NOT NULL DEFAULT 'awaiting_confirmation',
    session_id text NOT NULL,
    trace_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS refunds_active ON refunds (order_id) WHERE status <> 'canceled';

CREATE TABLE IF NOT EXISTS staff (
    id text PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE IF NOT EXISTS tickets (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind text NOT NULL,
    status text NOT NULL DEFAULT 'open',
    customer_id text NOT NULL REFERENCES customers,
    session_id text NOT NULL,
    trace_id text NOT NULL,
    order_id bigint REFERENCES orders,
    refund_id bigint UNIQUE REFERENCES refunds,
    summary text NOT NULL,
    reply text NOT NULL DEFAULT '',
    decided_by text REFERENCES staff,
    decided_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS tickets_open ON tickets (customer_id, session_id) WHERE kind = 'support' AND status = 'open';

CREATE TABLE IF NOT EXISTS messages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    session_id text NOT NULL,
    customer_id text NOT NULL REFERENCES customers,
    role text NOT NULL,
    content text NOT NULL,
    trace_id text NOT NULL,
    helpful boolean,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS messages_session ON messages (session_id, customer_id, id);

CREATE TABLE IF NOT EXISTS usage (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id text NOT NULL REFERENCES customers,
    tokens int NOT NULL DEFAULT 0,
    started_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX IF NOT EXISTS usage_customer ON usage (customer_id, started_at);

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
    embedding vector NOT NULL,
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

CREATE TABLE IF NOT EXISTS alerts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    detail text NOT NULL,
    started_at timestamptz NOT NULL,
    ended_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS alerts_open ON alerts (name) WHERE ended_at IS NULL;
