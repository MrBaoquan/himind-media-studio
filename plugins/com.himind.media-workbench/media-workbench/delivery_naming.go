package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// The display metadata never replaces a stable file ID or changes a media path.
type deliveryNaming struct {
	Work    string `json:"work_title"`
	Edition string `json:"edition_name,omitempty"`
}

var technicalVideoName = regexp.MustCompile(`(?i)^(video-artifact|artifact|render|video|delivery|edition|finished|timeline|draft|job|account-grade)[-_](?:.*[-_])?[a-z0-9]{6,}$`)
var projectDateSuffix = regexp.MustCompile(`^(.+?[^0-9])((?:19|20)[0-9]{2})?([01][0-9][0-3][0-9])$`)
var reservedFile = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|com[1-9¹²³]|lpt[1-9¹²³]) *(?:\.|$)`)

func validNamePart(s string, limit int) bool {
	return s != "" && strings.TrimSpace(s) == s && !strings.HasPrefix(s, ".") && !strings.HasSuffix(s, ".") &&
		utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, unicode.IsControl) < 0 && !strings.ContainsAny(s, `\/:*?"<>|`) && !reservedFile.MatchString(s)
}

func validatedNaming(n deliveryNaming) (deliveryNaming, error) {
	n.Work = strings.TrimSpace(n.Work)
	n.Edition = strings.TrimSpace(n.Edition)
	if !validNamePart(n.Work, 50) || strings.HasSuffix(strings.ToLower(n.Work), ".mp4") {
		return n, fmt.Errorf("作品名需为 1 到 50 个有效字符，请去掉文件扩展名和路径符号")
	}
	if n.Edition != "" && !validNamePart(n.Edition, 24) {
		return n, fmt.Errorf("版本名最多 24 个字符，请去掉路径符号")
	}
	return n, nil
}

func projectWorkTitle(name string) string {
	name = strings.TrimSpace(name)
	if parts := projectDateSuffix.FindStringSubmatch(name); parts != nil {
		year := firstNonEmpty(parts[2], "2000")
		if _, err := time.Parse("20060102", year+parts[3]); err == nil {
			if title := strings.TrimRight(parts[1], " -_·."); title != "" {
				name = title
			}
		}
	}
	name = strings.Trim(name, ". ")
	if name == "" {
		return "成片"
	}
	name = strings.TrimSuffix(safeDeliveryFilename(name), ".mp4")
	if r := []rune(name); len(r) > 50 {
		name = strings.TrimRight(string(r[:50]), " .")
	}
	if !validNamePart(name, 50) {
		return "成片"
	}
	return name
}

func isNamedVideo(v artifact) bool {
	return strings.HasPrefix(v.Kind, "video/") && v.Role != "source" && !strings.HasPrefix(strings.ToLower(v.Renderer), "source")
}

func suggestedNaming(work string, v artifact) deliveryNaming {
	if v.Naming != nil {
		if n, err := validatedNaming(*v.Naming); err == nil {
			return n
		}
	}
	n := deliveryNaming{Work: work}
	title := strings.TrimSpace(v.Title)
	if strings.HasSuffix(strings.ToLower(title), ".mp4") {
		title = title[:len(title)-4]
	}
	if title == "" || title == v.ID || technicalVideoName.MatchString(title) || strings.HasPrefix(v.Renderer, "account-grade/") {
		return n
	}
	if v.Renderer == "external-finish" {
		for _, prefix := range []string{work + "-", work + " · ", work + "_"} {
			if strings.HasPrefix(title, prefix) {
				n.Edition = strings.TrimSpace(strings.TrimPrefix(title, prefix))
				break
			}
		}
		if n.Edition == "" && title != work && !strings.HasPrefix(title, work) && !strings.HasSuffix(strings.ToLower(v.Title), ".mp4") {
			n.Edition = title
		}
	} else if validNamePart(title, 50) && title != "成片" && title != "视频" && projectWorkTitle(title) != work {
		n.Work = title
	}
	if result, err := validatedNaming(n); err == nil {
		return result
	}
	return deliveryNaming{Work: work}
}

