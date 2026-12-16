package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gaurav2025-gv/mv/models"
	"github.com/gaurav2025-gv/mv/repository"
	"github.com/google/uuid"
)

var ErrFileTooLarge = errors.New("file too large")
var ErrInvalidFileType = errors.New("invalid file type")

const MaxUploadSize = 10 << 20
var allowedTypes = map[string]bool{
	"application/pdf":           true,
	"image/png":                 true,
	"image/jpeg":                true,
	"text/plain; charset=utf-8": true,
}

type FileService struct {
	Repo      *repository.FileRepository
	UploadDir string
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
	path := filepath.Join(s.UploadDir, storageKey)
	dst,err := os.Create(path)
	if err != nil {
		return nil, err
	}
	defer dst.Close()
	hasher := sha256.New()
	reader := io.MultiReader(bytes.NewReader(head), src)
	limited := io.LimitReader(reader, MaxUploadSize+1)
	size, err := io.Copy(io.MultiWriter(dst, hasher), limited)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	if size > MaxUploadSize {
		os.Remove(path)
		return nil, ErrFileTooLarge
	}
   file, err := s.Repo.Create(ctx, userID, originalName, storageKey, contentType,
		hex.EncodeToString(hasher.Sum(nil)), size)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	return file, nil	
}