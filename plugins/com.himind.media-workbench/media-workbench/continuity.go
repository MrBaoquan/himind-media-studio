package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"os"
	"path/filepath"
	"strings"
)

// A checkpoint binds one confirmed decision to its own inputs. A version
// switch never promotes a review or a file to "passed".
type checkpoint struct {
	Scope      string  `json:"scope,omitempty"`
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Seconds    float64 `json:"seconds"`
	Source     string  `json:"source,omitempty"`
	Clip       string  `json:"clip,omitempty"`
	Sample     string  `json:"sample,omitempty"`
	Digest     string  `json:"digest"`
	SampleHash string  `json:"sample_hash,omitempty"`
	Revision   int     `json:"revision"`
	Confirmed  string  `json:"confirmed"`
	Changed    bool    `json:"changed,omitempty"`
}
type speechCue struct {
	ID    string  `json:"id"`
	Text  string  `json:"text"`
	Voice string  `json:"voice"`
	Mood  string  `json:"mood"`
	File  string  `json:"file"`
	At    float64 `json:"at"`
	Pause float64 `json:"pause"`
	Duck  float64 `json:"duck"`
	Gain  float64 `json:"gain"`
}
type handoffRecord struct {
	Reviews       map[string]warningReview `json:"reviews,omitempty"`
	Version       int                      `json:"version"`
	Parent        string                   `json:"parent,omitempty"`
	Confirmations []checkpoint             `json:"confirmations"`
	Cues          []speechCue              `json:"cues"`
	Deliveries    []deliveryLink           `json:"deliveries"`
	Note          string                   `json:"note"`
	Updated       string                   `json:"updated"`
}
type deliveryLink struct {
	Label      string            `json:"label"`
	Files      map[string]string `json:"files"`
	Digests    map[string]string `json:"digests"`
	Source     string            `json:"source"`
	Inspection string            `json:"inspection"`
	Created    string            `json:"created"`
}
type studioChange struct {
	Fingerprint string            `json:"fingerprint,omitempty"`
	Version     int               `json:"version"`
	Action      string            `json:"action"`
	Point       checkpoint        `json:"point"`
	Cue         speechCue         `json:"cue"`
	Note        string            `json:"note"`
	Files       map[string]string `json:"files"`
	From        float64           `json:"from"`
	To          float64           `json:"to"`
	Base        string            `json:"base"`
	Replacement string            `json:"replacement"`
}

