package visual

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const styleProfileSchema = "himind.style-profile.v1"

type stylePaletteColor struct {
	Hex   string  `json:"hex"`
	Share float64 `json:"share"`
}

type styleFrameEvidence struct {
	Time             float64             `json:"time_seconds"`
	Path             string              `json:"path"`
	MeanLuma         float64             `json:"mean_luma"`
	Contrast         float64             `json:"contrast"`
	Saturation       float64             `json:"saturation"`
	Palette          []stylePaletteColor `json:"palette"`
	UniqueLumaLevels int                 `json:"unique_luma_levels"`
}

type styleDimension struct {
	Dimension      string    `json:"dimension"`
	Observed       string    `json:"observed"`
	Rule           string    `json:"rule"`
	Evidence       []float64 `json:"evidence,omitempty"`
	Confidence     float64   `json:"confidence"`
	Transferable   bool      `json:"transferable"`
	Implementation string    `json:"implementation"`
}

type styleProfile struct {
	Schema          string               `json:"schema"`
	ID              string               `json:"id"`
	AnalyzerVersion string               `json:"analyzer_version"`
	CreatedAt       string               `json:"created_at"`
	Source          map[string]any       `json:"source"`
	Visual          map[string]any       `json:"visual"`
	Editing         map[string]any       `json:"editing"`
	Dimensions      []styleDimension     `json:"dimensions"`
	Keyframes       []styleFrameEvidence `json:"keyframes"`
	Cuts            []sceneCut           `json:"cuts"`
	Confidence      float64              `json:"confidence"`
	Notes           []string             `json:"notes"`
}

func styleProfileCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	videoPath, err := workspaceFile(root, in.VideoPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("video_path: " + err.Error())
	}
	info, statErr := os.Stat(videoPath)
	if statErr != nil || info.IsDir() || info.Size() == 0 {
		return nil, himindjsonrpc.InvalidParams("video_path must be a non-empty file")
	}
	sceneResult, rpcErr := videoScenesCapability(in)
	if rpcErr != nil {
		return nil, rpcErr
	}
	scenePayload, ok := sceneResult.(map[string]any)
	if !ok {
		return nil, himindjsonrpc.InternalError("scene analysis returned invalid payload")
	}
	probe, ok := scenePayload["probe"].(videoProbe)
	if !ok {
		return nil, himindjsonrpc.InternalError("scene analysis did not return probe")
	}
	cuts, _ := scenePayload["cuts"].([]sceneCut)
	hash, err := fileSHA256(videoPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	profileID := "style-" + strings.ToLower(hash[:12])
	profilePath := strings.TrimSpace(in.OutputPath)
	if profilePath == "" {
		profilePath = filepath.ToSlash(filepath.Join(".himind-media", "style-profiles", profileID, "style-profile.json"))
	}
	resolvedProfilePath, err := workspaceFile(root, profilePath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("output_path: " + err.Error())
	}
	keyframeDir := filepath.Join(filepath.Dir(resolvedProfilePath), "keyframes")
	if err := os.RemoveAll(keyframeDir); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := os.MkdirAll(keyframeDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, himindjsonrpc.InternalError("ffmpeg not found in PATH")
	}
	sampleCount := in.SampleCount
	if sampleCount <= 0 {
		sampleCount = 8
	}
	if sampleCount == 1 {
		sampleCount = 2
	}
	if sampleCount > 12 {
		sampleCount = 12
	}
	times := styleSampleTimes(cuts, probe.Duration, sampleCount)
	frames := make([]styleFrameEvidence, 0, len(times))
	for index, at := range times {
		framePath := filepath.Join(keyframeDir, fmt.Sprintf("frame-%02d.png", index+1))
		if err := extractVideoFrame(ffmpeg, videoPath, at, framePath); err != nil {
			return nil, himindjsonrpc.InternalError(fmt.Sprintf("extract %.2fs: %v", at, err))
		}
		img, err := decodeImage(framePath)
		if err != nil {
			return nil, himindjsonrpc.InternalError(fmt.Sprintf("decode %.2fs: %v", at, err))
		}
		metrics := analyzeImage(img)
		stats := styleFrameStats(img)
		frames = append(frames, styleFrameEvidence{
			Time: at, Path: workspaceRelative(root, framePath), MeanLuma: stats.MeanLuma,
			Contrast: stats.Contrast, Saturation: stats.Saturation, Palette: stats.Palette,
			UniqueLumaLevels: metrics.UniqueLuma,
		})
	}
	aggregate := aggregateStyleFrames(frames)
	lengths := shotLengths(cuts, probe.Duration)
	medianShot := medianFloat(lengths)
	cutRate := 0.0
	if probe.Duration > 0 {
		cutRate = float64(len(cuts)) / probe.Duration * 60
	}
	profile := styleProfile{
		Schema: styleProfileSchema, ID: profileID, AnalyzerVersion: "style-profile-v1", CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Source: map[string]any{
			"path": workspaceRelative(root, videoPath), "sha256": hash, "size_bytes": info.Size(),
			"duration_seconds": probe.Duration, "width": probe.Width, "height": probe.Height,
			"fps": probe.FPS, "codec": probe.Codec, "aspect_ratio": styleAspectRatio(probe.Width, probe.Height),
		},
		Visual: map[string]any{
			"mean_luma": aggregate.MeanLuma, "contrast": aggregate.Contrast, "saturation": aggregate.Saturation,
			"palette": aggregate.Palette, "luminance_key": styleLuminanceKey(aggregate.MeanLuma),
			"saturation_level": styleSaturationLevel(aggregate.Saturation),
		},
		Editing: map[string]any{
			"cut_count": len(cuts), "shot_count": len(lengths), "median_shot_seconds": medianShot,
			"min_shot_seconds": minFloat(lengths), "max_shot_seconds": maxFloat(lengths),
			"cuts_per_minute": round4(cutRate), "pacing_curve_5s": pacingCurve(cuts, probe.Duration, 5),
		},
		Keyframes: frames, Cuts: cuts,
		Notes: []string{
			"首版为视觉与剪辑画像，不包含 OCR、语义理解、镜头运动和音频风格。",
			"每个维度由真实关键帧或切点计算；低置信度场景应要求更多参考视频。",
		},
	}
	profile.Dimensions = styleDimensions(profile, medianShot, cutRate)
	profile.Confidence = styleProfileConfidence(profile)
	if err := writeJSON(resolvedProfilePath, profile); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "ready", "profile": profile, "profile_path": workspaceRelative(root, resolvedProfilePath),
		"keyframe_dir": workspaceRelative(root, keyframeDir), "keyframe_count": len(frames),
	}, nil
}

