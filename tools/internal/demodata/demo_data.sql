TRUNCATE usage, tickets, staff, messages, refunds, orders, customers RESTART IDENTITY;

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
