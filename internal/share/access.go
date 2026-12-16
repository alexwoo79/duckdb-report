package share

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const (
	sessionCookieName = "duckdb_report_share"
	sessionLifetime   = 8 * time.Hour
	rateWindow        = time.Minute
	rateLimit         = 30
	passwordRateLimit = 5
)

type sessionPayload struct {
	ShareID          string `json:"s"`
	GrantID          string `json:"g"`
	PasswordRevision string `json:"p,omitempty"`
	Expires          int64  `json:"e"`
}

type attemptWindow struct {
	start time.Time
	count int
}

type rateLimiter struct {
	attempts map[string]attemptWindow
	limit    int
	now      func() time.Time
}

func newRateLimiter() *rateLimiter {
	return newRateLimiterWithLimit(rateLimit)
}

func newRateLimiterWithLimit(limit int) *rateLimiter {
	if limit <= 0 {
		limit = rateLimit
	}
	return &rateLimiter{
		attempts: make(map[string]attemptWindow),
		limit:    limit,
		now:      time.Now,
	}
}

func (l *rateLimiter) allow(key string) bool {
	now := l.now()
	if len(l.attempts) > 1024 {
		for candidate, window := range l.attempts {
			if now.Sub(window.start) >= rateWindow {
				delete(l.attempts, candidate)
			}
		}
	}
	window, ok := l.attempts[key]
	if !ok || now.Sub(window.start) >= rateWindow {
		l.attempts[key] = attemptWindow{start: now, count: 1}
		return true
	}
	if window.count >= l.limit {
		return false
	}
	window.count++
	l.attempts[key] = window
	return true
}

func newToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate share token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func newIdentifier(prefix string) (string, error) {
	value := make([]byte, 12)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate share identifier: %w", err)
	}
	return prefix + base64.RawURLEncoding.EncodeToString(value), nil
}

func (m *Manager) loadOrCreateTokenKey() error {
	if err := os.MkdirAll(m.shareRoot, 0o700); err != nil {
		return fmt.Errorf("create share settings directory: %w", err)
	}
	keyPath := filepath.Join(m.shareRoot, ".share.key")
	data, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		data = make([]byte, 32)
		if _, err := rand.Read(data); err != nil {
			return fmt.Errorf("generate share link key: %w", err)
		}
		if err := os.WriteFile(keyPath, data, 0o600); err != nil {
			return fmt.Errorf("write share link key: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("read share link key: %w", err)
	}
	_ = os.Chmod(keyPath, 0o600)
	if len(data) != 32 {
		return errors.New("share link key is invalid")
	}
	m.tokenKey = append([]byte{}, data...)
	return nil
}

func sealToken(key []byte, token string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("initialize share token cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("initialize share token encryption: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate share token nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(token), nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func openToken(key []byte, sealed string) (string, error) {
	data, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		return "", errors.New("share token ciphertext is invalid")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("initialize share token cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("initialize share token encryption: %w", err)
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("share token ciphertext is truncated")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("share token cannot be decrypted with the local key")
	}
	return string(plain), nil
}

func (m *Manager) signSession(payload sessionPayload) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode share session: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(encoded))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + signature, nil
}

func (m *Manager) verifySession(value string) (sessionPayload, bool) {
	if len(m.secret) == 0 {
		return sessionPayload{}, false
	}
	encoded, signature, ok := strings.Cut(value, ".")
	if !ok || encoded == "" || signature == "" {
		return sessionPayload{}, false
	}
	provided, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return sessionPayload{}, false
	}
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(encoded))
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return sessionPayload{}, false
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return sessionPayload{}, false
	}
	var payload sessionPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return sessionPayload{}, false
	}
	if payload.ShareID == "" || payload.GrantID == "" || time.Now().Unix() >= payload.Expires {
		return sessionPayload{}, false
	}
	return payload, true
}

func parseAllowedCIDRs(values []string) ([]string, error) {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		var normalized string
		if address, err := netip.ParseAddr(value); err == nil {
			normalized = address.Unmap().String()
		} else if prefix, err := netip.ParsePrefix(value); err == nil {
			normalized = prefix.Masked().String()
		} else {
			return nil, fmt.Errorf("无效的 IP 或 CIDR 地址 %q", value)
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		result = append(result, normalized)
	}
	if len(result) > 16 {
		return nil, errors.New("单个接收人最多配置 16 个 IP 白名单")
	}
	return result, nil
}

func addressAllowed(remote string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	address, err := netip.ParseAddr(strings.TrimSpace(remote))
	if err != nil {
		return false
	}
	address = address.Unmap()
	for _, entry := range allowed {
		if candidate, err := netip.ParseAddr(entry); err == nil {
			if address == candidate.Unmap() {
				return true
			}
			continue
		}
		if prefix, err := netip.ParsePrefix(entry); err == nil && prefix.Contains(address) {
			return true
		}
	}
	return false
}

func (m *Manager) sessionCookieMaxAge(grant persistedGrant) int {
	seconds := int(sessionLifetime.Seconds())
	if expiresAt, ok := parseTimestamp(grant.ExpiresAt); ok {
		remaining := int(time.Until(expiresAt).Seconds())
		if remaining < seconds {
			seconds = remaining
		}
	}
	if seconds < 1 {
		return 0
	}
	return seconds
}

func publicRecipientLink(baseURL, shareID, recipientID, name, token, expiresAt string, allowed []string) model.ShareRecipientLink {
	return model.ShareRecipientLink{
		ShareID:      shareID,
		RecipientID:  recipientID,
		Name:         name,
		URL:          strings.TrimRight(baseURL, "/") + "/s/" + shareID + "#t=" + token,
		ExpiresAt:    expiresAt,
		AllowedCIDRs: append([]string{}, allowed...),
	}
}