type styleFrameStatsResult struct {
	MeanLuma   float64
	Contrast   float64
	Saturation float64
	Palette    []stylePaletteColor
}

func styleFrameStats(img image.Image) styleFrameStatsResult {
	bounds := img.Bounds()
	step := 1
	maxSide := bounds.Dx()
	if bounds.Dy() > maxSide {
		maxSide = bounds.Dy()
	}
	if maxSide > 320 {
		step = int(math.Ceil(float64(maxSide) / 320.0))
	}
	counts := map[string]int{}
	values := make([]float64, 0, (bounds.Dx()/step+1)*(bounds.Dy()/step+1))
	satValues := make([]float64, 0, cap(values))
	total := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y += step {
		for x := bounds.Min.X; x < bounds.Max.X; x += step {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r, g, b := float64(r16>>8), float64(g16>>8), float64(b16>>8)
			luma := 0.299*r + 0.587*g + 0.114*b
			maxChannel, minChannel := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
			saturation := 0.0
			if maxChannel > 0 {
				saturation = (maxChannel - minChannel) / maxChannel
			}
			values = append(values, luma)
			satValues = append(satValues, saturation)
			key := fmt.Sprintf("%02x%02x%02x", quantizeColor(r), quantizeColor(g), quantizeColor(b))
			counts[key]++
			total++
		}
	}
	mean, std := meanStd(values)
	meanSat, _ := meanStd(satValues)
	type colorCount struct {
		hex   string
		count int
	}
	list := make([]colorCount, 0, len(counts))
	for hex, count := range counts {
		list = append(list, colorCount{hex: hex, count: count})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].count == list[j].count {
			return list[i].hex < list[j].hex
		}
		return list[i].count > list[j].count
	})
	limit := len(list)
	if limit > 5 {
		limit = 5
	}
	palette := make([]stylePaletteColor, 0, limit)
	for _, item := range list[:limit] {
		share := 0.0
		if total > 0 {
			share = float64(item.count) / float64(total)
		}
		palette = append(palette, stylePaletteColor{Hex: "#" + item.hex, Share: round4(share)})
	}
	return styleFrameStatsResult{MeanLuma: round4(mean), Contrast: round4(std), Saturation: round4(meanSat), Palette: palette}
}

