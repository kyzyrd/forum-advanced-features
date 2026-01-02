package config

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
)

//--------------------------------------------------------------------------------------|

func Migrate(db *sql.DB, schemaPath string) error {
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		return err
	}

	if _, err = db.Exec(string(schema)); err != nil {
		return err
	}

	log.Println("[database] running migrations...")

	if err := addColumn(db, "users", "google_id"); err != nil {
		return err
	}
	if err := addColumn(db, "users", "github_id"); err != nil {
		return err
	}
	if err := addColumn(db, "posts", "image_url"); err != nil {
		return err
	}
	if err := addColumn(db, "posts", "approval_status", "pending"); err != nil {
		return err
	}
	if err := addColumn(db, "posts", "approved", "0"); err != nil {
		return err
	}
	if err := addColumn(db, "comments", "approval_status", "pending"); err != nil {
		return err
	}
	if err := addColumn(db, "comments", "approved", "0"); err != nil {
		return err
	}

	_, err = db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_moderator_requests_user_id ON moderator_requests(user_id)")
	if err != nil {
		return fmt.Errorf("creating unique index: %v", err)
	}

	return nil
}

//--------------------------------------------------------------------------------------|

func addColumn(db *sql.DB, table, column string, defaultValue ...string) error {
	query := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s TEXT", table, column)
	if len(defaultValue) > 0 {
		query = fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s TEXT NOT NULL DEFAULT '%s'", table, column, defaultValue[0])
	}
	_, err := db.Exec(query)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate column name") {
			return nil
		}
		return fmt.Errorf("adding %s to %s: %v", column, table, err)
	}

	if table == "users" {
		if _, err := db.Exec(fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS idx_users_%s ON users(%s)", column, column)); err != nil {
			log.Printf("[warning] Failed to create index for %s.%s: %v", table, column, err)
		}
	}
	return nil
}
