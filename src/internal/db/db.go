package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
)

//--------------------------------------------------------------------------------------|
// Migrate database schema to current version and return error if any occurs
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

//--------------------------------------------------------------------------------------|
// Check if a value exists in a table
//--------------------------------------------------------------------------------------|

func Exists(
	ctx context.Context,
	db *sql.DB,
	table, column string,
	value interface{},
) (bool, error) {
	var exists bool
	err := db.QueryRowContext(
		ctx,
		fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s WHERE %s = ?)", table, column),
		value,
	).Scan(&exists)
	return exists, err
}
