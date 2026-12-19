package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	capabilityBrokerURLEnv   = "HIMIND_CAPABILITY_BROKER_URL"
	capabilityBrokerTokenEnv = "HIMIND_CAPABILITY_BROKER_TOKEN"
)

func invokeHostCapability(capability string, input map[string]any) (map[string]any, error) {
	url := strings.TrimSpace(os.Getenv(capabilityBrokerURLEnv))
	token := strings.TrimSpace(os.Getenv(capabilityBrokerTokenEnv))
	if url == "" || token == "" {
		return nil, fmt.Errorf("Agent capability broker is unavailable for %s", capability)
	}
	body, err := json.Marshal(map[string]any{"capability": capability, "input": input})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 15 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("Agent capability broker request failed: %w", err)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 17*1024*1024))
	if err != nil {
		return nil, err
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return nil, fmt.Errorf("Agent capability broker returned invalid JSON: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := asString(decoded["message"])
		if message == "" {
			message = asString(decoded["error"])
		}
		if message == "" {
			message = response.Status
		}
		return nil, fmt.Errorf("Agent capability broker rejected %s: %s", capability, message)
	}
	result, _ := decoded["result"].(map[string]any)
	if result == nil {
		return map[string]any{}, nil
	}
	return result, nil
}

func agentTTSProviders() ([]map[string]any, error) {
	catalog, err := invokeHostCapability("media.provider.catalog", map[string]any{})
	if err != nil {
		return nil, err
	}
	providers := asMapSlice(catalog["providers"])
	result := make([]map[string]any, 0)
	for _, provider := range providers {
		serviceID := strings.TrimSpace(asString(provider["id"]))
		if serviceID == "" {
			continue
		}
		for _, capability := range asMapSlice(provider["media_capabilities"]) {
			if asString(capability["capability"]) != "audio.speech" {
				continue
			}
			adapter := strings.TrimSpace(asString(capability["adapter"]))
			if adapter == "" {
				continue
			}
			result = append(result, map[string]any{
				"id":         "agent:" + serviceID,
				"name":       firstNonEmpty(asString(provider["display_name"]), serviceID),
				"available":  asBool(provider["has_api_key"]),
				"network":    true,
				"offline":    false,
				"adapter":    adapter,
				"service_id": serviceID,
				"model":      asString(capability["model"]),
				"features":   capability["features"],
				"limits":     capability["limits"],
				"health":     provider["health"],
			})
			break
		}
	}
	return result, nil
}

func agentVoiceList(serviceID string, input map[string]any) (map[string]any, error) {
	request := map[string]any{
		"service":     "custom:" + strings.TrimSpace(serviceID),
		"query":       strings.TrimSpace(asString(input["query"])),
		"language":    strings.TrimSpace(asString(input["language"])),
		"tag":         strings.TrimSpace(asString(input["tag"])),
		"self_only":   true,
		"page_size":   50,
		"page_number": 1,
	}
	if value := numberFloat(input["page_size"]); value > 0 {
		request["page_size"] = int(value)
	}
	if value := numberFloat(input["page_number"]); value > 0 {
		request["page_number"] = int(value)
	}
	if value, ok := input["self_only"].(bool); ok {
		request["self_only"] = value
	}
	return invokeHostCapability("media.audio.voice.list", request)
}
