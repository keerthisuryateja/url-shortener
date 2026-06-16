package db

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
)

type DB struct {
	*sql.DB
}

type URLInfo struct {
	ShortID     string    `json:"short_id"`
	OriginalURL string    `json:"original_url"`
	CreatedAt   time.Time `json:"created_at"`
	Clicks      int       `json:"clicks"`
}

// ConnectWithRetry dials PostgreSQL with exponential backoff to handle container startup latency.
func ConnectWithRetry(connStr string, maxRetries int) (*DB, error) {
	var db *sql.DB
	var err error

	backoff := 1 * time.Second
	for i := 0; i < maxRetries; i++ {
		db, err = sql.Open("postgres", connStr)
		if err == nil {
			if err = db.Ping(); err == nil {
				log.Printf("Connected to database on attempt %d", i+1)
				return &DB{db}, nil
			}
		}

		log.Printf("Database connection attempt %d/%d failed: %v. Retrying in %v...", i+1, maxRetries, err, backoff)
		if db != nil {
			db.Close()
		}
		time.Sleep(backoff)
		backoff *= 2
		if backoff > 15*time.Second {
			backoff = 15 * time.Second
		}
	}

	return nil, fmt.Errorf("failed to connect to postgres after %d attempts: %w", maxRetries, err)
}

func (db *DB) InitializeSchema(schemaPath string) error {
	content, err := os.ReadFile(schemaPath)
	if err != nil {
		return fmt.Errorf("failed to read schema file: %w", err)
	}

	if _, err = db.Exec(string(content)); err != nil {
		return fmt.Errorf("failed to run schema DDL: %w", err)
	}

	log.Println("Database schema initialized successfully")
	return nil
}

func (db *DB) SaveURL(shortID, originalURL string) error {
	query := `INSERT INTO urls (short_id, original_url) VALUES ($1, $2) ON CONFLICT (short_id) DO NOTHING`
	_, err := db.Exec(query, shortID, originalURL)
	return err
}

func (db *DB) GetOriginalURL(shortID string) (string, error) {
	query := `SELECT original_url FROM urls WHERE short_id = $1`
	var originalURL string
	err := db.QueryRow(query, shortID).Scan(&originalURL)
	return originalURL, err
}

func (db *DB) LogClick(shortID, browser string) error {
	query := `INSERT INTO click_analytics (short_id, browser) VALUES ($1, $2)`
	_, err := db.Exec(query, shortID, browser)
	return err
}

// GetRecentURLs fetches recent URL mappings joined with their redirection click counts.
func (db *DB) GetRecentURLs(limit int) ([]URLInfo, error) {
	query := `
		SELECT u.short_id, u.original_url, u.created_at, COUNT(c.id) AS clicks
		FROM urls u
		LEFT JOIN click_analytics c ON u.short_id = c.short_id
		GROUP BY u.short_id, u.original_url, u.created_at
		ORDER BY u.created_at DESC
		LIMIT $1
	`
	rows, err := db.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var urls []URLInfo
	for rows.Next() {
		var u URLInfo
		if err := rows.Scan(&u.ShortID, &u.OriginalURL, &u.CreatedAt, &u.Clicks); err != nil {
			return nil, err
		}
		urls = append(urls, u)
	}
	return urls, nil
}

