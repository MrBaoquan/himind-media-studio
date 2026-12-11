package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestProjectLocationResolvesDocumentsAndRejectsExtensionFolders(t *testing.T) {
	t.Setenv("HIMIND_PLUGIN_DATA_ROOT", t.TempDir())
	result, rpcErr := projectLocationCapability(requestInput{})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	defaultFolder := result.(map[string]any)["path"].(string)
	if !filepath.IsAbs(defaultFolder) || filepath.Base(defaultFolder) != "创作项目" || filepath.Base(filepath.Dir(defaultFolder)) != "HiMind" {
		t.Fatalf("unexpected default folder %q", defaultFolder)
	}

	root := t.TempDir()
	projectFolder := filepath.Join(root, "my-projects")
	extensionFolder := filepath.Join(root, "extension")
	generatedFolder := filepath.Join(extensionFolder, "output")
	for _, folder := range []string{projectFolder, generatedFolder} {
		if err := os.MkdirAll(folder, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(extensionFolder, "plugin.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := projectLocationCapability(requestInput{WorkspaceRoot: projectFolder}); rpcErr != nil {
		t.Fatalf("accepted custom project folder: %v", rpcErr)
	}
	if _, rpcErr := projectLocationCapability(requestInput{WorkspaceRoot: generatedFolder}); rpcErr == nil {
		t.Fatal("saved an extension output directory as the default project location")
	}
	if _, err := projectWorkspace(filepath.Join(root, "missing"), true); err == nil {
		t.Fatal("created an arbitrary directory for project storage")
	}
	input := requestInput{WorkspaceRoot: generatedFolder, Name: "Rejected project", OpenMode: "blank"}
	for _, create := range []func(requestInput) (any, *himindjsonrpc.Error){
		projectCreate, creativeCreate, projectDuplicate, projectImport,
		generateRun, creativeMaterialize, stylePackScaffold, creativeImportSeed,
	} {
		if _, rpcErr := create(input); rpcErr == nil || !strings.Contains(rpcErr.Message, "扩展开发目录之外") {
			t.Fatalf("extension write was not rejected at the workspace boundary: %v", rpcErr)
		}
	}
	if _, err := os.Stat(filepath.Join(generatedFolder, metadataDir)); !os.IsNotExist(err) {
		t.Fatalf("rejected requests left project state in %s", generatedFolder)
	}
	if _, rpcErr := projectList(input); rpcErr != nil {
		t.Fatalf("legacy listings must still work: %v", rpcErr)
	}
	if _, err := projectWorkspace(".", true); err == nil {
		t.Fatal("accepted a relative destination")
	}
}

func TestProjectLocationSharedDefaultAndExplicitOverride(t *testing.T) {
	t.Setenv("HIMIND_PLUGIN_DATA_ROOT", t.TempDir())
	configuredRoot := t.TempDir()
	explicitRoot := t.TempDir()
	if _, rpcErr := setProjectLocationCapability(requestInput{WorkspaceRoot: configuredRoot}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	location, rpcErr := projectLocationCapability(requestInput{})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	current := location.(map[string]any)
	configured := current["path"].(string)
	if current["configured"] != true {
		t.Fatalf("expected saved setting, got %v", current)
	}
	project, rpcErr := projectCreate(requestInput{Name: "Shared default project", OpenMode: "blank"})
	if rpcErr != nil || project.(map[string]any)["workspace_root"] != configured {
		t.Fatalf("create with configured default: %v, %v", project, rpcErr)
	}
	projects, rpcErr := projectList(requestInput{})
	if rpcErr != nil || projects.(map[string]any)["total"] != 1 {
		t.Fatalf("list with configured default: %v, %v", projects, rpcErr)
	}
	creative, rpcErr := creativeCreate(requestInput{Title: "Shared default creative", CreativeBrief: "A draft"})
	if rpcErr != nil || creative.(map[string]any)["workspace_root"] != configured {
		t.Fatalf("creative with configured default: %v, %v", creative, rpcErr)
	}
	override, rpcErr := projectCreate(requestInput{WorkspaceRoot: explicitRoot, Name: "Explicit destination", OpenMode: "blank"})
	if rpcErr != nil || override.(map[string]any)["workspace_root"] != explicitRoot {
		t.Fatalf("create with explicit destination: %v, %v", override, rpcErr)
	}
	reset, rpcErr := setProjectLocationCapability(requestInput{})
	if rpcErr != nil || reset.(map[string]any)["configured"] != false || reset.(map[string]any)["path"] != current["system_path"] {
		t.Fatalf("reset to system path: %v, %v", reset, rpcErr)
	}
}

func TestProjectLocationRejectsManagedAgentDataRoot(t *testing.T) {
	agentHome := t.TempDir()
	pluginRoot := filepath.Join(agentHome, "extension-data", "com.himind.media-workbench")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HIMIND_PLUGIN_DATA_ROOT", pluginRoot)
	if err := checkProjectRoot(agentHome); err == nil {
		t.Fatal("accepted Agent data root as a project workspace")
	}
}