func (n deliveryNaming) label() string {
	if n.Edition == "" {
		return n.Work
	}
	return n.Work + " · " + n.Edition
}

// Items arrive newest first. Number only otherwise identical versions, oldest first.
func labelDeliveries(root, projectID string, items []artifact) {
	if len(items) == 0 {
		return
	}
	p, err := loadProject(root, projectID)
	if err != nil {
		return
	}
	work := projectWorkTitle(p.Name)
	seen := map[string]int{}
	for i := len(items) - 1; i >= 0; i-- {
		v := &items[i]
		if !isNamedVideo(*v) {
			continue
		}
		n := suggestedNaming(work, *v)
		v.ResolvedNaming = &n
		label := n.label()
		if n.Edition == "" && v.Lineage != nil && v.Lineage.TimelineRevision > 0 {
			label += fmt.Sprintf(" · 第%d版", v.Lineage.TimelineRevision)
		}
		switch {
		case strings.HasPrefix(v.Renderer, "account-grade/"):
			label += " · 已调色"
		case v.Renderer == "external-finish" && n.Edition == "":
			label += " · 后期版"
		case v.RenderDraftJob != "":
			label += " · 工作稿"
		}
		seen[label]++
		v.DisplayName = label
		if seen[label] > 1 {
			v.DisplayName += fmt.Sprintf("（%d）", seen[label])
		}
	}
}

func renameDelivery(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil || !idPattern.MatchString(in.ProjectID) || !idPattern.MatchString(in.ArtifactID) || in.Naming == nil || !validAtelierSHA256(in.SHA256) {
		return nil, himindjsonrpc.InvalidParams("请先选择项目中的成片")
	}
	n, err := validatedNaming(*in.Naming)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	v, _, err := findArtifactRecord(root, in.ProjectID, in.ArtifactID)
	if err != nil || !isNamedVideo(v) || !v.Ready {
		return nil, himindjsonrpc.InvalidParams("所选成片不可用")
	}
	unlock, err := acquireFilePathLock(v.Path+".publication.lock", 5*time.Second)
	if err != nil {
		return nil, himindjsonrpc.InternalError("正在保存成片，请稍后再试")
	}
	defer unlock()
	latest, path, err := findArtifactRecord(root, in.ProjectID, in.ArtifactID)
	if err != nil || !isNamedVideo(latest) || !sameArtifactFile(v.Path, latest.Path) || latest.SHA256 != in.SHA256 || verifyArtifactDigest(latest.Path, in.SHA256) != nil {
		return nil, himindjsonrpc.InvalidParams("成片发生变化，请刷新后再命名")
	}
	latest.Naming = &n
	if err = writeArtifactRecord(path, latest); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "renamed", "artifact_id": latest.ID, "naming": n}, nil
}

func validNamingPattern(s string) bool {
	return s == "" || s == "title" || s == "title_edition" || s == "title_date"
}
func deliveryPattern(root string, p project) string {
	profile, parent := activeEditingProfile(root, p)
	if parent != "" {
		if a, err := readCreationAccount(parent); err == nil && a.NamingPattern != "" && validNamingPattern(a.NamingPattern) {
			return a.NamingPattern
		}
		if profile != nil && validNamingPattern(profile.Defaults.NamingPattern) {
			return profile.Defaults.NamingPattern
		}
	}
	return ""
}

func outputBase(root string, p project, batch deliveryBatch) (string, error) {
	if batch.Filename != "" {
		s := strings.TrimSpace(batch.Filename)
		if strings.HasSuffix(strings.ToLower(s), ".mp4") {
			s = s[:len(s)-4]
		}
		if !validNamePart(s, 80) || strings.HasSuffix(strings.ToLower(s), ".mp4") {
			return "", fmt.Errorf("文件名需为 1 到 80 个有效字符，不能包含路径或保留设备名")
		}
		return s, nil
	}
	n := deliveryNaming{Work: projectWorkTitle(p.Name)}
	if batch.Naming != nil {
		var err error
		if n, err = validatedNaming(*batch.Naming); err != nil {
			return "", err
		}
	}
	switch deliveryPattern(root, p) {
	case "title_date":
		if !deliveryBatchIDPattern.MatchString(batch.ID) {
			return "", fmt.Errorf("导出批次无效")
		}
		return n.Work + "-" + strings.ReplaceAll(batch.ID[:10], "-", ""), nil
	case "title_edition":
		if n.Edition != "" {
			return n.Work + "-" + n.Edition, nil
		}
	}
	return n.Work, nil
}

