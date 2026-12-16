package repository

import (
	"context"
	"database/sql"
	"github.com/gaurav2025-gv/mv/models"
)

type FileRepository struct {
	DB *sql.DB
}

func (r *FileRepository) Create(
	ctx context.Context, userID int64, originalName, storageKey, contentType, sha256 string, size int64) (*models.File, error) {
	var f models.File

	err := r.DB.QueryRowContext(ctx, `
         INSERT INTO files (user_id, original_name, storage_key, content_type, size_bytes, sha256)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, original_name, content_type, size_bytes, version, created_at
		`, userID, originalName, storageKey, contentType, size, sha256,
	).Scan(&f.ID, &f.OriginalName, &f.ContentType, &f.SizeBytes, &f.Version, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &f, nil
}
