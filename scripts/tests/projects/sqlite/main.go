package main

import (
	"database/sql"
	_ "embed"
	"fmt"
	"log"
	"net/http"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed migrations/001.sql
var schema string

func openNotes(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func main() {
	db, err := openNotes("/tmp/notes.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	http.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM notes").Scan(&count); err != nil {
			http.Error(w, "SQLite error", 500)
			return
		}
		log.Printf("SQLite ready, notes=%d", count)
		fmt.Fprintf(w, `{"notes":%d}`, count)
	})
	log.Fatal(http.ListenAndServe("127.0.0.1:8090", nil))
}
