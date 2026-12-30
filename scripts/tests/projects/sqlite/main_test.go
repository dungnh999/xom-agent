package main

import "testing"

func TestNotes(t *testing.T) {
	db, err := openNotes(t.TempDir() + "/notes.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO notes(title) VALUES (?)", "Hello"); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := db.QueryRow("SELECT title FROM notes").Scan(&title); err != nil || title != "Hello" {
		t.Fatalf("%q %v", title, err)
	}
}
