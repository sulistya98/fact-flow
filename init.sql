CREATE TABLE IF NOT EXISTS facts (
    id SERIAL PRIMARY KEY,
    text TEXT NOT NULL UNIQUE,
    category VARCHAR(50) DEFAULT 'general',
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_facts_category ON facts(category);

INSERT INTO facts (text, category) VALUES
    ('The New York Stock Exchange was founded in 1792 under a buttonwood tree.', 'financial'),
    ('Honey never spoils. Archaeologists have found 3000-year-old honey in Egyptian tombs that was still edible.', 'food'),
    ('A single strand of DNA is about 2 meters long when uncoiled.', 'science'),
    ('Octopuses have three hearts, nine brains, and blue blood.', 'science'),
    ('The average person walks about 100,000 miles in a lifetime, roughly the same as going around the world four times.', 'general')
ON CONFLICT (text) DO NOTHING;
