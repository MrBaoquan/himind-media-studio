package main

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

//go:embed catalog/creation-library.json
var builtinCreationLibrary []byte

//go:embed catalog/opuscar-project-styles.json
var opuscarCreationStyles []byte

//go:embed catalog/yilu-timeline-styles.json
var yiluTimelineStyles []byte

//go:embed catalog/creation-previews/*
var builtinCreationPreviews embed.FS

const builtinCreationPack = "media-workbench-base"
const opuscarCreationPack = "media-workbench-opuscar"
const yiluTimelinePack = "media-workbench-yilu-huafan"
const builtinCreationVersion = "1.0.0"

type creationRef struct {
	ID            string `json:"id"`
	PackID        string `json:"pack_id"`
	Version       string `json:"version"`
	ContentSHA256 string `json:"content_sha256"`
}

type creationInput struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type creationOutlineShot struct {
	Task     string   `json:"task"`
	Duration int      `json:"duration_seconds"`
	Slots    []string `json:"slots"`
	Template string   `json:"template,omitempty"`
}

type creationEntry struct {
	creationRef
	Kind             string                `json:"kind"`
	Name             string                `json:"name"`
	Description      string                `json:"description"`
	Tasks            []string              `json:"tasks,omitempty"`
	Aspects          []string              `json:"aspects,omitempty"`
	Duration         int                   `json:"duration_seconds,omitempty"`
	MinDuration      int                   `json:"min_duration_seconds,omitempty"`
	MaxDuration      int                   `json:"max_duration_seconds,omitempty"`
	Styles           []string              `json:"styles,omitempty"`
	Inputs           []creationInput       `json:"inputs,omitempty"`
	Outline          []creationOutlineShot `json:"outline,omitempty"`
	RecommendedStyle string                `json:"recommended_style,omitempty"`
	Aliases          []string              `json:"aliases,omitempty"`
	Visual           map[string]any        `json:"visual,omitempty"`
	TimelineStyle    map[string]any        `json:"timeline_style,omitempty"`
	SampleOnly       bool                  `json:"sample_only,omitempty"`
	SampleResource   string                `json:"sample_resource,omitempty"`
	SampleMIME       string                `json:"sample_mime,omitempty"`
	PreviewResource  string                `json:"preview_resource,omitempty"`
	Runtime          string                `json:"runtime,omitempty"`
	RenderResource   string                `json:"render_resource,omitempty"`
	LegacyTemplate   string                `json:"legacy_template,omitempty"`
	Alternatives     []string              `json:"alternatives,omitempty"`
	Permissions      map[string]any        `json:"permissions,omitempty"`
	DirectoryState   string                `json:"directory_state"`
	Installed        bool                  `json:"installed"`
	Availability     string                `json:"availability"`
	Missing          []string              `json:"missing,omitempty"`
	Reason           string                `json:"reason,omitempty"`
	PackageSHA256    string                `json:"package_sha256,omitempty"`
	CanInstall       bool                  `json:"can_install,omitempty"`
}

type creationQuery struct {
	Task     string         `json:"task"`
	Aspect   string         `json:"aspect"`
	Duration float64        `json:"duration_seconds"`
	Style    string         `json:"style_id"`
	Inputs   map[string]any `json:"inputs"`
}

func decodeCreationValue(value any, into any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func creationBuiltins() []creationEntry {
	return append(append(builtinCreationEntries(builtinCreationLibrary, builtinCreationPack),
		builtinCreationEntries(opuscarCreationStyles, opuscarCreationPack)...),
		builtinCreationEntries(yiluTimelineStyles, yiluTimelinePack)...)
}

func builtinCreationEntries(data []byte, packID string) []creationEntry {
	var entries []creationEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		panic(err)
	}
	hash := sha256.Sum256(data)
	for i := range entries {
		entry := &entries[i]
		entryHash := hash
		if packID == opuscarCreationPack || packID == yiluTimelinePack {
			// Another style's addition must not change an existing project's pin.
			encoded, err := json.Marshal(entry)
			if err != nil {
				panic(err)
			}
			entryHash = sha256.Sum256(encoded)
		}
		entry.PackID = packID
		entry.Version = builtinCreationVersion
		entry.ContentSHA256 = hex.EncodeToString(entryHash[:])
		entry.DirectoryState = "builtin"
		entry.Installed = true
		// Previews do not change the identity of the saved template or style.
		if _, err := fs.Stat(builtinCreationPreviews, builtinCreationPreviewPath(entry.ID, ".webp")); err == nil {
			entry.PreviewResource = "poster"
		}
		if _, err := fs.Stat(builtinCreationPreviews, builtinCreationPreviewPath(entry.ID, ".mp4")); err == nil {
			entry.SampleResource, entry.SampleMIME = "sample", "video/mp4"
		}
	}
	return entries
}

