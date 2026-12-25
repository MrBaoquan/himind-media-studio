package main

import (
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFinishedEditionRegistersPairWithoutChangingFiles(t *testing.T) {
	root := t.TempDir()
	pid := "edition-demo"
	folder := filepath.Join(root, metadataDir, projectDir, pid)
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(folder, "project.json"), project{ID: pid, Name: "成片", Revision: 1}); err != nil {
		t.Fatal(err)
	}
	doc := timelineDoc{Revision: 2, Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 3, Canvas: timelineCanvas{Width: 320, Height: 480}}
	if err := writeJSON(timelineStorePath(root, pid), doc); err != nil {
		t.Fatal(err)
	}
	input := requestInput{WorkspaceRoot: root, ProjectID: pid, Path: "finish.mp4", ImagePath: "cover.png", ArtifactRole: "delivery", Title: "校色版", ExpectedTimelineSHA256: currentTimelineSHA256(root, pid)}
	src := filepath.Join(root, input.Path)
	makeDeliveryTestVideo(t, src, 320, 480)
	digest, _ := fileSHA256(src)
	stale := input
	stale.ExpectedTimelineSHA256 = strings.Repeat("0", 64)
	if _, e := artifactRegisterCapability(stale); e == nil {
		t.Fatal("stale timeline accepted")
	}
	escape := input
	escape.ImagePath = "../cover.png"
	if _, e := artifactRegisterCapability(escape); e == nil {
		t.Fatal("path escape accepted")
	}
	if _, e := artifactRegisterCapability(input); e == nil {
		t.Fatal("missing cover accepted")
	}
	if files, _ := os.ReadDir(filepath.Join(root, metadataDir, artifactDir)); len(files) > 0 {
		t.Fatal("partial files after failure")
	}
	f, err := os.Create(filepath.Join(root, input.ImagePath))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 540, 720))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if len(finishedFileOptions(root)) != 2 {
		t.Fatal("files missing")
	}
	r, e := artifactRegisterCapability(input)
	if e != nil {
		t.Fatal(e)
	}
	video := r.(map[string]any)["artifact"].(artifact)
	if video.Path == src || video.Lineage.TimelineRevision != 2 || video.SHA256 != digest || video.DeliverySpec != nil {
		t.Fatal(video)
	}
	if hash, _ := fileSHA256(src); hash != digest {
		t.Fatal("source changed")
	}
	items := enrichCoverArtifacts(root, pid, projectArtifacts(root, pid))
	if len(items) != 2 || projectDeliveryBundle(items)["state"] != "ready" {
		t.Fatalf("pair not ready: %+v", items)
	}
	doc.Revision++
	if err := writeJSON(timelineStorePath(root, pid), doc); err != nil {
		t.Fatal(err)
	}
	if projectDeliveryBundle(enrichCoverArtifacts(root, pid, projectArtifacts(root, pid)))["state"] == "ready" {
		t.Fatal("stale pair reused")
	}
	doc.DurationFrames = 600
	if err := writeJSON(timelineStorePath(root, pid), doc); err != nil {
		t.Fatal(err)
	}
	input.ExpectedTimelineSHA256 = currentTimelineSHA256(root, pid)
	if _, e := artifactRegisterCapability(input); e == nil || len(projectArtifacts(root, pid)) != 2 {
		t.Fatal("duration mismatch or lost history")
	}
}

func TestAccountEditionGradeAndIsolation(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "class")
	pid := "lesson"
	acct := creationAccount{ID: "dance", Name: "舞蹈", Schema: creationAccountSchema}
	settings := filepath.Join(parent, metadataDir, "quickcut")
	proj := filepath.Join(root, metadataDir, projectDir, pid)
	for _, d := range []string{settings, proj} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeJSON(filepath.Join(parent, metadataDir, "account.json"), acct); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(proj, "project.json"), project{ID: pid, Name: "课", Revision: 1, OwnerAccountID: acct.ID}); err != nil {
		t.Fatal(err)
	}
	doc := timelineDoc{Revision: 1, Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 3, Canvas: timelineCanvas{Width: 320, Height: 480}}
	if err := writeJSON(timelineStorePath(root, pid), doc); err != nil {
		t.Fatal(err)
	}
	hash := currentTimelineSHA256(root, pid)
	lut := filepath.Join(settings, "studio.cube")
	if err := os.WriteFile(lut, []byte("LUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	digest, _ := fileSHA256(lut)
	if err := writeJSON(filepath.Join(settings, "profile.json"), map[string]any{"account": acct.Name, "account_id": acct.ID, "defaults": map[string]any{"grade": map[string]string{"sha256": digest, "file": "studio.cube", "name": "测试"}}}); err != nil {
		t.Fatal(err)
	}
	if p, _ := activeEditingProfile(root, project{OwnerAccountID: "other"}); p != nil {
		t.Fatal("profile crossed account boundary")
	}
	exe, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "master.mp4")
	cmd := exec.Command(exe, "-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=320x480:r=30", "-frames:v", "3", "-c:v", "libx264", "-x264-params", "colorprim=bt709:transfer=bt709:colormatrix=bt709", "-colorspace", "bt709", "-color_range", "tv", "-color_trc", "bt709", "-color_primaries", "bt709", src)
	configureTimelineWorker(cmd)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	video, e := makeArtifactWithLineage("master", "video/mp4", src, pid, "timeline", true, &renderLineage{TimelineRevision: 1, TimelineSHA256: hash})
	if e != nil {
		t.Fatal(e)
	}
	req := requestInput{WorkspaceRoot: root, ProjectID: pid, ArtifactRole: "delivery", Path: src, ExpectedTimelineSHA256: hash, ArtifactID: video.ID, SHA256: digest, Title: "参考色"}
	registered, rpcErr := artifactRegisterCapability(req)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result := registered.(map[string]any)["artifact"].(artifact)
	if result.Renderer != "account-grade/"+digest || result.ID == video.ID || verifyArtifactDigest(src, video.SHA256) != nil {
		t.Fatal("lost source or LUT identity")
	}
	req.ArtifactID = result.ID
	req.Path = result.Path
	if _, rpcErr := artifactRegisterCapability(req); rpcErr == nil {
		t.Fatal("double grading accepted")
	}
	req.ArtifactID = video.ID
	req.Path = src
	if err = os.WriteFile(lut, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := artifactRegisterCapability(req); rpcErr == nil {
		t.Fatal("changed grade accepted")
	}
}
