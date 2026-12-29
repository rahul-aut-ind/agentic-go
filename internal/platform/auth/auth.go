package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	Customer = "customer"
	Staff    = "staff"

	lifetime = 12 * time.Hour
)

var ErrInvalidToken = errors.New("invalid or expired token")

type (
	Signer struct {
		key []byte
	}

	claims struct {
		Role      string    `json:"role"`
		ID        string    `json:"id"`
		ExpiresAt time.Time `json:"expires_at"`
	}
)

func NewSigner(secret string) *Signer {
	if secret == "" {
		secret = rand.Text()
	}
	return &Signer{key: []byte(secret)}
}

func (s *Signer) Sign(role, id string) (string, error) {
	b, err := json.Marshal(claims{Role: role, ID: id, ExpiresAt: time.Now().Add(lifetime)})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(b)
	return payload + "." + s.sign(payload), nil
}

func (s *Signer) Verify(token, role string) (string, error) {
	payload, signature, ok := strings.Cut(token, ".")
	if !ok || !hmac.Equal([]byte(signature), []byte(s.sign(payload))) {
		return "", ErrInvalidToken
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", ErrInvalidToken
	}
	var c claims
	if err := json.Unmarshal(b, &c); err != nil || c.Role != role || time.Now().After(c.ExpiresAt) {
		return "", ErrInvalidToken
	}
	return c.ID, nil
}

func (s *Signer) sign(payload string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
