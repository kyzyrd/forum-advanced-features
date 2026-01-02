package utils

import (
	"os"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestGetenv(t *testing.T) {
	key := "TEST_ENV_VAR"
	expectedVal := "test_value"
	defaultVal := "default_value"

	// Test with existing env var
	os.Setenv(key, expectedVal)
	defer os.Unsetenv(key)
	if val := Getenv(key, defaultVal); val != expectedVal {
		t.Errorf("Getenv() = %s, want %s", val, expectedVal)
	}

	// Test with non-existing env var
	if val := Getenv("NON_EXISTENT", defaultVal); val != defaultVal {
		t.Errorf("Getenv() = %s, want %s", val, defaultVal)
	}
}

//--------------------------------------------------------------------------------------|

func TestGetIntEnv(t *testing.T) {
	key := "TEST_INT_VAR"
	expectedVal := 123
	defaultVal := 456

	// Test with valid int env var
	os.Setenv(key, "123")
	defer os.Unsetenv(key)
	if val := GetIntEnv(key, defaultVal); val != expectedVal {
		t.Errorf("GetIntEnv() = %d, want %d", val, expectedVal)
	}

	// Test with invalid int env var
	os.Setenv(key, "invalid")
	if val := GetIntEnv(key, defaultVal); val != defaultVal {
		t.Errorf("GetIntEnv() = %d, want %d", val, defaultVal)
	}

	// Test with non-existing env var
	if val := GetIntEnv("NON_EXISTENT", defaultVal); val != defaultVal {
		t.Errorf("GetIntEnv() = %d, want %d", val, defaultVal)
	}
}

//--------------------------------------------------------------------------------------|

func TestParseInt(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"123", 123},
		{"-456", -456},
		{"0", 0},
		{"invalid", 0},
		{"", 0},
	}

	for _, tt := range tests {
		if val := ParseInt(tt.input); val != tt.expected {
			t.Errorf("ParseInt(%s) = %d, want %d", tt.input, val, tt.expected)
		}
	}
}

//--------------------------------------------------------------------------------------|

func TestLoadEnv(t *testing.T) {
	tmpFile := "test.env"
	content := "KEY1=VALUE1\n# COMMENT\nKEY2=\"VALUE2\"\nKEY3='VALUE3'\nINVALID_LINE"

	err := os.WriteFile(tmpFile, []byte(content), 0644)
	if err != nil {
		t.Fatalf("Failed to create temp env file: %v", err)
	}
	defer os.Remove(tmpFile)

	err = LoadEnv(tmpFile)
	if err != nil {
		t.Errorf("LoadEnv() error = %v, want nil", err)
	}

	if val := os.Getenv("KEY1"); val != "VALUE1" {
		t.Errorf("KEY1 = %s, want VALUE1", val)
	}
	if val := os.Getenv("KEY2"); val != "VALUE2" {
		t.Errorf("KEY2 = %s, want VALUE2", val)
	}
	if val := os.Getenv("KEY3"); val != "VALUE3" {
		t.Errorf("KEY3 = %s, want VALUE3", val)
	}
}
