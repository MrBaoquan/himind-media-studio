package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

func resolveArchiveInput(in input) (input, error) {
	if in.ContextStep == "" && in.IdeasStep == "" {
		return in, nil
	}
	steps, _ := in.WorkflowContext["steps"].(map[string]any)
	if in.ContextStep != "" {
		out, _ := steps[in.ContextStep].(map[string]any)
		snapshot, _ := out["context"].(map[string]any)
		id, _ := snapshot["id"].(string)
		if id == "" {
			id = in.ContextID
			if id == "" {
				return in, errors.New("上游未返回灵感输入快照；分段生成需提供原context_id")
			}
		}
		if in.ContextID != "" && in.ContextID != id {
			return in, errors.New("归档快照与上游不一致")
		}
		in.ContextID = id
	}
	if in.IdeasStep != "" {
		out, _ := steps[in.IdeasStep].(map[string]any)
		if _, ok := out["ideas"]; !ok {
			return in, errors.New("上游未返回结构化灵感候选")
		}
		data, err := json.Marshal(out)
		if err != nil {
			return in, err
		}
		var generated struct {
			Ideas     []Idea `json:"ideas"`
			Summary   string `json:"summary"`
			ContextID string `json:"context_id"`
		}
		if err = json.Unmarshal(data, &generated); err != nil {
			return in, fmt.Errorf("灵感结果格式无效：%w", err)
		}
		if generated.ContextID != "" && generated.ContextID != in.ContextID {
			return in, errors.New("AI结果引用了不同的输入快照")
		}
		in.Ideas, in.Summary = generated.Ideas, generated.Summary
		in.GeneratedBy = map[string]string{"provider": "himind.ai-service"}
		for _, key := range []string{"model", "service_id"} {
			if value, ok := out[key].(string); ok {
				in.GeneratedBy[key] = value
			}
		}
	}
	return in, nil
}

func boundedText(text string, min, max int) bool {
	n := len([]rune(strings.TrimSpace(text)))
	return n >= min && n <= max
}

