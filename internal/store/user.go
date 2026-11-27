package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var ErrNotFound = errors.New("record not found")

type User struct {
	ID           string
	Username     string
	DisplayName  string
	PasswordHash string
	AvatarURL    string
	Role         string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type UserStore struct {
	pool *pgxpool.Pool
}

func (s *UserStore) Create(ctx context.Context, username, displayName, password string) (*User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &User{
		ID:           NewULID(),
		Username:     username,
		DisplayName:  displayName,
		PasswordHash: string(hash),
		Role:         "user",
	}

	err = s.pool.QueryRow(ctx, `
		INSERT INTO users (id, username, display_name, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING role, created_at, updated_at
	`, user.ID, user.Username, user.DisplayName, user.PasswordHash).Scan(&user.Role, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert user: %w", err)
	}
	return user, nil
}

func (s *UserStore) GetByID(ctx context.Context, id string) (*User, error) {
	return s.scanOne(ctx, `
		SELECT id, username, display_name, password_hash, avatar_url, role, created_at, updated_at
		FROM users WHERE id = $1
	`, id)
}

func (s *UserStore) GetByUsername(ctx context.Context, username string) (*User, error) {
	return s.scanOne(ctx, `
		SELECT id, username, display_name, password_hash, avatar_url, role, created_at, updated_at
		FROM users WHERE username = $1
	`, username)
}

func (s *UserStore) scanOne(ctx context.Context, query string, arg any) (*User, error) {
	user := &User{}
	err := s.pool.QueryRow(ctx, query, arg).Scan(
		&user.ID, &user.Username, &user.DisplayName,
		&user.PasswordHash, &user.AvatarURL, &user.Role,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	return user, nil
}

func (s *UserStore) CheckPassword(user *User, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) == nil
}

func (s *UserStore) UpdateProfile(ctx context.Context, userID, username, displayName, avatarURL string) (*User, error) {
	user := &User{}
	var err error
	if username != "" {
		err = s.pool.QueryRow(ctx, `
			UPDATE users
			SET username = $2,
			    display_name = $3,
			    avatar_url = $4,
			    updated_at = now()
			WHERE id = $1
			RETURNING id, username, display_name, password_hash, avatar_url, role, created_at, updated_at
		`, userID, username, displayName, avatarURL).Scan(
			&user.ID, &user.Username, &user.DisplayName,
			&user.PasswordHash, &user.AvatarURL, &user.Role,
			&user.CreatedAt, &user.UpdatedAt,
		)
	} else {
		err = s.pool.QueryRow(ctx, `
			UPDATE users
			SET display_name = $2,
			    avatar_url = $3,
			    updated_at = now()
			WHERE id = $1
			RETURNING id, username, display_name, password_hash, avatar_url, role, created_at, updated_at
		`, userID, displayName, avatarURL).Scan(
			&user.ID, &user.Username, &user.DisplayName,
			&user.PasswordHash, &user.AvatarURL, &user.Role,
			&user.CreatedAt, &user.UpdatedAt,
		)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update user profile: %w", err)
	}
	return user, nil
}

func (s *UserStore) PromoteByUsernames(ctx context.Context, usernames []string) error {
	if len(usernames) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET role = 'admin' WHERE username = ANY($1) AND role <> 'admin'
	`, usernames)
	return err
}

func (s *UserStore) ListAll(ctx context.Context, limit, offset int) ([]User, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, username, display_name, avatar_url, role, created_at, updated_at
		FROM users
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.AvatarURL, &u.Role, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *UserStore) SetRole(ctx context.Context, userID, role string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET role = $2, updated_at = now() WHERE id = $1`, userID, role)
	if err != nil {
		return fmt.Errorf("set role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *UserStore) Delete(ctx context.Context, userID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
