package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func HashPassword(password string) (string, error) {
	return argon2id.CreateHash(password, argon2id.DefaultParams)
}
func CheckPasswordHash(password, hash string) (bool, error) {
	return argon2id.ComparePasswordAndHash(password, hash)
}
func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		ExpiresAt: jwt.NewNumericDate(time.Now().UTC().Add(expiresIn)),
		Subject:   userID.String(),
	})
	secretSlice := []byte(tokenSecret)
	ss, err := token.SignedString(secretSlice)
	if err != nil {
		return "", fmt.Errorf("signing token: %w", err)
	}
	return ss, nil
}

func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(tokenSecret), nil
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("parsing token: %w", err)
	}
	subject, err := token.Claims.GetSubject()
	if err != nil {
		return uuid.Nil, fmt.Errorf("claim subject: %w", err)
	}
	id, err := uuid.Parse(subject)
	if err != nil {
		return uuid.Nil, fmt.Errorf("parse subject: %w", err)
	}
	return id, nil

}
func GetBearerToken(headers http.Header) (string, error) {
	val := headers.Get("Authorization")
	after, ok := strings.CutPrefix(val, "Bearer ")
	if !ok {
		return "", errors.New("missing bearer prefix")
	}
	newVal := strings.TrimSpace(after)
	if newVal == "" {
		return "", errors.New("missing bearer token")
	}
	return newVal, nil
}
func MakeRefreshToken() string {
	key := make([]byte, 32)
	rand.Read(key)
	encodedStr := hex.EncodeToString(key)
	return encodedStr
}
func GetAPIKey(headers http.Header) (string, error) {
	val := headers.Get("Authorization")
	after, ok := strings.CutPrefix(val, "ApiKey ")
	if !ok {
		return "", errors.New("missing api key prefix")
	}
	newVal := strings.TrimSpace(after)
	if newVal == "" {
		return "", errors.New("missing api key")
	}
	return newVal, nil
}
