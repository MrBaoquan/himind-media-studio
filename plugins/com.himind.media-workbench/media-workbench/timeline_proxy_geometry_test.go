package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTimelineProxyKeepsOriginalGeometryOnBuildAndCacheHit(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := toolPath(name); err != nil {
			t.Skip(name + " unavailable")
		}
	}
	root := t.TempDir()
	source := filepath.Join(root, "source.mp4")
	if output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=320x180:r=30:d=0.2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", source).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, output)
	}
	for _, hit := range []bool{false, true} {
		value, rpcErr := timelineProxyBuildCapability(requestInput{WorkspaceRoot: root, MediaPaths: map[string]string{"legacy": "source.mp4"}, ProxyWidth: 160})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		items := value.(map[string]any)["items"].([]map[string]any)
		if len(items) != 1 || items[0]["state"] != "ready" || items[0]["source_width"] != 320 || items[0]["source_height"] != 180 || items[0]["cache_hit"] != hit {
			t.Fatalf("source geometry lost: %+v", items)
		}
		width, height := proxySourceDimensions(filepath.Join(root, filepath.FromSlash(items[0]["proxy_uri"].(string))))
		if width != 160 || height != 90 {
			t.Fatalf("test proxy must have different dimensions: %dx%d", width, height)
		}
	}
	if width, height := proxySourceDimensions(filepath.Join(root, "missing.mp4")); width != 0 || height != 0 {
		t.Fatalf("missing media invented dimensions: %dx%d", width, height)
	}
}
