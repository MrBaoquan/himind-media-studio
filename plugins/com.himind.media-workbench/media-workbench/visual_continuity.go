package main

import (
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type visualContinuityPair struct {
	PreviousShotID  string         `json:"previous_shot_id"`
	NextShotID      string         `json:"next_shot_id"`
	Metrics         map[string]any `json:"metrics"`
	Warnings        []string       `json:"warnings"`
	AutomaticStatus string         `json:"automatic_status"`
	ReviewStatus    string         `json:"review_status"`
	ManualReview    map[string]any `json:"manual_review,omitempty"`
}

func visualizeContinuityAuditCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	if len(shots) < 2 {
		return map[string]any{"state": "empty", "reason": "SHOTS_LESS_THAN_TWO", "pairs": []any{}, "total": 0, "warning_pairs": 0}, nil
	}
	frameDir := filepath.Join(root, metadataDir, "qa", "continuity-frames")
	if err := os.MkdirAll(frameDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	pairs := make([]visualContinuityPair, 0, len(shots)-1)
	for index := 0; index < len(shots)-1; index++ {
		previous := shots[index]
		next := shots[index+1]
		_, previousPath := selectedShotTakePath(previous)
		_, nextPath := selectedShotTakePath(next)
		if previousPath == "" || nextPath == "" {
			continue
		}
		previousImage, extractErr := extractContinuityFrame(root, frameDir, "previous-"+sanitizeTimelineID(asString(previous["id"])), previousPath, false)
		if extractErr != nil {
			continue
		}
		nextImage, extractErr := extractContinuityFrame(root, frameDir, "next-"+sanitizeTimelineID(asString(next["id"])), nextPath, true)
		if extractErr != nil {
			continue
		}
		metrics := compareContinuityImages(previousImage, nextImage)
		warnings := continuityWarnings(metrics)
		status := "passed"
		if len(warnings) > 0 {
			status = "needs_manual_review"
		}
		pairs = append(pairs, visualContinuityPair{
			PreviousShotID:  strings.TrimSpace(asString(previous["id"])),
			NextShotID:      strings.TrimSpace(asString(next["id"])),
			Metrics:         metrics,
			Warnings:        warnings,
			AutomaticStatus: status,
			ReviewStatus:    status,
		})
	}
	if len(pairs) == 0 {
		return map[string]any{"state": "empty", "reason": "NO_PAIRED_VIDEO_TAKES", "pairs": []any{}, "total": 0, "warning_pairs": 0, "algorithm": continuityReviewAlgorithm, "review_policy": continuityReviewPolicy(item), "review_summary": continuityReviewSummary(nil), "review_state": "empty"}, nil
	}
	warningPairs := 0
	for _, pair := range pairs {
		if len(pair.Warnings) > 0 {
			warningPairs++
		}
	}
	state := "passed"
	if warningPairs > 0 {
		state = "needs_manual_review"
	}
	applyContinuityReviews(shots, pairs)
	pairItems := visualContinuityPairsAny(pairs)
	reviewSummary := continuityReviewSummary(pairItems)
	reviewState := "ready"
	if numberValue(reviewSummary["pending"]) > 0 || numberValue(reviewSummary["stale"]) > 0 || numberValue(reviewSummary["retake"]) > 0 {
		reviewState = "needs_review"
	}
	return map[string]any{"state": state, "pairs": pairItems, "total": len(pairs), "warning_pairs": warningPairs, "algorithm": continuityReviewAlgorithm, "review_policy": continuityReviewPolicy(item), "review_summary": reviewSummary, "review_state": reviewState}, nil
}

func extractContinuityFrame(root, dir, name, relative string, first bool) (image.Image, error) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, err
	}
	source, err := workspaceFile(root, relative)
	if err != nil {
		return nil, err
	}
	output := filepath.Join(dir, name+".png")
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if first {
		args = append(args, "-ss", "0.05")
	} else {
		args = append(args, "-sseof", "-0.20")
	}
	args = append(args, "-i", source, "-frames:v", "1", "-vf", "scale=128:128:force_original_aspect_ratio=decrease,pad=128:128:(ow-iw)/2:(oh-ih)/2:color=black", output)
	if commandOutput, runErr := exec.Command(ffmpeg, args...).CombinedOutput(); runErr != nil {
		return nil, fmt.Errorf("%v: %s", runErr, strings.TrimSpace(string(commandOutput)))
	}
	file, err := os.Open(output)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoded, _, err := image.Decode(file)
	return decoded, err
}

func continuityGrayscale(source image.Image) []float64 {
	bounds := source.Bounds()
	out := make([]float64, 128*128)
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			sx := bounds.Min.X + x*bounds.Dx()/128
			sy := bounds.Min.Y + y*bounds.Dy()/128
			r, g, b, _ := source.At(sx, sy).RGBA()
			out[y*128+x] = 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
		}
	}
	return out
}

