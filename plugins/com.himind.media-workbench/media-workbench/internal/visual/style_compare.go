package visual

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const styleAuditSchema = "himind.style-audit.v1"

type styleDimensionScore struct {
	Dimension string  `json:"dimension"`
	Reference any     `json:"reference"`
	Target    any     `json:"target"`
	Score     float64 `json:"score"`
	Weight    float64 `json:"weight"`
	Note      string  `json:"note,omitempty"`
}

type styleFidelityReport struct {
	Score      float64               `json:"score"`
	Status     string                `json:"status"`
	Dimensions []styleDimensionScore `json:"dimensions"`
}

type contentSimilarityReport struct {
	Score       float64 `json:"score"`
	Status      string  `json:"status"`
	Method      string  `json:"method"`
	MeanBest    float64 `json:"mean_best_frame_similarity"`
	MaxBest     float64 `json:"max_best_frame_similarity"`
	ExactSource bool    `json:"exact_source_file"`
	Note        string  `json:"note"`
}

type identityRiskReport struct {
	Score   float64  `json:"score"`
	Status  string   `json:"status"`
	Flags   []string `json:"flags"`
	Blocked bool     `json:"blocked"`
	Note    string   `json:"note"`
}

type styleAuditReport struct {
	Schema               string                  `json:"schema"`
	ID                   string                  `json:"id"`
	CreatedAt            string                  `json:"created_at"`
	ReferenceProfileID   string                  `json:"reference_profile_id"`
	TargetProfileID      string                  `json:"target_profile_id"`
	ReferencePath        string                  `json:"reference_path"`
	TargetVideoPath      string                  `json:"target_video_path"`
	TargetProfilePath    string                  `json:"target_profile_path"`
	StyleFidelity        styleFidelityReport     `json:"style_fidelity"`
	ContentSimilarity    contentSimilarityReport `json:"content_similarity"`
	IdentityRisk         identityRiskReport      `json:"identity_risk"`
	Decision             string                  `json:"decision"`
	Blockers             []map[string]any        `json:"blockers"`
	Warnings             []map[string]any        `json:"warnings"`
	TransferableRules    []string                `json:"transferable_rules"`
	NonTransferable      []string                `json:"non_transferable_elements"`
	ManualReviewRequired bool                    `json:"manual_review_required"`
}

func styleCompareCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	profilePath, err := workspaceFile(root, in.ProfilePath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("profile_path: " + err.Error())
	}
	var reference styleProfile
	if err := readJSON(profilePath, &reference); err != nil {
		return nil, himindjsonrpc.InvalidParams("read profile: " + err.Error())
	}
	if reference.Schema != styleProfileSchema {
		return nil, himindjsonrpc.InvalidParams("profile_path must point to himind.style-profile.v1")
	}
	targetPath, err := workspaceFile(root, in.VideoPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("video_path: " + err.Error())
	}
	targetInfo, err := os.Stat(targetPath)
	if err != nil || targetInfo.IsDir() || targetInfo.Size() == 0 {
		return nil, himindjsonrpc.InvalidParams("video_path must be a non-empty file")
	}
	targetHash, err := fileSHA256(targetPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	auditID := "audit-" + strings.TrimPrefix(reference.ID, "style-") + "-" + strings.ToLower(targetHash[:10])
	targetProfileRelative := filepath.ToSlash(filepath.Join(".himind-media", "style-audits", auditID, "target-style-profile.json"))
	targetResult, rpcErr := styleProfileCapability(requestInput{
		WorkspaceRoot: in.WorkspaceRoot, VideoPath: in.VideoPath, OutputPath: targetProfileRelative,
		SampleCount: in.SampleCount, SceneThreshold: in.SceneThreshold,
	})
	if rpcErr != nil {
		return nil, rpcErr
	}
	targetPayload := targetResult.(map[string]any)
	target, ok := targetPayload["profile"].(styleProfile)
	if !ok {
		return nil, himindjsonrpc.InternalError("target style profile is unavailable")
	}
	fidelity := compareStyleFidelity(reference, target)
	content, contentErr := compareContentSimilarity(root, reference, target, stringFromMap(reference.Source, "sha256") == targetHash)
	if contentErr != nil {
		return nil, himindjsonrpc.InternalError(contentErr.Error())
	}
	identity := assessIdentityRisk(content, in, stringFromMap(reference.Source, "sha256") == targetHash)
	blockers := make([]map[string]any, 0)
	warnings := make([]map[string]any, 0)
	if content.ExactSource {
		blockers = append(blockers, issue("STYLE_AUDIT_EXACT_SOURCE", "content_similarity", "目标视频就是参考视频本身", "生成不同主题和不同剪辑序列的原创内容"))
	} else if content.Score >= 0.92 {
		blockers = append(blockers, issue("STYLE_AUDIT_CONTENT_COPY_RISK", "content_similarity", fmt.Sprintf("关键帧相似度过高: %.3f", content.Score), "修改脚本、镜头顺序或视觉主体"))
	} else if content.Score >= 0.78 {
		warnings = append(warnings, issue("STYLE_AUDIT_CONTENT_NEAR_COPY", "content_similarity", fmt.Sprintf("内容相似度接近阈值: %.3f", content.Score), "人工复核是否过度接近参考内容"))
	}
	if identity.Blocked {
		blockers = append(blockers, issue("STYLE_AUDIT_IDENTITY_RISK", "identity_risk", "存在品牌、人物或身份相似风险", "移除受保护身份元素或取得明确授权"))
	}
	if in.CommercialUse && !in.ReferenceRightsConfirmed {
		blockers = append(blockers, issue("STYLE_AUDIT_RIGHTS_UNCONFIRMED", "rights", "商用发布前参考权利未确认", "确认参考视频、音乐、品牌和人物授权"))
	}
	if in.HasThirdPartyMusic && !in.ReferenceRightsConfirmed {
		warnings = append(warnings, issue("STYLE_AUDIT_MUSIC_RIGHTS_UNCONFIRMED", "identity_risk.third_party_music", "参考片含第三方音乐，尚未确认使用权", "确认音乐授权；分析结果不能推导为可复用或可发布"))
	}
	if fidelity.Score < 0.62 {
		warnings = append(warnings, issue("STYLE_AUDIT_LOW_FIDELITY", "style_fidelity", fmt.Sprintf("风格保真度偏低: %.3f", fidelity.Score), "调整主色、明暗、饱和度或剪辑节奏"))
	}
	decision := "approved"
	if len(blockers) > 0 {
		decision = "blocked"
	} else if len(warnings) > 0 || !in.ReferenceRightsConfirmed {
		decision = "needs_review"
	}
	reportPath := strings.TrimSpace(in.OutputPath)
	if reportPath == "" {
		reportPath = filepath.ToSlash(filepath.Join(".himind-media", "style-audits", auditID, "style-audit.json"))
	}
	resolvedReportPath, err := workspaceFile(root, reportPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("output_path: " + err.Error())
	}
	transferableRules := make([]string, 0)
	for _, dimension := range reference.Dimensions {
		if dimension.Transferable {
			transferableRules = append(transferableRules, dimension.Dimension+": "+dimension.Rule)
		}
	}
	report := styleAuditReport{
		Schema: styleAuditSchema, ID: auditID, CreatedAt: time.Now().UTC().Format(time.RFC3339),
		ReferenceProfileID: reference.ID, TargetProfileID: target.ID,
		ReferencePath: workspaceRelative(root, profilePath), TargetVideoPath: workspaceRelative(root, targetPath),
		TargetProfilePath: targetProfileRelative,
		StyleFidelity:     fidelity, ContentSimilarity: content, IdentityRisk: identity,
		Decision: decision, Blockers: blockers, Warnings: warnings,
		TransferableRules: transferableRules,
		NonTransferable: []string{
			"参考视频原始画面与具体剪辑序列", "第三方音乐、音效和字体文件", "品牌 Logo、独特角色和可识别人物身份", "原片逐句文案和受保护表达",
		},
		ManualReviewRequired: decision != "approved" || !in.ReferenceRightsConfirmed,
	}
	if err := writeJSON(resolvedReportPath, report); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	state := "ready"
	if decision == "blocked" {
		state = "blocked"
	}
	return map[string]any{"state": state, "report": report, "report_path": workspaceRelative(root, resolvedReportPath), "target_profile_path": targetProfileRelative, "target_profile": target}, nil
}

