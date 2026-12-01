package images

import (
	"bytes"
	"image"
	"image/color"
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
