package main

import (
	"image"
	"image/color"
	"testing"
)

func testContinuityImage(value uint8) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			shade := value
			if x < 64 {
				shade = 255 - value
			}
			img.Set(x, y, color.RGBA{R: shade, G: shade, B: shade, A: 255})
		}
	}
	return img
}

func TestVisualContinuityIdenticalAndDifferentFrames(t *testing.T) {
	left := testContinuityImage(20)
	same := compareContinuityImages(left, testContinuityImage(20))
	if numberFloat(same["phash_distance"]) != 0 || numberFloat(same["ssim"]) < 0.99 {
		t.Fatalf("identical frames should match: %#v", same)
	}
	right := testContinuityImage(240)
	different := compareContinuityImages(left, right)
	if numberFloat(different["histogram_similarity"]) >= 0.99 {
		t.Fatalf("different histograms should diverge: %#v", different)
	}
}
func TestPerceptualHashIgnoresUniformBrightnessOffset(t *testing.T) {
	base := make([]float64, 128*128)
	shifted := make([]float64, len(base))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			index := y*128 + x
			base[index] = float64((x*3 + y*5) % 96)
			shifted[index] = base[index] + 40
		}
	}
	if perceptualHash(base) != perceptualHash(shifted) {
		t.Fatal("DCT pHash should ignore a uniform brightness offset")
	}
}
