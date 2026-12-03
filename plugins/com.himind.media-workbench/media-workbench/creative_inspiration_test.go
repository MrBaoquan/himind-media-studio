package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func inspirationTestInput(t *testing.T) requestInput {
	t.Helper()
	candidate := map[string]any{"id": "copy-a", "main": "镜头里的故乡", "sub": "风替我说了想念"}
	return requestInput{WorkspaceRoot: t.TempDir(), AdoptionID: "adopt-example", IdeaSeed: map[string]any{
		"schema": ideaSeedSchema, "idea_id": "idea-one", "idea_revision": 1, "profile_id": "regional", "context_id": "context-one",
		"title": "故乡的风", "angle": "用已有航拍和音乐表达回望故乡", "creative_path": "short_montage", "duration_seconds": 10,
		"selected_copy": candidate, "copy_candidates": []any{candidate, map[string]any{"id": "copy-b", "main": "长大后才看见故乡", "sub": "那些熟悉的平常，也值得记录"}},
		"sources":    []any{map[string]any{"id": "source-one", "title": "创作者的航拍笔记", "url": "https://example.com/reference"}},
		"asset_refs": []any{}, "music_refs": []any{}, "uncertainties": []any{"音乐片段待选"},
	}}
}

func TestCreativeInspirationRetryAndPayloadConflict(t *testing.T) {
	in := inspirationTestInput(t)
	created, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	first := created.(map[string]any)
	if first["created"] != true {
		t.Fatal("initial import not created")
	}
	retried, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	second := retried.(map[string]any)
	if second["creative_id"] != first["creative_id"] || second["reused"] != true {
		t.Fatal("retry allocated a different creative")
	}
	in.IdeaSeed["angle"] = "另一个内容"
	if _, rpcErr = creativeImportSeed(in); rpcErr == nil {
		t.Fatal("same adoption accepted different content")
	}
}

func TestCreativeInspirationConcurrentAdoptionCreatesOnePackage(t *testing.T) {
	in := inspirationTestInput(t)
	var wg sync.WaitGroup
	ids := make(chan string, 8)
	failures := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, rpcErr := creativeImportSeed(in)
			if rpcErr != nil {
				failures <- rpcErr.Message
				return
			}
			ids <- result.(map[string]any)["creative_id"].(string)
		}()
	}
	wg.Wait()
	close(ids)
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	unique := map[string]bool{}
	for id := range ids {
		unique[id] = true
	}
	if len(unique) != 1 {
		t.Fatalf("created %d creative ids", len(unique))
	}
	paths, err := filepath.Glob(filepath.Join(in.WorkspaceRoot, metadataDir, creativeDir, "*", "creative.json"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("expected one persisted package: %v %v", paths, err)
	}
}

func TestCreativeInspirationRetryPreservesEditedCopyAndOrigin(t *testing.T) {
	in := inspirationTestInput(t)
	result, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	created := result.(map[string]any)["creative"].(creativePackage)
	copy, err := cloneMap(created.Copy)
	if err != nil {
		t.Fatal(err)
	}
	asMap(copy["screen"])["main"] = "用户改过的标题"
	if _, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: in.WorkspaceRoot, CreativeID: created.ID, Section: "copy", Value: copy}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	retry, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := retry.(map[string]any)["creative"].(creativePackage)
	if item.Revision != 2 || asString(asMap(item.Copy["screen"])["main"]) != "用户改过的标题" {
		t.Fatal("adoption retry overwrote user text")
	}
	if asString(item.Origin["adoption_id"]) != in.AdoptionID {
		t.Fatal("origin was lost after editing")
	}
}