func handoffPath(root, id string) string {
	return filepath.Join(root, metadataDir, projectDir, id, "continuity.json")
}
func loadHandoff(root, id string) (h handoffRecord, err error) {
	err = readJSON(handoffPath(root, id), &h)
	if os.IsNotExist(err) {
		err = nil
	}
	return
}
func snapshotDigest(value any) string {
	data, _ := json.Marshal(value)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func pointDigest(root string, item project, pt checkpoint, doc *timelineDoc, hash string) (string, error) {
	if pt.Scope != "" && (pt.Source == "" || pt.Clip != "" || projectMode(item) != "code") {
		return "", fmt.Errorf("请先绑定代码工程内的文件")
	}
	if pt.Clip != "" {
		if doc != nil {
			for _, t := range doc.Tracks {
				for _, c := range t.Clips {
					if c.ID == pt.Clip {
						return snapshotDigest([]any{t.ID, t.Muted, t.VolumeDB, c}), nil
					}
				}
			}
		}
		return "", fmt.Errorf("时间线片段已移除")
	}
	if projectMode(item) == "code" {
		if pt.Source == "" {
			if hash != "" {
				return hash, nil
			}
			dir, e := sourceRootForProject(root, item)
			if e != nil {
				return "", e
			}
			return hashCodeSource(dir)
		}
		dir, e := sourceRootForProject(root, item)
		if e != nil {
			return "", e
		}
		path, e := workspaceFile(dir, pt.Source)
		if e != nil {
			return "", e
		}
		if pt.Scope != "" {
			return scopedDigest(path, pt.Scope)
		}
		return fileSHA256Stream(path)
	}
	if doc != nil {
		return snapshotDigest(doc), nil
	}
	return snapshotDigest(item.Recipe), nil
}
func reviewHandoff(root string, item project, doc *timelineDoc, hash string) (handoffRecord, error) {
	h, e := loadHandoff(root, item.ID)
	if e != nil {
		return h, e
	}
	for i, pt := range h.Confirmations {
		d, err := pointDigest(root, item, pt, doc, hash)
		h.Confirmations[i].Changed = err != nil || d != pt.Digest
	}
	return h, nil
}
func checkDecisions(root string, item project, doc *timelineDoc, hash string) []map[string]any {
	h, e := reviewHandoff(root, item, doc, hash)
	if e != nil {
		return []map[string]any{issue("CONFIRMATION_UNREADABLE", "project", "无法读取确认记录", e.Error())}
	}
	var issues []map[string]any
	for _, p := range h.Confirmations {
		if p.Changed {
			issues = append(issues, issue("CONFIRMED_INPUT_CHANGED", p.Key, fmt.Sprintf("%.2f 秒 · %s 的确认依据已变更或丢失", p.Seconds, p.Label), "对照样片，恢复原内容或重新确认该项"))
		}
	}
	return issues
}
func archivePaths(root string, item project, c studioChange) (deliveryLink, error) {
	d := deliveryLink{Label: strings.TrimSpace(c.Note), Files: map[string]string{}, Digests: map[string]string{}, Created: now(), Inspection: "未走平台质检"}
	if c.Files["master"] == "" || d.Label == "" {
		return d, fmt.Errorf("需要版本名和母版文件")
	}
	for k, v := range c.Files {
		if v == "" {
			continue
		}
		path, e := resolveArtifactFile(root, v)
		if e != nil {
			return d, e
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch k {
		case "cover":
			if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp" {
				return d, fmt.Errorf("封面须为图片")
			}
		case "master", "mobile":
			if ext != ".mov" && ext != ".mp4" && ext != ".webm" {
				return d, fmt.Errorf("请选择视频文件")
			}
		case "copy":
			if ext != ".txt" && ext != ".md" {
				return d, fmt.Errorf("文案须为文本")
			}
		default:
			return d, fmt.Errorf("未知文件用途")
		}
		d.Files[k] = workspaceRelativePath(root, path)
		d.Digests[k], e = fileSHA256Stream(path)
		if e != nil {
			return d, e
		}
	}
	doc, e := loadCreativeCopilotTimeline(root, &item)
	if e != nil {
		return d, e
	}
	d.Source, e = pointDigest(root, item, checkpoint{}, doc, "")
	return d, e
}
func studioUpdate(in requestInput) (any, *himindjsonrpc.Error) {
	root, e := workspace(in.WorkspaceRoot)
	if e != nil {
		return nil, himindjsonrpc.InvalidParams(e.Error())
	}
	item, e := loadProject(root, in.ProjectID)
	if e != nil {
		return nil, himindjsonrpc.InvalidParams(e.Error())
	}
	// Prepare immutable outputs without holding the project lock. Commit below
	// serializes only the version check and metadata writes.
	h, e := loadHandoff(root, item.ID)
	if e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	c := in.Studio
	if c.Version != h.Version {
		return nil, himindjsonrpc.InvalidParams("项目记录已更新，请刷新后重试")
	}
	before, err := studioInputStamp(root, item, c, h)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	var output any
	switch c.Action {
	case "confirm", "release":
		p := c.Point
		p.Scope = strings.TrimSpace(p.Scope)
		p.Source = strings.TrimSpace(p.Source)
		if !idPattern.MatchString(p.Key) || p.Seconds < 0 || len(p.Label) > 600 {
			return nil, himindjsonrpc.InvalidParams("确认项或时间无效")
		}
		kept := h.Confirmations[:0]
		for _, old := range h.Confirmations {
			if old.Key != p.Key {
				kept = append(kept, old)
			}
		}
		h.Confirmations = kept
		if c.Action == "confirm" {
			if strings.TrimSpace(p.Label) == "" || filepath.IsAbs(p.Source) {
				return nil, himindjsonrpc.InvalidParams("请填写确认要求，源码使用工程相对路径")
			}
			doc, err := loadCreativeCopilotTimeline(root, &item)
			if err != nil {
				return nil, himindjsonrpc.InvalidParams(err.Error())
			}
			p.Digest, e = pointDigest(root, item, p, doc, "")
			if e != nil {
				return nil, himindjsonrpc.InvalidParams(e.Error())
			}
			p.SampleHash = ""
			p.Changed = false
			p.Revision = item.Revision
			p.Confirmed = now()
			if p.Sample != "" {
				a, _, err := findArtifactRecord(root, item.ID, p.Sample)
				if err != nil || !a.Ready || !strings.HasPrefix(a.Kind, "video/") || verifyArtifactDigest(a.Path, a.SHA256) != nil {
					return nil, himindjsonrpc.InvalidParams("样片不可用")
				}
				p.SampleHash = a.SHA256
			}
			h.Confirmations = append(h.Confirmations, p)
		}
	case "cue", "remove_cue":
		v := c.Cue
		if !idPattern.MatchString(v.ID) || v.At < 0 || v.At > 86400 || v.Duck > 0 || v.Duck < -48 || v.Gain > 12 || v.Gain < -48 || v.Pause < 0 || v.Pause > 60 {
			return nil, himindjsonrpc.InvalidParams("播报参数无效")
		}
		kept := h.Cues[:0]
		for _, old := range h.Cues {
			if old.ID != v.ID {
				kept = append(kept, old)
			}
		}
		h.Cues = kept
		if c.Action == "cue" {
			if v.File != "" {
				f, err := cuePath(root, v.File)
				if err != nil {
					return nil, himindjsonrpc.InvalidParams(err.Error())
				}
				v.File = workspaceRelativePath(root, f)
			}
			h.Cues = append(h.Cues, v)
		}
	case "review":
		if err := acknowledgeWarning(root, item.ID, &h, c); err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	case "note":
		h.Note = c.Note
	case "archive":
		d, err := archivePaths(root, item, c)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		h.Deliveries = append(h.Deliveries, d)
	case "mix", "patch":
		a, err := renderRevision(root, item, c, h)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		output = a
	default:
		return nil, himindjsonrpc.InvalidParams("未识别的创作操作")
	}
	revision, hasRevision := output.(artifact)
	committed := false
	registered := false
	if hasRevision {
		defer func() {
			if !committed {
				if registered {
					_ = os.Remove(revision.Path + ".json")
				}
				_ = os.Remove(revision.Path)
			}
		}()
	}
	unlock, e := lockTimelineMutation(root, item.ID)
	if e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	defer unlock()
	current, e := loadHandoff(root, item.ID)
	if e != nil || current.Version != c.Version {
		return nil, himindjsonrpc.InvalidParams("处理期间项目记录已更新，已保留新记录，请刷新后重试")
	}
	latest, e := loadProject(root, item.ID)
	if e != nil {
		return nil, himindjsonrpc.InvalidParams(e.Error())
	}
	after, err := studioInputStamp(root, latest, c, current)
	if err != nil || after != before {
		return nil, himindjsonrpc.InvalidParams("处理期间工程或素材发生变化，请刷新后重试")
	}
	if hasRevision {
		if err = writeArtifactRecord(revision.Path+".json", revision); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		registered = true
	}
	h.Version++
	h.Updated = now()
	if e = writeProjectSpaceJSON(handoffPath(root, item.ID), h); e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	committed = true
	return map[string]any{"continuity": h, "artifact": output}, nil
}

func duplicateCode(root, target string, item project, in requestInput, name string) (any, *himindjsonrpc.Error) {
	if in.TemplateID != "" || in.StyleID != "" {
		return nil, himindjsonrpc.InvalidParams("代码项目复制保留原风格包")
	}
	src, e := sourceRootForProject(root, item)
	if e != nil {
		return nil, himindjsonrpc.InvalidParams(e.Error())
	}
	if _, err := os.Stat(filepath.Join(target, metadataDir, projectDir, projectIDForName(name))); !os.IsNotExist(err) {
		return nil, himindjsonrpc.InvalidParams("目标工程已存在或不可用，请更换名称")
	}
	dest := filepath.Join(target, "code-projects", projectIDForName(name))
	if _, err := workspaceFile(src, dest); err == nil {
		return nil, himindjsonrpc.InvalidParams("复制目标须位于原工程之外")
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	if _, e = workspaceFile(target, filepath.Dir(dest)); e != nil {
		return nil, himindjsonrpc.InvalidParams(e.Error())
	}
	if e = os.Mkdir(dest, 0755); e != nil {
		return nil, himindjsonrpc.InvalidParams("目标目录已存在或不可用")
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dest)
		}
	}()
	e = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil || path == src {
			return err
		}
		if info.IsDir() && codeSourceSkipDirs[info.Name()] {
			return filepath.SkipDir
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("工程包含链接，请先将素材放入工程")
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.Mkdir(to, 0755)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("非普通素材文件")
		}
		return copyDeliveryFile(path, to)
	})
	if e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	h, e := loadHandoff(root, item.ID)
	if e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	h.Parent = item.ID
	h.Deliveries = nil
	h.Reviews = nil
	h.Version = 1
	h.Updated = now()
	for i := range h.Cues {
		if h.Cues[i].File == "" {
			continue
		}
		f, err := cuePath(root, h.Cues[i].File)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		// Imported speech is a handoff asset, separate from the hashed source.
		if sameArtifactFile(root, target) {
			continue
		}
		to := filepath.Join(dest, ".himind-media", "speech", newID("cue")+filepath.Ext(f))
		if err = os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		if err = copyDeliveryFile(f, to); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		h.Cues[i].File = workspaceRelativePath(target, to)
	}
	// Use the original indexed sample in the same workspace. An independent
	// workspace needs a source copy, never a new delivery or a passed verdict.
	if !sameArtifactFile(root, target) {
		copied := map[string]string{}
		for i, p := range h.Confirmations {
			if p.Sample == "" {
				continue
			}
			if copied[p.Sample] == "" {
				a, _, err := findArtifactRecord(root, "", p.Sample)
				if err != nil || !a.Ready || a.SHA256 != p.SampleHash || verifyArtifactDigest(a.Path, a.SHA256) != nil {
					return nil, himindjsonrpc.InvalidParams("样片已变更或不可用")
				}
				r, fail := artifactRegisterCapability(requestInput{WorkspaceRoot: target, ProjectID: projectIDForName(name), Path: a.Path, ArtifactRole: "source", Renderer: "source-confirmed"})
				if fail != nil {
					return nil, fail
				}
				copied[p.Sample] = r.(map[string]any)["artifact"].(artifact).ID
			}
			h.Confirmations[i].Sample = copied[p.Sample]
		}
	}
	request := requestInput{WorkspaceRoot: target, Name: name, OpenMode: "code", SourceDir: dest, StylePack: item.StylePack, StyleVersion: item.StyleVersion, Entry: item.Entry, CreativeBrief: firstNonEmpty(in.CreativeBrief, item.CreativeBrief), Description: firstNonEmpty(in.Description, item.Description), NamingPolicyVersion: in.NamingPolicyVersion}
	result, fail := projectImport(request)
	if fail != nil {
		return nil, fail
	}
	keep = true
	data := result.(map[string]any)
	child := data["project"].(project)
	data["source_project_id"] = item.ID
	if e = writeProjectSpaceJSON(handoffPath(target, child.ID), h); e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	return result, nil
}