func aggregateStyleFrames(frames []styleFrameEvidence) styleFrameStatsResult {
	if len(frames) == 0 {
		return styleFrameStatsResult{Palette: []stylePaletteColor{}}
	}
	meanLuma, contrast, saturation := 0.0, 0.0, 0.0
	colors := map[string]float64{}
	for _, frame := range frames {
		meanLuma += frame.MeanLuma
		contrast += frame.Contrast
		saturation += frame.Saturation
		for _, color := range frame.Palette {
			colors[color.Hex] += color.Share
		}
	}
	n := float64(len(frames))
	type colorShare struct {
		hex   string
		share float64
	}
	list := make([]colorShare, 0, len(colors))
	for hex, share := range colors {
		list = append(list, colorShare{hex: hex, share: share / n})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].share == list[j].share {
			return list[i].hex < list[j].hex
		}
		return list[i].share > list[j].share
	})
	limit := len(list)
	if limit > 5 {
		limit = 5
	}
	palette := make([]stylePaletteColor, 0, limit)
	for _, item := range list[:limit] {
		palette = append(palette, stylePaletteColor{Hex: item.hex, Share: round4(item.share)})
	}
	return styleFrameStatsResult{MeanLuma: round4(meanLuma / n), Contrast: round4(contrast / n), Saturation: round4(saturation / n), Palette: palette}
}

func styleSampleTimes(cuts []sceneCut, duration float64, count int) []float64 {
	if duration <= 0 {
		return []float64{0}
	}
	times := []float64{}
	bounds := []float64{0}
	for _, cut := range cuts {
		if cut.Time > 0 && cut.Time < duration {
			bounds = append(bounds, cut.Time)
		}
	}
	bounds = append(bounds, duration)
	for index := 0; index < len(bounds)-1; index++ {
		times = append(times, round4((bounds[index]+bounds[index+1])/2))
	}
	if len(times) < count {
		times = append(times, defaultFrameTimes(duration, count)...)
	}
	unique := map[float64]bool{}
	out := make([]float64, 0, count)
	for _, at := range times {
		if at < 0 || at >= duration || unique[at] {
			continue
		}
		unique[at] = true
		out = append(out, at)
	}
	sort.Float64s(out)
	if len(out) > count {
		selected := make([]float64, 0, count)
		for i := 0; i < count; i++ {
			index := int(math.Round(float64(i) * float64(len(out)-1) / float64(count-1)))
			selected = append(selected, out[index])
		}
		out = selected
	}
	return out
}

func shotLengths(cuts []sceneCut, duration float64) []float64 {
	if duration <= 0 {
		return nil
	}
	bounds := []float64{0}
	for _, cut := range cuts {
		if cut.Time > 0 && cut.Time < duration {
			bounds = append(bounds, cut.Time)
		}
	}
	bounds = append(bounds, duration)
	lengths := make([]float64, 0, len(bounds)-1)
	for i := 1; i < len(bounds); i++ {
		lengths = append(lengths, round4(bounds[i]-bounds[i-1]))
	}
	return lengths
}

func pacingCurve(cuts []sceneCut, duration, bucketSeconds float64) []map[string]any {
	if duration <= 0 || bucketSeconds <= 0 {
		return nil
	}
	buckets := int(math.Ceil(duration / bucketSeconds))
	out := make([]map[string]any, 0, buckets)
	for index := 0; index < buckets; index++ {
		start := float64(index) * bucketSeconds
		end := math.Min(start+bucketSeconds, duration)
		count := 0
		for _, cut := range cuts {
			if cut.Time >= start && cut.Time < end {
				count++
			}
		}
		out = append(out, map[string]any{"start": round4(start), "end": round4(end), "cuts": count})
	}
	return out
}

