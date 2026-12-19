package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// A montage is an ordinary editable Timeline. Its identity includes the adopted
// creative revision, media hashes and trim points, so retry never replaces edits.
func montageTimeline(item creativePackage, video, music timelineMediaRef, value map[string]any) (timelineDoc, error) {
	duration := numberFloat(item.Brief["duration_seconds"])
	if duration < 1 || duration > 300 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return timelineDoc{}, fmt.Errorf("短片时长需为1–300秒")
	}
	if video.Kind != "video" || music.Kind != "audio" {
		return timelineDoc{}, fmt.Errorf("请选择视频文件和独立的BGM音频文件")
	}
	frames := int(math.Round(duration * 30))
	starts := []float64{numberFloat(value["video_start_seconds"]), numberFloat(value["music_start_seconds"])}
	lengths := []float64{video.VideoDurationSeconds, music.AudioDurationSeconds}
	for i, start := range starts {
		if math.IsNaN(start) || math.IsInf(start, 0) || start < 0 || start+float64(frames)/30 > lengths[i]+0.001 {
			return timelineDoc{}, fmt.Errorf("素材片段不足目标时长，请调整起点或更换素材")
		}
	}
	if err := validateCreativeCopy(item.Copy); err != nil {
		return timelineDoc{}, err
	}
	screen := asMap(item.Copy["screen"])
	if strings.TrimSpace(asString(screen["main"])) == "" {
		return timelineDoc{}, fmt.Errorf("请先保存屏幕主标题")
	}
	tracks := []timelineTrack{
		{ID: "V1", Kind: "video", Index: 1, Role: "program", Clips: []timelineClip{{ID: "montage-video", MediaID: video.ID, TrackID: "V1", DurationFrames: frames, SourceInFrame: int(math.Round(starts[0] * 30)), SourceOutFrame: int(math.Round(starts[0]*30)) + frames, Speed: 1, SourceCreativeID: item.ID, Transform: &timelineTransform{Fit: "cover", Scale: 1}}}},
		{ID: "A1", Kind: "audio", Index: 2, Role: "bgm", Clips: []timelineClip{{ID: "montage-music", MediaID: music.ID, TrackID: "A1", DurationFrames: frames, SourceInFrame: int(math.Round(starts[1] * 30)), SourceOutFrame: int(math.Round(starts[1]*30)) + frames, Speed: 1, SourceCreativeID: item.ID}}},
	}
	for i, key := range []string{"main", "sub"} {
		if text := strings.TrimSpace(asString(screen[key])); text != "" {
			x, y := .5, .70+float64(i)*.07
			tracks = append(tracks, timelineTrack{ID: "T" + key, Kind: "subtitle", Index: 3 + i, Role: "text", Name: map[string]string{"main": "主标题", "sub": "副标题"}[key], Clips: []timelineClip{{ID: "copy-" + key, TrackID: "T" + key, DurationFrames: frames, Text: text, SourceCreativeID: item.ID, TextStyle: &timelineTextStyle{FontSize: 72 - float64(i)*26, Color: "#ffffff", PositionX: &x, PositionY: &y}}}})
		}
	}
	doc := timelineDoc{Schema: "himind.timeline.v1", Revision: 1, Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: frames, Canvas: timelineCanvas{Width: 1080, Height: 1920}, Tracks: tracks, Media: []timelineMediaRef{video, music}}
	if blockers := validateTimeline(doc); len(blockers) > 0 {
		return timelineDoc{}, fmt.Errorf("%s", strings.Join(blockers, "；"))
	}
	return doc, nil
}

func creativeMontagePrepare(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlock, err := lockCreativeMutation(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer unlock()
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(item.Brief["creative_path"]) != "short_montage" {
		return nil, himindjsonrpc.InvalidParams("此入口用于音乐短片，请在对应创作路径展开讲解或短剧")
	}
	if err = ensureCreativeSnapshot(root, item.ID, in.ExpectedUpdatedAt); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	draft, err := montageCoverDraft(item)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	video, err := probeMediaRef(root, "montage-video", asString(in.Value["video_path"]))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	music, err := probeMediaRef(root, "montage-music", asString(in.Value["music_path"]))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	doc, err := montageTimeline(item, video, music, in.Value)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, item.ID, item.Revision)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	identity, _ := json.Marshal(map[string]any{"creative_hash": creativeHash, "timeline": doc})
	sum := sha256.Sum256(identity)
	identityKey := hex.EncodeToString(sum[:12])
	id := projectIDForName("montage-" + identityKey)
	projectWorkspace := ""
	var projectItem project
	for _, candidateRoot := range discoverProjectRoots(root) {
		existing, loadErr := loadProject(candidateRoot, id)
		if loadErr != nil {
			continue
		}
		projectWorkspace, projectItem = candidateRoot, existing
		var timeline timelineDoc
		if readJSON(timelineStorePath(candidateRoot, id), &timeline) == nil {
			return map[string]any{"state": "ready", "project": existing, "project_id": id, "workspace_root": candidateRoot, "creative": item, "reused": true}, nil
		}
		break
	}
	if projectWorkspace == "" {
		name := projectNameFromTitle(item.Title)
		for suffix := 1; ; suffix++ {
			candidateName := name
			if suffix > 1 {
				candidateName = projectNameWithSuffix(name, fmt.Sprintf("%d版", suffix))
			}
			if _, statErr := os.Lstat(filepath.Join(root, candidateName)); os.IsNotExist(statErr) {
				name = candidateName
				break
			} else if statErr != nil {
				return nil, himindjsonrpc.InternalError(statErr.Error())
			}
		}
		created, rpcErr := projectCreate(requestInput{
			WorkspaceRoot: root, ProjectID: id, IsolatedProject: true, NamingPolicyVersion: "1",
			Name: name, Description: item.Title, OpenMode: "source_cut",
		})
		if rpcErr != nil {
			return nil, rpcErr
		}
		createdResult := created.(map[string]any)
		projectItem = createdResult["project"].(project)
		projectWorkspace = asString(createdResult["workspace_root"])
	}
	root = projectWorkspace
	projectItem.NamingPolicyVersion = "1"
	projectItem.SourceCreativeID = item.ID
	projectItem.SourceCreativeRevision = item.Revision
	projectItem.SourceCreativeHash = creativeHash
	projectItem.Recipe["duration_seconds"] = numberFloat(item.Brief["duration_seconds"])
	if err = writeJSON(filepath.Join(root, metadataDir, projectDir, id, "project.json"), projectItem); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err = writeJSON(coverDraftPath(root, id), draft); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	saved, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: id, Timeline: doc})
	if rpcErr != nil {
		return nil, rpcErr
	}
	if asString(asMap(saved)["state"]) != "ready" {
		return saved, nil
	}
	return map[string]any{"state": "ready", "project": projectItem, "project_id": id, "workspace_root": projectWorkspace, "creative": item, "reused": false, "timeline": doc}, nil
}

func montageCoverDraft(item creativePackage) (coverDraft, error) {
	copy := asMap(item.Copy["cover"])
	if len(copy) == 0 {
		copy = asMap(item.Copy["screen"])
	}
	title, detail := strings.TrimSpace(asString(copy["main"])), strings.TrimSpace(asString(copy["sub"]))
	if title == "" || len([]rune(title)) > 30 || len([]rune(detail)) > 40 {
		return coverDraft{}, fmt.Errorf("请先保存封面文字：主标题1–30字，副标题最多40字；视频文字可另行保留")
	}
	return coverDraft{Schema: "himind.cover-draft.v1", Title: title, Detail: detail, Notes: "来自创作稿已保存文字", UpdatedAt: now()}, nil
}
