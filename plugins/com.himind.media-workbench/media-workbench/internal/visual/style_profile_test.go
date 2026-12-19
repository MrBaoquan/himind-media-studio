package visual

import (
	"encoding/json"
	"image"
	"image/color"
	"os"
	"testing"
)

func TestStyleFrameStatsFindsPaletteAndContrast(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if x < 4 {
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	stats := styleFrameStats(img)
	if len(stats.Palette) < 2 {
		t.Fatalf("expected at least two palette colors, got %#v", stats.Palette)
	}
	if stats.Contrast <= 20 {
		t.Fatalf("expected meaningful contrast, got %.2f", stats.Contrast)
	}
	if stats.Saturation <= 0.5 {
		t.Fatalf("expected saturated colors, got %.2f", stats.Saturation)
	}
}

func TestShotLengthsAndPacing(t *testing.T) {
	cuts := []sceneCut{{Index: 1, Time: 2}, {Index: 2, Time: 5}}
	lengths := shotLengths(cuts, 9)
	if len(lengths) != 3 || lengths[0] != 2 || lengths[1] != 3 || lengths[2] != 4 {
		t.Fatalf("unexpected shot lengths: %#v", lengths)
	}
	if medianFloat(lengths) != 3 {
		t.Fatalf("unexpected median: %.2f", medianFloat(lengths))
	}
	pacing := pacingCurve(cuts, 9, 5)
	if len(pacing) != 2 || pacing[0]["cuts"] != 1 || pacing[1]["cuts"] != 1 {
		t.Fatalf("unexpected pacing curve: %#v", pacing)
	}
}

func TestStyleSampleTimesRespectsCount(t *testing.T) {
	cuts := []sceneCut{{Index: 1, Time: 2}, {Index: 2, Time: 5}}
	times := styleSampleTimes(cuts, 9, 6)
	if len(times) != 6 {
		t.Fatalf("expected 6 samples, got %d: %#v", len(times), times)
	}
	for index := 1; index < len(times); index++ {
		if times[index] <= times[index-1] {
			t.Fatalf("samples must be sorted and unique: %#v", times)
		}
	}
}

func TestStyleAspectRatio(t *testing.T) {
	if got := styleAspectRatio(1080, 1920); got != "9:16" {
		t.Fatalf("aspect ratio = %s", got)
	}
}

func TestStyleProfileSchemaDeclaresVersion(t *testing.T) {
	raw, err := os.ReadFile("schemas/style-profile.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	properties, _ := schema["properties"].(map[string]any)
	version, _ := properties["schema"].(map[string]any)
	if version["const"] != styleProfileSchema {
		t.Fatalf("unexpected schema const: %#v", version["const"])
	}
}

func TestCompareStyleFidelity(t *testing.T) {
	reference := styleProfile{
		Visual:  map[string]any{"palette": []stylePaletteColor{{Hex: "#203040", Share: 0.6}, {Hex: "#f0e0d0", Share: 0.4}}, "mean_luma": 100.0, "contrast": 40.0, "saturation": 0.35},
		Editing: map[string]any{"median_shot_seconds": 2.5, "cuts_per_minute": 24.0, "pacing_curve_5s": []map[string]any{{"cuts": 2}, {"cuts": 3}}},
		Source:  map[string]any{"aspect_ratio": "9:16"},
	}
	targetSame := reference
	high := compareStyleFidelity(reference, targetSame)
	if high.Score < 0.99 || high.Status != "high" {
		t.Fatalf("same style should score high: %#v", high)
	}
	targetDifferent := styleProfile{
		Visual:  map[string]any{"palette": []stylePaletteColor{{Hex: "#ffffff", Share: 0.8}, {Hex: "#000000", Share: 0.2}}, "mean_luma": 220.0, "contrast": 10.0, "saturation": 0.05},
		Editing: map[string]any{"median_shot_seconds": 9.0, "cuts_per_minute": 2.0, "pacing_curve_5s": []map[string]any{{"cuts": 0}, {"cuts": 0}}},
		Source:  map[string]any{"aspect_ratio": "16:9"},
	}
	low := compareStyleFidelity(reference, targetDifferent)
	if low.Score >= high.Score {
		t.Fatalf("different style should score lower: same=%f different=%f", high.Score, low.Score)
	}
}

func TestIdentityRiskBlocksExactSource(t *testing.T) {
	risk := assessIdentityRisk(contentSimilarityReport{Score: 1}, requestInput{HasBrandAssets: true, HasPeople: true}, true)
	if !risk.Blocked || risk.Status != "high" {
		t.Fatalf("exact source must be blocked: %#v", risk)
	}
}

func TestStyleAuditRequiresReviewForUnconfirmedReferenceRights(t *testing.T) {
	content := contentSimilarityReport{Score: 0.38, Status: "low"}
	identity := assessIdentityRisk(content, requestInput{HasThirdPartyMusic: true}, false)
	if identity.Blocked {
		t.Fatalf("third-party music should be a review warning, not an automatic identity block: %#v", identity)
	}
	if len(identity.Flags) != 2 || identity.Flags[0] != "music_requires_license" || identity.Flags[1] != "third_party_music" {
		t.Fatalf("expected explicit music rights flags: %#v", identity.Flags)
	}
}

func TestStyleAuditSchemaDeclaresVersion(t *testing.T) {
	raw, err := os.ReadFile("schemas/style-audit.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	properties, _ := schema["properties"].(map[string]any)
	version, _ := properties["schema"].(map[string]any)
	if version["const"] != styleAuditSchema {
		t.Fatalf("unexpected schema const: %#v", version["const"])
	}
}
