package main

import (
	"fmt"
	"math"
)

// Rotate an upper picture about its center and keep uncovered bounds transparent.
// Orthogonal rotations preserve exact dimensions and avoid extra sampled borders.
func overlayVideoRotationFilter(clip timelineClip) string {
	if clip.Transform == nil {
		return ""
	}
	rotation := math.Mod(clip.Transform.Rotation, 360)
	if rotation < 0 {
		rotation += 360
	}
	switch rotation {
	case 0:
		return ""
	case 90:
		return ",transpose=clock"
	case 180:
		return ",hflip,vflip"
	case 270:
		return ",transpose=cclock"
	default:
		angle := rotation * math.Pi / 180
		return fmt.Sprintf(",format=rgba,rotate=%.10f:ow='ceil(rotw(%.10f)/2)*2':oh='ceil(roth(%.10f)/2)*2':c=none", angle, angle, angle)
	}
}

// Existing framing offsets remain source-crop controls. Main-picture scale and
// rotation operate around the center of that fitted canvas, over an opaque black
// matte. Upper-track scale retains its existing source-relative PIP semantics.
func primaryVideoTransformFilter(clip timelineClip, width, height int) string {
	if clip.Transform == nil {
		return ""
	}
	scale := clip.Transform.Scale
	if scale == 0 {
		scale = 1 // Old omitted/default scale must keep its original framing.
	}
	rotation := math.Mod(clip.Transform.Rotation, 360)
	if scale == 1 && rotation == 0 {
		return ""
	}
	filter := ",format=rgba"
	if scale != 1 {
		filter += fmt.Sprintf(",scale=%d:%d", max(1, int(math.Round(float64(width)*scale))), max(1, int(math.Round(float64(height)*scale))))
	}
	if rotation != 0 {
		angle := rotation * math.Pi / 180
		filter += fmt.Sprintf(",rotate=%.10f:ow=rotw(%.10f):oh=roth(%.10f):c=black", angle, angle, angle)
	}
	// Return exactly one canvas for concat/xfade, without scaling the rotated
	// bounds back to fit. The monitor clips the same centered picture at its edge.
	return filter + fmt.Sprintf(",pad=w='max(iw,%d)':h='max(ih,%d)':x=(ow-iw)/2:y=(oh-ih)/2:color=black,crop=%d:%d:(iw-ow)/2:(ih-oh)/2,setsar=1", width, height, width, height)
}
