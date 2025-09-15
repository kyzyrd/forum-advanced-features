package db

import (
	"database/sql"
	"os"
)

//--------------------------------------------------------------------------------------|

func Migrate(db *sql.DB) error {
	schema, err := os.ReadFile("internal/db/schema.sql")
	if err != nil {
		return err
	}
	_, err = db.Exec(string(schema))
	return err
}
