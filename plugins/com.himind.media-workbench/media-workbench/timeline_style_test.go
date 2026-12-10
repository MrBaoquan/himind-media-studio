package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestYiluTimelineStylePlanUsesPinnedSelectionWithoutWriting(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload struct {
			Capability string
			Input      map[string]any
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			return
		}
		result := map[string]any{}
		switch payload.Capability {
		case "asset.pack.list", "asset.pack.catalog.list":
			result["items"] = []map[string]any{}
			result["assets"] = []map[string]any{}
		case "media-library.asset.get":
			fixed := map[string]any{
				"schema": "himind.media-asset-ref.v1", "catalog_id": "catalog-test", "library_id": "lib-test",
				"asset_id": "asset-fixed", "version_id": "version-test", "role": "original",
				"content_digest": map[string]any{"algorithm": "sha256", "value": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			}
			if ref := asMap(payload.Input["ref"]); len(ref) > 0 {
				result["ref"] = ref
				result["hash_state"] = "verified"
				if asString(ref["library_id"]) == "lib-03e94ad08942fe5b42bc456ddadb3e4c" {
					result["entry_id"] = "cur-" + asString(ref["asset_id"])
					result["title"] = "课堂素材"
					result["metadata"] = map[string]any{"duration_ms": 24000, "source_path": "E:/media/style.mp4", "width": 1920, "height": 1080, "fps": 30}
				} else {
					result["title"] = "Reverie"
					result["metadata"] = map[string]any{"duration_ms": 30000}
				}
			} else {
				fixed["asset_id"] = asString(payload.Input["id"])
				result["ref"] = fixed
				result["title"] = asString(payload.Input["id"])
				result["hash_state"] = "verified"
				result["metadata"] = map[string]any{"duration_ms": 24000}
			}
		case "media-library.asset.resolve":
			result["path"] = "E:/media/reverie.mp3"
			result["sha256"] = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		default:
			t.Errorf("unexpected capability %s", payload.Capability)
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"result": result})
	}))
	defer server.Close()
	t.Setenv(capabilityBrokerURLEnv, server.URL)
	t.Setenv(capabilityBrokerTokenEnv, "fixture")

	result, rpcErr := timelineStylePlanCapability(requestInput{
		WorkspaceRoot: t.TempDir(), StyleIDOrAlias: "艺路繁华课堂快剪 v1", TargetDurationSeconds: 20, Title: "中国舞课堂",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if asString(payload["state"]) != "ready" {
		t.Fatalf("plan blocked: %#v", payload)
	}
	plan := asMap(payload["plan"])
	if numberFloat(plan["target_duration_seconds"]) != 20 || len(asMapSlice(plan["shots"])) != 4 {
		t.Fatalf("unexpected 20 second plan: %#v", plan)
	}
	timeline, ok := plan["timeline"].(timelineDoc)
	if !ok || timeline.DurationFrames != 600 || timeline.Canvas.Width != 1080 || timeline.Canvas.Height != 1920 {
		t.Fatalf("unexpected timeline: %#v", plan["timeline"])
	}
	var videoTrack, originalTrack, bgmTrack *timelineTrack
	for index := range timeline.Tracks {
		switch timeline.Tracks[index].ID {
		case "V1":
			videoTrack = &timeline.Tracks[index]
		case "A1":
			originalTrack = &timeline.Tracks[index]
		case "A2":
			bgmTrack = &timeline.Tracks[index]
		}
	}
	if videoTrack == nil || len(videoTrack.Clips) != 4 || videoTrack.Clips[1].TransitionIn == nil || videoTrack.Clips[1].TransitionIn.Type != "fade" || videoTrack.Clips[1].TransitionIn.DurationFrames != 9 {
		t.Fatalf("missing gentle cut transitions: %#v", videoTrack)
	}
	if originalTrack == nil || len(originalTrack.Clips) != 4 || bgmTrack == nil || bgmTrack.Role != "bgm" {
		t.Fatalf("classroom original or BGM track missing: %#v", timeline.Tracks)
	}
	if len(asMapSlice(plan["media_assets"])) != 4 {
		t.Fatal("excluded media entered the style selection")
	}
	if asString(asMap(asMap(plan["selection"])["binding"])["preferred_tag"]) != "剪辑优先" {
		t.Fatal("filter binding was not preserved")
	}
	rechecked, hashErr := timelineStylePlanHash(plan)
	if hashErr != nil || rechecked != asString(plan["plan_sha256"]) {
		t.Fatalf("plan id changed its content hash: %v", hashErr)
	}

	plan["target_duration_seconds"] = 10
	stale := true
	result, rpcErr = timelineStyleApplyCapability(requestInput{WorkspaceRoot: t.TempDir(), Plan: plan, Confirmed: &stale})
	if rpcErr == nil || asString(result) != "" {
		t.Fatal("tampered plan must be rejected before project creation")
	}
}

func TestTimelineStyleApplyRequiresConfirmation(t *testing.T) {
	falseValue := false
	if _, rpcErr := timelineStyleApplyCapability(requestInput{Plan: map[string]any{}, Confirmed: &falseValue}); rpcErr == nil {
		t.Fatal("expected confirmation error")
	}
}

func TestYiluTimelineStyleBoundsSelectionGoldenSamplesAndShotQuery(t *testing.T) {
	entry, err := resolveTimelineStyleEntry("", creationRef{}, "艺路繁华课堂快剪 v1")
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID != "yilu-huafan-classroom-shortcut" || entry.Kind != "timeline_style" || entry.PreviewResource == "" {
		t.Fatalf("unexpected style identity: %#v", entry)
	}
	binding := asMap(entry.TimelineStyle["media_binding"])
	if asString(binding["selection_id"]) != "sel-6ed0bfa5b4f1f2bb0c85c24a0bda2bcb" || asString(binding["selection_name"]) != "艺路繁华中国舞" {
		t.Fatalf("media selection is not pinned: %#v", binding)
	}
	if len(asMapSlice(entry.TimelineStyle["golden_samples"])) < 3 || len(asMapSlice(entry.TimelineStyle["quality_rules"])) < 6 {
		t.Fatal("golden samples or executable QA missing")
	}
	available := creationAvailability(entry, creationQuery{Aspect: "9:16", Duration: 5}, "")
	if available.Availability != "ready" {
		t.Fatalf("whole-film style was incorrectly filtered by shot duration: %#v", available)
	}
}
