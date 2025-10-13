package db

import (
	"database/sql"
	"log"
	"os"
)

//--------------------------------------------------------------------------------------|
// Migrate applies the database schema from schema.sql to the provided database.
//--------------------------------------------------------------------------------------|

func Migrate(db *sql.DB) error {
	// Enable foreign key constraints
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		log.Printf("Failed to enable foreign key constraints: %v", err)
		return err
	}

	// Read the schema file
	schemaPath := os.Getenv("SCHEMA_PATH")
	if schemaPath == "" {
		schemaPath = "internal/db/schema.sql"
	}
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		log.Printf("Failed to read schema file %s: %v", schemaPath, err)
		return err
	}

	// Execute the schema SQL
	if _, err := db.Exec(string(schema)); err != nil {
		log.Printf("Failed to execute schema SQL: %v", err)
		return err
	}

	log.Println("Database schema applied successfully")
	return nil
}
