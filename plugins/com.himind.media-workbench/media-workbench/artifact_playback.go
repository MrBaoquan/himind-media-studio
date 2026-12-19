package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"time"
)

func mediaModified(info os.FileInfo) string { return info.ModTime().UTC().Format(time.RFC3339Nano) }

// Metadata is a fast invalidation signal only. It never produces a verified result.
func previewIntegrity(a artifact, info os.FileInfo) string {
	if a.Size > 0 && a.Size != info.Size() || a.FileModified != "" && a.FileModified != mediaModified(info) {
		return "changed"
	}
	if a.FileModified == "" {
		if created, e := time.Parse(time.RFC3339Nano, a.CreatedAt); e == nil && info.ModTime().After(created.Add(time.Second)) {
			return "changed"
		}
	}
	return "unchecked"
}

func previewArtifactList(root, projectID string) []artifact {
	items := projectArtifacts(root, projectID)
	for i, a := range items {
		items[i] = previewArtifact(a)
	}
	return items
}

func previewArtifact(a artifact) artifact {
	if !a.Ready || !strings.HasPrefix(a.Kind, "video/") {
		return a
	}
	info, e := os.Stat(a.Path)
	if e != nil || !info.Mode().IsRegular() || previewIntegrity(a, info) == "changed" {
		a.QualityStatus = "unchecked"
		a.QualityReport = nil
	}
	return a
}

// Use the production host's read-only Range endpoint. Call only after the
// registered workspace file and size have been checked by artifactRead.
func playbackURL(a artifact) string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("HIMIND_MEDIA_STREAM_BASE")), "/")
	host, err := url.Parse(base)
	secret := os.Getenv("HIMIND_MEDIA_STREAM_SECRET")
	if err != nil || host.Scheme != "http" || host.Hostname() != "127.0.0.1" || host.Port() == "" || host.User != nil || host.Path != "" || host.RawQuery != "" || host.Fragment != "" || secret == "" || !a.Ready || !strings.HasPrefix(a.Kind, "video/") || !validAtelierSHA256(a.SHA256) {
		return ""
	}
	data, err := json.Marshal(map[string]any{"p": a.Path, "e": time.Now().Add(45 * time.Minute).Unix(), "id": "com.himind.media-workbench"})
	if err != nil {
		return ""
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return base + "/plugin-media?ticket=" + payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