func styleDimensions(profile styleProfile, medianShot, cutRate float64) []styleDimension {
	palette := asPalette(profile.Visual["palette"])
	colors := make([]string, 0, len(palette))
	for _, color := range palette {
		colors = append(colors, color.Hex)
	}
	evidence := make([]float64, 0, len(profile.Keyframes))
	for _, frame := range profile.Keyframes {
		evidence = append(evidence, frame.Time)
	}
	return []styleDimension{
		{Dimension: "visual.palette", Observed: strings.Join(colors, ", "), Rule: "使用不超过 5 个主色，并保持相近面积层级", Evidence: evidence, Confidence: 0.82, Transferable: true, Implementation: "Style Pack color tokens"},
		{Dimension: "visual.luminance_contrast", Observed: fmt.Sprintf("mean_luma=%.1f contrast=%.1f", number(profile.Visual["mean_luma"]), number(profile.Visual["contrast"])), Rule: "在目标画面复现 " + asString(profile.Visual["luminance_key"]) + " 调与相近明暗层次", Evidence: evidence, Confidence: 0.72, Transferable: true, Implementation: "palette + grain + contrast grade"},
		{Dimension: "visual.saturation", Observed: fmt.Sprintf("saturation=%.2f (%s)", number(profile.Visual["saturation"]), asString(profile.Visual["saturation_level"])), Rule: "复现 " + asString(profile.Visual["saturation_level"]) + " 色彩强度，不复制具体品牌色", Evidence: evidence, Confidence: 0.76, Transferable: true, Implementation: "saturation and color balance"},
		{Dimension: "editing.cut_rhythm", Observed: fmt.Sprintf("median_shot=%.2fs cuts_per_minute=%.1f", medianShot, cutRate), Rule: "镜头中位长度约 " + fmt.Sprintf("%.1fs", medianShot) + "，按每分钟约 " + fmt.Sprintf("%.0f", cutRate) + " 次切点组织节奏", Confidence: 0.88, Transferable: true, Implementation: "timeline.plan cut rhythm"},
		{Dimension: "editing.pacing_curve", Observed: fmt.Sprintf("%d 个 5 秒节奏桶", len(asMapSliceAny(profile.Editing["pacing_curve_5s"]))), Rule: "保留各阶段的切点密度变化，不逐镜头复制原序列", Confidence: 0.70, Transferable: true, Implementation: "timeline plan profile"},
		{Dimension: "visual.aspect_ratio", Observed: asString(profile.Source["aspect_ratio"]), Rule: "按目标平台调整画幅，只保留构图倾向", Confidence: 0.95, Transferable: true, Implementation: "canvas and safe area"},
	}
}

func styleProfileConfidence(profile styleProfile) float64 {
	if len(profile.Keyframes) == 0 || len(profile.Dimensions) == 0 {
		return 0
	}
	total := 0.0
	for _, dimension := range profile.Dimensions {
		total += dimension.Confidence
	}
	return round4(total / float64(len(profile.Dimensions)))
}

func styleLuminanceKey(value float64) string {
	if value < 70 {
		return "low-key"
	}
	if value > 180 {
		return "high-key"
	}
	return "balanced"
}

func styleSaturationLevel(value float64) string {
	if value < 0.22 {
		return "muted"
	}
	if value > 0.55 {
		return "vivid"
	}
	return "balanced"
}

func styleAspectRatio(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	gcd := func(a, b int) int {
		for b != 0 {
			a, b = b, a%b
		}
		return a
	}
	divisor := gcd(width, height)
	return fmt.Sprintf("%d:%d", width/divisor, height/divisor)
}

func quantizeColor(value float64) int {
	quantized := int(math.Round(value/32.0)) * 32
	if quantized > 255 {
		quantized = 255
	}
	if quantized < 0 {
		quantized = 0
	}
	return quantized
}

func meanStd(values []float64) (float64, float64) {
	if len(values) == 0 {
		return 0, 0
	}
	mean := 0.0
	for _, value := range values {
		mean += value
	}
	mean /= float64(len(values))
	variance := 0.0
	for _, value := range values {
		delta := value - mean
		variance += delta * delta
	}
	variance /= float64(len(values))
	return mean, math.Sqrt(variance)
}

func medianFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	middle := len(copyValues) / 2
	if len(copyValues)%2 == 1 {
		return round4(copyValues[middle])
	}
	return round4((copyValues[middle-1] + copyValues[middle]) / 2)
}

func minFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	minimum := values[0]
	for _, value := range values[1:] {
		if value < minimum {
			minimum = value
		}
	}
	return round4(minimum)
}

func maxFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	maximum := values[0]
	for _, value := range values[1:] {
		if value > maximum {
			maximum = value
		}
	}
	return round4(maximum)
}

func asPalette(value any) []stylePaletteColor {
	if palette, ok := value.([]stylePaletteColor); ok {
		return palette
	}
	if items, ok := value.([]any); ok {
		out := make([]stylePaletteColor, 0, len(items))
		for _, item := range items {
			switch color := item.(type) {
			case stylePaletteColor:
				out = append(out, color)
			case map[string]any:
				out = append(out, stylePaletteColor{Hex: asString(color["hex"]), Share: number(color["share"])})
			}
		}
		return out
	}
	return nil
}

func asMapSliceAny(value any) []map[string]any {
	if items, ok := value.([]map[string]any); ok {
		return items
	}
	if items, ok := value.([]any); ok {
		out := make([]map[string]any, 0, len(items))
		for _, item := range items {
			if mapped, ok := item.(map[string]any); ok {
				out = append(out, mapped)
			}
		}
		return out
	}
	return nil
}

func number(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		return 0
	}
}
