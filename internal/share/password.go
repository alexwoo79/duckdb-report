package share

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	passwordHashAlgorithm = "pbkdf2-sha256"
	passwordIterations    = 310_000
	passwordSaltBytes     = 16
	passwordKeyBytes      = 32
	minPasswordRunes      = 6
	maxPasswordRunes      = 128
)

func validateSharePassword(password string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("请输入访问密码")
	}
	runes := utf8.RuneCountInString(password)
	if runes < minPasswordRunes {
		return fmt.Errorf("访问密码至少需要 %d 个字符", minPasswordRunes)
	}
	if runes > maxPasswordRunes {
		return fmt.Errorf("访问密码不能超过 %d 个字符", maxPasswordRunes)
	}
	return nil
}

func hashSharePassword(password string) (string, error) {
	if err := validateSharePassword(password); err != nil {
		return "", err
	}
	salt := make([]byte, passwordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate share password salt: %w", err)
	}
	derived, err := pbkdf2.Key(
		sha256.New,
		password,
		salt,
		passwordIterations,
		passwordKeyBytes,
	)
	if err != nil {
		return "", fmt.Errorf("derive share password hash: %w", err)
	}
	return strings.Join([]string{
		passwordHashAlgorithm,
		strconv.Itoa(passwordIterations),
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(derived),
	}, "$"), nil
}

func verifySharePassword(encoded, password string) bool {
	if encoded == "" || password == "" || utf8.RuneCountInString(password) > maxPasswordRunes {
		return false
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != passwordHashAlgorithm {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 100_000 || iterations > 2_000_000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(expected) != passwordKeyBytes {
		return false
	}
	derived, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(derived, expected) == 1
}

func resolveSharePassword(enabled bool, password, existingHash string) (string, bool, error) {
	if !enabled {
		return "", existingHash != "", nil
	}
	if password == "" {
		if existingHash == "" {
			return "", false, errors.New("请输入访问密码")
		}
		return existingHash, false, nil
	}
	hash, err := hashSharePassword(password)
	if err != nil {
		return "", false, err
	}
	return hash, true, nil
}
