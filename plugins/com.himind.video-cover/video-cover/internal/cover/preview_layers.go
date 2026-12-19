package cover

import (
	"encoding/base64"
	"image"
	"image/draw"

	xdraw "golang.org/x/image/draw"
)

type PreviewSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type PreviewLayer struct {
	Role    string `json:"role"`
	Line    int    `json:"line,omitempty"`
	DataURL string `json:"data_url"`
}

type coverLayers struct {
	base       *image.RGBA
	title      *image.RGBA
	detail     *image.RGBA
	brand      *image.RGBA
	titleLines [2]*image.RGBA
}

func (p *coverLayers) titleLine(line int) *image.RGBA {
	if p.title == nil {
		return p.base
	}
	layer := &p.titleLines[line-1]
	if *layer == nil {
		*layer = image.NewRGBA(p.base.Bounds())
	}
	return *layer
}

func newCoverLayers(canvas *image.RGBA, preview bool) coverLayers {
	layers := coverLayers{base: canvas}
	if preview {
		layers.title = image.NewRGBA(canvas.Bounds())
		layers.detail = image.NewRGBA(canvas.Bounds())
		layers.brand = image.NewRGBA(canvas.Bounds())
	}
	return layers
}

func (p coverLayers) text(role string) *image.RGBA {
	if p.title == nil {
		return p.base
	}
	if role == "brand" {
		return p.brand
	}
	if role == "detail" {
		return p.detail
	}
	return p.title
}

func (p coverLayers) finish() ([]PreviewLayer, error) {
	if p.title == nil {
		return nil, nil
	}
	var result []PreviewLayer
	for _, layer := range []struct {
		role string
		line int
		img  *image.RGBA
	}{{"title", 1, p.titleLines[0]}, {"title", 2, p.titleLines[1]}, {"title", 0, p.title}, {"detail", 0, p.detail}, {"brand", 0, p.brand}} {
		if layer.img == nil || (layer.role == "title" && layer.line == 0 && p.titleLines[0] != nil) {
			continue
		}
		data, err := imageDataURL(layer.img, "png")
		if err != nil {
			return nil, err
		}
		result = append(result, PreviewLayer{Role: layer.role, Line: layer.line, DataURL: data})
	}
	return result, nil
}

func imageDataURL(img *image.RGBA, format string) (string, error) {
	x := img.Bounds()
	const maxEdge = 960
	if edge := max(x.Dx(), x.Dy()); edge > maxEdge {
		scaled := image.NewRGBA(image.Rect(0, 0, max(1, x.Dx()*maxEdge/edge), max(1, x.Dy()*maxEdge/edge)))
		xdraw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, x, draw.Src, nil)
		img = scaled
		x = img.Bounds()
	}
	if format == "jpeg" && !img.Opaque() {
		copy := image.NewRGBA(x)
		draw.Draw(copy, x, image.Black, image.Point{}, draw.Src)
		draw.Draw(copy, x, img, x.Min, draw.Over)
		img = copy
	}
	data, err := encodeImage(img, format)
	if err != nil {
		return "", err
	}
	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
