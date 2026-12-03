package cover

import (
	"fmt"
	"image"
	"math"
)

type Adjustments struct {
	Brightness int `json:"brightness,omitempty"`
	Contrast   int `json:"contrast,omitempty"`
	Saturation int `json:"saturation,omitempty"`
	Warmth     int `json:"warmth,omitempty"`
}

func (a Adjustments) validate() error {
	for _, value := range [...]int{a.Brightness, a.Contrast, a.Saturation, a.Warmth} {
		if value < -100 || value > 100 {
			return fmt.Errorf("封面调色范围为 −100 到 100")
		}
	}
	return nil
}

func (a Adjustments) apply(canvas *image.RGBA) {
	if a == (Adjustments{}) {
		return
	}
	brightness := 1 + float64(a.Brightness)/200
	contrast := 1 + float64(a.Contrast)/150
	saturation := 1 + float64(a.Saturation)/100
	warmth := float64(a.Warmth) * .30
	channel := func(value float64) uint8 {
		return uint8(math.Round(math.Min(255, math.Max(0, value))))
	}
	for y := 0; y < canvas.Bounds().Dy(); y++ {
		for x := 0; x < canvas.Bounds().Dx(); x++ {
			i := canvas.PixOffset(x, y)
			r, g, b := float64(canvas.Pix[i]), float64(canvas.Pix[i+1]), float64(canvas.Pix[i+2])
			luma := .2126*r + .7152*g + .0722*b
			canvas.Pix[i] = channel(((luma+(r-luma)*saturation)*brightness-128)*contrast + 128 + warmth)
			canvas.Pix[i+1] = channel(((luma+(g-luma)*saturation)*brightness-128)*contrast + 128)
			canvas.Pix[i+2] = channel(((luma+(b-luma)*saturation)*brightness-128)*contrast + 128 - warmth)
		}
	}
}
