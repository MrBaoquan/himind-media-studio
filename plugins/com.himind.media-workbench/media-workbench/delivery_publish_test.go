package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func makeDeliveryTestVideo(t *testing.T, path string, width, height int) {
	t.Helper()
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := toolPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	source := fmt.Sprintf("color=c=blue:s=%dx%d:r=30", width, height)
	command := exec.Command(ffmpeg, "-nostdin", "-v", "error", "-f", "lavfi", "-i", source,
		"-frames:v", "3", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", path)
	configureTimelineWorker(command)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("encode delivery sample: %v: %s", err, output)
	}
}

func TestDeliveryVideoOnlyDoesNotRequireDouyinCover(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "video.mp4")
	makeDeliveryTestVideo(t, source, 1080, 1920)
	input := requestInput{WorkspaceRoot: root, Path: "video.mp4", OutputDir: filepath.Join(root, "out"), DeliveryPreset: "douyin"}
	blocked, rpcErr := deliveryPublishCapability(input)
	if rpcErr != nil || asMap(blocked)["state"] != "blocked" {
		t.Fatalf("bundle must still require a cover: %#v %v", blocked, rpcErr)
	}
	input.VideoOnly = true
	saved, rpcErr := deliveryPublishCapability(input)
	if rpcErr != nil || asMap(saved)["state"] != "published" {
		t.Fatalf("explicit video-only save failed: %#v %v", saved, rpcErr)
	}
	if _, err := os.Stat(filepath.Join(root, "out", "video.mp4")); err != nil {
		t.Fatal(err)
	}
}

func TestDeliveryRejectsResolutionMismatchBeforeCopy(t *testing.T) {
	root := t.TempDir()
	makeDeliveryTestVideo(t, filepath.Join(root, "clip.mp4"), 540, 960)
	in := requestInput{WorkspaceRoot: root, Path: "clip.mp4", OutputDir: filepath.Join(root, "out"), DeliveryPreset: "douyin", VideoOnly: true}
	result, rpcErr := deliveryQACapability(in)
	if rpcErr != nil || asMap(result)["passed"] != false {
		t.Fatalf("incorrect size passed QA: %#v %v", result, rpcErr)
	}
	result, rpcErr = deliveryPublishCapability(in)
	if rpcErr != nil || asMap(result)["state"] != "blocked" {
		t.Fatalf("incorrect size passed publish: %#v %v", result, rpcErr)
	}
	if _, err := os.Stat(in.OutputDir); !os.IsNotExist(err) {
		t.Fatalf("blocked publish created the destination: %v", err)
	}
	in.DeliveryPreset = "web"
	in.Width, in.Height = 720, 1280
	result, rpcErr = deliveryPublishCapability(in)
	if rpcErr != nil || asMap(result)["state"] != "blocked" {
		t.Fatalf("file below the cap passed despite mismatching requested size: %#v %v", result, rpcErr)
	}
}

