package handlers

import (
	"fmt"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/gaurav2025-gv/mv/service"
	"github.com/gin-gonic/gin"
)

type FileHandler struct {
	Files *service.FileService
}

func (h *FileHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxUploadSize+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file required"})
		return
	}
	f, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot read file"})
		return
	}
	defer f.Close()
	userID := c.GetInt64("user_id")
	file, err := h.Files.Upload(c.Request.Context(), userID, filepath.Base(fh.Filename), f)
	if errors.Is(err, service.ErrInvalidFileType) {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "file type not allowed"})
		return
	}
	if errors.Is(err, service.ErrFileTooLarge) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "file too large"})
		return
	}
	if err != nil {
		slog.Error("upload failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusCreated, file)
}

func (h *FileHandler) List(c *gin.Context) {
	cursor := c.Query("cursor")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	userID := c.GetInt64("user_id")

	res, err := h.Files.List(c.Request.Context(), userID, cursor, limit)
	if errors.Is(err, service.ErrInvalidCursor) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	if err != nil {
		slog.Error("list files failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h* FileHandler) Download(c *gin.Context) {
	id,err := strconv.ParseInt(c.Param("id"),10,64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file id"})
		return
	}
     userID := c.GetInt64("user_id")
	file, rc, err := h.Files.Open(c.Request.Context(), id, userID)
	if errors.Is(err, service.ErrFileNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
		return
	}
	if err != nil {
		slog.Error("open file failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	defer rc.Close()
	c.Header("X-Content-Type-Options", "nosniff")
	extraHeaders := map[string]string{
		"Content-Disposition": fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(file.OriginalName)),
	}
	c.DataFromReader(http.StatusOK, file.SizeBytes, file.ContentType, rc, extraHeaders)
}

func (h *FileHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
   if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file id"})
		return
	}
    	userID := c.GetInt64("user_id")
	err = h.Files.Delete(c.Request.Context(), id, userID)
	if errors.Is(err, service.ErrFileNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
		return
	}
	if err != nil {
		slog.Error("delete file failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.Status(http.StatusNoContent)
} 


