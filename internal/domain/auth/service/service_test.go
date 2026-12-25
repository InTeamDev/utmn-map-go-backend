package service_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/repository"
	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/auth/service"
)

const (
	adminTGID = int64(1)
	userTGID  = int64(2)

	adminName = "@admin"
	userName  = "@user"
)

// botStub запоминает последнее сообщение каждому пользователю.
type botStub struct {
	messages map[int64]string
	err      error
}

func (b *botStub) SendMessage(chatID int64, msg string) error {
	b.messages[chatID] = msg
	return b.err
}

type AuthServiceTestSuite struct {
	suite.Suite
	repo *repository.InMemory
	bot  *botStub
	auth *service.Service
}

func TestAuthServiceTestSuite(t *testing.T) {
	suite.Run(t, new(AuthServiceTestSuite))
}

func (s *AuthServiceTestSuite) SetupTest() {
	s.repo = repository.NewInMemory()
	s.bot = &botStub{messages: map[int64]string{}}
	s.auth = service.New(s.repo, s.bot, []byte("test-secret"), []int64{adminTGID})
	s.Require().NoError(s.auth.RegisterUser(adminTGID, adminName))
	s.Require().NoError(s.auth.RegisterUser(userTGID, userName))
}

// code запрашивает код и достаёт его из сообщения бота.
func (s *AuthServiceTestSuite) code(tgID int64, username string) string {
	_, err := s.auth.SendCode(username)
	s.Require().NoError(err)
	code := strings.TrimPrefix(s.bot.messages[tgID], "Ваш код: ")
	s.Require().Len(code, 6)
	return code
}

func (s *AuthServiceTestSuite) login(tgID int64, username string) *entities.TokenPair {
	pair, err := s.auth.VerifyCode(username, s.code(tgID, username))
	s.Require().NoError(err)
	return pair
}

func (s *AuthServiceTestSuite) claims(token string) map[string]any {
	parts := strings.Split(token, ".")
	s.Require().Len(parts, 3)
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	s.Require().NoError(err)
	var claims map[string]any
	s.Require().NoError(json.Unmarshal(raw, &claims))
	return claims
}

func (s *AuthServiceTestSuite) TestRegisterUser_Conflict() {
	s.Require().ErrorIs(s.auth.RegisterUser(userTGID, "@other"), service.ErrConflict)
	s.Require().ErrorIs(s.auth.RegisterUser(3, userName), service.ErrConflict)
}

func (s *AuthServiceTestSuite) TestSendCode() {
	expires, err := s.auth.SendCode(userName)
	s.Require().NoError(err)
	s.WithinDuration(time.Now().Add(5*time.Minute), expires, time.Minute)
	s.Contains(s.bot.messages, userTGID)
	s.NotContains(s.bot.messages, adminTGID)

	_, err = s.auth.SendCode(userName)
	s.Require().ErrorIs(err, service.ErrTooMany, "повторный код раньше чем через минуту")

	_, err = s.auth.SendCode("@stranger")
	s.Require().ErrorIs(err, service.ErrNotFound)
}

// TestSendCode_BotFailure: сбой бота не считается ошибкой запроса кода.
func (s *AuthServiceTestSuite) TestSendCode_BotFailure() {
	s.bot.err = errors.New("telegram is down")
	_, err := s.auth.SendCode(userName)
	s.Require().NoError(err)
}

func (s *AuthServiceTestSuite) TestVerifyCode_IsOneTime() {
	code := s.code(userTGID, userName)
	_, err := s.auth.VerifyCode(userName, code)
	s.Require().NoError(err)

	_, err = s.auth.VerifyCode(userName, code)
	s.Require().ErrorIs(err, service.ErrInvalidCode)
}

func (s *AuthServiceTestSuite) TestVerifyCode_Attempts() {
	code := s.code(userTGID, userName)
	for range 3 {
		_, err := s.auth.VerifyCode(userName, "wrong")
		s.Require().ErrorIs(err, service.ErrUnauthorized)
	}
	_, err := s.auth.VerifyCode(userName, code)
	s.Require().ErrorIs(err, service.ErrTooMany, "верный код после трёх ошибок не принимается")
}