func creationCatalog(root string) ([]creationEntry, []string) {
	entries := creationBuiltins()
	warnings := make([]string, 0)
	input := map[string]any{"workspace_root": root}
	packs, err := invokeHostCapability("asset.pack.list", input)
	if err != nil {
		warnings = append(warnings, "素材包目录暂不可用："+err.Error())
	}
	index, err := invokeHostCapability("asset.pack.catalog.list", input)
	if err != nil {
		warnings = append(warnings, "可安装素材包暂不可用："+err.Error())
	}
	seen := map[[2]string]bool{}
	for _, pack := range asMapSlice(packs["items"]) {
		ref := creationRef{PackID: asString(pack["id"]), Version: asString(pack["version"]), ContentSHA256: asString(pack["content_sha256"])}
		seen[[2]string{ref.PackID, ref.Version}] = true
		installed := pack["installed"] == true
		state := "workspace"
		if installed {
			state = "installed"
		}
		if pack["conflicted"] == true || (installed && pack["integrity"] != "verified") {
			state = "conflict"
		}
		entries = append(entries, creationPackEntries(pack, ref, state, installed)...)
	}
	for _, pack := range asMapSlice(index["assets"]) {
		ref := creationRef{PackID: asString(pack["id"]), Version: asString(pack["version"]), ContentSHA256: asString(pack["content_sha256"])}
		if seen[[2]string{ref.PackID, ref.Version}] {
			// A catalog can provide the install source for a workspace copy.
			for i := range entries {
				entry := &entries[i]
				if entry.PackID == ref.PackID && entry.Version == ref.Version && entry.DirectoryState == "workspace" &&
					ref.ContentSHA256 != "" && entry.ContentSHA256 == ref.ContentSHA256 && pack["available"] == true {
					entry.CanInstall = true
					entry.PackageSHA256 = asString(pack["sha256"])
				}
			}
			continue
		}
		state := "listed"
		if pack["available"] == true && validCreationDigest(ref.ContentSHA256) {
			state = "installable"
		}
		entries = append(entries, creationPackEntries(pack, ref, state, false)...)
	}
	return entries, warnings
}

func creationPackEntries(pack map[string]any, ref creationRef, state string, installed bool) []creationEntry {
	if ref.PackID == "" || ref.PackID == builtinCreationPack || ref.PackID == opuscarCreationPack || ref.PackID == yiluTimelinePack || ref.Version == "" {
		return nil
	}
	var manifest struct {
		Schema  string          `json:"schema"`
		Entries []creationEntry `json:"entries"`
	}
	if decodeCreationValue(pack["creation_library"], &manifest) != nil || manifest.Schema != "himind.creation-library.v1" {
		if ref.PackID != "terrain-route-camera" || ref.Version != "1.0.0" ||
			ref.ContentSHA256 != "ab3696f657253afb557cf9c8336a9dcfa8595b138ef13346c35dd132bdc9973f" {
			return nil
		}
		// The production 1.0.0 package predates creation-library metadata.
		manifest.Entries = []creationEntry{{
			creationRef: creationRef{ID: "terrain-route"}, Kind: "shot_template", Name: "地形地图运镜",
			Description: "按迁驻次序显示地点的原版地形镜头。",
			Tasks:       []string{"迁驻顺序"}, Aspects: []string{"9:16"}, Duration: 8, MinDuration: 8, MaxDuration: 8,
			Styles: []string{"ink-teal-bronze"}, Runtime: "browser-code", RenderResource: "template",
			Inputs: []creationInput{
				{ID: "scene", Label: "路线与地点", Type: "json", Required: true},
				{ID: "terrain", Label: "地形坐标参数", Type: "json", Required: true},
				{ID: "terrain_image", Label: "地形图的项目内路径", Type: "file", Required: true},
			},
			SampleResource: "preview", SampleMIME: "image/jpeg", Alternatives: []string{"事件时间线"},
		}}
	}
	resources := asMapSlice(pack["resources"])
	var entries []creationEntry
	for _, entry := range manifest.Entries {
		if !idPattern.MatchString(entry.ID) || strings.TrimSpace(entry.Name) == "" ||
			(entry.Kind != "project_template" && entry.Kind != "project_style" && entry.Kind != "shot_template" && entry.Kind != "timeline_style") {
			continue
		}
		ref.ID = entry.ID
		entry.creationRef = ref
		entry.DirectoryState = state
		entry.Installed = installed
		entry.Availability = ""
		entry.Missing = nil
		entry.Reason = ""
		entry.Permissions = asMap(pack["permissions"])
		entry.PackageSHA256 = asString(pack["sha256"])
		entry.CanInstall = state == "installable"
		entry.PreviewResource = creationPosterResource(resources, entry.PreviewResource, len(manifest.Entries) == 1)
		entries = append(entries, entry)
	}
	return entries
}

