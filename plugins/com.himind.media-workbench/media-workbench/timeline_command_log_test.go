package main

import (
	"bytes"
	"fmt"
	"os"
	"testing"
)

func TestTimelineSavedBatchHistoryReferencesCommittedSnapshots(t *testing.T) {
	for _, normalizeRevision := range []bool{false, true} {
		t.Run(fmt.Sprintf("normalize_revision_%t", normalizeRevision), func(t *testing.T) {
			root := t.TempDir()
			setupTimelineProject(t, root)
			base := timelineFixture()
			base.Revision = 52
			if _, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: base}); rpcErr != nil {
				t.Fatalf("seed: %+v", rpcErr)
			}
			commands := []timelineCommand{
				{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 299, CommandID: "first"},
				{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 298, CommandID: "second"},
				{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 297, CommandID: "third"},
			}
			next, blockers := applyTimelineCommands(base, commands)
			if len(blockers) != 0 {
				t.Fatalf("preview: %v", blockers)
			}
			wantRevision := 55
			if normalizeRevision {
				// A restored/imported snapshot may need its revision normalized.
				next.Revision = 52
				wantRevision = 53
			}
			result, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: next, ExpectedRevision: 52, Commands: commands})
			if rpcErr != nil || result.(map[string]any)["ok"] != true {
				t.Fatalf("save: %+v / %+v", result, rpcErr)
			}
			saved := result.(map[string]any)["timeline"].(timelineDoc)
			if saved.Revision != wantRevision {
				t.Fatalf("saved revision = %d, want %d", saved.Revision, wantRevision)
			}
			entries, err := loadTimelineCommandLog(root, "p1")
			if err != nil || len(entries) != len(commands) {
				t.Fatalf("history: %+v / %v", entries, err)
			}
			for i, entry := range entries {
				if entry.Revision != saved.Revision || entry.CommandID != commands[i].CommandID || entry.Command.DurationFrames != commands[i].DurationFrames {
					t.Fatalf("command %d does not reference the committed snapshot or preserve order/payload: %+v", i, entry)
				}
			}
			originalLog, err := os.ReadFile(timelineCommandLogPath(root, "p1"))
			if err != nil {
				t.Fatal(err)
			}
			originalSnapshot, err := os.ReadFile(timelineStorePath(root, "p1"))
			if err != nil {
				t.Fatal(err)
			}
			conflict, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: next, ExpectedRevision: 52, Commands: commands})
			if rpcErr != nil || conflict.(map[string]any)["state"] != "blocked" {
				t.Fatalf("stale save must block: %+v / %+v", conflict, rpcErr)
			}
			afterConflict, err := os.ReadFile(timelineCommandLogPath(root, "p1"))
			if err != nil || !bytes.Equal(afterConflict, originalLog) {
				t.Fatalf("conflicting save changed history: %v", err)
			}
			snapshotAfterConflict, err := os.ReadFile(timelineStorePath(root, "p1"))
			if err != nil || !bytes.Equal(snapshotAfterConflict, originalSnapshot) {
				t.Fatalf("conflicting save changed snapshot: %v", err)
			}
			more := []timelineCommand{
				{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 296, CommandID: "fourth"},
				{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 295, CommandID: "fifth"},
			}
			next, blockers = applyTimelineCommands(saved, more)
			if len(blockers) != 0 {
				t.Fatal(blockers)
			}
			result, rpcErr = timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: next, ExpectedRevision: saved.Revision, Commands: more})
			if rpcErr != nil || result.(map[string]any)["ok"] != true {
				t.Fatalf("second save: %+v / %+v", result, rpcErr)
			}
			saved = result.(map[string]any)["timeline"].(timelineDoc)
			raw, err := os.ReadFile(timelineCommandLogPath(root, "p1"))
			if err != nil || !bytes.HasPrefix(raw, originalLog) {
				t.Fatalf("second save rewrote existing history: %v", err)
			}
			history, rpcErr := timelineCommandLogCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1"})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			entries = history.(map[string]any)["items"].([]timelineCommandLogEntry)
			if len(entries) != 5 || entries[3].Revision != saved.Revision || entries[4].Revision != saved.Revision || entries[3].CommandID != "fourth" || entries[4].CommandID != "fifth" {
				t.Fatalf("second batch does not reference the committed snapshot: %+v", entries)
			}
		})
	}
}
