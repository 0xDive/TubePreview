package images

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"github.com/0xDive/TubePreview/internal/domain"
)

func Inspect(body []byte) (domain.Asset, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return domain.Asset{}, errors.New("response is not a supported image")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 24000000 {
		return domain.Asset{}, errors.New("image dimensions exceed safety limit")
	}
	img, decodedFormat, err := image.Decode(bytes.NewReader(body))
	if err != nil || decodedFormat != format || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return domain.Asset{}, errors.New("image decoding failed")
	}
	mime := map[string]string{"jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp"}[format]
	if mime == "" {
		return domain.Asset{}, errors.New("unsupported image format")
	}
	digest := sha256.Sum256(body)
	return domain.Asset{SHA256: hex.EncodeToString(digest[:]), PixelSHA256: pixelHash(img), Width: cfg.Width, Height: cfg.Height, MIME: mime, Bytes: len(body)}, nil
}

func pixelHash(img image.Image) string {
	bounds := img.Bounds()
	h := sha256.New()
	var dimensions [8]byte
	binary.BigEndian.PutUint32(dimensions[:4], uint32(bounds.Dx()))
	binary.BigEndian.PutUint32(dimensions[4:], uint32(bounds.Dy()))
	h.Write(dimensions[:])

	// For opaque JPEG, WebP and grayscale images RGBA bytes equal NRGBA.
	// This lets image/draw use its optimized converters with one row of memory.
	rect := image.Rect(0, 0, bounds.Dx(), 1)
	var dst draw.Image
	var pixels []byte
	switch img.(type) {
	case *image.YCbCr, *image.Gray:
		row := image.NewRGBA(rect)
		dst, pixels = row, row.Pix
	default:
		row := image.NewNRGBA(rect)
		dst, pixels = row, row.Pix
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		draw.Draw(dst, rect, img, image.Pt(bounds.Min.X, y), draw.Src)
		h.Write(pixels)
	}
	return hex.EncodeToString(h.Sum(nil))
}
