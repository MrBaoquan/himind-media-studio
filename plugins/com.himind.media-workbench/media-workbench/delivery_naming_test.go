package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeliveryNamingLabelsAndGuards(t *testing.T) {
	for in, want := range map[string]string{"俯卧抓后腿1213": "俯卧抓后腿", "山景-20261219": "山景", "课堂2026": "课堂2026", "列车12306": "列车12306", "日落0231": "日落0231", "1213": "1213"} {
		if got := projectWorkTitle(in); got != want {
			t.Errorf("%s got %s", in, got)
		}
	}
	for _, bad := range []string{"../x", "a:b", "con", "lpt1.backup", "x.mp4", " ", "a\\b", strings.Repeat("大", 51)} {
		if _, err := validatedNaming(deliveryNaming{Work: bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, bad := range []string{"..\\secret.mp4", "../abc.png", "C:vid.mp4", "aux.mp4", "x.json", "临时.jpg", "x.mp4:extra"} {
		if validDeliveryFile(bad) {
			t.Errorf("unsafe receipt %q", bad)
		}
	}
	for _, ok := range []string{"成片.mp4", "封面.png", "封面-2.jpg", "作品-02.mp4", "作品-02-封面-3.jpeg"} {
		if !validDeliveryFile(ok) {
			t.Errorf("invalid receipt %q", ok)
		}
	}
}

func TestDeliveryNamingRoundtrip(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "项目")
	pid := "project-test"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	account := creationAccount{ID: "dance", Name: "舞蹈", Schema: creationAccountSchema}
	must(writeJSON(filepath.Join(parent, metadataDir, "account.json"), account))
	var profile editingProfile
	profile.AccountID = account.ID
	profile.Account = account.Name
	profile.Defaults.NamingPattern = "title_edition"
	must(writeJSON(filepath.Join(parent, metadataDir, "quickcut", "profile.json"), profile))
	p := project{ID: pid, Name: "俯卧抓后腿1213", IndependentWorkspace: true, OwnerAccountID: account.ID}
	must(writeJSON(filepath.Join(root, metadataDir, projectDir, pid, "project.json"), p))
	write := func(path, text string) string {
		must(os.MkdirAll(filepath.Dir(path), 0755))
		must(os.WriteFile(path, []byte(text), 0600))
		h, e := fileSHA256(path)
		must(e)
		return h
	}
	vid := "video-artifact-1797605249179383200"
	path := filepath.Join(root, metadataDir, artifactDir, vid+".mp4")
	hash := write(path, "mp4 contents")
	v, e := makeArtifactWithLineage(vid, "video/mp4", path, pid, "timeline-ffmpeg", true, &renderLineage{TimelineRevision: 2})
	must(e)
	before := projectArtifacts(root, pid)
	if len(before) != 1 || before[0].DisplayName != "俯卧抓后腿 · 第2版" {
		t.Fatalf("legacy label: %+v", before)
	}
	dupe := []artifact{v, v}
	labelDeliveries(root, pid, dupe)
	if dupe[0].DisplayName == dupe[1].DisplayName {
		t.Fatal("identical display names")
	}
	n := deliveryNaming{Work: "俯卧抓后腿", Edition: "多人展示版"}
	req := requestInput{WorkspaceRoot: root, ProjectID: pid, ArtifactID: vid, Naming: &n, SHA256: strings.Repeat("0", 64)}
	if _, err := renameDelivery(req); err == nil {
		t.Fatal("accepted stale rename")
	}
	req.SHA256 = hash
	if _, err := renameDelivery(req); err != nil {
		t.Fatal(err)
	}
	after := projectArtifacts(root, pid)[0]
	if after.DisplayName != "俯卧抓后腿 · 多人展示版" || describeLibraryMedia(root, pid).DisplayName != after.DisplayName || after.Path != v.Path || after.ID != v.ID || after.Lineage.TimelineRevision != 2 {
		t.Fatalf("renamed: %+v", after)
	}
	must(verifyArtifactDigest(path, hash))
	batch := deliveryBatch{ID: "2026-12-19_09-31-00-aaaa11112222", Naming: &n}
	dir := filepath.Join(root, "成片")
	foreign := filepath.Join(dir, "俯卧抓后腿-多人展示版-封面.png")
	original := write(foreign, "non-project image")
	cp := filepath.Join(root, "cover.png")
	ch := write(cp, "cover")
	c := artifact{ID: "cover", Cover: &coverMetadata{Outputs: []coverOutput{{Path: cp, SHA256: ch}}}}
	plan, e := planDeliveryDestination(root, pid, &batch)
	must(e)
	if plan.Filename != "俯卧抓后腿-多人展示版-02.mp4" || plan.CoverStem != "俯卧抓后腿-多人展示版-02-封面" {
		t.Fatal(plan)
	}
	batch.PlannedFilename = plan.Filename
	for range []int{1, 2} {
		out, e := saveProjectDelivery(root, pid, dir, batch, &after, &c)
		must(e)
		if filepath.Base(out.PublishedPath) != plan.Filename || filepath.Base(out.CoverOutputs[0].Path) != plan.CoverStem+".png" {
			t.Fatal(out)
		}
		must(verifyArtifactDigest(out.PublishedPath, hash))
		must(verifyArtifactDigest(out.CoverOutputs[0].Path, ch))
	}
	must(verifyArtifactDigest(foreign, original))
	history := deliveryBatch{ID: "2026-12-19_09-31-01-aaaa11112222", KeepVersion: true, Naming: &n}
	second, e := planDeliveryDestination(root, pid, &history)
	must(e)
	if second.Filename != "俯卧抓后腿-多人展示版-03.mp4" {
		t.Fatal(second)
	}
	history.Filename = "我的短片"
	second, e = planDeliveryDestination(root, pid, &history)
	must(e)
	if second.Filename != "我的短片.mp4" {
		t.Fatal(second)
	}
	history.Filename = "../outside"
	if _, e = planDeliveryDestination(root, pid, &history); e == nil {
		t.Fatal("unsafe override")
	}
	account.NamingPattern = "title_date"
	must(writeJSON(filepath.Join(parent, metadataDir, "account.json"), account))
	got, e := outputBase(root, p, batch)
	must(e)
	if got != "俯卧抓后腿-20261219" {
		t.Fatal(got)
	}
	p.OwnerAccountID = "another"
	got, e = outputBase(root, p, batch)
	must(e)
	if got != "俯卧抓后腿" {
		t.Fatal("inherited another account's pattern")
	}
}

func TestDeliveryNamingExternalCoverConflict(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "我的作品-封面.png"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	name, err := externalPairName(dir, "我的作品.mp4", "", []coverOutput{{Path: "test.png"}})
	if err != nil || name != "我的作品-02.mp4" {
		t.Fatal(name, err)
	}
}
