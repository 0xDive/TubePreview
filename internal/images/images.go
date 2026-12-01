package images

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	_ "golang.org/x/image/webp"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"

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
	h := sha256.New()
	var dimensions [8]byte
	binary.BigEndian.PutUint32(dimensions[:4], uint32(cfg.Width))
	binary.BigEndian.PutUint32(dimensions[4:], uint32(cfg.Height))
	h.Write(dimensions[:])
	row := image.NewNRGBA(image.Rect(0, 0, cfg.Width, 1))
	bounds := img.Bounds()
	for y := 0; y < cfg.Height; y++ {
		draw.Draw(row, row.Bounds(), img, image.Pt(bounds.Min.X, bounds.Min.Y+y), draw.Src)
		h.Write(row.Pix)
	}
	digest := sha256.Sum256(body)
	return domain.Asset{SHA256: hex.EncodeToString(digest[:]), PixelSHA256: hex.EncodeToString(h.Sum(nil)), Width: cfg.Width, Height: cfg.Height, MIME: mime, Bytes: len(body)}, nil
}
