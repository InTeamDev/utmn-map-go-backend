package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/repository"
	authservice "github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/service"
	"github.com/InTeamDev/utmn-map-go-backend/internal/entrypoints/authapi/http/handler"
)

type codeCatcher struct{ code string }

func (c *codeCatcher) SendMessage(_ int64, msg string) error {
	c.code = strings.TrimPrefix(msg, "Ваш код: ")
	return nil
}

type client struct {
	t      *testing.T
	router *gin.Engine
	bot    *codeCatcher
}

func newClient(t *testing.T) *client {
	gin.SetMode(gin.TestMode)
	secret := []byte("test-secret")
	repo, bot := repository.NewInMemory(), &codeCatcher{}
	router := gin.New()
	handler.NewAuthAPI(authservice.New(repo, bot, secret, nil), repo, secret, "bot", "bot-token").RegisterRoutes(router)
	return &client{t: t, router: router, bot: bot}
}

func (c *client) post(path, body string, auth func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/"+path, strings.NewReader(body))
	if auth != nil {
		auth(req)
	}
	rec := httptest.NewRecorder()
	c.router.ServeHTTP(rec, req)
	return rec
}

func (c *client) tokens(rec *httptest.ResponseRecorder) entities.TokenPair {
	c.t.Helper()
	require.Equal(c.t, http.StatusOK, rec.Code, rec.Body.String())
	var pair entities.TokenPair
	require.NoError(c.t, json.Unmarshal(rec.Body.Bytes(), &pair))
	require.NotEmpty(c.t, pair.AccessToken)
	require.NotEmpty(c.t, pair.RefreshToken)
	return pair
}

func asBot(req *http.Request) { req.SetBasicAuth("bot", "bot-token") }

func bearer(token string) func(*http.Request) {
	return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+token) }
}

const registration = `{"tg_id":1,"tg_username":"@user"}`

func TestSaveUser(t *testing.T) {
	c := newClient(t)
	require.Equal(t, http.StatusUnauthorized, c.post("save_tg_user", registration, nil).Code)
	require.Equal(t, http.StatusUnauthorized, c.post("save_tg_user", registration, func(r *http.Request) {
		r.SetBasicAuth("bot", "wrong")
	}).Code)
	require.Equal(t, http.StatusBadRequest, c.post("save_tg_user", `{"tg_id":1}`, asBot).Code)
	require.Equal(t, http.StatusNoContent, c.post("save_tg_user", registration, asBot).Code)
	require.Equal(t, http.StatusConflict, c.post("save_tg_user", registration, asBot).Code)
}

func TestLoginRefreshLogout(t *testing.T) {
	c := newClient(t)
	require.Equal(t, http.StatusNoContent, c.post("save_tg_user", registration, asBot).Code)

	const username = `{"tg_username":"@user"}`
	require.Equal(t, http.StatusOK, c.post("send_code", username, nil).Code)
	require.Equal(t, http.StatusTooManyRequests, c.post("send_code", username, nil).Code)

	verify := func(code string) *httptest.ResponseRecorder {
		return c.post("verify", fmt.Sprintf(`{"tg_username":"@user","code":%q}`, code), nil)
	}
	refresh := func(token string) *httptest.ResponseRecorder {
		return c.post("refresh", fmt.Sprintf(`{"refresh_token":%q}`, token), nil)
	}

	require.Equal(t, http.StatusUnauthorized, verify("wrong").Code)
	first := c.tokens(verify(c.bot.code))
	require.Equal(t, http.StatusBadRequest, verify(c.bot.code).Code, "код одноразовый")

	second := c.tokens(refresh(first.RefreshToken))
	require.Equal(t, http.StatusUnauthorized, refresh(first.RefreshToken).Code, "refresh-токен одноразовый")

	body := fmt.Sprintf(`{"refresh_token":%q}`, second.RefreshToken)
	require.Equal(t, http.StatusUnauthorized, c.post("logout", body, nil).Code)
	require.Equal(t, http.StatusNoContent, c.post("logout", body, bearer(second.AccessToken)).Code)
	require.Equal(t, http.StatusUnauthorized, c.post("logout", body, bearer(second.AccessToken)).Code)
	require.Equal(t, http.StatusUnauthorized, refresh(second.RefreshToken).Code)
}

func TestVerify_TooManyAttempts(t *testing.T) {
	c := newClient(t)
	require.Equal(t, http.StatusNoContent, c.post("save_tg_user", registration, asBot).Code)
	require.Equal(t, http.StatusOK, c.post("send_code", `{"tg_username":"@user"}`, nil).Code)
	for range 3 {
		rec := c.post("verify", `{"tg_username":"@user","code":"wrong"}`, nil)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	rec := c.post("verify", fmt.Sprintf(`{"tg_username":"@user","code":%q}`, c.bot.code), nil)
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestUnknownUserAndBadRequest(t *testing.T) {
	c := newClient(t)
	require.Equal(t, http.StatusNotFound, c.post("send_code", `{"tg_username":"@nobody"}`, nil).Code)
	require.Equal(t, http.StatusNotFound, c.post("verify", `{"tg_username":"@nobody","code":"1"}`, nil).Code)
	require.Equal(t, http.StatusBadRequest, c.post("send_code", `{}`, nil).Code)
	require.Equal(t, http.StatusBadRequest, c.post("verify", `{`, nil).Code)
	require.Equal(t, http.StatusBadRequest, c.post("refresh", `{`, nil).Code)
	require.Equal(t, http.StatusUnauthorized, c.post("refresh", `{}`, nil).Code)
}