func compareStyleFidelity(reference, target styleProfile) styleFidelityReport {
	dimensions := []styleDimensionScore{
		{Dimension: "visual.palette", Reference: reference.Visual["palette"], Target: target.Visual["palette"], Score: paletteSimilarity(reference.Visual["palette"], target.Visual["palette"]), Weight: 0.25},
		{Dimension: "visual.mean_luma", Reference: reference.Visual["mean_luma"], Target: target.Visual["mean_luma"], Score: scoreClose(number(reference.Visual["mean_luma"]), number(target.Visual["mean_luma"]), 96), Weight: 0.12},
		{Dimension: "visual.contrast", Reference: reference.Visual["contrast"], Target: target.Visual["contrast"], Score: scoreClose(number(reference.Visual["contrast"]), number(target.Visual["contrast"]), 64), Weight: 0.10},
		{Dimension: "visual.saturation", Reference: reference.Visual["saturation"], Target: target.Visual["saturation"], Score: scoreClose(number(reference.Visual["saturation"]), number(target.Visual["saturation"]), 0.45), Weight: 0.10},
		{Dimension: "editing.median_shot_duration_ratio", Reference: medianShotRatio(reference), Target: medianShotRatio(target), Score: scoreClose(medianShotRatio(reference), medianShotRatio(target), 0.35), Weight: 0.18},
		{Dimension: "editing.cuts_per_minute", Reference: reference.Editing["cuts_per_minute"], Target: target.Editing["cuts_per_minute"], Score: scoreClose(number(reference.Editing["cuts_per_minute"]), number(target.Editing["cuts_per_minute"]), 30), Weight: 0.15},
		{Dimension: "editing.pacing_curve_5s", Reference: reference.Editing["pacing_curve_5s"], Target: target.Editing["pacing_curve_5s"], Score: pacingSimilarity(reference.Editing["pacing_curve_5s"], target.Editing["pacing_curve_5s"]), Weight: 0.05},
		{Dimension: "visual.aspect_ratio", Reference: reference.Source["aspect_ratio"], Target: target.Source["aspect_ratio"], Score: exactScore(reference.Source["aspect_ratio"], target.Source["aspect_ratio"]), Weight: 0.05},
	}
	totalWeight, weighted := 0.0, 0.0
	for index := range dimensions {
		dimensions[index].Score = round4(dimensions[index].Score)
		weighted += dimensions[index].Score * dimensions[index].Weight
		totalWeight += dimensions[index].Weight
	}
	score := 0.0
	if totalWeight > 0 {
		score = weighted / totalWeight
	}
	status := "low"
	if score >= 0.78 {
		status = "high"
	} else if score >= 0.62 {
		status = "medium"
	}
	return styleFidelityReport{Score: round4(score), Status: status, Dimensions: dimensions}
}

func medianShotRatio(profile styleProfile) float64 {
	duration := number(profile.Source["duration_seconds"])
	if duration <= 0 {
		return 0
	}
	return number(profile.Editing["median_shot_seconds"]) / duration
}

func compareContentSimilarity(root string, reference, target styleProfile, exactSource bool) (contentSimilarityReport, error) {
	report := contentSimilarityReport{Method: "keyframe imageSimilarity (structure + color proxy)", ExactSource: exactSource,
		Note: "确定性图像代理，不等于语义内容识别；高相似度只能作为复制风险信号。"}
	if exactSource {
		report.Score, report.MeanBest, report.MaxBest, report.Status = 1, 1, 1, "high"
		return report, nil
	}
	referenceImages, err := loadProfileImages(root, reference)
	if err != nil {
		return report, err
	}
	targetImages, err := loadProfileImages(root, target)
	if err != nil {
		return report, err
	}
	if len(referenceImages) == 0 || len(targetImages) == 0 {
		report.Status = "unknown"
		return report, nil
	}
	meanBest, maxBest, total := 0.0, 0.0, 0.0
	for _, ref := range referenceImages {
		best := 0.0
		for _, targetImage := range targetImages {
			score := imageSimilarity(ref, targetImage)
			if score > best {
				best = score
			}
		}
		total += best
		if best > maxBest {
			maxBest = best
		}
	}
	meanBest = total / float64(len(referenceImages))
	score := meanBest*0.7 + maxBest*0.3
	status := "low"
	if score >= 0.88 {
		status = "high"
	} else if score >= 0.72 {
		status = "medium"
	}
	report.Score, report.MeanBest, report.MaxBest, report.Status = round4(score), round4(meanBest), round4(maxBest), status
	return report, nil
}