func validateIdeas(snapshot ContextSnapshot, ideas []Idea) ([]Idea, error) {
	if len(ideas) > snapshot.Profile.DailyLimit {
		return nil, errors.New("灵感数量超过创作配置的每日上限")
	}
	items := map[string]SourceItem{}
	assets := map[string]bool{}
	for _, item := range snapshot.Items {
		items[item.ID] = item
		if len(item.MediaRef) > 0 {
			assets[digest(item.MediaRef)] = true
		}
	}
	result := make([]Idea, 0, len(ideas))
	seen := map[string]bool{}
	for _, raw := range ideas {
		idea := raw
		if !boundedText(idea.Title, 1, 100) || !boundedText(idea.Angle, 1, 1000) || !boundedText(idea.WhyNow, 1, 1000) || !boundedText(idea.WhyRelevant, 1, 1000) {
			return nil, errors.New("每条灵感需有标题、切入角度、时机及账号关联说明，且不得超长")
		}
		if err := validateProfile(CreatorProfile{ID: snapshot.Profile.ID, Name: "check", Positioning: "check", CreativePath: idea.CreativePath, DurationSeconds: idea.DurationSeconds, DailyLimit: 1}); err != nil {
			return nil, err
		}
		if len(idea.SourceRefs) == 0 || len(idea.SourceRefs) > 12 {
			return nil, errors.New("每条灵感需引用1–12条真实输入来源")
		}
		refs := map[string]bool{}
		for _, id := range idea.SourceRefs {
			if _, ok := items[id]; !ok {
				return nil, fmt.Errorf("灵感引用了快照之外的来源：%s", id)
			}
			if refs[id] {
				return nil, errors.New("来源引用不能重复")
			}
			refs[id] = true
		}
		music := map[string]bool{}
		for _, id := range idea.MusicRefs {
			item, ok := items[id]
			if !ok || item.Kind != "music" || music[id] {
				return nil, errors.New("音乐引用必须来自输入中的音乐条目且不能重复")
			}
			music[id] = true
		}
		if len(idea.CopyCandidates) < 2 || len(idea.CopyCandidates) > 3 {
			return nil, errors.New("每条灵感需提供2–3组主副标题")
		}
		copyIDs, copies := map[string]bool{}, map[string]bool{}
		for _, copy := range idea.CopyCandidates {
			if err := validateID(copy.ID); err != nil {
				return nil, err
			}
			if !boundedText(copy.Main, 1, 60) || !boundedText(copy.Sub, 1, 120) || copyIDs[copy.ID] || copies[copy.Main+"\x00"+copy.Sub] {
				return nil, errors.New("主副标题需填写完整、候选标识唯一且内容不同")
			}
			copyIDs[copy.ID], copies[copy.Main+"\x00"+copy.Sub] = true, true
		}
		if len(idea.AssetRefs) > 20 || len(idea.AssetQueries) > 10 || len(idea.MusicRefs) > 5 || len(idea.Claims) > 20 || len(idea.Uncertainties) > 20 {
			return nil, errors.New("候选素材、查询或事实线索过多")
		}
		for _, asset := range idea.AssetRefs {
			if !assets[digest(asset)] {
				return nil, errors.New("素材引用不在输入快照中；未找到素材时应填写检索词")
			}
		}
		for _, query := range idea.AssetQueries {
			if !boundedText(query, 1, 200) {
				return nil, errors.New("素材检索词需为1–200字")
			}
		}
		claimIDs := map[string]bool{}
		for _, claim := range idea.Claims {
			if validateID(claim.ID) != nil || claimIDs[claim.ID] || !boundedText(claim.Text, 1, 1000) || len(claim.EvidenceRefs) == 0 {
				return nil, errors.New("事实线索需有唯一标识、文字及来源引用")
			}
			claimIDs[claim.ID] = true
			for _, id := range claim.EvidenceRefs {
				if !refs[id] {
					return nil, errors.New("事实线索只能引用本灵感采用的真实来源")
				}
			}
		}
		for _, uncertainty := range idea.Uncertainties {
			if !boundedText(uncertainty, 1, 1000) {
				return nil, errors.New("待核实说明需为1–1000字")
			}
		}
		if len(idea.MusicRefs) == 0 {
			idea.Uncertainties = append(idea.Uncertainties, "尚未选择可制作的BGM；音乐发现不代表已取得音频或使用授权。")
		}
		for _, id := range idea.SourceRefs {
			if items[id].PublishedAt == "" {
				idea.Uncertainties = append(idea.Uncertainties, "来源“"+items[id].Title+"”发布时间未知，不能据采集时间宣称最新。")
			}
		}
		canonicalRefs := append([]string{}, idea.SourceRefs...)
		sort.Strings(canonicalRefs)
		idea.ID = stableID("idea", []any{snapshot.Profile.ID, strings.ToLower(strings.TrimSpace(idea.Title)), canonicalRefs})
		if seen[idea.ID] {
			return nil, errors.New("同一批灵感存在重复选题")
		}
		seen[idea.ID] = true
		idea.ProfileID, idea.ContextID, idea.Revision, idea.CreatedAt = snapshot.Profile.ID, snapshot.ID, 0, ""
		result = append(result, idea)
	}
	return result, nil
}

