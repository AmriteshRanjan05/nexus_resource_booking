package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

const SessionCookieName = "nexus_session"

var (
	ErrEmailInUse         = errors.New("email already in use")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidInput       = errors.New("invalid input")
	ErrUnauthorized       = errors.New("authentication required")
)

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
}

type AuthUser struct {
	ID        string
	Email     string
	Name      string
	Role      string
	SessionID string
}

type Service struct {
	db         *sql.DB
	sessionTTL time.Duration
}

func NewService(db *sql.DB, sessionTTLHours int) *Service {
	return &Service{
		db:         db,
		sessionTTL: time.Duration(sessionTTLHours) * time.Hour,
	}
}

func (s *Service) Register(ctx context.Context, email, name, password string) (User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)

	if _, err := mail.ParseAddress(email); err != nil || len(name) < 2 || len(password) < 8 || len(password) > 128 {
		return User{}, "", ErrInvalidInput
	}

	hash, err := HashPassword(password)
	if err != nil {
		return User{}, "", err
	}

	user := User{
		ID:        uuid.NewString(),
		Email:     email,
		Name:      name,
		Role:      "member",
		CreatedAt: time.Now().UTC(),
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, password_hash, role, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Email, user.Name, hash, user.Role, user.CreatedAt, user.CreatedAt,
	)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return User{}, "", ErrEmailInUse
		}
		return User{}, "", err
	}

	token, err := s.createSession(ctx, user.ID)
	if err != nil {
		return User{}, "", err
	}

	return user, token, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return User{}, "", ErrInvalidCredentials
	}

	var user User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, name, role, password_hash, created_at FROM users WHERE email = ?`,
		email,
	).Scan(&user.ID, &user.Email, &user.Name, &user.Role, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, "", ErrInvalidCredentials
		}
		return User{}, "", err
	}

	if !VerifyPassword(user.PasswordHash, password) {
		return User{}, "", ErrInvalidCredentials
	}

	token, err := s.createSession(ctx, user.ID)
	if err != nil {
		return User{}, "", err
	}

	return user, token, nil
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionID)
	return err
}

func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (AuthUser, error) {
	if strings.TrimSpace(rawToken) == "" {
		return AuthUser{}, ErrUnauthorized
	}

	tokenHash := HashToken(rawToken)
	var au AuthUser
	var expiresAt time.Time

	err := s.db.QueryRowContext(ctx,
		`SELECT s.id, s.expires_at, u.id, u.email, u.name, u.role
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ?`,
		tokenHash,
	).Scan(&au.SessionID, &expiresAt, &au.ID, &au.Email, &au.Name, &au.Role)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AuthUser{}, ErrUnauthorized
		}
		return AuthUser{}, err
	}

	if !expiresAt.UTC().After(time.Now().UTC()) {
		return AuthUser{}, ErrUnauthorized
	}

	return au, nil
}

func (s *Service) createSession(ctx context.Context, userID string) (string, error) {
	rawToken, err := GenerateOpaqueToken()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	expiresAt := now.Add(s.sessionTTL)

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		uuid.NewString(), userID, HashToken(rawToken), expiresAt, now,
	)
	if err != nil {
		return "", err
	}
	return rawToken, nil
}
