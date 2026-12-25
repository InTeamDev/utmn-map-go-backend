package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/repository"
	authservice "github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/service"
	mapentities "github.com/InTeamDev/utmn-map-go-backend/internal/domain/map/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/entrypoints/adminapi/http/handler"
	"github.com/InTeamDev/utmn-map-go-backend/internal/middleware"
)

const (
	jwtSecret = "test-secret"
	adminTGID = int64(1)
	userTGID  = int64(2)
)

// Метрики регистрируются глобально, второй раз создавать их нельзя.
var testMetrics = sync.OnceValue(middleware.NewMetrics)

// emptyMap отвечает только на чтение для GET /api/sync, остальные методы вызывать нельзя.
type emptyMap struct{ handler.MapService }

func (emptyMap) GetObjectCategories(context.Context) ([]mapentities.ObjectTypeInfo, error) {
	return nil, nil
}
func (emptyMap) GetBuildings(context.Context) ([]mapentities.Building, error) { return nil, nil }

type codeCatcher struct{ code string }

func (c *codeCatcher) SendMessage(_ int64, msg string) error {
	c.code = strings.TrimPrefix(msg, "Ваш код: ")
	return nil
}

// login проходит настоящий вход authapi, чтобы проверить оба сервиса вместе.
func login(t *testing.T, tgID int64) (access, refresh string) {
	t.Helper()
	bot := &codeCatcher{}
	auth := authservice.New(repository.NewInMemory(), bot, []byte(jwtSecret), []int64{adminTGID})
	require.NoError(t, auth.RegisterUser(tgID, "@name"))
	_, err := auth.SendCode("@name")
	require.NoError(t, err)
	pair, err := auth.VerifyCode("@name", bot.code)
	require.NoError(t, err)
	pair, err = auth.RefreshToken(pair.RefreshToken)
	require.NoError(t, err)
	return pair.AccessToken, pair.RefreshToken
}

func testRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	gin.DefaultWriter = io.Discard
	api := handler.NewAdminAPI(emptyMap{}, nil)
	return newRouter(api, testMetrics(), []byte(jwtSecret), repository.NewInMemory())
}

func request(router http.Handler, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// TestRouter_AdminOnly перебирает все зарегистрированные маршруты, поэтому новый маршрут
// без проверки прав тоже провалит тест.
func TestRouter_AdminOnly(t *testing.T) {
	router := testRouter()
	userToken, _ := login(t, userTGID)
	adminToken, adminRefresh := login(t, adminTGID)
	param := regexp.MustCompile(`:[a-z_]+`)

	checked := 0
	for _, route := range router.Routes() {
		if route.Path == "/metrics" {
			continue
		}
		path := param.ReplaceAllString(route.Path, uuid.NewString())
		t.Run(route.Method+" "+route.Path, func(t *testing.T) {
			require.Equal(t, http.StatusUnauthorized, request(router, route.Method, path, "").Code)
			require.Equal(t, http.StatusUnauthorized, request(router, route.Method, path, "a.b.c").Code)
			require.Equal(t, http.StatusForbidden, request(router, route.Method, path, userToken).Code)
			require.Equal(t, http.StatusForbidden, request(router, route.Method, path, adminRefresh).Code)
		})
		checked++
	}
	require.Greater(t, checked, 15)

	require.Equal(t, http.StatusOK, request(router, http.MethodGet, "/api/sync", adminToken).Code)
}

func TestRouter_CORS(t *testing.T) {
	router := testRouter()
	req := httptest.NewRequest(http.MethodOptions, "/api/buildings", nil)
	req.Header.Set("Origin", "https://frontend.test")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)
	allowed := strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers"))
	require.Contains(t, allowed, "authorization")
	require.Contains(t, allowed, "content-type")
	require.NotContains(t, allowed, "*")

	// Без CORS-заголовков в самом отказе браузер скроет от фронтенда код 401.
	req = httptest.NewRequest(http.MethodPost, "/api/buildings", nil)
	req.Header.Set("Origin", "https://frontend.test")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.NotEmpty(t, rec.Header().Get("Access-Control-Allow-Origin"))
}
