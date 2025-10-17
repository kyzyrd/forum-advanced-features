package db

import (
	"database/sql"
	"os"
)

//--------------------------------------------------------------------------------------|
// Migrate database schema to current version and return error if any occurs
//--------------------------------------------------------------------------------------|

func Migrate(db *sql.DB) error {
	// Begin transaction and check error
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	// Enable foreign key constraints
	if _, err := tx.Exec("PRAGMA foreign_keys = ON"); err != nil {
		tx.Rollback()
		return err
	}

	// Read and execute schema file
	schemaPath := os.Getenv("SCHEMA_PATH")
	if schemaPath == "" {
		schemaPath = "internal/db/schema.sql"
	}
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Execute schema file
	if _, err := tx.Exec(string(schema)); err != nil {
		tx.Rollback()
		return err
	}

	// Commit transaction and return error
	return tx.Commit()
}
