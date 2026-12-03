package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLibraryActionsUseScopedBrokerAndKeepNativeReceipt(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer test-session" {
			t.Error("invalid broker request")
		}
		var body struct {
			Capability string         `json:"capability"`
			Input      map[string]any `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Capability != "media-library.acquisition.status" || body.Input["job_id"] != "native-job" {
			t.Error(body)
		}
		json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"status": "completed", "job_id": "native-job"}})
	}))
	defer server.Close()
	t.Setenv("HIMIND_CAPABILITY_BROKER_URL", server.URL)
	t.Setenv("HIMIND_CAPABILITY_BROKER_TOKEN", "test-session")
	result, err := dispatch(context.Background(), "media.inspiration.video.acquisition.status", input{MediaInput: map[string]any{"job_id": "native-job"}})
	if err != nil || result.(map[string]any)["job_id"] != "native-job" || calls != 1 {
		t.Fatal(result, err, calls)
	}
}

func TestLibraryActionReturnsHostDenialAndMissingChannel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(map[string]any{"error": "capability_not_declared"})
	}))
	defer server.Close()
	t.Setenv("HIMIND_CAPABILITY_BROKER_URL", server.URL)
	t.Setenv("HIMIND_CAPABILITY_BROKER_TOKEN", "test-session")
	if _, err := invokeLibraryAction(context.Background(), "media-library.remote.preview", map[string]any{}); err == nil {
		t.Fatal("host denial hidden")
	}
	t.Setenv("HIMIND_CAPABILITY_BROKER_TOKEN", "")
	if _, err := invokeLibraryAction(context.Background(), "media-library.remote.preview", map[string]any{}); err == nil {
		t.Fatal("missing session hidden")
	}
}
