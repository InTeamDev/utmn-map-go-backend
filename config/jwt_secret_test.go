package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/InTeamDev/utmn-map-go-backend/config"
)

const baseConfig = `
server: {host: "127.0.0.1", port: 8001}
database: {dsn: "postgres://localhost/test"}
`

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestJWTSecret(t *testing.T) {
	loaders := map[string]func(path string) error{
		"adminapi": func(path string) error { _, err := config.LoadAdminAPI(path); return err },
		"authapi":  func(path string) error { _, err := config.LoadAuthAPI(path); return err },
	}
	tests := []struct {
		name    string
		secret  string
		message string
	}{
		{"пустой", "", "jwt_secret is required"},
		{"короткий", strings.Repeat("a", 31), "jwt_secret is too short"},
		{"достаточной длины", strings.Repeat("a", 32), ""},
	}
	for service, load := range loaders {
		for _, tt := range tests {
			t.Run(service+"/"+tt.name, func(t *testing.T) {
				err := load(writeConfig(t, baseConfig+"jwt_secret: \""+tt.secret+"\"\n"))
				if tt.message == "" {
					require.NoError(t, err)
					return
				}
				require.ErrorContains(t, err, tt.message)
				if tt.secret != "" {
					require.NotContains(t, err.Error(), tt.secret, "секрет попал в текст ошибки")
				}
			})
		}
	}
}

// TestTemplates_RequireSecret: сервис нельзя запустить с конфигурацией, скопированной из шаблона.
func TestTemplates_RequireSecret(t *testing.T) {
	_, err := config.LoadAdminAPI("adminapi.yaml.copy")
	require.ErrorContains(t, err, "jwt_secret")
	_, err = config.LoadAuthAPI("authapi.yaml.copy")
	require.ErrorContains(t, err, "jwt_secret")
}

func TestLoadAuthAPI_AdminTGIDs(t *testing.T) {
	secret := "jwt_secret: \"" + strings.Repeat("a", 32) + "\"\n"

	cfg, err := config.LoadAuthAPI(writeConfig(t, baseConfig+secret+"admin_tg_ids: [42, 7000000001]\n"))
	require.NoError(t, err)
	require.Equal(t, []int64{42, 7000000001}, cfg.AdminTGIDs)

	cfg, err = config.LoadAuthAPI(writeConfig(t, baseConfig+secret))
	require.NoError(t, err)
	require.Empty(t, cfg.AdminTGIDs)
}
