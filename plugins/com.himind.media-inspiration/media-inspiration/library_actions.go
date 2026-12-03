package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var libraryActions = map[string]string{
	"media.inspiration.video.preview":            "media-library.remote.preview",
	"media.inspiration.video.preview.cancel":     "media-library.remote.preview.cancel",
	"media.inspiration.video.resolve":            "media-library.remote.resolve",
	"media.inspiration.video.search":             "media-library.discovery.search",
	"media.inspiration.video.acquire":            "media-library.acquisition.start",
	"media.inspiration.video.acquisition.status": "media-library.acquisition.status",
}

func invokeLibraryAction(ctx context.Context, capability string, payload map[string]any) (any, error) {
	// The caller chooses one declared action; neither URL nor method is an
	// arbitrary proxy. The host broker authenticates and validates the dependency.
	url, token := os.Getenv("HIMIND_CAPABILITY_BROKER_URL"), os.Getenv("HIMIND_CAPABILITY_BROKER_TOKEN")
	if url == "" || token == "" {
		return nil, fmt.Errorf("媒体库能力通道不可用，请从 Agent 打开内容灵感")
	}
	body, err := json.Marshal(map[string]any{"capability": capability, "input": payload})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 17*1024*1024))
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Result  any    `json:"result"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err = json.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := envelope.Message
		if message == "" {
			message = envelope.Error
		}
		return nil, fmt.Errorf("媒体库操作失败: %s", message)
	}
	return envelope.Result, nil
}