func compareContinuityImages(left, right image.Image) map[string]any {
	leftGray := continuityGrayscale(left)
	rightGray := continuityGrayscale(right)
	leftHash := perceptualHash(leftGray)
	rightHash := perceptualHash(rightGray)
	phashDistance := popcount64(leftHash ^ rightHash)
	histogram := cosineHistogram(leftGray, rightGray)
	leftBrightness := meanValue(leftGray)
	rightBrightness := meanValue(rightGray)
	return map[string]any{
		"phash_distance": phashDistance, "histogram_similarity": histogram,
		"brightness_left": leftBrightness, "brightness_right": rightBrightness,
		"brightness_delta": math.Abs(leftBrightness - rightBrightness),
		"ssim":             structureSimilarity(leftGray, rightGray),
	}
}

func perceptualHash(values []float64) uint64 {
	const hashSize = 8
	const sampleSize = 32
	grid := resampleGrayscale(values, 128, sampleSize)
	cosines := make([][]float64, hashSize)
	for frequency := 0; frequency < hashSize; frequency++ {
		cosines[frequency] = make([]float64, sampleSize)
		for position := 0; position < sampleSize; position++ {
			cosines[frequency][position] = math.Cos(float64((2*position+1)*frequency) * math.Pi / float64(2*sampleSize))
		}
	}
	coefficients := make([]float64, 0, hashSize*hashSize-1)
	for vertical := 0; vertical < hashSize; vertical++ {
		for horizontal := 0; horizontal < hashSize; horizontal++ {
			if horizontal == 0 && vertical == 0 {
				continue // DC only encodes average brightness, not structure.
			}
			coefficient := 0.0
			for y := 0; y < sampleSize; y++ {
				for x := 0; x < sampleSize; x++ {
					coefficient += grid[y*sampleSize+x] * cosines[horizontal][x] * cosines[vertical][y]
				}
			}
			coefficients = append(coefficients, coefficient)
		}
	}
	sorted := append([]float64(nil), coefficients...)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	var hash uint64
	for index, value := range coefficients {
		if value > median {
			hash |= 1 << index
		}
	}
	return hash
}

func resampleGrayscale(values []float64, sourceSize, targetSize int) []float64 {
	out := make([]float64, targetSize*targetSize)
	for y := 0; y < targetSize; y++ {
		sourceY := y * sourceSize / targetSize
		for x := 0; x < targetSize; x++ {
			sourceX := x * sourceSize / targetSize
			out[y*targetSize+x] = values[sourceY*sourceSize+sourceX]
		}
	}
	return out
}

func cosineHistogram(left, right []float64) float64 {
	a := grayscaleHistogram(left)
	b := grayscaleHistogram(right)
	dot, an, bn := 0.0, 0.0, 0.0
	for index := range a {
		dot += a[index] * b[index]
		an += a[index] * a[index]
		bn += b[index] * b[index]
	}
	if an == 0 || bn == 0 {
		return 0
	}
	return dot / (math.Sqrt(an) * math.Sqrt(bn))
}

func grayscaleHistogram(values []float64) []float64 {
	out := make([]float64, 16)
	for _, value := range values {
		index := int(value / 16)
		if index < 0 {
			index = 0
		}
		if index > 15 {
			index = 15
		}
		out[index]++
	}
	for index := range out {
		out[index] /= float64(len(values))
	}
	return out
}

func meanValue(values []float64) float64 {
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	if len(values) == 0 {
		return 0
	}
	return sum / float64(len(values))
}

func structureSimilarity(left, right []float64) float64 {
	meanLeft, meanRight := meanValue(left), meanValue(right)
	varianceLeft, varianceRight, covariance := 0.0, 0.0, 0.0
	for index := range left {
		dl := left[index] - meanLeft
		dr := right[index] - meanRight
		varianceLeft += dl * dl
		varianceRight += dr * dr
		covariance += dl * dr
	}
	n := math.Max(1, float64(len(left)-1))
	varianceLeft /= n
	varianceRight /= n
	covariance /= n
	c1 := math.Pow(0.01*255, 2)
	c2 := math.Pow(0.03*255, 2)
	return ((2*meanLeft*meanRight + c1) * (2*covariance + c2)) / ((meanLeft*meanLeft + meanRight*meanRight + c1) * (varianceLeft + varianceRight + c2))
}

func popcount64(value uint64) int {
	count := 0
	for value != 0 {
		value &= value - 1
		count++
	}
	return count
}

func continuityWarnings(metrics map[string]any) []string {
	warnings := make([]string, 0)
	if numberFloat(metrics["phash_distance"]) > 24 {
		warnings = append(warnings, "PHASH_DISTANCE_HIGH")
	}
	if numberFloat(metrics["histogram_similarity"]) < 0.55 {
		warnings = append(warnings, "COLOR_HISTOGRAM_DIVERGENCE")
	}
	if numberFloat(metrics["brightness_delta"]) > 45 {
		warnings = append(warnings, "BRIGHTNESS_JUMP")
	}
	if numberFloat(metrics["ssim"]) < 0.25 {
		warnings = append(warnings, "FRAME_SSIM_LOW")
	}
	sort.Strings(warnings)
	return warnings
}
