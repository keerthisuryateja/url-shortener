-- Idempotent schema definition. If tables already exist, this execution will run without errors.

CREATE TABLE IF NOT EXISTS urls (
    short_id VARCHAR(10) PRIMARY KEY,
    original_url TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS click_analytics (
    id SERIAL PRIMARY KEY,
    short_id VARCHAR(10) REFERENCES urls(short_id) ON DELETE CASCADE,
    browser VARCHAR(50) NOT NULL,
    clicked_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
