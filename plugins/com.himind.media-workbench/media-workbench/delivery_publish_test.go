package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectDeliveryUpdatesCurrentAndRetainsExplicitVersion(t *testing.T) {
	root := t.TempDir()
	projectID := "project-exports"
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"),
		project{ID: projectID, IndependentWorkspace: true}); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(root, metadataDir, artifactDir, "video.mp4")
	if err := os.MkdirAll(filepath.Dir(videoPath), 0755); err != nil {
		t.Fatal(err)
	}
	makeVideo := func(id, contents string) artifact {
		t.Helper()
		path := filepath.Join(filepath.Dir(videoPath), id+".mp4")
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		item, err := makeArtifact(id, "video/mp4", path, projectID, "", true)
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	first := makeVideo("first-video", "first version")
	second := makeVideo("second-video", "second version")
	batch := deliveryBatch{ID: "2026-12-12_09-30-00-123456789abc"}
	plan, err := planDeliveryDestination(root, projectID, &batch)
	if err != nil || plan.Path != filepath.Join(root, "成片") || plan.PreviousBatchID != "" {
		t.Fatalf("unexpected first destination: %+v %v", plan, err)
	}
	if _, err := os.Stat(plan.Path); !os.IsNotExist(err) {
		t.Fatalf("planning created the folder: %v", err)
	}
	export := func(item artifact, batch deliveryBatch) map[string]any {
		t.Helper()
		value, rpcErr := deliveryPublishCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID,
			ArtifactID: item.ID, Path: item.Path, DeliveryBatch: &batch, VideoOnly: true})
		result := asMap(value)
		if rpcErr != nil || result["state"] != "published" {
			t.Fatalf("project export failed: %+v %v", result, rpcErr)
		}
		return result
	}
	firstResult := export(first, batch)
	current := asString(firstResult["published_path"])
	historyBatch := deliveryBatch{ID: "2026-12-12_09-31-00-123456789abc", KeepVersion: true}
	historical := asString(export(first, historyBatch)["published_path"])
	if historical != filepath.Join(plan.Path, "历史版本", historyBatch.ID, "成片.mp4") {
		t.Fatalf("unexpected historical version location: %s", historical)
	}
	batch2 := deliveryBatch{ID: "2026-12-12_09-32-00-123456789abc", Replaces: batch.ID}
	secondPlan, err := planDeliveryDestination(root, projectID, &batch2)
	if err != nil || secondPlan.Path != plan.Path || secondPlan.PreviousBatchID != batch.ID {
		t.Fatalf("unexpected replacement plan: %+v %v", secondPlan, err)
	}
	for range []int{1, 2} {
		if result := export(second, batch2); result["published_path"] != current {
			t.Fatalf("replacement moved to another output path: %+v", result)
		}
	}
	if err := verifyArtifactDigest(current, second.SHA256); err != nil {
		t.Fatal(err)
	}
	if err := verifyArtifactDigest(historical, first.SHA256); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := deliveryPublishCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID,
		ArtifactID: first.ID, Path: first.Path, DeliveryBatch: &batch, VideoOnly: true}); rpcErr == nil || !strings.Contains(rpcErr.Message, "已有更新") {
		t.Fatalf("stale retry unexpectedly replaced new version: %v", rpcErr)
	}
	if err := os.WriteFile(current, []byte("user changed the file"), 0600); err != nil {
		t.Fatal(err)
	}
	batch3 := deliveryBatch{ID: "2026-12-12_09-33-00-123456789abc", Replaces: batch2.ID}
	if _, rpcErr := deliveryPublishCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID,
		ArtifactID: first.ID, Path: first.Path, DeliveryBatch: &batch3, VideoOnly: true}); rpcErr == nil || !strings.Contains(rpcErr.Message, "已修改或未登记") {
		t.Fatalf("manually modified output was not protected: %v", rpcErr)
	}
}

func TestProjectDeliveryRecoversInterruptedBundle(t *testing.T) {
	root := t.TempDir()
	output := filepath.Join(root, "成片")
	meta := filepath.Join(root, "meta")
	stage := filepath.Join(meta, "stage-test")
	for _, dir := range []string{output, stage} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	prepare := func(path, content string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		digest, err := fileSHA256(path)
		if err != nil {
			t.Fatal(err)
		}
		return digest
	}
	video := "成片.mp4"
	cover := "封面.png"
	oldVideo := prepare(filepath.Join(stage, "old-"+video), "original video")
	oldCover := prepare(filepath.Join(output, cover), "original cover")
	newVideo := prepare(filepath.Join(output, video), "uncommitted video")
	newCover := prepare(filepath.Join(stage, "new-"+cover), "new cover")
	transaction := projectDeliveryTransaction{Stage: filepath.Base(stage), Before: map[string]string{video: oldVideo, cover: oldCover},
		Next: projectDeliveryReceipt{BatchID: "2026-12-12_10-30-00-123456789abc", VideoID: "sample-video", Files: map[string]string{video: newVideo, cover: newCover}}}
	if err := writeArchiveJSON(filepath.Join(meta, "pending.json"), transaction); err != nil {
		t.Fatal(err)
	}
	if err := recoverProjectDelivery(meta, output, "2026-12-12_10-00-00-123456789abc"); err != nil {
		t.Fatal(err)
	}
	for name, expected := range transaction.Before {
		if err := verifyArtifactDigest(filepath.Join(output, name), expected); err != nil {
			t.Fatal(err)
		}
	}
}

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
