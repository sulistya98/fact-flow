package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type Fact struct {
	ID        int       `json:"id"`
	Text      string    `json:"text"`
	Category  string    `json:"category"`
	CreatedAt time.Time `json:"created_at"`
}

var db *sql.DB

var categoryKeywords = map[string][]string{
	"financial":  {"stock", "invest", "money", "bank", "finance", "economy", "tax", "debt", "currency", "dollar"},
	"science":    {"atom", "molecule", "planet", "space", "experiment", "research", "physics", "chemistry", "biology", "dna"},
	"food":       {"recipe", "cook", "ingredient", "dish", "meal", "bake", "kitchen", "food", "eat", "restaurant"},
	"technology": {"computer", "software", "hardware", "internet", "code", "program", "algorithm", "data", "server", "app"},
	"history":    {"ancient", "war", "century", "empire", "king", "queen", "civilization", "medieval", "dynasty", "colony"},
}

func categorize(text string) string {
	lower := strings.ToLower(text)
	for category, keywords := range categoryKeywords {
		for _, kw := range keywords {
			if strings.Contains(lower, kw) {
				return category
			}
		}
	}
	return "general"
}

func connectDB() *sql.DB {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	var conn *sql.DB
	var err error
	for i := 0; i < 30; i++ {
		conn, err = sql.Open("postgres", dsn)
		if err == nil {
			err = conn.Ping()
			if err == nil {
				log.Println("Connected to database")
				return conn
			}
		}
		log.Printf("DB connect attempt %d/30 failed: %v", i+1, err)
		time.Sleep(time.Second)
	}
	log.Fatalf("Could not connect to database after 30 attempts: %v", err)
	return nil
}

func initSchema() {
	query := `CREATE TABLE IF NOT EXISTS facts (
		id SERIAL PRIMARY KEY,
		text TEXT NOT NULL UNIQUE,
		category VARCHAR(50) DEFAULT 'general',
		created_at TIMESTAMPTZ DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_facts_category ON facts(category);`
	if _, err := db.Exec(query); err != nil {
		log.Fatalf("Failed to init schema: %v", err)
	}
	log.Println("Schema initialized")
}

func jsonResponse(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	jsonResponse(w, status, map[string]string{"error": msg})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := db.Ping(); err != nil {
		jsonError(w, http.StatusServiceUnavailable, "database unhealthy")
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"status": "ok"})
}

func handleRandomFact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	category := r.URL.Query().Get("category")
	var fact Fact
	var err error

	if category != "" {
		err = db.QueryRow(
			"SELECT id, text, category, created_at FROM facts WHERE category = $1 ORDER BY RANDOM() LIMIT 1",
			category,
		).Scan(&fact.ID, &fact.Text, &fact.Category, &fact.CreatedAt)
	} else {
		err = db.QueryRow(
			"SELECT id, text, category, created_at FROM facts ORDER BY RANDOM() LIMIT 1",
		).Scan(&fact.ID, &fact.Text, &fact.Category, &fact.CreatedAt)
	}

	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "no facts found")
		return
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}

	jsonResponse(w, http.StatusOK, fact)
}

func handleListFacts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	category := r.URL.Query().Get("category")
	var rows *sql.Rows
	var err error

	if category != "" {
		rows, err = db.Query(
			"SELECT id, text, category, created_at FROM facts WHERE category = $1 ORDER BY id",
			category,
		)
	} else {
		rows, err = db.Query("SELECT id, text, category, created_at FROM facts ORDER BY id")
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	facts := []Fact{}
	for rows.Next() {
		var f Fact
		if err := rows.Scan(&f.ID, &f.Text, &f.Category, &f.CreatedAt); err != nil {
			jsonError(w, http.StatusInternalServerError, "scan error")
			return
		}
		facts = append(facts, f)
	}

	jsonResponse(w, http.StatusOK, facts)
}

func handleCreateFact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		apiKey = "dev-api-key-change-me"
	}
	if r.Header.Get("X-API-Key") != apiKey {
		jsonError(w, http.StatusUnauthorized, "invalid or missing API key")
		return
	}

	var input struct {
		Text     string `json:"text"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(input.Text) == "" {
		jsonError(w, http.StatusBadRequest, "text is required")
		return
	}

	if input.Category == "" {
		input.Category = categorize(input.Text)
	}

	var fact Fact
	err := db.QueryRow(
		"INSERT INTO facts (text, category) VALUES ($1, $2) RETURNING id, text, category, created_at",
		input.Text, input.Category,
	).Scan(&fact.ID, &fact.Text, &fact.Category, &fact.CreatedAt)

	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique") {
			jsonError(w, http.StatusConflict, "fact already exists")
			return
		}
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}

	jsonResponse(w, http.StatusCreated, fact)
}

func route(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/health":
		handleHealth(w, r)
	case "/facts/random":
		handleRandomFact(w, r)
	case "/facts":
		if r.Method == http.MethodPost {
			handleCreateFact(w, r)
		} else {
			handleListFacts(w, r)
		}
	default:
		jsonError(w, http.StatusNotFound, "not found")
	}
}

func main() {
	db = connectDB()
	defer db.Close()
	initSchema()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/", route)
	addr := fmt.Sprintf(":%s", port)
	log.Printf("Server starting on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
