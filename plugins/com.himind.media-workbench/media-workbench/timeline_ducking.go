package main

import (
	"fmt"
	"math"
)

type timelineMusicDucking struct {
	DepthDB        float64 `json:"depth_db"`
	AttackSeconds  float64 `json:"attack_seconds"`
	ReleaseSeconds float64 `json:"release_seconds"`
}

func (d timelineMusicDucking) valid() bool {
	return d.DepthDB >= 0 && d.DepthDB <= 24 && d.AttackSeconds >= 0 && d.AttackSeconds <= 2 && d.ReleaseSeconds >= 0 && d.ReleaseSeconds <= 2
}

// A clip's manual gains and fades are already in its signal. This envelope
// multiplies the music bus only and uses the same program clock for previews.
func appendTimelineDucking(doc timelineDoc, labels, roles []string, num, den int) ([]string, []string) {
	duck := doc.MusicDucking
	if duck == nil || duck.DepthDB == 0 {
		return nil, labels
	}
	music := false
	for _, role := range roles {
		music = music || audioBusRole(role) == "music"
	}
	if !music {
		return nil, labels
	}
	seconds := float64(den) / float64(num)
	envelope := "0"
	for _, track := range doc.Tracks {
		if track.Kind != "audio" || audioBusRole(track.Role) != "voice" || !audioTrackAudible(doc, track) {
			continue
		}
		for _, clip := range track.Clips {
			start, end := float64(clip.StartFrame)*seconds, float64(clipEnd(clip))*seconds
			attack := fmt.Sprintf("gte(t,%.9f)", start)
			if duck.AttackSeconds > 0 {
				attack = fmt.Sprintf("clip((t-%.9f)/%.9f,0,1)", start-duck.AttackSeconds, duck.AttackSeconds)
			}
			release := fmt.Sprintf("lt(t,%.9f)", end)
			if duck.ReleaseSeconds > 0 {
				release = fmt.Sprintf("clip((%.9f-t)/%.9f,0,1)", end+duck.ReleaseSeconds, duck.ReleaseSeconds)
			}
			envelope = fmt.Sprintf("max(%s,min(%s,%s))", envelope, attack, release)
		}
	}
	if envelope == "0" {
		return nil, labels
	}
	next := append([]string(nil), labels...)
	var filters []string
	for index, label := range labels {
		if audioBusRole(roles[index]) != "music" {
			continue
		}
		next[index] = fmt.Sprintf("[musicduck%d]", index)
		reduction := 1 - math.Pow(10, -duck.DepthDB/20)
		filters = append(filters, fmt.Sprintf("%svolume='1-%.9f*(%s)':eval=frame%s", label, reduction, envelope, next[index]))
	}
	return filters, next
}
