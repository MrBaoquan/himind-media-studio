package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A contract fixture for the consumer, not an alternate Agent instance.
func setupCoverAssetHost(t *testing.T) {
	t.Helper()
	cwd, _ := os.Getwd()
	packs := []map[string]any{}
	for _, id := range []string{"wanmei-shiguang-cover", "yilu-art-cover"} {
		dir := filepath.Clean(filepath.Join(cwd, "../../..", "asset-packs", id, "1.0.0"))
		data, err := os.ReadFile(filepath.Join(dir, "asset-pack.json"))
		if err != nil {
			t.Fatal(err)
		}
		var pack map[string]any
		if err := json.Unmarshal(data, &pack); err != nil {
			t.Fatal(err)
		}
		pack["path"] = dir
		pack["content_sha256"] = fmt.Sprintf("%x", sha256.Sum256(data))
		packs = append(packs, pack)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cover-test-token" {
			http.Error(w, "unauthorized", 401)
			return
		}
		var req struct {
			Capability string         `json:"capability"`
			Input      map[string]any `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		items := []map[string]any{}
		for _, pack := range packs {
			if id, ok := req.Input["pack_id"].(string); ok && id != pack["id"] {
				continue
			}
			if version, ok := req.Input["version"].(string); ok && version != pack["version"] {
				continue
			}
			items = append(items, pack)
		}
		if req.Capability == "asset.pack.list" {
			json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"items": items, "warnings": []any{}}})
			return
		}
		if req.Capability == "asset.pack.resolve" && len(items) == 1 && req.Input["content_sha256"] == items[0]["content_sha256"] && req.Input["runtime"] == "himind-cover-v1" {
			json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"pack_path": items[0]["path"], "source": "host-fixture"}})
			return
		}
		w.WriteHeader(409)
		json.NewEncoder(w).Encode(map[string]any{"message": "exact reference rejected"})
	}))
	t.Cleanup(server.Close)
	t.Setenv("HIMIND_CAPABILITY_BROKER_URL", server.URL)
	t.Setenv("HIMIND_CAPABILITY_BROKER_TOKEN", "cover-test-token")
}
