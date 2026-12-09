package services

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
)

var allowedImageExts = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".webp": true,
	".gif":  true,
}

// ImageService handles saving uploaded product images to local storage.
type ImageService struct {
	UploadDir string
}

// NewImageService creates an ImageService using the specified directory (defaults to "uploads/products").
func NewImageService(uploadDir string) *ImageService {
	if uploadDir == "" {
		uploadDir = filepath.Join("uploads", "products")
	}
	return &ImageService{UploadDir: uploadDir}
}

// SaveProductImage validates and persists an uploaded multipart image file and returns its public URL path.
func (s *ImageService) SaveProductImage(fileHeader *multipart.FileHeader) (string, error) {
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if !allowedImageExts[ext] {
		return "", fmt.Errorf("unsupported image format %q: allowed jpg, jpeg, png, webp, gif", ext)
	}

	if err := os.MkdirAll(s.UploadDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to prepare upload directory: %w", err)
	}

	randomBytes := make([]byte, 12)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("failed to generate filename: %w", err)
	}
	filename := hex.EncodeToString(randomBytes) + ext
	destPath := filepath.Join(s.UploadDir, filename)

	src, err := fileHeader.Open()
	if err != nil {
		return "", fmt.Errorf("failed to open uploaded file: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(destPath)
	if err != nil {
		return "", fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return "", fmt.Errorf("failed to write uploaded file: %w", err)
	}

	return "/" + filepath.ToSlash(destPath), nil
}

// DeleteLocalImage removes a locally stored image if it resides in UploadDir.
func (s *ImageService) DeleteLocalImage(imageURL string) {
	cleanURL := strings.TrimPrefix(imageURL, "/")
	expectedPrefix := filepath.ToSlash(s.UploadDir) + "/"
	if !strings.HasPrefix(cleanURL, expectedPrefix) {
		return
	}
	_ = os.Remove(filepath.FromSlash(cleanURL))
}