func creationPosterResource(resources []map[string]any, requested string, usePackPoster bool) string {
	for _, resource := range resources {
		id := asString(resource["id"])
		mime := asString(resource["mime"])
		if id == "" || resource["type"] != "image" || (mime != "image/jpeg" && mime != "image/png" && mime != "image/webp") {
			continue
		}
		if (requested != "" && id == requested) || (requested == "" && usePackPoster && resource["role"] == "preview") {
			return id
		}
	}
	return ""
}

func creationAvailability(entry creationEntry, query creationQuery, root string) creationEntry {
	switch {
	case entry.DirectoryState == "conflict":
		entry.Availability = "integrity_conflict"
		entry.Reason = "同版本内容发生冲突或校验失败，请恢复已核对的版本。"
	case entry.SampleOnly && entry.SampleResource == "":
		entry.Availability = "unavailable"
		entry.Reason = "暂无可执行入口，可以使用已有底图。"
	case entry.SampleOnly:
		entry.Availability = "sample_only"
		entry.Reason = "仅供参考，暂无可执行的输入契约。"
	case !entry.Installed:
		entry.Availability = "not_installed"
		entry.Reason = "安装此版本后可应用。"
	case len(entry.Aspects) > 0 && query.Aspect != "" && !slices.Contains(entry.Aspects, query.Aspect):
		entry.Availability = "incompatible"
		entry.Reason = "不支持当前画幅。"
	case entry.Kind != "timeline_style" && query.Duration > 0 && ((entry.MinDuration > 0 && query.Duration < float64(entry.MinDuration)) ||
		(entry.MaxDuration > 0 && query.Duration > float64(entry.MaxDuration))):
		entry.Availability = "incompatible"
		entry.Reason = "不支持当前镜头时长。"
	case entry.Kind == "shot_template" && query.Style != "" && !creationSupportsStyle(entry, query.Style):
		entry.Availability = "incompatible"
		entry.Reason = "此镜头模板无法继承当前项目风格。"
	default:
		entry.Availability = "ready"
	}
	if entry.Availability != "ready" {
		return entry
	}
	entry.Missing = creationMissingRuntime(entry)
	if len(entry.Missing) > 0 {
		entry.Availability = "missing_dependency"
		entry.Reason = "补齐本机渲染依赖后可生成。"
		return entry
	}
	for _, input := range entry.Inputs {
		value := query.Inputs[input.ID]
		missing := value == nil || value == ""
		if input.Type == "file" && !missing && root != "" {
			path, err := workspaceFile(root, asString(value))
			missing = err != nil || !fileExists(path)
		}
		if input.Required && missing {
			entry.Missing = append(entry.Missing, input.Label)
		}
	}
	if len(entry.Missing) > 0 {
		entry.Availability = "missing_input"
		entry.Reason = "可以应用模板，生成前需补齐输入。"
	}
	return entry
}

func creationSupportsStyle(entry creationEntry, style string) bool {
	if slices.Contains(entry.Styles, style) {
		return true
	}
	if entry.PackID != builtinCreationPack || entry.Runtime != "remotion" || entry.LegacyTemplate != "timeline" {
		return false
	}
	switch style {
	case "opuscar-blueprint", "opuscar-swiss-motion", "opuscar-dark-keynote":
		return true
	default:
		return false
	}
}

func creationMissingRuntime(entry creationEntry) []string {
	if entry.Runtime == "" {
		return nil
	}
	if entry.Runtime != "remotion" && entry.Runtime != "browser-code" {
		return []string{entry.Runtime}
	}
	if entry.Runtime == "remotion" && entry.PackID != builtinCreationPack ||
		entry.Runtime == "browser-code" && !creationManagedBrowserEntry(entry) {
		return []string{"受管的镜头渲染入口"}
	}
	var missing []string
	for _, tool := range []string{"node", "npm", "ffmpeg"} {
		if _, err := toolPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}
	if findRemotionBrowser() == "" {
		missing = append(missing, "Chrome / Edge")
	}
	return missing
}

