package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectRemovalDeletesOnlyTheIndependentWorkspace(t *testing.T) {
	library := t.TempDir()
	in := removalTestProject(t, library, "owned")
	root := in.ProjectRemoval.ProjectRoot
	kept := removalTestProject(t, library, "neighbor")
	outside := filepath.Join(library, "delivered.mp4")
	for _, path := range []string{outside, filepath.Join(root, "video.mp4"), filepath.Join(root, "cover.png")} {
		if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, rpcErr := projectList(requestInput{WorkspaceRoot: library, IncludeLibraryDetails: true})
	if rpcErr != nil || len(snapshot.(map[string]any)["items"].([]project)) != 2 {
		t.Fatalf("list = %#v, %v", snapshot, rpcErr)
	}
	for _, item := range snapshot.(map[string]any)["items"].([]project) {
		if item.RemovalKind != removeProjectFolderKind {
			t.Fatalf("independent project %s has removal kind %q", item.ID, item.RemovalKind)
		}
	}
	result, rpcErr := removeProject(in)
	if rpcErr != nil || result != (projectRemovalResult{Kind: removeProjectFolderKind}) {
		t.Fatalf("remove = %#v, %v", result, rpcErr)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("deleted directory remains: %v", err)
	}
	if _, err := os.Stat(kept.ProjectRemoval.ProjectRoot); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "fixture" {
		t.Fatalf("external delivery changed: %q, %v", data, err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(library, removedProjectPrefix+"*")); len(leftovers) != 0 {
		t.Fatalf("leftover cleanup directories: %v", leftovers)
	}
	if _, rpcErr := removeProject(in); rpcErr == nil {
		t.Fatal("stale deletion was accepted")
	}
}

func TestProjectRemovalRejectsUnconfirmedSharedRedirectedAndBusyProjects(t *testing.T) {
	for _, name := range []string{"unconfirmed", "stale creation", "foreign library", "shared root", "multiple projects", "nested workspace", "redirected contents", "running job"} {
		t.Run(name, func(t *testing.T) {
			library := t.TempDir()
			in := removalTestProject(t, library, "owned")
			root := in.ProjectRemoval.ProjectRoot
			switch name {
			case "unconfirmed":
				in.ProjectRemoval.Confirmed = false
			case "stale creation":
				in.ProjectRemoval.CreatedAt = "stale"
			case "foreign library":
				in.WorkspaceRoot = t.TempDir()
			case "shared root":
				in.WorkspaceRoot = root
			case "multiple projects":
				if err := writeJSON(filepath.Join(root, metadataDir, projectDir, "other", "project.json"), project{ID: "other"}); err != nil {
					t.Fatal(err)
				}
			case "nested workspace":
				if err := os.MkdirAll(filepath.Join(root, "nested", metadataDir), 0755); err != nil {
					t.Fatal(err)
				}
			case "redirected contents":
				if err := os.Symlink(t.TempDir(), filepath.Join(root, "redirected")); err != nil {
					t.Skipf("cannot create test symlink: %v", err)
				}
			case "running job":
				if err := writeJSON(filepath.Join(root, metadataDir, jobDir, "busy.json"), job{ID: "busy", ProjectID: "owned", Status: "running"}); err != nil {
					t.Fatal(err)
				}
			}
			if _, rpcErr := removeProject(in); rpcErr == nil {
				t.Fatal("unsafe removal was accepted")
			}
			if _, err := loadProject(root, "owned"); err != nil {
				t.Fatalf("project changed: %v", err)
			}
		})
	}
}

func TestProjectRemovalUnlinksLiveAndMissingSources(t *testing.T) {
	library := t.TempDir()
	account := filepath.Join(library, "account")
	album := filepath.Join(account, "album")
	if err := writeJSON(filepath.Join(account, metadataDir, "account.json"), creationAccount{Schema: creationAccountSchema, ID: "account", Name: "Account"}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(album, metadataDir, "album.json"), creationAlbum{Schema: creationAlbumSchema, ID: "album", AccountID: "account", Name: "Album"}); err != nil {
		t.Fatal(err)
	}
	owner := removalTestProject(t, library, "original")
	for _, name := range []string{"original", "missing"} {
		t.Run(name, func(t *testing.T) {
			source := filepath.Join(library, name)
			path := filepath.Join(projectLinksFolder(album), name+".json")
			if err := writeJSON(path, projectLink{Schema: projectLinkSchema, ProjectID: name, Name: name, Source: source}); err != nil {
				t.Fatal(err)
			}
			if name == "original" {
				if _, rpcErr := removeProject(owner); rpcErr == nil || !strings.Contains(rpcErr.Message, "原位链接") {
					t.Fatalf("direct deletion of linked project: %v", rpcErr)
				}
			}
			input := projectRemovalInput{Kind: removeProjectLinkKind, AccountID: "account", AlbumID: "album", ProjectRoot: source + "-stale", Confirmed: true}
			in := requestInput{WorkspaceRoot: library, ProjectID: name, ProjectRemoval: &input}
			if _, rpcErr := removeProject(in); rpcErr == nil {
				t.Fatal("unlink accepted a stale source")
			}
			input.ProjectRoot = source
			if _, rpcErr := removeProject(in); rpcErr != nil {
				t.Fatal(rpcErr)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("link file remains")
			}
			snapshot, rpcErr := projectList(requestInput{WorkspaceRoot: library, IncludeLibraryDetails: true})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			items := snapshot.(map[string]any)["items"].([]project)
			if len(items) != 1 || items[0].ID != "original" || items[0].ProjectLinkState != "" || items[0].OwnerAccountID != "" {
				t.Fatalf("physical project did not remain unfiled: %+v", items)
			}
		})
	}
}

func removalTestProject(t *testing.T, library, id string) requestInput {
	t.Helper()
	created, rpcErr := projectCreate(requestInput{WorkspaceRoot: library, ProjectID: id, Name: id, IsolatedProject: true, OpenMode: "blank"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result := created.(map[string]any)
	return requestInput{WorkspaceRoot: library, ProjectID: id, ProjectRemoval: &projectRemovalInput{
		Kind: removeProjectFolderKind, ProjectRoot: result["workspace_root"].(string), CreatedAt: result["project"].(project).CreatedAt, Confirmed: true,
	}}
}

func TestProjectRemovalSharedRootDeletesOnlyOwnedRecordsAndOutputs(t *testing.T) {
	root := t.TempDir()
	owned := project{ID: "legacy-a", Name: "旧项目", CreatedAt: now()}
	other := project{ID: "legacy-b", Name: "邻居"}
	write := func(path string, value any) {
		t.Helper()
		if err := writeJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	metadata := filepath.Join(root, metadataDir)
	projectFolder := filepath.Join(metadata, projectDir, owned.ID)
	otherIdentity := filepath.Join(metadata, projectDir, other.ID, "project.json")
	write(filepath.Join(projectFolder, "project.json"), owned)
	write(otherIdentity, other)
	album := filepath.Join(root, "account", "album")
	write(filepath.Join(filepath.Dir(album), metadataDir, "account.json"), creationAccount{Schema: creationAccountSchema, ID: "account", Name: "Account"})
	write(filepath.Join(album, metadataDir, "album.json"), creationAlbum{Schema: creationAlbumSchema, ID: "album", AccountID: "account", Name: "Album"})
	link := filepath.Join(projectLinksFolder(album), owned.ID+".json")
	write(link, projectLink{Schema: projectLinkSchema, ProjectID: owned.ID, Name: owned.Name, Source: root})
	artifacts := filepath.Join(metadata, artifactDir)
	if err := os.MkdirAll(artifacts, 0755); err != nil {
		t.Fatal(err)
	}
	exclusive := filepath.Join(artifacts, "exclusive.mp4")
	shared := filepath.Join(artifacts, "shared.mp4")
	external := filepath.Join(root, "delivery.mp4")
	for _, path := range []string{exclusive, shared, external} {
		if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
		digest, err := fileSHA256Stream(path)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(artifacts, filepath.Base(path)+".json"), artifact{ID: filepath.Base(path), ProjectID: owned.ID, Path: path, SHA256: digest})
	}
	write(timelineStorePath(root, other.ID), timelineDoc{Media: []timelineMediaRef{{URI: workspaceRelativePath(root, shared)}}})
	oldJob := filepath.Join(metadata, jobDir, "abandoned.json")
	jobSpec := filepath.Join(metadata, jobDir, "abandoned.worker.json")
	write(oldJob, job{ID: "abandoned", ProjectID: owned.ID, Status: "queued", Adapter: "timeline-ffmpeg", UpdatedAt: time.Now().Add(-time.Hour).Format(time.RFC3339Nano)})
	write(jobSpec, map[string]any{})
	completed := filepath.Join(metadata, jobDir, "render-completed.json")
	completedSpec := filepath.Join(metadata, jobDir, "render-completed.worker.json")
	write(completed, job{ID: "render-completed", ProjectID: owned.ID, Stage: "render", Status: "completed"})
	write(completedSpec, codeWorkerSpec{Kind: "browser-code", ProjectID: owned.ID, JobPath: completed})
	if jobs := projectJobs(root, owned.ID); len(jobs) != 2 {
		t.Errorf("project activity should contain only two job records, got %+v", jobs)
	}
	candidate := filepath.Join(metadata, "candidates", "proposal.json")
	write(candidate, map[string]string{"candidate_id": "proposal", "project_id": owned.ID})
	otherJob := filepath.Join(metadata, jobDir, "keep-job.json")
	write(otherJob, job{ID: "keep-job", ProjectID: other.ID, Status: "running"})
	listed, rpcErr := projectList(requestInput{WorkspaceRoot: root, IncludeLibraryDetails: true})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	for _, row := range listed.(map[string]any)["items"].([]project) {
		if (row.ID == owned.ID && !row.CanDeleteLinkedProject) || (row.ID == other.ID && row.RemovalKind != removeProjectRecordsKind) {
			t.Fatalf("legacy project has no deletion entry: %#v", row)
		}
	}
	in := requestInput{WorkspaceRoot: root, ProjectID: owned.ID, ProjectRemoval: &projectRemovalInput{Kind: removeProjectRecordsKind, ProjectRoot: root, CreatedAt: owned.CreatedAt, Confirmed: true}}
	result, rpcErr := removeProject(in)
	if rpcErr != nil || result != (projectRemovalResult{Kind: removeProjectRecordsKind}) {
		t.Fatalf("remove = %#v, %v", result, rpcErr)
	}
	for _, path := range []string{projectFolder, link, exclusive, exclusive + ".json", shared + ".json", oldJob, jobSpec, completed, completedSpec, candidate} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("expected removal of %s, got %v", path, err)
		}
	}
	for _, path := range []string{otherIdentity, otherJob, shared, external} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected preservation of %s, got %v", path, err)
		}
	}
}
