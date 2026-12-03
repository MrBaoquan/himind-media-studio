package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAgentTTSProvidersDiscoverFishFromBroker(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatalf("unexpected authorization: %s", r.Header.Get("Authorization"))
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request["capability"] != "media.provider.catalog" {
			t.Fatalf("unexpected capability: %#v", request["capability"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"result": map[string]any{
				"providers": []any{map[string]any{
					"id":           "fish-main",
					"display_name": "Fish Audio",
					"has_api_key":  true,
					"health":       map[string]any{"state": "ready"},
					"media_capabilities": []any{map[string]any{
						"capability": "audio.speech",
						"adapter":    "fish-audio-tts",
						"model":      "s2.1-pro-free",
					}},
				}},
			},
		})
	}))
	defer server.Close()
	t.Setenv(capabilityBrokerURLEnv, server.URL)
	t.Setenv(capabilityBrokerTokenEnv, "test-token")
	providers, err := agentTTSProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 {
		t.Fatalf("expected one provider, got %#v", providers)
	}
	if providers[0]["id"] != "agent:fish-main" || providers[0]["adapter"] != "fish-audio-tts" {
		t.Fatalf("unexpected provider: %#v", providers[0])
	}
}

func TestInvokeHostCapabilityReturnsBrokerResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"capability": "media.audio.speech",
			"result":     map[string]any{"path": `C:\workspace\speech.wav`, "sha256": "abc"},
		})
	}))
	defer server.Close()
	t.Setenv(capabilityBrokerURLEnv, server.URL)
	t.Setenv(capabilityBrokerTokenEnv, "token")
	result, err := invokeHostCapability("media.audio.speech", map[string]any{"text": "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if result["sha256"] != "abc" {
		t.Fatalf("unexpected result: %#v", result)
	}
}
