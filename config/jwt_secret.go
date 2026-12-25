package config

import (
	"errors"
	"fmt"
)

// minJWTSecretLen — минимальная длина секрета для HS256: 256 бит. Более короткий секрет
// можно подобрать по любому выданному токену и подписать себе роль администратора.
const minJWTSecretLen = 32

// validateJWTSecret не даёт запустить сервис с пустым или коротким секретом,
// в том числе со старым значением из шаблонов конфигурации: оно опубликовано.
func validateJWTSecret(secret string) error {
	if secret == "" {
		return errors.New("jwt_secret is required, generate one with: openssl rand -hex 32")
	}
	if len(secret) < minJWTSecretLen {
		return fmt.Errorf(
			"jwt_secret is too short: need at least %d characters, generate one with: openssl rand -hex 32",
			minJWTSecretLen,
		)
	}
	return nil
}
