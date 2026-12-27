DROP TABLE IF EXISTS usage, tickets, staff, messages, refunds, orders, customers;

CREATE TABLE customers (
    id text PRIMARY KEY,
    name text NOT NULL,
    plus boolean NOT NULL
);

CREATE TABLE orders (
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

CREATE TABLE refunds (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders,
    customer_id text NOT NULL REFERENCES customers,
    amount_cents int NOT NULL,
    status text NOT NULL DEFAULT 'awaiting_confirmation',
    session_id text NOT NULL,
    trace_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX refunds_active ON refunds (order_id) WHERE status <> 'canceled';

CREATE TABLE staff (
    id text PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE tickets (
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

CREATE UNIQUE INDEX tickets_open ON tickets (customer_id, session_id) WHERE kind = 'support' AND status = 'open';

CREATE TABLE messages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    session_id text NOT NULL,
    customer_id text NOT NULL REFERENCES customers,
    role text NOT NULL,
    content text NOT NULL,
    trace_id text NOT NULL,
    helpful boolean,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX messages_session ON messages (session_id, customer_id, id);

CREATE TABLE usage (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id text NOT NULL REFERENCES customers,
    tokens int NOT NULL DEFAULT 0,
    started_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX usage_customer ON usage (customer_id, started_at);

INSERT INTO customers VALUES
    ('ananya', 'Ananya', true),
    ('jonas', 'Jonas', false),
    ('mia', 'Mia', false);

INSERT INTO staff VALUES
    ('lea', 'Lea'),
    ('sam', 'Sam');

INSERT INTO orders VALUES
    (48291, 'ananya', 'Wireless headphones', 'electronics', false, 8900, 0, 'delivered', current_date - 6, current_date - 3, current_date - 3),
    (48305, 'ananya', 'Linen shirt', 'clothing', false, 3490, 0, 'delivered', current_date - 42, current_date - 38, current_date - 38),
    (48340, 'ananya', 'Desk lamp', 'home', false, 2750, 0, 'shipped', current_date - 2, NULL, current_date - 1),
    (48312, 'jonas', 'Running shoes', 'clothing', false, 4490, 490, 'delivered', current_date - 14, current_date - 10, current_date - 10),
    (48277, 'jonas', 'Bluetooth speaker', 'electronics', false, 3900, 490, 'delivered', current_date - 16, current_date - 12, current_date - 12),
    (48350, 'jonas', 'Coffee grinder', 'home', false, 5900, 0, 'processing', current_date - 1, NULL, NULL),
    (48320, 'mia', 'Summer dress', 'clothing', true, 2490, 490, 'delivered', current_date - 9, current_date - 5, current_date - 5),
    (48266, 'mia', 'Kitchen scale', 'home', false, 1990, 490, 'delivered', current_date - 24, current_date - 20, current_date - 20),
    (48333, 'mia', 'Rain jacket', 'clothing', false, 6990, 0, 'shipped', current_date - 16, NULL, current_date - 13);
