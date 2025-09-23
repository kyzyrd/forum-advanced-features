package db

import (
	"database/sql"
	"os"
)

//--------------------------------------------------------------------------------------|

// Migrate applies the database schema from the schema.sql file to the provided database.
func Migrate(db *sql.DB) error {
	// Enable foreign key constraints
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return err
	}

	// Read the schema file
	schema, err := os.ReadFile("internal/db/schema.sql")
	if err != nil {
		return err
	}

	// Execute the schema SQL
	_, err = db.Exec(string(schema))
	return err
}