func TestDeliveryPublishCopiesToConfiguredDirectoryAndMediaLibrary(t *testing.T) {
	root := t.TempDir()
	sourceRel := filepath.ToSlash(filepath.Join(metadataDir, artifactDir, "delivery-test.mp4"))
	source := filepath.Join(root, filepath.FromSlash(sourceRel))
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("fake-mp4-delivery"), 0o644); err != nil {
		t.Fatal(err)
	}
	projectID := "project-delivery-lineage"
	artifactID := "artifact-delivery-lineage"
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), project{ID: projectID, Name: "Delivery lineage", Revision: 1}); err != nil {
		t.Fatal(err)
	}
	hash, err := fileSHA256(source)
	if err != nil {
		t.Fatal(err)
	}
	artifactItem := artifact{ID: artifactID, Kind: "video/mp4", Role: "delivery", Path: source, Size: int64(len("fake-mp4-delivery")), SHA256: hash, ProjectID: projectID, Ready: true, CreatedAt: now()}
	if err := writeJSON(source+".json", artifactItem); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	oldAdopt := deliveryMediaLibraryAdopt
	t.Cleanup(func() { deliveryMediaLibraryAdopt = oldAdopt })
	adopted := false
	deliveryMediaLibraryAdopt = func(capability string, input map[string]any) (map[string]any, error) {
		adopted = capability == "media-library.asset.adopt"
		if asString(input["library_id"]) != "library-test" {
			t.Fatalf("unexpected library input: %#v", input)
		}
		return map[string]any{"state": "saved", "saved": []any{map[string]any{"id": "asset-delivery"}}}, nil
	}
	result, rpcErr := deliveryPublishCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, ArtifactID: artifactID, Path: sourceRel, OutputDir: outDir,
		Filename: "灯火快剪.mp4", LibraryID: "library-test", Title: "灯火快剪", Tags: []string{"aerial"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := asMap(result)
	if asString(payload["state"]) != "published" || !adopted {
		t.Fatalf("delivery was not published and adopted: %#v", payload)
	}
	published := asString(payload["published_path"])
	if !filepath.IsAbs(published) {
		t.Fatalf("published path must be absolute: %s", published)
	}
	if _, err := os.Stat(published); err != nil {
		t.Fatalf("published file missing: %v", err)
	}
	if asString(payload["published_sha256"]) == "" {
		t.Fatalf("published digest missing: %#v", payload)
	}
	delivery, ok := payload["delivery"].(deliveryPublication)
	if !ok || delivery.Schema != "himind.delivery-publication.v1" || delivery.ArtifactID != artifactID {
		t.Fatalf("delivery lineage was not returned: delivery=%#v payload=%#v", payload["delivery"], payload)
	}
	var saved artifact
	if err := readJSON(source+".json", &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Publications) != 1 || saved.Publications[0].PublishedSHA256 != asString(payload["published_sha256"]) {
		t.Fatalf("delivery publication was not persisted on the artifact owner: %#v", saved.Publications)
	}
	graph, rpcErr := buildMediaFactGraph(root, projectID, "")
	if rpcErr != nil {
		t.Fatalf("build facts: %s", rpcErr.Message)
	}
	deliveries := asMapSlice(graph["deliveries"])
	if len(deliveries) != 1 || len(asStringSlice(deliveries[0]["publication_refs"])) != 1 {
		t.Fatalf("published delivery was not projected from its owner: %#v", deliveries)
	}
}

func TestDeliveryPublishRejectsRelativeOutputDirectory(t *testing.T) {
	root := t.TempDir()
	sourceRel := filepath.ToSlash(filepath.Join(metadataDir, artifactDir, "delivery-test.mp4"))
	source := filepath.Join(root, filepath.FromSlash(sourceRel))
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("fake-mp4-delivery"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := deliveryPublishCapability(requestInput{WorkspaceRoot: root, Path: sourceRel, OutputDir: "relative-output"}); rpcErr == nil {
		t.Fatal("relative output_dir must be rejected")
	}
}

func TestDeliveryPublishKeepsBothNameVariantsAndReusesEach(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first.mp4")
	second := filepath.Join(root, "second.mp4")
	if err := os.WriteFile(first, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "out")
	input := requestInput{WorkspaceRoot: root, Path: first, OutputDir: out, Filename: "project-v1.mp4"}
	save := func(in requestInput) string {
		t.Helper()
		res, err := deliveryPublishCapability(in)
		if err != nil || asMap(res)["state"] != "published" {
			t.Fatalf("save: %v %v", res, err)
		}
		return asString(asMap(res)["published_path"])
	}
	base := save(input)
	input.Path = second
	variant := save(input)
	if base == variant || save(input) != variant {
		t.Fatal("different content must get a stable separate filename")
	}
	input.Path = first
	entries, err := os.ReadDir(out)
	if save(input) != base || err != nil || len(entries) != 2 {
		t.Fatalf("expected exactly two video files: %v %v", entries, err)
	}
}
