package config

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|
// Test Helpers
//--------------------------------------------------------------------------------------|

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	return db
}

//--------------------------------------------------------------------------------------|
// loadAppConfig Tests
//--------------------------------------------------------------------------------------|

func TestLoadAppConfig_Defaults(t *testing.T) {
	// Clear environment variables
	os.Clearenv()

	cfg := loadAppConfig()

	if cfg.Port != defaultPort {
		t.Errorf("Port = %v, want %v", cfg.Port, defaultPort)
	}

	if cfg.DBPath != defaultDBPath {
		t.Errorf("DBPath = %v, want %v", cfg.DBPath, defaultDBPath)
	}

	if cfg.SchemaPath != defaultSchemaPath {
		t.Errorf("SchemaPath = %v, want %v", cfg.SchemaPath, defaultSchemaPath)
	}

	if cfg.StaticDir != DefaultStaticDir {
		t.Errorf("StaticDir = %v, want %v", cfg.StaticDir, DefaultStaticDir)
	}

	if cfg.ForceHTTPS != false {
		t.Errorf("ForceHTTPS = %v, want false", cfg.ForceHTTPS)
	}
}

func TestLoadAppConfig_EnvironmentVariables(t *testing.T) {
	// Set environment variables
	os.Setenv("PORT", "9000")
	os.Setenv("DB_PATH", "/custom/db.db")
	os.Setenv("SCHEMA_PATH", "/custom/schema.sql")
	os.Setenv("STATIC_DIR", "/custom/static")
	os.Setenv("FORCE_HTTPS", "true")
	os.Setenv("CERT_FILE", "/custom/cert.pem")
	os.Setenv("KEY_FILE", "/custom/key.pem")
	defer os.Clearenv()

	cfg := loadAppConfig()

	if cfg.Port != 9000 {
		t.Errorf("Port = %v, want 9000", cfg.Port)
	}

	if cfg.DBPath != "/custom/db.db" {
		t.Errorf("DBPath = %v, want /custom/db.db", cfg.DBPath)
	}

	if cfg.SchemaPath != "/custom/schema.sql" {
		t.Errorf("SchemaPath = %v, want /custom/schema.sql", cfg.SchemaPath)
	}

	if cfg.StaticDir != "/custom/static" {
		t.Errorf("StaticDir = %v, want /custom/static", cfg.StaticDir)
	}

	if cfg.ForceHTTPS != true {
		t.Errorf("ForceHTTPS = %v, want true", cfg.ForceHTTPS)
	}

	if cfg.CertFile != "/custom/cert.pem" {
		t.Errorf("CertFile = %v, want /custom/cert.pem", cfg.CertFile)
	}

	if cfg.KeyFile != "/custom/key.pem" {
		t.Errorf("KeyFile = %v, want /custom/key.pem", cfg.KeyFile)
	}
}

//--------------------------------------------------------------------------------------|
// NewContainer Tests
//--------------------------------------------------------------------------------------|

func TestNewContainer_Success(t *testing.T) {
	// Create temporary directory for templates
	tempDir := t.TempDir()
	templateDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templateDir, 0755); err != nil {
		t.Fatalf("Failed to create template dir: %v", err)
	}

	// Create all required template files
	templates := []string{
		"layout.html",
		"error.html",
		"posts.html",
		"post.html",
		"login.html",
		"register.html",
		"categories.html",
		"create_post.html",
		"edit_post.html",
		"category_create.html",
		"admin_dashboard.html",
		"moderator_request.html",
		"notifications.html",
		"like_dislike.html",
		"comments.html",
	}

	for _, tmpl := range templates {
		templateFile := filepath.Join(templateDir, tmpl)
		content := `<!DOCTYPE html><html><body>{{.}}</body></html>`
		if err := os.WriteFile(templateFile, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to create template file %s: %v", tmpl, err)
		}
	}

	// Create in-memory database
	db := setupTestDB(t)
	defer db.Close()

	cfg := appConfig{
		Port:        8443,
		DBPath:      ":memory:",
		SchemaPath:  defaultSchemaPath,
		TemplateDir: templateDir,
		StaticDir:   DefaultStaticDir,
		ForceHTTPS:  false,
		CertFile:    "./certs/cert.pem",
		KeyFile:     "./certs/key.pem",
	}

	container, err := NewContainer(db, cfg)

	if err != nil {
		t.Fatalf("NewContainer error = %v, want nil", err)
	}

	if container == nil {
		t.Fatal("container = nil, want non-nil")
	}

	if container.Templates == nil {
		t.Error("Templates = nil, want non-nil")
	}

	if container.Sessions == nil {
		t.Error("Sessions = nil, want non-nil")
	}

	if container.AuthRepo == nil {
		t.Error("AuthRepo = nil, want non-nil")
	}

	if container.PostsRepo == nil {
		t.Error("PostsRepo = nil, want non-nil")
	}

	if container.CategoriesRepo == nil {
		t.Error("CategoriesRepo = nil, want non-nil")
	}

	if container.CommentsRepo == nil {
		t.Error("CommentsRepo = nil, want non-nil")
	}

	if container.AdminRepo == nil {
		t.Error("AdminRepo = nil, want non-nil")
	}

	if container.ModeratorRepo == nil {
		t.Error("ModeratorRepo = nil, want non-nil")
	}

	if container.NotificationsRepo == nil {
		t.Error("NotificationsRepo = nil, want non-nil")
	}
}

func TestNewContainer_InvalidTemplateDir(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := appConfig{
		TemplateDir: "/nonexistent/templates",
		StaticDir:   DefaultStaticDir,
	}

	_, err := NewContainer(db, cfg)

	if err == nil {
		t.Fatal("NewContainer error = nil, want error for invalid template dir")
	}
}

//--------------------------------------------------------------------------------------|
// Setup Tests
//--------------------------------------------------------------------------------------|

func TestSetup_InvalidDBPath(t *testing.T) {
	// Set invalid DB path
	os.Setenv("DB_PATH", "/invalid/path/db.db")
	os.Setenv("SCHEMA_PATH", "/invalid/schema.sql")
	defer os.Clearenv()

	_, _, err := Setup()

	if err == nil {
		t.Fatal("Setup error = nil, want error for invalid DB path")
	}
}

//--------------------------------------------------------------------------------------|
// Config Close Tests
//--------------------------------------------------------------------------------------|

func TestConfig_Close(t *testing.T) {
	db := setupTestDB(t)

	cfg := &Config{
		DB:       db,
		Port:     8443,
		CertFile: "./certs/cert.pem",
		KeyFile:  "./certs/key.pem",
	}

	// Should not panic
	cfg.Close()

	// Verify database is closed
	err := db.Ping()
	if err == nil {
		t.Error("DB.Ping() after Close = nil, want error")
	}
}
