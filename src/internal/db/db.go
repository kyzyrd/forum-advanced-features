package db

import (
	"database/sql"
	"os"
)

//--------------------------------------------------------------------------------------|

func Migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	if _, err := tx.Exec("PRAGMA foreign_keys = ON"); err != nil {
		tx.Rollback()
		return err
	}

	schemaPath := os.Getenv("SCHEMA_PATH")
	if schemaPath == "" {
		schemaPath = "internal/db/schema.sql"
	}
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		tx.Rollback()
		return err
	}

	if _, err := tx.Exec(string(schema)); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}
