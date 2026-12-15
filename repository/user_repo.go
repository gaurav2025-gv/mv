package repository

import (
	"context"
	"database/sql"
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