func (s *AuthServiceTestSuite) TestVerifyCode_Errors() {
	_, err := s.auth.VerifyCode("@stranger", "123456")
	s.Require().ErrorIs(err, service.ErrNotFound)

	_, err = s.auth.VerifyCode(userName, "123456")
	s.Require().ErrorIs(err, service.ErrInvalidCode, "код не запрашивали")

	s.repo.SaveCode(userName, "123456", time.Now().Add(-time.Second))
	_, err = s.auth.VerifyCode(userName, "123456")
	s.Require().ErrorIs(err, service.ErrExpired)
}

func (s *AuthServiceTestSuite) TestRoles_SurviveRefresh() {
	tests := []struct {
		tgID     int64
		username string
		roles    []any
	}{
		{adminTGID, adminName, []any{entities.RoleUser, entities.RoleAdmin}},
		{userTGID, userName, []any{entities.RoleUser}},
	}
	for _, tt := range tests {
		s.Run(tt.username, func() {
			pair := s.login(tt.tgID, tt.username)
			access := s.claims(pair.AccessToken)
			s.Equal(tt.roles, access["roles"])
			s.NotContains(s.claims(pair.RefreshToken), "roles")

			for range 2 {
				next, err := s.auth.RefreshToken(pair.RefreshToken)
				s.Require().NoError(err)
				refreshed := s.claims(next.AccessToken)
				s.Equal(tt.roles, refreshed["roles"])
				s.Equal(access["sub"], refreshed["sub"])
				pair = next
			}
		})
	}
}

// TestRoles_FollowAdminList: роль берётся из списка при каждом выпуске токена, а не из старого токена.
func (s *AuthServiceTestSuite) TestRoles_FollowAdminList() {
	pair := s.login(adminTGID, adminName)
	demoted := service.New(s.repo, s.bot, []byte("test-secret"), nil)

	next, err := demoted.RefreshToken(pair.RefreshToken)
	s.Require().NoError(err)
	s.Equal([]any{entities.RoleUser}, s.claims(next.AccessToken)["roles"])
}

func (s *AuthServiceTestSuite) TestRefreshToken_IsOneTime() {
	pair := s.login(userTGID, userName)
	_, err := s.auth.RefreshToken(pair.RefreshToken)
	s.Require().NoError(err)

	_, err = s.auth.RefreshToken(pair.RefreshToken)
	s.Require().ErrorIs(err, service.ErrUnauthorized)
}

func (s *AuthServiceTestSuite) TestRefreshToken_Rejected() {
	pair := s.login(userTGID, userName)

	foreignRepo := repository.NewInMemory()
	foreign := service.New(foreignRepo, s.bot, []byte("other-secret"), nil)
	s.Require().NoError(foreign.RegisterUser(userTGID, userName))
	_, err := foreign.SendCode(userName)
	s.Require().NoError(err)
	forged, err := foreign.VerifyCode(userName, strings.TrimPrefix(s.bot.messages[userTGID], "Ваш код: "))
	s.Require().NoError(err)

	// Хранилище в памяти: после перезапуска подпись верна, но сессия уже неизвестна.
	restarted := service.New(repository.NewInMemory(), s.bot, []byte("test-secret"), nil)

	tests := []struct {
		name  string
		auth  *service.Service
		token string
	}{
		{"пустой", s.auth, ""},
		{"не JWT", s.auth, "a.b.c"},
		{"access вместо refresh", s.auth, pair.AccessToken},
		{"подписан другим секретом", s.auth, forged.RefreshToken},
		{"сессия потеряна при перезапуске", restarted, pair.RefreshToken},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			_, err := tt.auth.RefreshToken(tt.token)
			s.Require().ErrorIs(err, service.ErrUnauthorized)
		})
	}
}

func (s *AuthServiceTestSuite) TestLogout() {
	pair := s.login(userTGID, userName)
	s.Require().NoError(s.auth.Logout(pair.AccessToken, pair.RefreshToken))

	jti, ok := s.claims(pair.AccessToken)["jti"].(string)
	s.Require().True(ok)
	s.True(s.repo.IsBlacklisted(jti))
	_, err := s.auth.RefreshToken(pair.RefreshToken)
	s.Require().ErrorIs(err, service.ErrUnauthorized)

	s.Require().ErrorIs(s.auth.Logout("a.b.c", ""), service.ErrUnauthorized)
	s.Require().ErrorIs(s.auth.Logout("", "a.b.c"), service.ErrUnauthorized)
}
