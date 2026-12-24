// Package upload validates dish image uploads via MIME sniffing and dimension caps.
package upload

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
)

const MaxImageDimension = 4096

var (
	ErrTooLarge      = errors.New("upload: file exceeds maximum size")
	ErrUnsupported   = errors.New("upload: unsupported image type (must be JPEG, PNG, or WebP)")
	ErrBadDimensions = errors.New("upload: image dimensions exceed 4096x4096")
)

var allowedTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// ValidatedImage holds verified image bytes, detected MIME type, and file extension.
type ValidatedImage struct {
	Data        []byte
	ContentType string
	Ext         string
}

// ValidateImage reads up to maxBytes+1, sniffs MIME type, and checks dimensions for JPEG/PNG.
func ValidateImage(r io.Reader, maxBytes int64) (ValidatedImage, error) {
	limited := io.LimitReader(r, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return ValidatedImage{}, err
	}
	if int64(len(data)) > maxBytes {
		return ValidatedImage{}, ErrTooLarge
	}

	ct := http.DetectContentType(data)
	ext, ok := allowedTypes[ct]
	if !ok {
		return ValidatedImage{}, ErrUnsupported
	}

	if ct == "image/jpeg" || ct == "image/png" {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return ValidatedImage{}, ErrUnsupported
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension {
			return ValidatedImage{}, ErrBadDimensions
		}
	}

	return ValidatedImage{
		Data:        data,
		ContentType: ct,
		Ext:         ext,
	}, nil
}