func archiveDigest(ctx context.Context, s *store, raw input) (any, error) {
	in, err := resolveArchiveInput(raw)
	if err != nil {
		return nil, err
	}
	var snapshot ContextSnapshot
	if err = s.get("context", in.ContextID, &snapshot); err != nil {
		return nil, errors.New("归档需要已保存的输入快照")
	}
	if in.ProfileID != "" && in.ProfileID != snapshot.Profile.ID {
		return nil, errors.New("创作配置与输入快照不一致")
	}
	if !boundedText(in.Summary, 1, 2000) {
		return nil, errors.New("请提供不超过2000字的本期说明")
	}
	ideas, err := validateIdeas(snapshot, in.Ideas)
	if err != nil {
		return nil, err
	}
	requestID := stableID("archive", []any{snapshot.ID, ideas, in.Summary, in.GeneratedBy})
	var result DailyDigest
	reused := false
	err = s.writeTransaction(ctx, func(conn *sql.Conn) error {
		var previous IdeaVersion
		if err := readRecord(ctx, conn, "archive_request", requestID, 0, &previous); err == nil {
			reused = true
			return readRecord(ctx, conn, "digest", previous.ID, previous.Revision, &result)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		result = DailyDigest{Schema: schemaVersion, ID: stableID("digest", []string{snapshot.Profile.ID, snapshot.ReportDate}), ProfileID: snapshot.Profile.ID, ReportDate: snapshot.ReportDate, ContextID: snapshot.ID, IdeaIDs: []string{}, Ideas: []IdeaVersion{}, Summary: in.Summary, GeneratedBy: in.GeneratedBy, CreatedAt: nowUTC()}
		if snapshot.Scope == "focused" {
			result.Scope = "focused"
			result.ID = stableID("digest", []string{snapshot.Profile.ID, snapshot.ID, "focused"})
		}
		for _, candidate := range ideas {
			idea := candidate
			_, err := putRevision(ctx, conn, "idea", idea.ID, func(revision int) any { idea.Revision, idea.CreatedAt = revision, result.CreatedAt; return idea })
			if err != nil {
				return err
			}
			result.IdeaIDs = append(result.IdeaIDs, idea.ID)
			result.Ideas = append(result.Ideas, IdeaVersion{ID: idea.ID, Revision: idea.Revision})
		}
		if _, err := putRevision(ctx, conn, "digest", result.ID, func(revision int) any { result.Revision = revision; return result }); err != nil {
			return err
		}
		_, err := putRevision(ctx, conn, "archive_request", requestID, func(int) any { return IdeaVersion{ID: result.ID, Revision: result.Revision} })
		return err
	})
	if err != nil {
		return nil, err
	}
	artifact, err := s.artifact(fmt.Sprintf("%s-r%d", result.ID, result.Revision), "media_inspiration_digest", result)
	if err != nil {
		return nil, err
	}
	artifact["artifact_id"] = "media-inspiration-digest"
	return map[string]any{"digest": result, "reused": reused, "artifacts": []any{artifact}}, nil
}

func listDigests(s *store, in input) (any, error) {
	rows, err := s.listRevisions("digest")
	if err != nil {
		return nil, err
	}
	digests, err := decodeRows[DailyDigest](rows)
	if err != nil {
		return nil, err
	}
	result := []DailyDigest{}
	for _, item := range digests {
		if item.Scope == "focused" {
			continue
		}
		if in.ProfileID != "" && item.ProfileID != in.ProfileID {
			continue
		}
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].ReportDate != result[j].ReportDate {
			return result[i].ReportDate > result[j].ReportDate
		}
		if result[i].ID == result[j].ID {
			return result[i].Revision > result[j].Revision
		}
		return result[i].CreatedAt > result[j].CreatedAt
	})
	limit := in.Limit
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return map[string]any{"digests": result}, nil
}

func getDigest(s *store, in input) (any, error) {
	var item DailyDigest
	if err := readRecord(context.Background(), s.db, "digest", in.ID, in.Revision, &item); err != nil {
		return nil, errors.New("未找到该期灵感")
	}
	if in.ProfileID != "" && item.ProfileID != in.ProfileID {
		return nil, errors.New("该期灵感不属于当前创作配置")
	}
	ideas := []any{}
	for _, version := range item.Ideas {
		idea, err := getIdea(s, input{IdeaID: version.ID, IdeaRevision: version.Revision, ProfileID: item.ProfileID})
		if err != nil {
			return nil, err
		}
		ideas = append(ideas, idea)
	}
	var snapshot ContextSnapshot
	if err := s.get("context", item.ContextID, &snapshot); err != nil {
		return nil, err
	}
	return map[string]any{"digest": item, "ideas": ideas, "context": snapshot}, nil
}

