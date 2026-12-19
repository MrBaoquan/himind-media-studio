package main

import (
	"reflect"
	"testing"
)

func TestDouyinViewport(t *testing.T) {
	for _, k := range []float64{0.5, 1, 2} {
		input := &labelViewport{Width: 1080 * k, Height: 1920 * k, SafeProfile: "douyin"}
		vp, err := placementViewport(input)
		if err != nil || !reflect.DeepEqual(vp.SafeArea, []float64{96 * k, 240 * k, 768 * k, 1200 * k}) {
			t.Fatal(vp, err)
		}
		input.SafeArea = []float64{0, 500 * k, 700 * k, 1200 * k}
		vp, err = placementViewport(input)
		if err != nil || !reflect.DeepEqual(vp.SafeArea, []float64{96 * k, 500 * k, 604 * k, 940 * k}) {
			t.Fatal(vp, err)
		}
	}
	for _, v := range []labelViewport{{SafeProfile: "douyin", Width: 1920, Height: 1080}, {SafeProfile: "douyin", SafeArea: []float64{0, 0, 100, 100}}, {SafeProfile: "other"}} {
		if _, err := placementViewport(&v); err == nil {
			t.Fatal(v)
		}
	}
}
func TestDouyinLabelPlaceAndValidate(t *testing.T) {
	input := requestInput{Viewport: &labelViewport{SafeProfile: "douyin"}, Labels: []labelInput{{ID: "hf", Text: "合肥南站", X: 845, Y: 1110, Width: 130, Height: 36}}}
	r, err := labelPlace(input)
	if err != nil {
		t.Fatal(err)
	}
	item := r.(map[string]any)["placements"].([]labelPlacement)[0]
	if !item.Visible || item.Box[0]+item.Box[2] > 864 {
		t.Fatal(item)
	}
	for _, tt := range []struct {
		box []float64
		ok  bool
	}{{item.Box, true}, {[]float64{840, 1100, 130, 36}, false}, {[]float64{160, 82, 180, 36}, false}} {
		input.PlacementInputs = []labelPlacementInput{{ID: "hf", Box: tt.box}}
		got, err := labelValidate(input)
		if err != nil || got.(map[string]any)["ok"] != tt.ok {
			t.Fatal(got, err)
		}
	}
}