func creationLibraryList(in requestInput) (any, *himindjsonrpc.Error) {
	entries, warnings := creationCatalog(in.WorkspaceRoot)
	query := in.CreationQuery
	result := make([]creationEntry, 0, len(entries))
	hasLocatorPack := slices.ContainsFunc(entries, func(entry creationEntry) bool {
		return entry.PackID == "region-locator" && entry.ID == "region-locator" &&
			entry.DirectoryState != "conflict" && (!creationHasProjectSample(entry) || entry.creationRef == in.CreationAsset)
	})
	for _, entry := range entries {
		if entry.ID == "anqing-178-years" && entry.PackID == "terrain-route-camera" {
			continue
		}
		if creationHasProjectSample(entry) {
			if entry.creationRef != in.CreationAsset {
				continue
			}
			entry.SampleResource = ""
			entry.SampleMIME = ""
			entry.PreviewResource = ""
		}
		if hasLocatorPack && entry.PackID == builtinCreationPack && entry.ID == "region-locator" {
			continue
		}
		if query.Task != "" && !slices.Contains(entry.Tasks, query.Task) {
			continue
		}
		result = append(result, creationAvailability(entry, query, in.WorkspaceRoot))
	}
	if query.Task != "" {
		sort.SliceStable(result, func(i, j int) bool {
			rank := map[string]int{"ready": 0, "missing_input": 1, "not_installed": 2, "missing_dependency": 3, "sample_only": 4, "incompatible": 5, "integrity_conflict": 6, "unavailable": 7}
			return rank[result[i].Availability] < rank[result[j].Availability]
		})
	}
	return map[string]any{"entries": result, "warnings": warnings}, nil
}

// Previously delivered packs can resolve saved references even though their
// project-specific demonstration assets are no longer discoverable here.
func creationHasProjectSample(entry creationEntry) bool {
	switch entry.PackID {
	case "region-locator":
		return entry.Version == "1.0.0"
	case "terrain-route-camera":
		return entry.Version == "1.0.0" || entry.Version == "1.1.0" || entry.Version == "1.1.1"
	default:
		return false
	}
}

func validCreationDigest(value string) bool {
	data, err := hex.DecodeString(value)
	return err == nil && len(data) == sha256.Size && strings.ToLower(value) == value
}

func creationManagedBrowserEntry(entry creationEntry) bool {
	supported := entry.PackID == "terrain-route-camera" ||
		(entry.PackID == "region-locator" && entry.ID == "region-locator")
	return supported && entry.RenderResource == "template" &&
		entry.Permissions["filesystem"] == "workspace" && asMap(entry.Permissions["network"])["mode"] == "none"
}

func exactCreationEntry(root string, ref creationRef) (creationEntry, error) {
	entries := creationBuiltins()
	if ref.PackID != builtinCreationPack && ref.PackID != opuscarCreationPack && ref.PackID != yiluTimelinePack {
		entries, _ = creationCatalog(root)
	}
	for _, entry := range entries {
		if entry.creationRef == ref {
			return entry, nil
		}
	}
	return creationEntry{}, fmt.Errorf("缺少原资产 %s / %s@%s（%s）。请从创作库安装此版本后重试", ref.ID, ref.PackID, ref.Version, ref.ContentSHA256)
}

func creationHostRef(root string, ref creationRef) map[string]any {
	return map[string]any{"workspace_root": root, "pack_id": ref.PackID, "version": ref.Version, "content_sha256": ref.ContentSHA256}
}

func creationLibrarySample(in requestInput) (any, *himindjsonrpc.Error) {
	entry, err := exactCreationEntry(in.WorkspaceRoot, in.CreationAsset)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	resource, mime, extension := entry.SampleResource, entry.SampleMIME, ".mp4"
	if in.Action == "poster" {
		resource, mime, extension = entry.PreviewResource, "image/webp", ".webp"
	}
	if creationHasProjectSample(entry) || resource == "" || entry.DirectoryState == "conflict" {
		return nil, himindjsonrpc.InvalidParams("当前条目没有可读取的效果预览")
	}
	if entry.DirectoryState == "builtin" {
		content, err := builtinCreationPreviews.ReadFile(builtinCreationPreviewPath(entry.ID, extension))
		if err != nil {
			return nil, himindjsonrpc.InternalError("内置效果预览缺失")
		}
		return map[string]any{"base64": base64.StdEncoding.EncodeToString(content), "mime": mime, "asset": entry.creationRef}, nil
	}
	input := creationHostRef(in.WorkspaceRoot, entry.creationRef)
	input["resource_id"] = resource
	result, err := invokeHostCapability("asset.pack.read", input)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if in.Action == "poster" {
		mime = asString(asMap(result["resource"])["mime"])
		if mime != "image/jpeg" && mime != "image/png" && mime != "image/webp" {
			return nil, himindjsonrpc.InternalError("效果预览图片格式不受支持")
		}
	}
	return map[string]any{"base64": result["base64"], "mime": mime, "asset": entry.creationRef}, nil
}

func builtinCreationPreviewPath(id, extension string) string {
	return "catalog/creation-previews/" + id + extension
}
