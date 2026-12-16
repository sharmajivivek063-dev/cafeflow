package auth

import (
	"errors"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{" PERSON@Example.test ", "person@example.test"},
		{"Alice <person@example.test>", ""},
		{"name@example.test,other@example.test", ""},
		{"person@café.example", ""},
	} {
		got, err := NormalizeEmail(tc.input)
		if got != tc.want || (tc.want == "" && !errors.Is(err, ErrInvalid)) {
			t.Errorf("input %q returned %q, %v", tc.input, got, err)
		}
	}
}
func TestTokenFormat(t *testing.T) {
	a, b := token(), token()
	if a == b || !validToken(a) || !validToken(b) || validToken(a+"=") || validToken("") {
		t.Fatal("unexpected session token format")
	}
}
