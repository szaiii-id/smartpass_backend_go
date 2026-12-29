package service

import (
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/config"
)

var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// savePaymentProof validates and stores an uploaded image. It never trusts the
// client-provided filename or extension: the extension is derived from the
// sniffed content type, and the file is written atomically through a temp file.
func savePaymentProof(file *multipart.FileHeader, cfg *config.Config) (string, error) {
	if file == nil || file.Size == 0 {
		return "", apperr.ErrPaymentProofRequired
	}
	if file.Size > cfg.MaxUploadBytes {
		return "", apperr.ErrPaymentProofTooLarge
	}

	src, err := file.Open()
	if err != nil {
		return "", fmt.Errorf("membuka file upload: %w", err)
	}
	defer src.Close()

	header := make([]byte, 512)
	n, err := src.Read(header)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("membaca file upload: %w", err)
	}
	contentType := http.DetectContentType(header[:n])
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		return "", apperr.ErrPaymentProofInvalid
	}

	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("mengembalikan posisi file: %w", err)
	}
	if _, _, err := image.DecodeConfig(src); err != nil {
		return "", apperr.ErrPaymentProofInvalid
	}

	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		return "", fmt.Errorf("membuat direktori upload: %w", err)
	}

	name := uuid.NewString() + ext
	dstPath := filepath.Join(cfg.UploadDir, name)
	tmp, err := os.CreateTemp(cfg.UploadDir, ".upload-*")
	if err != nil {
		return "", fmt.Errorf("membuat file sementara: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if _, err := src.Seek(0, io.SeekStart); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("mengembalikan posisi file: %w", err)
	}
	written, err := io.Copy(tmp, io.LimitReader(src, cfg.MaxUploadBytes+1))
	if closeErr := tmp.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("menyimpan file upload: %w", err)
	}
	if written > cfg.MaxUploadBytes {
		return "", apperr.ErrPaymentProofTooLarge
	}
	if err := os.Rename(tmpName, dstPath); err != nil {
		return "", fmt.Errorf("memindahkan file upload: %w", err)
	}

	return filepath.ToSlash(dstPath), nil
}

func removeFile(path string) {
	if path == "" {
		return
	}
	if err := os.Remove(strings.TrimSpace(path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("gagal menghapus file bukti pembayaran", "path", path, "error", err)
	}
}
