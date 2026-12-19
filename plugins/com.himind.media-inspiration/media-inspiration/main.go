package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"himind-plugin/media-inspiration/internal/douyinreview"
	"himind-plugin/media-inspiration/internal/himindjsonrpc"
)

type input struct {
	Query           string            `json:"query,omitempty"`
	SampleStep      string            `json:"sample_step,omitempty"`
	Saved           bool              `json:"saved,omitempty"`
	Mode            string            `json:"mode,omitempty"`
	ItemIDs         []string          `json:"item_ids,omitempty"`
	WorkspaceRoot   string            `json:"workspace_root"`
	ProfileID       string            `json:"profile_id,omitempty"`
	SourceID        string            `json:"source_id,omitempty"`
	Preset          string            `json:"preset,omitempty"`
	Kind            string            `json:"kind,omitempty"`
	ID              string            `json:"id,omitempty"`
	Limit           int               `json:"limit,omitempty"`
	ReportDate      string            `json:"report_date,omitempty"`
	Refresh         bool              `json:"refresh,omitempty"`
	Profile         *CreatorProfile   `json:"profile,omitempty"`
	Source          *Source           `json:"source,omitempty"`
	Subscription    *Subscription     `json:"subscription,omitempty"`
	Item            *SourceItem       `json:"item,omitempty"`
	ContextID       string            `json:"context_id,omitempty"`
	Ideas           []Idea            `json:"ideas,omitempty"`
	Summary         string            `json:"summary,omitempty"`
	GeneratedBy     map[string]string `json:"generated_by,omitempty"`
	IdeaID          string            `json:"idea_id,omitempty"`
	IdeaRevision    int               `json:"idea_revision,omitempty"`
	Revision        int               `json:"revision,omitempty"`
	AdoptionID      string            `json:"adoption_id,omitempty"`
	ContextStep     string            `json:"context_step,omitempty"`
	IdeasStep       string            `json:"ideas_step,omitempty"`
	CopyID          string            `json:"copy_id,omitempty"`
	Feedback        string            `json:"feedback,omitempty"`
	Receipt         map[string]any    `json:"receipt,omitempty"`
	MediaInput      map[string]any    `json:"media_input,omitempty"`
	WorkflowContext map[string]any    `json:"workflow_context,omitempty"`
}

func main() {
	if err := himindjsonrpc.Serve(os.Stdin, os.Stdout, handle); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func handle(request himindjsonrpc.Request) (any, *himindjsonrpc.Error) {
	if strings.HasPrefix(request.Method, "media.inspiration.douyin.") {
		return douyinreview.Handle(request)
	}
	var in input
	if err := himindjsonrpc.DecodeParams(request, &in); err != nil {
		return nil, err
	}
	result, err := dispatch(context.Background(), request.Method, in)
	if err != nil {
		return nil, &himindjsonrpc.Error{Code: -32602, Message: err.Error()}
	}
	return result, nil
}

func dispatch(ctx context.Context, method string, in input) (any, error) {
	if capability, ok := libraryActions[method]; ok {
		return invokeLibraryAction(ctx, capability, in.MediaInput)
	}
	if method == "media.inspiration.preset.list" {
		return presetCatalog()
	}
	s, err := openStore(in.WorkspaceRoot)
	if err != nil {
		return nil, err
	}
	defer s.close()
	switch method {
	case "media.inspiration.trend.refresh":
		return refreshHotTopics(ctx, s, in)
	case "media.inspiration.trend.list":
		return listTrends(s, in)
	case "media.inspiration.trend.capture":
		return captureTrend(ctx, s, in)
	case "media.inspiration.trend.music.save":
		return saveTrendMusic(s, in)
	case "media.inspiration.trend.music.receipt":
		return recordMusicReceipt(s, in)
	case "media.inspiration.trend.video.save":
		return saveTrendVideo(s, in)
	case "media.inspiration.trend.video.receipt":
		return recordVideoReceipt(s, in)
	case "media.inspiration.config.get":
		result := map[string]any{"schema": schemaVersion}
		for _, kind := range []string{"profile", "source", "subscription"} {
			items, err := s.list(kind, 200)
			if err != nil {
				return nil, err
			}
			result[kind+"s"] = items
		}
		return result, nil
	case "media.inspiration.preset.apply":
		return applyPreset(s, in.Preset)
	case "media.inspiration.profile.upsert":
		if in.Profile == nil {
			return nil, errors.New("缺少profile")
		}
		if err := validateProfile(*in.Profile); err != nil {
			return nil, err
		}
		revision, err := s.put("profile", in.Profile.ID, in.Profile)
		return map[string]any{"profile": in.Profile, "revision": revision}, err
	case "media.inspiration.source.upsert":
		if in.Source == nil {
			return nil, errors.New("缺少source")
		}
		if err := validateSource(*in.Source); err != nil {
			return nil, err
		}
		revision, err := s.put("source", in.Source.ID, in.Source)
		return map[string]any{"source": in.Source, "revision": revision}, err
	case "media.inspiration.subscription.upsert":
		if in.Subscription == nil {
			return nil, errors.New("缺少subscription")
		}
		if err := validateSubscription(s, *in.Subscription); err != nil {
			return nil, err
		}
		revision, err := s.put("subscription", in.Subscription.ID, in.Subscription)
		return map[string]any{"subscription": in.Subscription, "revision": revision}, err
	case "media.inspiration.source.probe":
		var source Source
		if err := s.get("source", in.SourceID, &source); err != nil {
			return nil, err
		}
		items, result := fetchSource(ctx, source)
		return map[string]any{"source": result, "items": items}, nil
	case "media.inspiration.collect":
		return collect(ctx, s, in.SourceID)
	case "media.inspiration.item.import":
		return importItem(s, in)
	case "media.inspiration.item.list":
		items, err := s.list("item", in.Limit)
		return map[string]any{"items": items}, err
	case "media.inspiration.context.prepare":
		return prepareContext(ctx, s, in)
	case "media.inspiration.digest.archive":
		return archiveDigest(ctx, s, in)
	case "media.inspiration.digest.list":
		return listDigests(s, in)
	case "media.inspiration.digest.get":
		return getDigest(s, in)
	case "media.inspiration.idea.get":
		return getIdea(s, in)
	case "media.inspiration.idea.list":
		return listIdeas(s, in)
	case "media.inspiration.feedback.set":
		return setFeedback(s, in)
	case "media.inspiration.adoption.prepare":
		return prepareAdoption(ctx, s, in)
	case "media.inspiration.adoption.complete":
		return completeAdoption(ctx, s, in)
	case "media.inspiration.adoption.list":
		return listAdoptions(s, in)
	default:
		return nil, fmt.Errorf("未知能力：%s", method)
	}
}

func decodeRows[T any](rows []json.RawMessage) ([]T, error) {
	items := []T{}
	for _, row := range rows {
		var item T
		if err := json.Unmarshal(row, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}
