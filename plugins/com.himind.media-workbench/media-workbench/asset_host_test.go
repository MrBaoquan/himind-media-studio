package main

import (
	"encoding/json"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAssetCompatibilityEntryForwardsToAuthenticatedHost(t *testing.T) {
	root := t.TempDir()
	writeAssetPackFixture(t, root)
	seen := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer asset-test-token" {
			t.Error("missing broker authentication")
		}
		var req struct {
			Capability string         `json:"capability"`
			Input      map[string]any `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if req.Capability != "asset.pack.list" || req.Input["workspace_root"] != root {
			t.Errorf("wrong host request: %#v", req)
		}
		seen = true
		json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"items": []any{map[string]any{"id": "host-only", "version": "2.0.0"}}, "total": 1}})
	}))
	defer server.Close()
	t.Setenv(capabilityBrokerURLEnv, server.URL)
	t.Setenv(capabilityBrokerTokenEnv, "asset-test-token")
	raw, _ := json.Marshal(map[string]any{"workspace_root": root})
	value, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.asset.list", Params: raw})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	encoded, _ := json.Marshal(value)
	if !seen || !strings.Contains(string(encoded), "host-only") || strings.Contains(string(encoded), "demo") {
		t.Fatalf("entry bypassed host: %s", encoded)
	}
}

func TestAssetCompatibilityNeverFallsBackWhenHostIsUnavailable(t *testing.T) {
	root := t.TempDir()
	writeAssetPackFixture(t, root)
	t.Setenv(capabilityBrokerURLEnv, "")
	t.Setenv(capabilityBrokerTokenEnv, "")
	if _, rpcErr := hostAssetRequest("list", requestInput{WorkspaceRoot: root}); rpcErr == nil {
		t.Fatal("runtime silently fell back to local catalog")
	}
}
