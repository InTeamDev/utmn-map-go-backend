package middleware_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/repository"
	"github.com/InTeamDev/utmn-map-go-backend/internal/middleware"
)

const secret = "test-secret"

type claims map[string]any

func sign(t *testing.T, key string, payload any) string {
	t.Helper()
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	input := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) +
		"." + base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(input))
	return input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestRequireRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := repository.NewInMemory()
	repo.BlacklistToken("revoked")
	router := gin.New()
	router.GET("/",
		middleware.JWTAuth(middleware.JWTAuthConfig{Secret: []byte(secret), Repo: repo}),
		middleware.RequireRole("admin"),
		func(c *gin.Context) { c.Status(http.StatusOK) },
	)

	valid := time.Now().Add(time.Minute).Unix()
	expired := time.Now().Add(-time.Minute).Unix()
	admin := []string{"user", "admin"}

	tests := []struct {
		name   string
		header string
		want   int
	}{
		{"нет заголовка", "", http.StatusUnauthorized},
		{"не Bearer", "Basic YWRtaW46YWRtaW4=", http.StatusUnauthorized},
		{"не JWT", "Bearer abc", http.StatusUnauthorized},
		{"чужая подпись", "Bearer " + sign(t, "other", claims{"exp": valid, "roles": admin}), http.StatusUnauthorized},
		{"просрочен", "Bearer " + sign(t, secret, claims{"exp": expired, "roles": admin}), http.StatusUnauthorized},
		{"без срока", "Bearer " + sign(t, secret, claims{"roles": admin}), http.StatusUnauthorized},
		{
			"отозван", "Bearer " + sign(t, secret, claims{"exp": valid, "roles": admin, "jti": "revoked"}),
			http.StatusUnauthorized,
		},
		{
			"роль user",
			"Bearer " + sign(t, secret, claims{"exp": valid, "roles": []string{"user"}}),
			http.StatusForbidden,
		},
		{"нет ролей (refresh-токен)", "Bearer " + sign(t, secret, claims{"exp": valid}), http.StatusForbidden},
		{"roles: null", "Bearer " + sign(t, secret, claims{"exp": valid, "roles": nil}), http.StatusForbidden},
		{"роль строкой", "Bearer " + sign(t, secret, claims{"exp": valid, "roles": "admin"}), http.StatusForbidden},
		{"роль admin", "Bearer " + sign(t, secret, claims{"exp": valid, "roles": admin}), http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, tt.want, rec.Code)
		})
	}
}

// TestRequireRole_WithoutJWTAuth: если забыть JWTAuth, доступ закрыт, а не открыт.
func TestRequireRole_WithoutJWTAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", middleware.RequireRole("admin"), func(c *gin.Context) { c.Status(http.StatusOK) })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusForbidden, rec.Code)
}
