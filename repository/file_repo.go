package repository

import (
	"context"
	"database/sql"
	"github.com/gaurav2025-gv/mv/models"
	"time"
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
func (r *FileRepository) ListByUser(
	ctx context.Context, userID int64, cursorTime *time.Time, cursorID *int64, limit int,
) ([]models.File, error) {
	var (
		rows *sql.Rows
		err  error
	)

	if cursorTime == nil || cursorID == nil {
		rows, err = r.DB.QueryContext(ctx, `
			SELECT id, original_name, content_type, size_bytes, version, created_at
			FROM files
			WHERE user_id = $1 AND deleted_at IS NULL AND status = 'ready'
			ORDER BY created_at DESC, id DESC
			LIMIT $2`,
			userID, limit,
		)
	} else {
		rows, err = r.DB.QueryContext(ctx, `
			SELECT id, original_name, content_type, size_bytes, version, created_at
			FROM files
			WHERE user_id = $1
			  AND deleted_at IS NULL
			  AND status = 'ready'
			  AND (created_at, id) < ($2, $3)
			ORDER BY created_at DESC, id DESC
			LIMIT $4`,
			userID, *cursorTime, *cursorID, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := []models.File{}
	for rows.Next() {
		var f models.File
		if err := rows.Scan(&f.ID, &f.OriginalName, &f.ContentType, &f.SizeBytes, &f.Version, &f.CreatedAt); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}
func (r *FileRepository) GetOwned(ctx context.Context, id, userID int64) (*models.File, string, error) {
	var f models.File
	var storageKey string
	err := r.DB.QueryRowContext(ctx, `
		SELECT id, original_name, content_type, size_bytes, version, created_at, storage_key
		FROM files
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL AND status = 'ready'`,
		id, userID,
	).Scan(&f.ID, &f.OriginalName, &f.ContentType, &f.SizeBytes, &f.Version, &f.CreatedAt, &storageKey)
	if err != nil {
		return nil, "", err
	}
	return &f, storageKey, nil
}

func (r *FileRepository) SoftDelete(ctx context.Context, id, userID int64) error {
	res, err := r.DB.ExecContext(ctx, `
		UPDATE files
		SET deleted_at = NOW()
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL AND status = 'ready'`,
		id, userID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *FileRepository) FindReadyBySHA256(ctx context.Context, userID int64, sha256 string) (*models.File, error) {
	var f models.File
	err := r.DB.QueryRowContext(ctx, `
		SELECT id, original_name, content_type, size_bytes, version, created_at
		FROM files
		WHERE user_id = $1 AND sha256 = $2 AND deleted_at IS NULL AND status = 'ready'
		LIMIT 1`,
		userID, sha256,
	).Scan(&f.ID, &f.OriginalName, &f.ContentType, &f.SizeBytes, &f.Version, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *FileRepository) CreatePending(
	ctx context.Context, userID int64, originalName, storageKey, contentType, sha256 string, size int64,
) (*models.File, error) {
	var f models.File
	err := r.DB.QueryRowContext(ctx, `
		INSERT INTO files (user_id, original_name, storage_key, content_type, size_bytes, sha256, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'pending')
		RETURNING id, original_name, content_type, size_bytes, version, created_at`,
		userID, originalName, storageKey, contentType, size, sha256,
	).Scan(&f.ID, &f.OriginalName, &f.ContentType, &f.SizeBytes, &f.Version, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *FileRepository) GetPending(ctx context.Context, id, userID int64) (string, error) {
	var storageKey string
	err := r.DB.QueryRowContext(ctx, `
		SELECT storage_key
		FROM files
		WHERE id = $1 AND user_id = $2 AND status = 'pending' AND deleted_at IS NULL`,
		id, userID,
	).Scan(&storageKey)
	return storageKey, err
}

func (r *FileRepository) ConfirmPending(ctx context.Context, id, userID, actualSize int64) (*models.File, error) {
	var f models.File
	err := r.DB.QueryRowContext(ctx, `
		UPDATE files
		SET status = 'ready', size_bytes = $3
		WHERE id = $1 AND user_id = $2 AND status = 'pending' AND deleted_at IS NULL
		RETURNING id, original_name, content_type, size_bytes, version, created_at`,
		id, userID, actualSize,
	).Scan(&f.ID, &f.OriginalName, &f.ContentType, &f.SizeBytes, &f.Version, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &f, nil
}