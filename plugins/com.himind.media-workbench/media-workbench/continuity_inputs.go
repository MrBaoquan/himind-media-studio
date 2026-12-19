package main

import (
	"os"
	"path/filepath"
)

// Compare only the inputs used for the operation. In particular a long FFmpeg
// operation must not block unrelated project edits.
func studioInputStamp(root string, p project, c studioChange, h handoffRecord) (string, error) {
	var deps []any
	file := func(path string) error {
		info, e := os.Stat(path)
		if e != nil {
			return e
		}
		deps = append(deps, []any{path, info.Size(), mediaModified(info)})
		return nil
	}
	record := func(id string) error {
		a, _, e := findArtifactRecord(root, "", id)
		if e != nil {
			return e
		}
		deps = append(deps, []string{a.ID, a.ProjectID, a.SHA256})
		if c.Action == "review" {
			deps = append(deps, reviewFingerprint(a))
		}
		return file(a.Path)
	}
	switch c.Action {
	case "confirm", "archive":
		deps = append(deps, currentTimelineSHA256(root, p.ID))
		if projectMode(p) == "code" && c.Point.Source != "" {
			dir, e := sourceRootForProject(root, p)
			if e != nil {
				return "", e
			}
			path, e := workspaceFile(dir, c.Point.Source)
			if e != nil {
				return "", e
			}
			if e = file(path); e != nil {
				return "", e
			}
		}
		if c.Action == "confirm" && c.Point.Sample != "" {
			if e := record(c.Point.Sample); e != nil {
				return "", e
			}
		}
		if c.Action == "archive" {
			for _, key := range []string{"master", "mobile", "cover", "copy"} {
				if c.Files[key] == "" {
					continue
				}
				path, e := resolveArtifactFile(root, c.Files[key])
				if e != nil {
					return "", e
				}
				if e = file(path); e != nil {
					return "", e
				}
			}
		}
	case "mix", "patch", "review":
		if e := record(c.Base); e != nil {
			return "", e
		}
		if c.Action == "patch" {
			if e := record(c.Replacement); e != nil {
				return "", e
			}
		}
		if c.Action == "mix" {
			for _, v := range h.Cues {
				path, e := cuePath(root, v.File)
				if e != nil {
					return "", e
				}
				if e = file(path); e != nil {
					return "", e
				}
			}
		}
	default:
		return "", nil
	}
	return snapshotDigest([]any{p.Revision, p.SourceHash, filepath.Clean(p.SourceDir), deps}), nil
}
