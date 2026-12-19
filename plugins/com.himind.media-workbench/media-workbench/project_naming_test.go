package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeProjectNameAllowsChineseEnglishAndMixedSafeNames(t *testing.T) {
	name, err := normalizeProjectName("  手臂延展   练习 ")
	if err != nil || name != "手臂延展 练习" {
		t.Fatalf("unexpected normalized name %q, %v", name, err)
	}
	for _, valid := range []string{"Dance-01", "2026 舞蹈练习", "拉丁舞-Training"} {
		if got, err := normalizeProjectName(valid); err != nil || got != valid {
			t.Fatalf("rejected safe project name %q: normalized=%q err=%v", valid, got, err)
		}
	}
	for _, invalid := range []string{"手臂延展练习手臂延展练习手臂延展练习", "手臂/延展", "CON", "lpt1.txt"} {
		if _, err := normalizeProjectName(invalid); err == nil {
			t.Fatalf("accepted invalid project name %q", invalid)
		}
	}
}

func TestProjectNameSuggestionsPreserveLatinAndNumericWords(t *testing.T) {
	if got := projectNameFromTitle("艺路繁华 · Dance 02 拉丁舞手臂延展训练"); got != "艺路繁华 · Dance 02" {
		t.Fatalf("unexpected project name suggestion %q", got)
	}
	if got := projectNameWithSuffix("拉丁舞手臂延展训练", "02"); got != "拉丁舞手臂延展训练02" {
		t.Fatalf("unexpected suffixed project name %q", got)
	}
}

func TestProjectNamingRulesPresentChineseAsRecommendation(t *testing.T) {
	result, rpcErr := projectNamingRulesCapability(requestInput{})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	rules := asMap(result)
	if !strings.Contains(asString(rules["recommended_language"]), "推荐") ||
		!strings.Contains(asString(rules["recommended_language"]), "英文") ||
		asInt(rules["maximum_characters"]) != projectNameMaxLength {
		t.Fatalf("naming rules do not distinguish recommendation from validation: %+v", rules)
	}
}

func TestVersionedProjectCreationUsesSafeDisplayNameFolderAndLegacyCreationRemainsCompatible(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, Name: "手臂延展练习", NamingPolicyVersion: "1", OpenMode: "blank"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result := asMap(created)
	item := result["project"].(project)
	wantRoot := filepath.Join(root, item.Name)
	if result["workspace_root"] != wantRoot || result["project_folder"] != wantRoot || item.NamingPolicyVersion != "1" {
		t.Fatalf("versioned creation did not use its readable name as the folder: %#v", result)
	}
	if _, err := loadProject(wantRoot, item.ID); err != nil {
		t.Fatalf("project was not saved at its named folder: %v", err)
	}
	english, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, Name: "Dance-01", NamingPolicyVersion: "1", OpenMode: "blank"})
	if rpcErr != nil {
		t.Fatalf("safe English project name was rejected: %v", rpcErr)
	}
	englishItem := asMap(english)["project"].(project)
	if got := asString(asMap(english)["workspace_root"]); got != filepath.Join(root, "Dance-01") || englishItem.NamingPolicyVersion != "1" {
		t.Fatalf("safe English project name did not use a readable folder: %#v", english)
	}
	if _, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, Name: "english-legacy-project", OpenMode: "blank"}); rpcErr != nil {
		t.Fatalf("legacy callers should retain the prior naming contract: %v", rpcErr)
	}
}

func TestVersionedProjectDuplicateUsesSafeMixedNameAndReadableProjectFolder(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := projectCreate(requestInput{
		WorkspaceRoot: root, Name: "原始练习", NamingPolicyVersion: "1",
		TemplateID: "leaderboard-tech", StyleID: "tech-blue",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	source := asMap(created)["project"].(project)
	copyResult, rpcErr := projectDuplicate(requestInput{
		WorkspaceRoot: root, SourceWorkspaceRoot: filepath.Join(root, source.Name), SourceProjectID: source.ID,
		Name: "Dance-02 舞蹈", NamingPolicyVersion: "1",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result := asMap(copyResult)
	copy := result["project"].(project)
	wantRoot := filepath.Join(root, copy.Name)
	if result["workspace_root"] != wantRoot || copy.NamingPolicyVersion != "1" {
		t.Fatalf("safe mixed project name did not use a readable folder: %#v", result)
	}
	if _, err := loadProject(wantRoot, copy.ID); err != nil {
		t.Fatalf("duplicated project was not saved in its named folder: %v", err)
	}
}

func TestProjectOutputFolderUsesPolicyNameAndPreservesLegacyIDPath(t *testing.T) {
	legacy := project{ID: "legacy-project", Name: "旧项目"}
	strict := legacy
	strict.NamingPolicyVersion = "1"
	if got := projectOutputFolderName(legacy); got != legacy.ID {
		t.Fatalf("legacy folder changed unexpectedly: %s", got)
	}
	if got := projectOutputFolderName(strict); got != strict.Name {
		t.Fatalf("strict folder did not follow project name: %s", got)
	}
	if strings.Contains(projectFolderName(strict.Name), "\\") {
		t.Fatalf("folder name unexpectedly contains a separator: %q", strict.Name)
	}
}
