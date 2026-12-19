package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPictureReviewReuse(t *testing.T) {
	root := t.TempDir()
	src := writeCodeDemo(t, root)
	raw, err := projectImport(requestInput{WorkspaceRoot: root, SourceDir: src, Name: "training"})
	if err != nil {
		t.Fatal(err)
	}
	p := raw.(map[string]any)["project"].(project)
	p.PreviewHash, p.PreviewStatus = p.SourceHash, "ready"
	p.DeterminismHash, p.DeterminismStatus = p.SourceHash, "passed"
	if e := os.MkdirAll(filepath.Join(src, "audio"), 0755); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"STORYBOARD.md", "deliver.ps1", "audio/master.m4a"} {
		if err := os.WriteFile(filepath.Join(src, path), []byte("change"), 0600); err != nil {
			t.Fatal(err)
		}
		next, e := inspectCodeSource(src, "")
		if e != nil {
			t.Fatal(e)
		}
		changed, visual := syncSourceSnapshot(&p, next)
		if !changed || visual || p.PreviewHash != next.full || p.DeterminismHash != next.full || p.PreviewStatus != "ready" {
			t.Fatalf("unrelated change %s", path)
		}
	}
	if visualInput("audio/master.m4a", nil) || !visualInput("audio/master.m4a", []string{"audio"}) || !visualInput("audio/timing.json", nil) {
		t.Fatal("visual dependency rules")
	}
	if cached, e := inspectCodeSource(src, p.SourceStamp); e != nil || cached.full != "" {
		t.Fatal("context shortcut", e)
	}
	if e := os.WriteFile(filepath.Join(src, "reel/reel.js"), []byte("logo changed"), 0600); e != nil {
		t.Fatal(e)
	}
	next, e := inspectCodeSource(src, p.SourceStamp)
	if e != nil {
		t.Fatal(e)
	}
	changed, visual := syncSourceSnapshot(&p, next)
	if !changed || !visual || p.PreviewStatus != "stale" || p.DeterminismHash != "" {
		t.Fatal("stale checks reused")
	}
}

func TestConfirmationScopeAndConcurrentSave(t *testing.T) {
	root := t.TempDir()
	src := writeCodeDemo(t, root)
	raw, err := projectImport(requestInput{WorkspaceRoot: root, SourceDir: src, Name: "selective"})
	if err != nil {
		t.Fatal(err)
	}
	p := raw.(map[string]any)["project"].(project)
	file := filepath.Join(src, "reel", "reel.js")
	set := func(s string) {
		if e := os.WriteFile(file, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	set("// @begin logo\noriginal\n// @end logo\ndate1")
	in := requestInput{WorkspaceRoot: root, ProjectID: p.ID, Studio: studioChange{Action: "confirm", Point: checkpoint{Key: "logo", Label: "轨道标志", Source: "reel/reel.js", Scope: "#logo"}}}
	if _, e := studioUpdate(in); e != nil {
		t.Fatal(e)
	}
	set("// @begin logo\noriginal\n// @end logo\ndate2")
	if len(checkDecisions(root, p, nil, "")) != 0 {
		t.Fatal("unrelated date")
	}
	set("// @begin logo\nnew\n// @end logo\ndate2")
	if len(checkDecisions(root, p, nil, "")) != 1 {
		t.Fatal("missing change")
	}
	set("// @begin logo\nnew\n// @end logo\n// @begin logo")
	if len(checkDecisions(root, p, nil, "")) != 1 {
		t.Fatal("ambiguous region")
	}
	set("{\"layers\":[{\"logo\":true}],\"date\":2}")
	a, e := scopedDigest(file, "/layers/0/logo")
	if e != nil {
		t.Fatal(e)
	}
	set("{\"date\":3,\"layers\":[{\"logo\":true}]}")
	b, e := scopedDigest(file, "/layers/0/logo")
	if e != nil || a != b {
		t.Fatal(e)
	}
	if _, e := scopedDigest(file, "/missing"); e == nil {
		t.Fatal("missing key")
	}
	in.Studio = studioChange{Version: 1, Action: "note", Note: "new"}
	results := make(chan bool, 2)
	for i := 0; i < 2; i++ {
		go func() { _, e := studioUpdate(in); results <- e == nil }()
	}
	if (<-results) == (<-results) {
		t.Fatal("need exactly one successful save")
	}
	h, e := loadHandoff(root, p.ID)
	if e != nil || h.Version != 2 || h.Note != "new" {
		t.Fatal(h, e)
	}
}

func TestOnlySteppedGradientsBlock(t *testing.T) {
	line := func(levels ...float64) bool {
		var l []float64
		for _, v := range levels {
			for i := 0; i < 70; i++ {
				l = append(l, v)
			}
		}
		return analyzeBandingLine("x", l, 24, 12).Severe
	}
	if line(42) || line(20, 200, 44, 150) || line(12, 14, 12, 14) || !line(12, 14, 17, 20) {
		t.Fatal("flat design and stepped gradient must differ")
	}
}

func TestFastInspectionDoesNotCertify(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, metadataDir, artifactDir)
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "fast.mp4")
	makeDeliveryTestVideo(t, file, 320, 240)
	a, e := makeArtifact("fast", "video/mp4", file, "test-film", "fixture", true)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	data[len(data)-1] ^= 1
	if e = os.WriteFile(file, data, 0600); e != nil {
		t.Fatal(e)
	}
	future := time.Now().Add(time.Second * 3)
	if e = os.Chtimes(file, future, future); e != nil {
		t.Fatal(e)
	}
	in := requestInput{WorkspaceRoot: root, ProjectID: a.ProjectID, ArtifactID: a.ID, SHA256: a.SHA256, Inspection: "direct"}
	r, fail := qualityArtifactRecord(in)
	if fail != nil || r.(map[string]any)["state"] != "preview" || r.(map[string]any)["artifact"].(artifact).QualityStatus != "unchecked" {
		t.Fatal(r, fail)
	}
	in.Inspection = "deep"
	if _, fail = qualityArtifactRecord(in); fail == nil {
		t.Fatal("changed original accepted")
	}
	stored, _, e := findArtifactRecord(root, a.ProjectID, a.ID)
	if e != nil || stored.QualityStatus != "" {
		t.Fatal("preview wrote a verdict")
	}
}