func coverFile(base string, i int, ext string) string {
	prefix := base + "-封面"
	if base == "成片" {
		prefix = "封面"
	}
	if i > 0 {
		prefix += fmt.Sprintf("-%d", i+1)
	}
	return prefix + ext
}

func validDeliveryFile(name string) bool {
	if !validNamePart(name, 110) {
		return false
	}
	switch filepath.Ext(name) {
	case ".mp4":
		return true
	case ".png", ".jpg", ".jpeg":
		return coverOutputPattern.MatchString(name)
	}
	return false
}

var coverOutputPattern = regexp.MustCompile(`^(?:.+-)?封面(?:-[0-9]+)?\.(?:png|jpg|jpeg)$`)

// Choose one free stem for the whole pair. On a retry the committed receipt wins.
func availableDeliveryBase(dir, base string, previous projectDeliveryReceipt, batch deliveryBatch) (string, error) {
	if batch.ID == previous.BatchID {
		for file := range previous.Files {
			if strings.HasSuffix(file, ".mp4") {
				return strings.TrimSuffix(file, ".mp4"), nil
			}
		}
	}
	used := map[string]bool{}
	dirs := []string{dir}
	if batch.KeepVersion && base != "成片" {
		history := filepath.Dir(dir)
		dirs = append(dirs, filepath.Dir(history))
		siblings, err := os.ReadDir(history)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		for _, entry := range siblings {
			if entry.IsDir() && entry.Name() != filepath.Base(dir) && !strings.HasPrefix(entry.Name(), ".") {
				dirs = append(dirs, filepath.Join(history, entry.Name()))
			}
		}
	}
	for _, folder := range dirs {
		entries, err := os.ReadDir(folder)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		for _, entry := range entries {
			file := entry.Name()
			if previous.Files[file] != "" {
				continue
			}
			lower := strings.ToLower(file)
			switch filepath.Ext(lower) {
			case ".mp4":
				used[strings.TrimSuffix(lower, ".mp4")] = true
			case ".jpg", ".png", ".jpeg":
				if coverOutputPattern.MatchString(lower) {
					i := strings.LastIndex(lower, "-封面")
					if i >= 0 {
						used[lower[:i]] = true
					} else {
						used["成片"] = true
					}
				}
			}
		}
	}
	for i := 1; i <= 9999; i++ {
		name := base
		if i > 1 {
			name += fmt.Sprintf("-%02d", i)
		}
		if !used[strings.ToLower(name)] {
			return name, nil
		}
	}
	return "", fmt.Errorf("同名文件过多，请修改导出名称")
}

// Non-batch callers may deliver directly to a user folder. Reserve the same
// stem for video and every cover, reusing only byte-identical files.
func externalPairName(dir, filename, videoHash string, covers []coverOutput) (string, error) {
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	matches := func(name, digest string) bool {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		return os.IsNotExist(err) || (err == nil && info.Mode().IsRegular() && digest != "" && verifyArtifactDigest(path, digest) == nil)
	}
	for i := 1; i <= 100; i++ {
		base := stem
		if i > 1 {
			base += fmt.Sprintf("-%02d", i)
		}
		if !matches(base+ext, videoHash) {
			continue
		}
		ok := true
		for j, cover := range covers {
			suffix := strings.ToLower(filepath.Ext(cover.Path))
			if suffix == "" {
				suffix = ".png"
			}
			if !matches(coverFile(base, j, suffix), cover.SHA256) {
				ok = false
				break
			}
		}
		if ok {
			return base + ext, nil
		}
	}
	return "", fmt.Errorf("目录中的同名文件过多，请换一个成片名")
}
