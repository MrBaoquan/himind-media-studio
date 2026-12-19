package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type reviewFrame struct {
	Kind      string  `json:"kind"`
	Seconds   float64 `json:"seconds"`
	Region    string  `json:"region"`
	Thumbnail string  `json:"thumbnail,omitempty"`
}
type warningReview struct {
	SHA         string `json:"sha256"`
	Fingerprint string `json:"fingerprint"`
	Note        string `json:"note"`
	At          string `json:"at"`
}

// Keep only small evidence images. Full frames and the original stay local.
func reviewThumbnail(src image.Image) string {
	b := src.Bounds()
	if b.Empty() {
		return ""
	}
	ratio := math.Min(196/float64(b.Dx()), 152/float64(b.Dy()))
	w, h := max(1, int(float64(b.Dx())*ratio)), max(1, int(float64(b.Dy())*ratio))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, src.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 73}) != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

var detectorStamp = regexp.MustCompile(`(black_start|freeze_start):\s*([0-9.]+)`)

func detectorFrames(log string, offset float64) []reviewFrame {
	var frames []reviewFrame
	for _, pair := range detectorStamp.FindAllStringSubmatch(log, 4) {
		seconds, err := strconv.ParseFloat(pair[2], 64)
		if err != nil {
			continue
		}
		kind := "静帧"
		if pair[1] == "black_start" {
			kind = "黑帧"
		}
		frames = append(frames, reviewFrame{Kind: kind, Seconds: seconds + offset, Region: "全画面"})
	}
	return frames
}
func attachDetectorFrames(ctx context.Context, path string, frames []reviewFrame) []reviewFrame {
	frames = frames[:min(3, len(frames))]
	for i := range frames {
		if ctx.Err() != nil {
			break
		}
		if im, err := decodeVideoFrameContext(ctx, path, frames[i].Seconds); err == nil {
			frames[i].Thumbnail = reviewThumbnail(im)
		}
	}
	return frames
}

// Scope a human acknowledgement to both verified bytes and the exact set
// of warnings. It cannot change the export gate or excuse a failed check.
func reviewFingerprint(a artifact) string {
	if a.QualityStatus != "warning" || a.SHA256 == "" || a.QualityReport == nil {
		return ""
	}
	r := a.QualityReport
	return snapshotDigest([]any{a.SHA256, r["warnings"], r["checks"], r["evidence"]})
}
func acknowledgeWarning(root, projectID string, h *handoffRecord, c studioChange) error {
	a, _, err := findArtifactRecord(root, projectID, c.Base)
	if err != nil {
		return err
	}
	key := reviewFingerprint(a)
	if key == "" || key != c.Fingerprint || verifyArtifactDigest(a.Path, a.SHA256) != nil {
		return fmt.Errorf("成片或检查结果已变化，请先重新核对")
	}
	note := strings.TrimSpace(c.Note)
	if note == "" || len(note) > 2400 {
		return fmt.Errorf("请填写简短的复核依据")
	}
	if h.Reviews == nil {
		h.Reviews = map[string]warningReview{}
	}
	h.Reviews[key] = warningReview{SHA: a.SHA256, Fingerprint: key, Note: note, At: now()}
	return nil
}
