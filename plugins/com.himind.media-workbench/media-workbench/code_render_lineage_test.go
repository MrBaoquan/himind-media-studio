package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBrowserCodeRenderLineageFlowsFromArtifactIntoTimelineMedia(t *testing.T) {
	root := t.TempDir()
	projectID := "project-lineage"
	artifactID := "render-lineage"
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	artifactPath := filepath.Join(artifactRoot, artifactID+".mp4")
	if err := os.WriteFile(artifactPath, []byte("synthetic video artifact"), 0644); err != nil {
		t.Fatal(err)
	}

	sourceRoot := writeCodeDemo(t, root)
	sourceHash, err := hashCodeSource(sourceRoot)
	if err != nil {
		t.Fatal(err)
	}
	item := project{
		ID: projectID, Revision: 8,
		SourceCreativeID: "creative-meadow", SourceCreativeRevision: 6, SourceCreativeHash: "creative-sha256",
		RendererInputContractID: "lyric-karaoke.renderer-input", RendererInputContractVersion: "1.0.0",
		RendererInputProjection: codeDataProjectionLyricCues, RendererInputDataSHA256: "input-sha256",
		RendererInputValidation: "verified",
	}
	spec := codeWorkerSpec{ProjectID: item.ID, Lineage: browserCodeRenderLineage(item, sourceHash)}
	encodedSpec, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	var workerSpec codeWorkerSpec
	if err := json.Unmarshal(encodedSpec, &workerSpec); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(workerSpec.Lineage, spec.Lineage) {
		t.Fatalf("worker spec lost render lineage: got %+v, want %+v", workerSpec.Lineage, spec.Lineage)
	}

	if _, err := makeArtifactWithLineage(artifactID, "video/mp4", artifactPath, projectID, "browser-code", true, &workerSpec.Lineage); err != nil {
		t.Fatal(err)
	}
	artifacts := projectArtifacts(root, projectID)
	if len(artifacts) != 1 || artifacts[0].ID != artifactID || artifacts[0].Lineage == nil {
		t.Fatalf("project artifact index lost render lineage: %+v", artifacts)
	}
	if !reflect.DeepEqual(*artifacts[0].Lineage, spec.Lineage) {
		t.Fatalf("artifact lineage = %+v, want %+v", *artifacts[0].Lineage, spec.Lineage)
	}

	mediaPaths, rpcErr := mediaPathsForRequest(root, requestInput{ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if mediaPaths[artifactID] != artifactPath {
		t.Fatalf("timeline media catalog path for artifact %q = %q", artifactID, mediaPaths[artifactID])
	}
	media := timelineMediaRefFromProbe(artifactID, mediaPaths[artifactID], ffprobeOutput{
		Streams: []ffprobeStream{{CodecType: "video", Width: 1080, Height: 1920, RFrameRate: "30/1"}},
	})
	doc := timelineDoc{
		Media:  []timelineMediaRef{media},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{{ID: "clip-1", MediaID: artifactID, TrackID: "V1", DurationFrames: 30}}}},
	}
	if doc.Media[0].ID != artifactID || doc.Tracks[0].Clips[0].MediaID != doc.Media[0].ID {
		t.Fatalf("timeline did not retain the artifact identity link: %+v", doc)
	}
}

func TestValidateCodeRenderSourceHashRejectsSourceDrift(t *testing.T) {
	root := t.TempDir()
	sourceRoot := writeCodeDemo(t, root)
	expectedHash, err := hashCodeSource(sourceRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateCodeRenderSourceHash(sourceRoot, expectedHash); err != nil {
		t.Fatalf("unchanged source should match the render snapshot: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "reel", "reel.js"), []byte("export const version = 2;\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateCodeRenderSourceHash(sourceRoot, expectedHash); err == nil {
		t.Fatal("source drift after scheduling must block the render artifact")
	}
}
