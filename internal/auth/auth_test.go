package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMakeJWT(t *testing.T) {
	testID := uuid.New()
	timeDuration := 10 * time.Minute
	test, err := MakeJWT(testID, "my-test-string", timeDuration)
	if err != nil {
		t.Fatal(err)
	}

	validation, err := ValidateJWT(test, "my-test-string")
	if err != nil {
		t.Fatal(err)
	}
	if validation != testID {
		t.Fatal("validation failed")
	}
}

func TestExpiredJWT(t *testing.T) {
	testID := uuid.New()
	tokenString, err := MakeJWT(testID, "my-test-string", -10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ValidateJWT(tokenString, "my-test-string")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
func TestWrongSecret(t *testing.T) {
	testID := uuid.New()
	tokenString, err := MakeJWT(testID, "my-test-string", 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ValidateJWT(tokenString, "my-test-string-wrong")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetBearerToken_MissingPrefix(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "my-test-string")
	_, err := GetBearerToken(h)
	if err == nil {
		t.Fatal("expected an error for a header without the Bearer prefix")
	}
}
