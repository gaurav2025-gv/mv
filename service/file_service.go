package service

import (
	"fmt"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gaurav2025-gv/mv/models"
	"github.com/gaurav2025-gv/mv/repository"
	"github.com/gaurav2025-gv/mv/storage"
	"github.com/google/uuid"
)

var ErrFileTooLarge = errors.New("file too large")
var ErrInvalidFileType = errors.New("invalid file type")
var ErrFileNotFound = errors.New("file not found")
var ErrInvalidCursor = errors.New("invalid cursor")
var ErrPresignUnsupported = errors.New("presigned urls require object storage")



const MaxUploadSize = 10 << 20
var allowedTypes = map[string]bool{
	"application/pdf":           true,
	"image/png":                 true,
	"image/jpeg":                true,
	"text/plain; charset=utf-8": true,
	"text/plain"             :   true,
}
type ListResult struct {
	Files      []models.File `json:"files"`
	NextCursor string        `json:"next_cursor,omitempty"`
	HasMore    bool          `json:"has_more"`
}

type FileService struct {
	Repo      *repository.FileRepository
	Store storage.Store
}
type countingReader struct {
	r io.Reader
	n int64
}

type PresignResult struct {
	File         *models.File `json:"file"`
	UploadURL    string       `json:"upload_url,omitempty"`
	Deduplicated bool         `json:"deduplicated"`
}

func (cr *countingReader) Read(p []byte) (int, error) {
	n, err := cr.r.Read(p)
	cr.n += int64(n)
	return n, err
}

func(s *FileService) Upload(ctx context.Context,userID int64,originalName string, src io.Reader) (*models.File,error) {
	head := make([]byte,512)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	head = head[:n]
	contentType := http.DetectContentType(head)
	if !allowedTypes[contentType] {
		return nil, ErrInvalidFileType
	}
	storageKey := uuid.NewString()
	hasher := sha256.New()
	reader := io.MultiReader(bytes.NewReader(head), src)
	limited := io.LimitReader(reader, MaxUploadSize+1)
	cr := &countingReader{r: io.TeeReader(limited, hasher)}

	if err := s.Store.Put(ctx, storageKey, cr); err != nil {
		return nil, err
	}
	if cr.n > MaxUploadSize {
		_ = s.Store.Delete(ctx, storageKey)
		return nil, ErrFileTooLarge
	}

       file, err := s.Repo.Create(ctx, userID, originalName, storageKey, contentType,
		hex.EncodeToString(hasher.Sum(nil)), cr.n)
	if err != nil {
		_ = s.Store.Delete(ctx, storageKey)
		return nil, err
	}
	return file, nil
}

func (s *FileService) List(ctx context.Context, userID int64, cursor string, limit int) (*ListResult, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var (
		ct  *time.Time
		cid *int64
	)
	if cursor != "" {
		t, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, err
		}
		ct, cid = &t, &id
	}
	files, err := s.Repo.ListByUser(ctx, userID, ct, cid, limit+1)
	if err != nil {
		return nil, err
	}
	res := &ListResult{Files: files}
	if len(files) > limit {
		res.HasMore = true
		res.Files = files[:limit]
		last := res.Files[limit-1]
		res.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return res, nil

}

func (s *FileService) Open(ctx context.Context, id, userID int64) (*models.File, io.ReadCloser, error) {
	file, storageKey, err := s.Repo.GetOwned(ctx, id, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrFileNotFound
		}
		return nil, nil, err
	}

	rc, err := s.Store.Open(ctx, storageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, nil, ErrFileNotFound
		}
		return nil, nil, err
	}
	return file, rc, nil
}

func (s *FileService) Delete(ctx context.Context, id, userID int64) error {
	err := s.Repo.SoftDelete(ctx, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrFileNotFound
	}
	return err
}

func (s *FileService) PresignUpload(
	ctx context.Context, userID int64, originalName, contentType, sha256Hex string, size int64,
) (*PresignResult, error) {
	presigner, ok := s.Store.(storage.Presigner)
	if !ok {
		return nil, ErrPresignUnsupported
	}
	if size <= 0 || size > MaxUploadSize {
		return nil, ErrFileTooLarge
	}
	if !allowedTypes[contentType] {
		return nil, ErrInvalidFileType
	}

	if sha256Hex != "" {
		existing, err := s.Repo.FindReadyBySHA256(ctx, userID, sha256Hex)
		if err == nil {
			return &PresignResult{File: existing, Deduplicated: true}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}

	storageKey := uuid.NewString()
	file, err := s.Repo.CreatePending(ctx, userID, originalName, storageKey, contentType, sha256Hex, size)
	if err != nil {
		return nil, err
	}

	url, err := presigner.PresignPut(ctx, storageKey, contentType, 5*time.Minute)
	if err != nil {
		_ = s.Repo.SoftDelete(ctx, file.ID, userID)
		return nil, err
	}
	return &PresignResult{File: file, UploadURL: url}, nil
}

func (s *FileService) ConfirmUpload(ctx context.Context, id, userID int64) (*models.File, error) {
	storageKey, err := s.Repo.GetPending(ctx, id, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFileNotFound
		}
		return nil, err
	}

	actualSize, err := s.Store.Head(ctx, storageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, ErrFileNotFound
		}
		return nil, err
	}
	if actualSize <= 0 || actualSize > MaxUploadSize {
		_ = s.Store.Delete(ctx, storageKey)
		_ = s.Repo.SoftDelete(ctx, id, userID)
		return nil, ErrFileTooLarge
	}

	file, err := s.Repo.ConfirmPending(ctx, id, userID, actualSize)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFileNotFound
		}
		return nil, err
	}
	return file, nil
}

func (s *FileService) PresignDownload(ctx context.Context, id, userID int64) (string, error) {
	presigner, ok := s.Store.(storage.Presigner)
	if !ok {
		return "", ErrPresignUnsupported
	}
	file, storageKey, err := s.Repo.GetOwned(ctx, id, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrFileNotFound
		}
		return "", err
	}
	return presigner.PresignGet(ctx, storageKey, file.OriginalName, 5*time.Minute)
}

func encodeCursor(t time.Time, id int64) string {
	raw := fmt.Sprintf("%s|%d", t.UTC().Format(time.RFC3339Nano), id)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(cursor string) (time.Time, int64, error) {
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, 0, ErrInvalidCursor
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, 0, ErrInvalidCursor
	}
	t, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, 0, ErrInvalidCursor
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return time.Time{}, 0, ErrInvalidCursor
	}
	return t, id, nil
}

