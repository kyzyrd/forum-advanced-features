package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"

	_ "modernc.org/sqlite"

	"src/internal/auth"
	"src/internal/db"
)

//--------------------------------------------------------------------------------------|

func main() {
	// Open SQLite database (file-based)
	database, err := sql.Open("sqlite", "./src.db")
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	// Apply migrations
	if err := db.Migrate(database); err != nil {
		log.Fatal(err)
	}

	// HTTP routes
	http.HandleFunc("/register", auth.RegisterHandler(database))
	http.HandleFunc("/login", auth.LoginHandler(database))

	fmt.Println("Server running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
