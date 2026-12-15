package repository

import (
	"context"
	"database/sql"

	"github.com/gaurav2025-gv/mv/models"
)

type UserRepository struct {
	DB *sql.DB
}

func (r *UserRepository) Create(ctx context.Context, name, email, passwordHash string) (int64, error) {
	var id int64
	err := r.DB.QueryRowContext(ctx, `
	 INSERT INTO users (name,email,password_hash)
	 VALUES ($1,$2,$3)
	 RETURNING id`,
		name, email, passwordHash,
	).Scan(&id)
	return id, err
}

func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	var u models.User
	err := r.DB.QueryRowContext(ctx, `
	SELECT id, name, email, password_hash, role, created_at
		FROM users WHERE email = $1
	`, email).Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}
