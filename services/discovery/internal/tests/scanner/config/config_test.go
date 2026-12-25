package config_test

import (
	"testing"
	"time"

	"github.com/telark/telark/services/discovery/internal/scanner/config"
)

const (
	defaultMinutes = 15
	defaultImage   = 2048
	smallImage     = 10
)

func TestConfigFallsBack(t *testing.T) {
	if config.DBRepository() != "" || config.JavaDBRepository() != "" ||
		config.ImageTimeout() != defaultMinutes*time.Minute || config.MaxImageMB() != defaultImage {
		t.Fatal("unexpected defaults")
	}
	t.Setenv("SCANNER_IMAGE_TIMEOUT_SEC", "-1")
	t.Setenv("SCANNER_MAX_IMAGE_MB", "many")
	if config.ImageTimeout() != defaultMinutes*time.Minute || config.MaxImageMB() != defaultImage {
		t.Fatal("a value out of range was used")
	}
}

func TestConfigReadsTheEnvironment(t *testing.T) {
	t.Setenv("SCANNER_DB_REPOSITORY", "m/db:2")
	t.Setenv("SCANNER_JAVA_DB_REPOSITORY", "m/java:1")
	t.Setenv("SCANNER_IMAGE_TIMEOUT_SEC", "60")
	t.Setenv("SCANNER_MAX_IMAGE_MB", "10")
	if config.DBRepository() != "m/db:2" || config.JavaDBRepository() != "m/java:1" ||
		config.ImageTimeout() != time.Minute || config.MaxImageMB() != smallImage {
		t.Fatal("the environment was not read")
	}
}