func getIdea(s *store, in input) (any, error) {
	var idea Idea
	if err := readRecord(context.Background(), s.db, "idea", in.IdeaID, in.IdeaRevision, &idea); err != nil {
		return nil, errors.New("未找到该版本灵感")
	}
	if in.ProfileID != "" && in.ProfileID != idea.ProfileID {
		return nil, errors.New("灵感不属于当前创作配置")
	}
	feedback := IdeaFeedback{IdeaID: idea.ID, ProfileID: idea.ProfileID, State: "neutral"}
	if err := s.get("feedback", idea.ID, &feedback); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	adoptions, err := adoptionRows(s, idea.ProfileID, idea.ID)
	if err != nil {
		return nil, err
	}
	var snapshot ContextSnapshot
	if err = s.get("context", idea.ContextID, &snapshot); err != nil {
		return nil, err
	}
	refs := map[string]bool{}
	for _, id := range append(append([]string{}, idea.SourceRefs...), idea.MusicRefs...) {
		refs[id] = true
	}
	sources := []SourceItem{}
	for _, item := range snapshot.Items {
		if refs[item.ID] {
			sources = append(sources, item)
		}
	}
	return map[string]any{"idea": idea, "feedback": feedback, "adoptions": adoptions, "sources": sources, "source_results": snapshot.SourceResults}, nil
}

func listIdeas(s *store, in input) (any, error) {
	rows, err := s.list("idea", 2000)
	if err != nil {
		return nil, err
	}
	items, err := decodeRows[Idea](rows)
	if err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit < 1 || limit > 200 {
		limit = 100
	}
	result := []any{}
	for _, item := range items {
		if in.ProfileID != "" && item.ProfileID != in.ProfileID {
			continue
		}
		var feedback IdeaFeedback
		if err = s.get("feedback", item.ID, &feedback); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if in.Feedback != "" && feedback.State != in.Feedback {
			continue
		}
		view, err := getIdea(s, input{IdeaID: item.ID, ProfileID: in.ProfileID})
		if err != nil {
			return nil, err
		}
		result = append(result, view)
		if len(result) >= limit {
			break
		}
	}
	return map[string]any{"ideas": result}, nil
}

func setFeedback(s *store, in input) (any, error) {
	var idea Idea
	if err := s.get("idea", in.IdeaID, &idea); err != nil {
		return nil, errors.New("未找到灵感")
	}
	if in.ProfileID != "" && in.ProfileID != idea.ProfileID {
		return nil, errors.New("灵感不属于当前创作配置")
	}
	switch in.Feedback {
	case "neutral", "saved", "ignored":
	default:
		return nil, errors.New("反馈需为neutral、saved或ignored")
	}
	feedback := IdeaFeedback{IdeaID: idea.ID, ProfileID: idea.ProfileID, State: in.Feedback, UpdatedAt: nowUTC()}
	_, err := s.put("feedback", idea.ID, feedback)
	return map[string]any{"feedback": feedback}, err
}

func seedForIdea(idea Idea, snapshot ContextSnapshot, copyID string) (map[string]any, error) {
	var selected *CopyCandidate
	for index := range idea.CopyCandidates {
		if idea.CopyCandidates[index].ID == copyID {
			selected = &idea.CopyCandidates[index]
			break
		}
	}
	if selected == nil {
		return nil, errors.New("请选择该版本中存在的文字候选")
	}
	items := map[string]SourceItem{}
	for _, item := range snapshot.Items {
		items[item.ID] = item
	}
	sources, music := []SourceItem{}, []SourceItem{}
	for _, id := range idea.SourceRefs {
		item, ok := items[id]
		if !ok {
			return nil, errors.New("原始来源已缺失")
		}
		sources = append(sources, item)
	}
	for _, id := range idea.MusicRefs {
		item, ok := items[id]
		if !ok || item.Kind != "music" {
			return nil, errors.New("原始音乐来源已缺失")
		}
		music = append(music, item)
	}
	seed := map[string]any{"schema": "himind.media.idea-seed.v1", "idea_id": idea.ID, "idea_revision": idea.Revision, "profile_id": idea.ProfileID, "context_id": idea.ContextID, "title": idea.Title, "angle": idea.Angle, "creative_path": idea.CreativePath, "duration_seconds": idea.DurationSeconds, "tone": snapshot.Profile.Tone, "brand_ref": snapshot.Profile.BrandRef, "sources": sources, "music_refs": music, "asset_queries": idea.AssetQueries, "asset_refs": idea.AssetRefs, "copy_candidates": idea.CopyCandidates, "selected_copy": selected, "claims": idea.Claims, "uncertainties": idea.Uncertainties, "visual_intent": strings.Join(idea.AssetQueries, "；")}
	// Canonical map values match the target plugin's JSON-decoded payload hash.
	data, err := json.Marshal(seed)
	if err != nil {
		return nil, err
	}
	var canonical map[string]any
	err = json.Unmarshal(data, &canonical)
	return canonical, err
}

