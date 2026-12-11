package images

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestInspect(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 120, 90))
	m.SetNRGBA(1, 1, color.NRGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if e := png.Encode(&b, m); e != nil {
		t.Fatal(e)
	}
	a, e := Inspect(b.Bytes())
	if e != nil || a.Width != 120 || a.Height != 90 || a.MIME != "image/png" || len(a.SHA256) != 64 {
		t.Fatalf("%+v %v", a, e)
	}
	a2, e := Inspect(b.Bytes())
	if e != nil || a2.PixelSHA256 != a.PixelSHA256 {
		t.Fatal("pixel hash is unstable")
	}
	if _, e = Inspect([]byte("<html>error</html>")); e == nil {
		t.Fatal("accepted HTML")
	}
}

// Stored reports use the dimensions followed by straight-alpha NRGBA bytes.
func TestPixelHashCompatibility(t *testing.T) {
	rect := image.Rect(3, 5, 40, 24)
	fill := func(p []byte) {
		for i := range p {
			p[i] = byte(i * 73)
		}
	}
	check := func(img image.Image) {
		t.Helper()
		want := image.NewNRGBA(rect)
		draw.Draw(want, rect, img, rect.Min, draw.Src)
		data := binary.BigEndian.AppendUint32(nil, uint32(rect.Dx()))
		data = binary.BigEndian.AppendUint32(data, uint32(rect.Dy()))
		sum := sha256.Sum256(append(data, want.Pix...))
		if got := pixelHash(img); got != hex.EncodeToString(sum[:]) {
			t.Fatalf("pixel hash changed for %T: %s", img, got)
		}
	}
	for _, ratio := range []image.YCbCrSubsampleRatio{
		image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422,
		image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440,
		image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410,
	} {
		img := image.NewYCbCr(rect, ratio)
		fill(img.Y)
		fill(img.Cb)
		fill(img.Cr)
		check(img)
	}
	gray := image.NewGray(rect)
	fill(gray.Pix)
	check(gray)
	alpha := image.NewNRGBA(rect)
	fill(alpha.Pix)
	check(alpha)
}

func BenchmarkInspect(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			img.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	var jpg, gray bytes.Buffer
	if err := jpeg.Encode(&jpg, img, nil); err != nil {
		b.Fatal(err)
	}
	if err := png.Encode(&gray, image.NewGray(img.Rect)); err != nil {
		b.Fatal(err)
	}
	for name, body := range map[string][]byte{"JPEG": jpg.Bytes(), "GrayPNG": gray.Bytes()} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Inspect(body); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