func assessIdentityRisk(content contentSimilarityReport, in requestInput, exactSource bool) identityRiskReport {
	flags := make([]string, 0)
	if in.HasBrandAssets {
		flags = append(flags, "brand_assets")
	}
	if in.HasPeople {
		flags = append(flags, "people_or_faces")
	}
	if in.HasThirdPartyMusic {
		flags = append(flags, "third_party_music")
	}
	score := content.Score * 0.72
	if exactSource {
		score = 1
		flags = append(flags, "exact_source_file")
	}
	if in.HasBrandAssets && content.Score >= 0.72 {
		score = math.Max(score, 0.88)
		flags = append(flags, "brand_similarity_risk")
	}
	if in.HasPeople && content.Score >= 0.78 {
		score = math.Max(score, 0.90)
		flags = append(flags, "identity_similarity_risk")
	}
	if in.HasThirdPartyMusic {
		flags = append(flags, "music_requires_license")
	}
	status := "low"
	if score >= 0.85 {
		status = "high"
	} else if score >= 0.65 {
		status = "medium"
	}
	blocked := exactSource || (in.HasBrandAssets && content.Score >= 0.86) || (in.HasPeople && content.Score >= 0.90)
	return identityRiskReport{
		Score: round4(score), Status: status, Flags: uniqueStrings(flags), Blocked: blocked,
		Note: "首版身份风险是结构/颜色代理与用户声明组合，不是人脸识别、声纹识别或商标识别。",
	}
}

func loadProfileImages(root string, profile styleProfile) ([]image.Image, error) {
	images := make([]image.Image, 0, len(profile.Keyframes))
	for _, frame := range profile.Keyframes {
		path, err := workspaceFile(root, frame.Path)
		if err != nil {
			continue
		}
		img, err := decodeImage(path)
		if err != nil {
			continue
		}
		images = append(images, img)
	}
	return images, nil
}

func paletteSimilarity(a, b any) float64 {
	left, right := asPalette(a), asPalette(b)
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	totalWeight, score := 0.0, 0.0
	for _, color := range left {
		ar, ag, ab, err := parseHexColor(color.Hex)
		if err != nil {
			continue
		}
		best := 0.0
		for _, candidate := range right {
			br, bg, bb, candidateErr := parseHexColor(candidate.Hex)
			if candidateErr != nil {
				continue
			}
			distance := math.Sqrt(math.Pow(float64(ar-br), 2) + math.Pow(float64(ag-bg), 2) + math.Pow(float64(ab-bb), 2))
			similarity := 1 - math.Min(1, distance/math.Sqrt(3*255*255))
			if similarity > best {
				best = similarity
			}
		}
		weight := color.Share
		if weight <= 0 {
			weight = 1
		}
		score += best * weight
		totalWeight += weight
	}
	if totalWeight == 0 {
		return 0
	}
	return score / totalWeight
}

func pacingSimilarity(a, b any) float64 {
	left, right := pacingValues(a), pacingValues(b)
	if len(left) == 0 || len(right) == 0 {
		return 0.5
	}
	length := len(left)
	if len(right) < length {
		length = len(right)
	}
	if length == 0 {
		return 0.5
	}
	total := 0.0
	for index := 0; index < length; index++ {
		total += scoreClose(left[index], right[index], 4)
	}
	return total / float64(length)
}

func pacingValues(value any) []float64 {
	items := asMapSliceAny(value)
	out := make([]float64, 0, len(items))
	for _, item := range items {
		out = append(out, number(item["cuts"]))
	}
	return out
}

func parseHexColor(value string) (int, int, int, error) {
	value = strings.TrimPrefix(strings.TrimSpace(value), "#")
	if len(value) != 6 {
		return 0, 0, 0, fmt.Errorf("invalid color")
	}
	r, err := strconv.ParseInt(value[0:2], 16, 32)
	if err != nil {
		return 0, 0, 0, err
	}
	g, err := strconv.ParseInt(value[2:4], 16, 32)
	if err != nil {
		return 0, 0, 0, err
	}
	b, err := strconv.ParseInt(value[4:6], 16, 32)
	if err != nil {
		return 0, 0, 0, err
	}
	return int(r), int(g), int(b), nil
}

func scoreClose(a, b, scale float64) float64 {
	if scale <= 0 {
		return 0
	}
	return math.Max(0, 1-math.Min(1, math.Abs(a-b)/scale))
}

func exactScore(a, b any) float64 {
	if asString(a) == asString(b) && asString(a) != "" {
		return 1
	}
	return 0.4
}

func stringFromMap(value map[string]any, key string) string { return asString(value[key]) }

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