func prepareAdoption(ctx context.Context, s *store, in input) (any, error) {
	if in.IdeaRevision < 1 {
		return nil, errors.New("采用需明确idea_revision，避免采用已变化的文字")
	}
	var result Adoption
	err := s.writeTransaction(ctx, func(conn *sql.Conn) error {
		var idea Idea
		if err := readRecord(ctx, conn, "idea", in.IdeaID, in.IdeaRevision, &idea); err != nil {
			return errors.New("未找到该版本灵感")
		}
		if in.ProfileID != "" && in.ProfileID != idea.ProfileID {
			return errors.New("灵感不属于当前创作配置")
		}
		id := stableID("adoption", []any{idea.ProfileID, idea.ID, idea.Revision, in.CopyID})
		if err := readRecord(ctx, conn, "adoption", id, 0, &result); err == nil {
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var snapshot ContextSnapshot
		if err := readRecord(ctx, conn, "context", idea.ContextID, 0, &snapshot); err != nil {
			return err
		}
		seed, err := seedForIdea(idea, snapshot, in.CopyID)
		if err != nil {
			return err
		}
		result = Adoption{ID: id, IdeaID: idea.ID, IdeaRevision: idea.Revision, ProfileID: idea.ProfileID, CopyID: in.CopyID, State: "prepared", Seed: seed, PayloadSHA256: digest(seed), CreatedAt: nowUTC()}
		_, err = putRevision(ctx, conn, "adoption", id, func(int) any { return result })
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"adoption": result, "adoption_id": result.ID, "idea_seed": result.Seed, "payload_sha256": result.PayloadSHA256, "target_capability": "media.workbench.creative.import-seed"}, nil
}

func completeAdoption(ctx context.Context, s *store, in input) (any, error) {
	var result Adoption
	err := s.writeTransaction(ctx, func(conn *sql.Conn) error {
		if err := readRecord(ctx, conn, "adoption", in.AdoptionID, 0, &result); err != nil {
			return errors.New("未找到待完成的采用请求")
		}
		hash := sha256.Sum256([]byte(result.ID))
		expected := "creative-" + new(big.Int).SetBytes(hash[:16]).String()
		data, err := json.Marshal(in.Receipt)
		if err != nil {
			return err
		}
		var receipt struct {
			AdoptionID       string `json:"adoption_id"`
			CreativeID       string `json:"creative_id"`
			CreativeRevision int    `json:"creative_revision"`
			PayloadSHA256    string `json:"payload_sha256"`
		}
		if err = json.Unmarshal(data, &receipt); err != nil {
			return err
		}
		if receipt.AdoptionID != result.ID || receipt.CreativeID != expected || receipt.PayloadSHA256 != result.PayloadSHA256 || receipt.CreativeRevision < 1 {
			return errors.New("创作台回执不匹配；保留采用请求，可按原交接包重试")
		}
		if result.State == "completed" {
			return nil
		}
		result.State, result.CreativeID, result.CompletedAt = "completed", receipt.CreativeID, nowUTC()
		result.Receipt = map[string]any{"adoption_id": receipt.AdoptionID, "creative_id": receipt.CreativeID, "creative_revision": receipt.CreativeRevision, "payload_sha256": receipt.PayloadSHA256}
		_, err = putRevision(ctx, conn, "adoption", result.ID, func(int) any { return result })
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"adoption": result}, nil
}

func adoptionRows(s *store, profileID, ideaID string) ([]Adoption, error) {
	rows, err := s.list("adoption", 2000)
	if err != nil {
		return nil, err
	}
	items, err := decodeRows[Adoption](rows)
	if err != nil {
		return nil, err
	}
	result := []Adoption{}
	for _, item := range items {
		if profileID != "" && item.ProfileID != profileID {
			continue
		}
		if ideaID != "" && item.IdeaID != ideaID {
			continue
		}
		result = append(result, item)
	}
	return result, nil
}

func listAdoptions(s *store, in input) (any, error) {
	items, err := adoptionRows(s, in.ProfileID, in.IdeaID)
	return map[string]any{"adoptions": items}, err
}
