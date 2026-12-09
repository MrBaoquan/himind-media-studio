package cover

import (
	"image"
	"image/color"
	"runtime"
	"testing"
)

func TestOriginalCoverPixelsRequireReadyMarkerAndRemoveProbeRow(t *testing.T) {
	screen := image.NewNRGBA(image.Rect(0, 0, 12, 17))
	art := color.NRGBA{R: 17, G: 31, B: 53, A: 255}
	screen.SetNRGBA(0, 15, art)
	if _, err := originalCoverPixels(screen, 12, 16); err == nil {
		t.Fatal("a missing probe must fail")
	}
	screen.SetNRGBA(0, 16, color.NRGBA{R: 245, G: 0, B: 237, A: 255})
	if _, err := originalCoverPixels(screen, 12, 16); err == nil {
		t.Fatal("a pending probe must fail")
	}
	screen.SetNRGBA(0, 16, color.NRGBA{R: 38, G: 209, B: 89, A: 255})
	cover, err := originalCoverPixels(screen, 12, 16)
	if err != nil {
		t.Fatal(err)
	}
	if cover.Bounds() != image.Rect(0, 0, 12, 16) || cover.At(0, 15) != (color.RGBA{R: 17, G: 31, B: 53, A: 255}) {
		t.Fatalf("the final row of the cover changed: %v, %v", cover.Bounds(), cover.At(0, 15))
	}
}

func TestCoverFileURLHandlesWindowsExtendedPaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path normalization")
	}
	for path, want := range map[string]string{
		`\\?\E:\Cover Work\frame.png`:            "file:///E:/Cover%20Work/frame.png",
		`\\?\UNC\localhost\Cover Work\frame.png`: "file://localhost/Cover%20Work/frame.png",
	} {
		got := coverFileURL(path)
		if got.String() != want {
			t.Errorf("coverFileURL(%q) = %q, want %q", path, got.String(), want)
		}
	}
}