func TestCreativeInspirationRecoversMissingReceiptWithoutDuplicate(t *testing.T) {
	in := inspirationTestInput(t)
	result, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	id := result.(map[string]any)["creative_id"].(string)
	// Only remove a receipt created inside this test's temporary workspace.
	if err := os.Remove(filepath.Join(creativeRoot(in.WorkspaceRoot, id), "inspiration-import.json")); err != nil {
		t.Fatal(err)
	}
	retried, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if retried.(map[string]any)["creative_id"] != id {
		t.Fatal("recovery allocated a different id")
	}
	if _, err := os.Stat(filepath.Join(creativeRoot(in.WorkspaceRoot, id), "inspiration-import.json")); err != nil {
		t.Fatal("receipt not repaired", err)
	}
}

func TestCreativeInspirationProfessionalDraftRetainsResearchGate(t *testing.T) {
	in := inspirationTestInput(t)
	in.IdeaSeed["creative_path"] = "explainer"
	result, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := result.(map[string]any)["creative"].(creativePackage)
	if asString(item.Research["mode"]) != "required" || item.Status != "draft" {
		t.Fatal("professional seed bypassed research or approval")
	}
	in = inspirationTestInput(t)
	in.IdeaSeed["claims"] = []any{map[string]any{"id": "claim-one", "text": "未经证实的数字", "evidence_refs": []any{"missing"}}}
	if _, rpcErr = creativeImportSeed(in); rpcErr == nil {
		t.Fatal("accepted evidence outside imported sources")
	}
}

// Professional inspiration remains an editable CreativePackage. No imported
// seed may approve itself or create a production project before review.
func TestCreativeInspirationProfessionalPathsUseExistingAuthoring(t *testing.T) {
	for _, path := range []string{"explainer", "drama"} {
		t.Run(path, func(t *testing.T) {
			in := inspirationTestInput(t)
			in.IdeaSeed["creative_path"] = path
			in.IdeaSeed["claims"] = []any{map[string]any{"id": "claim-one", "text": "待核实的事实线索", "evidence_refs": []any{"source-one"}}}
			result, rpcErr := creativeImportSeed(in)
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			item := result.(map[string]any)["creative"].(creativePackage)
			if asString(item.Brief["creative_path"]) != path || item.Status != "draft" || asInt(item.Approval["approved_revision"]) != 0 {
				t.Fatal("professional import lost its path or approved itself")
			}
			if len(asMapSlice(item.Research["sources"])) != 1 || len(asMapSlice(item.Research["claims"])) != 1 || asString(item.Script["logline"]) == "" {
				t.Fatal("research provenance or script handoff missing")
			}
			for _, file := range []string{"script.md", "characters.json", "scenes.json", "storyboard.json"} {
				if _, err := os.Stat(filepath.Join(creativeRoot(in.WorkspaceRoot, item.ID), file)); err != nil {
					t.Fatal(err)
				}
			}
			materialized, rpcErr := creativeMaterialize(requestInput{WorkspaceRoot: in.WorkspaceRoot, CreativeID: item.ID})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			blocked := materialized.(map[string]any)
			if blocked["state"] != "blocked" || asString(asMapSlice(blocked["blockers"])[0]["code"]) != "CREATIVE_NOT_APPROVED" {
				t.Fatal("unreviewed inspiration bypassed existing materialization gate")
			}
			// The existing section editor owns formal writing after adoption.
			characters := map[string]any{"items": []any{map[string]any{"id": "protagonist", "name": "主角"}}}
			if _, rpcErr := creativeUpdate(requestInput{WorkspaceRoot: in.WorkspaceRoot, CreativeID: item.ID, Section: "characters", Value: characters}); rpcErr != nil {
				t.Fatal(rpcErr)
			}
			if _, rpcErr := creativeImportSeed(in); rpcErr != nil {
				t.Fatal(rpcErr)
			}
			edited, err := loadCreative(in.WorkspaceRoot, item.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(asMapSlice(edited.Characters["items"])) != 1 || asString(edited.Copy["selected_candidate_id"]) != "copy-a" {
				t.Fatal("adoption retry replaced formal authoring or selected text")
			}
		})
	}
}
