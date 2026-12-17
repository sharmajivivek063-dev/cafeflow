package auth

import (
	"context"
	"database/sql"
	"errors"
	driver "github.com/go-sql-driver/mysql"
	"log"
	"time"
)

type SQLRepository struct{ DB *sql.DB }

func (r SQLRepository) CreateUser(ctx context.Context, name, email string, hash []byte) (User, error) {
	query := `
		INSERT INTO users (name, email, password_hash)
		VALUES (?, ?, ?)`
	result, err := r.DB.ExecContext(ctx, query, name, email, hash)
	if err != nil {
		log.Printf("CreateUser in auth/mysql.go: %v", err)
		var mysqlErr *driver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return User{}, ErrConflict
		}
		return User{}, err
	}
	id, err := result.LastInsertId()
	return User{ID: id, Name: name, Email: email, Role: "customer"}, err
}

func (r SQLRepository) FindUser(ctx context.Context, email string) (User, []byte, error) {
	var u User
	var hash []byte
	query := `
		SELECT id, name, email, role, password_hash
		FROM users
		WHERE email = ?`
	err := r.DB.QueryRowContext(ctx, query, email).
		Scan(&u.ID, &u.Name, &u.Email, &u.Role, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUnauthorized
	}
	log.Printf("FindUser in auth/mysql.go: %v", err)
	return u, hash, err
}
func (r SQLRepository) CreateSession(ctx context.Context, id int64, access, refresh []byte, accessUntil, refreshUntil time.Time) error {
	query := `
		INSERT INTO sessions (user_id, access_hash, refresh_hash, access_until, refresh_until)
		VALUES (?, ?, ?, ?, ?)`
	_, err := r.DB.ExecContext(ctx, query, id, access, refresh, accessUntil, refreshUntil)
	log.Printf("CreateSession in auth/mysql.go: %v", err)
	return err
}
func (r SQLRepository) Rotate(ctx context.Context, old, access, refresh []byte, now, until time.Time) (time.Time, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return time.Time{}, err
	}
	defer tx.Rollback()
	var expires time.Time
	var id int64
	selectQuery := `
		SELECT id, refresh_until
		FROM sessions
		WHERE refresh_hash = ? AND refresh_until > ?
		FOR UPDATE`
	err = tx.QueryRowContext(ctx, selectQuery, old, now).Scan(&id, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return expires, ErrUnauthorized
	}
	if err != nil {
		log.Printf("error in session rotation in auth/mysql.go: %v", err)
		return expires, err
	}
	updateQuery := `
		UPDATE sessions
		SET access_hash = ?, refresh_hash = ?, access_until = ?
		WHERE id = ?`
	_, err = tx.ExecContext(ctx, updateQuery, access, refresh, until, id)
	if err != nil {
		return expires, err
	}
	return expires, tx.Commit()
}
func (r SQLRepository) UserByAccess(ctx context.Context, access []byte, now time.Time) (User, error) {
	var u User
	query := `
		SELECT u.id, u.name, u.email, u.role
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.access_hash = ? AND s.access_until > ? AND s.refresh_until > ?`
	err := r.DB.QueryRowContext(ctx, query, access, now, now).Scan(&u.ID, &u.Name, &u.Email, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUnauthorized
	}
	log.Printf("UserByAccess in auth/mysql.go: %v", err)
	return u, err
}
func (r SQLRepository) Revoke(ctx context.Context, access, refresh []byte) error {
	query := `
		DELETE FROM sessions
		WHERE access_hash = ? OR refresh_hash = ?`
	_, err := r.DB.ExecContext(ctx, query, access, refresh)
	log.Printf("Revoke session in auth/mysql.go: %v", err)
	return err
}
func (r SQLRepository) CreateGuest(ctx context.Context, hash []byte, expires time.Time) error {
	query := `
		INSERT INTO guest_sessions (token_hash, expires_at)
		VALUES (?, ?)`
	_, err := r.DB.ExecContext(ctx, query, hash, expires)
	log.Printf("CreateGuest session in auth/mysql.go: %v", err)
	return err
}
func (r SQLRepository) GuestExists(ctx context.Context, hash []byte, now time.Time) (bool, error) {
	var exists bool
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM guest_sessions
			WHERE token_hash = ? AND expires_at > ?
		)`
	err := r.DB.QueryRowContext(ctx, query, hash, now).Scan(&exists)
	log.Printf("Guest session exists in auth/mysql.go: %v", err)
	return exists, err
}
