package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalid      = errors.New("invalid account input")
	ErrUnauthorized = errors.New("invalid credentials")
	ErrConflict     = errors.New("account already exists")
)

const (
	AccessTTL  = 15 * time.Minute
	RefreshTTL = 7 * 24 * time.Hour
	GuestTTL   = 24 * time.Hour
)

type User struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type Credentials struct {
	Access, Refresh string
	ExpiresAt       time.Time
}

type RegistrationError struct {
	Fields map[string]string
}

func (e *RegistrationError) Error() string { return ErrInvalid.Error() }
func (e *RegistrationError) Unwrap() error { return ErrInvalid }

type Repository interface {
	CreateUser(context.Context, string, string, []byte) (User, error)
	FindUser(context.Context, string) (User, []byte, error)
	CreateSession(context.Context, int64, []byte, []byte, time.Time, time.Time) error
	Rotate(context.Context, []byte, []byte, []byte, time.Time, time.Time) (time.Time, error)
	UserByAccess(context.Context, []byte, time.Time) (User, error)
	Revoke(context.Context, []byte, []byte) error
	CreateGuest(context.Context, []byte, time.Time) error
	GuestExists(context.Context, []byte, time.Time) (bool, error)
}

type Service struct {
	repo      Repository
	now       func() time.Time
	dummyHash []byte
}

// New creates a new authentication service.
func New(repo Repository, now func() time.Time) (*Service, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), 12)
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, now: now, dummyHash: hash}, nil
}

// NormalizeEmail normalizes an email address by trimming whitespace, converting to lowercase, and validating the format.
func NormalizeEmail(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	a, err := mail.ParseAddress(value)
	if err != nil || a.Address != value || len(value) > 254 || strings.ContainsAny(value, " \"") {
		return "", ErrInvalid
	}
	log.Printf("Normalized email: %s", value)

	for _, r := range value {
		if r > 127 {
			return "", ErrInvalid
		}
	}
	return value, nil
}

// Register registers a new user with the given name, email, and password. It returns the created user or an error if registration fails.
func (s *Service) Register(ctx context.Context, name, email, password string) (User, error) {
	email, err := NormalizeEmail(email)
	name = strings.TrimSpace(name)
	fields := make(map[string]string)
	if err != nil {
		fields["email"] = "Enter a valid email address like name@example.com. Use ASCII characters, no display name, and at most 254 characters."
	}
	if name == "" || utf8.RuneCountInString(name) > 100 {
		fields["name"] = "Enter a name between 1 and 100 characters."
	}
	if utf8.RuneCountInString(password) < 12 || len(password) > 72 {
		fields["password"] = "Use at least 12 characters and at most 72 UTF-8 bytes. A passphrase is allowed."
	}
	if len(fields) > 0 {
		return User{}, &RegistrationError{Fields: fields}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		log.Printf("Error generating password hash in auth/service.go: %v", err)
		return User{}, err
	}
	return s.repo.CreateUser(ctx, name, email, hash)
}

// Login authenticates a user with the given email and password. It returns the authenticated user and credentials or an error if authentication fails.
func (s *Service) Login(ctx context.Context, email, password string) (User, Credentials, error) {
	email, err := NormalizeEmail(email)
	if err != nil || len(password) > 72 {
		return User{}, Credentials{}, ErrUnauthorized
	}
	u, hash, err := s.repo.FindUser(ctx, email)
	if errors.Is(err, ErrUnauthorized) {
		hash = s.dummyHash
	} else if err != nil {
		return User{}, Credentials{}, err
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || err != nil {
		return User{}, Credentials{}, ErrUnauthorized
	}
	now := s.now().UTC()
	c := Credentials{Access: token(), Refresh: token(), ExpiresAt: now.Add(RefreshTTL)}
	err = s.repo.CreateSession(ctx, u.ID, digest(c.Access), digest(c.Refresh), now.Add(AccessTTL), c.ExpiresAt)
	return u, c, err
}

// Refresh refreshes the user's session using the provided refresh token. It returns new credentials or an error if the refresh fails.
func (s *Service) Refresh(ctx context.Context, old string) (Credentials, error) {
	if !validToken(old) {
		return Credentials{}, ErrUnauthorized
	}
	now := s.now().UTC()
	c := Credentials{Access: token(), Refresh: token()}
	expires, err := s.repo.Rotate(ctx, digest(old), digest(c.Access), digest(c.Refresh), now, now.Add(AccessTTL))
	c.ExpiresAt = expires
	return c, err
}

// It retrieves the user associated with the provided access token. It returns the user or an error if the token is invalid or expired.
func (s *Service) User(ctx context.Context, access string) (User, error) {
	if !validToken(access) {
		return User{}, ErrUnauthorized
	}
	return s.repo.UserByAccess(ctx, digest(access), s.now().UTC())
}

// Logout revokes the user's session associated with the provided access and refresh tokens. It returns an error if the revocation fails.
func (s *Service) Logout(ctx context.Context, access, refresh string) error {
	if !validToken(access) && !validToken(refresh) {
		return nil
	}
	return s.repo.Revoke(ctx, digest(access), digest(refresh))
}

// Guest creates a new guest session with a unique token. If an old token is provided, it checks for its existence and returns an error if it exists or if there is an issue checking its existence.
func (s *Service) Guest(ctx context.Context, old string) (string, error) {
	now := s.now().UTC()
	if validToken(old) {
		exists, err := s.repo.GuestExists(ctx, digest(old), now)
		if exists || err != nil {
			return "", err
		}
	}
	value := token()
	return value, s.repo.CreateGuest(ctx, digest(value), now.Add(GuestTTL))
}

// GuestIdentity returns the digest of an active guest session.
func (s *Service) GuestIdentity(ctx context.Context, value string) ([]byte, error) {
	if !validToken(value) {
		return nil, ErrUnauthorized
	}
	hash := digest(value)
	active, err := s.repo.GuestExists(ctx, hash, s.now().UTC())
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, ErrUnauthorized
	}
	return hash, nil
}

// token generates a new random token encoded in base64 URL format.
func token() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// validToken checks if the provided token string is a valid base64 URL-encoded string of the expected length (43 characters).
func validToken(s string) bool {
	if len(s) != 43 {
		return false
	}
	_, err := base64.RawURLEncoding.Strict().DecodeString(s)
	return err == nil
}

// digest computes the (SHA-256 hash) of the provided string and returns it as a byte slice.
func digest(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }
