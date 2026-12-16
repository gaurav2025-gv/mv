package models

import "time"

type File struct {
	ID           int64     `json:"id"`
	OriginalName string    `json:"original_name"`
	ContentType  string    `json:"content_type"`
	SizeBytes    int64     `json:"size_bytes"`
	Version      int       `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
}