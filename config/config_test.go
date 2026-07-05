package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setEnv(t *testing.T, kvs map[string]string) {
	t.Helper()
	for k, v := range kvs {
		t.Setenv(k, v)
	}
}

func fullEnv() map[string]string {
	return map[string]string{
		"SOURCE_URL":  "https://source.example.com",
		"SOURCE_USER": "admin",
		"SOURCE_PASS": "secret",
		"TARGET_URL":  "https://target.example.com",
		"TARGET_USER": "admin",
		"TARGET_PASS": "secret",
	}
}

func TestLoad_AllVarsPresent(t *testing.T) {
	setEnv(t, fullEnv())
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "https://source.example.com", cfg.Source.URL)
	assert.Equal(t, "https://target.example.com", cfg.Target.URL)
}

func TestLoad_MissingSourceURL(t *testing.T) {
	env := fullEnv()
	delete(env, "SOURCE_URL")
	setEnv(t, env)
	os.Unsetenv("SOURCE_URL")
	_, err := Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SOURCE_URL")
}

func TestLoad_MissingTargetPass(t *testing.T) {
	env := fullEnv()
	delete(env, "TARGET_PASS")
	setEnv(t, env)
	os.Unsetenv("TARGET_PASS")
	_, err := Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "TARGET_PASS")
}

func TestLoad_DefaultMigrationDir(t *testing.T) {
	setEnv(t, fullEnv())
	os.Unsetenv("MIGRATION_DIR")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "./migrations", cfg.MigrationDir)
}

func TestLoad_CustomMigrationDir(t *testing.T) {
	env := fullEnv()
	env["MIGRATION_DIR"] = "./custom"
	setEnv(t, env)
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "./custom", cfg.MigrationDir)
}
