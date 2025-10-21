package database

import (
	"database/sql"
	"os"
)

//--------------------------------------------------------------------------------------|

func Migrate(db *sql.DB) error {
	schemaPath := os.Getenv("SCHEMA_PATH")
	if schemaPath == "" {
		schemaPath = "internal/database/schema.sql"
	}
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		return err
	}

	_, err = db.Exec(string(schema))
	return err
}
