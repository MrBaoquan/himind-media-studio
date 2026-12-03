package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const schemaVersion = "himind.media.inspiration.v1"

var identifierPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,79}$`)

type Source struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Connector   string            `json:"connector"`
	URL         string            `json:"url,omitempty"`
	Kind        string            `json:"kind"`
	UpstreamID  string            `json:"upstream_id"`
	Enabled     bool              `json:"enabled"`
	Mapping     map[string]string `json:"mapping,omitempty"`
	URLPattern  string            `json:"url_pattern,omitempty"`
	MetricScope string            `json:"metric_scope,omitempty"`
	MaxAgeDays  int               `json:"max_age_days,omitempty"`
}

type CreatorProfile struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Positioning     string   `json:"positioning"`
	Pillars         []string `json:"pillars"`
	Keywords        []string `json:"keywords"`
	ExcludeKeywords []string `json:"exclude_keywords"`
	Tone            string   `json:"tone"`
	CreativePath    string   `json:"creative_path"`
	DurationSeconds float64  `json:"duration_seconds"`
	DailyLimit      int      `json:"daily_limit"`
	BrandRef        string   `json:"brand_ref,omitempty"`
}

// Subscription is business configuration; adapters only receive generic queries.
type Subscription struct {
	ID         string   `json:"id"`
	ProfileID  string   `json:"profile_id"`
	SourceIDs  []string `json:"source_ids"`
	Keywords   []string `json:"keywords"`
	WindowDays int      `json:"window_days"`
}

type SourceItem struct {
	Evidence    map[string]any     `json:"evidence,omitempty"`
	ID          string             `json:"id"`
	SourceID    string             `json:"source_id"`
	UpstreamID  string             `json:"upstream_id"`
	ExternalID  string             `json:"external_id,omitempty"`
	Kind        string             `json:"kind"`
	Title       string             `json:"title"`
	URL         string             `json:"url,omitempty"`
	Summary     string             `json:"summary,omitempty"`
	PublishedAt string             `json:"published_at,omitempty"`
	ObservedAt  string             `json:"observed_at"`
	Metrics     map[string]float64 `json:"metrics,omitempty"`
	MetricScope string             `json:"metric_scope,omitempty"`
	MediaRef    map[string]any     `json:"media_ref,omitempty"`
	Freshness   string             `json:"freshness"`
}

type SourceResult struct {
	SourceID          string `json:"source_id"`
	UpstreamID        string `json:"upstream_id"`
	State             string `json:"state"`
	ObservedAt        string `json:"observed_at"`
	ItemCount         int    `json:"item_count"`
	SHA256            string `json:"response_sha256,omitempty"`
	Error             string `json:"error,omitempty"`
	LatestPublication string `json:"latest_publication,omitempty"`
}

type CopyCandidate struct {
	ID   string `json:"id"`
	Main string `json:"main"`
	Sub  string `json:"sub"`
}

type Idea struct {
	ID              string           `json:"id"`
	ProfileID       string           `json:"profile_id"`
	Revision        int              `json:"revision"`
	Title           string           `json:"title"`
	Angle           string           `json:"angle"`
	WhyNow          string           `json:"why_now"`
	WhyRelevant     string           `json:"why_relevant"`
	CreativePath    string           `json:"creative_path"`
	DurationSeconds float64          `json:"duration_seconds"`
	SourceRefs      []string         `json:"source_refs"`
	MusicRefs       []string         `json:"music_refs"`
	AssetQueries    []string         `json:"asset_queries"`
	AssetRefs       []map[string]any `json:"asset_refs"`
	CopyCandidates  []CopyCandidate  `json:"copy_candidates"`
	Uncertainties   []string         `json:"uncertainties"`
	Claims          []Claim          `json:"claims"`
	ContextID       string           `json:"context_id"`
	CreatedAt       string           `json:"created_at"`
}

type Claim struct {
	ID           string   `json:"id"`
	Text         string   `json:"text"`
	EvidenceRefs []string `json:"evidence_refs"`
}

type IdeaVersion struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

type IdeaFeedback struct {
	IdeaID    string `json:"idea_id"`
	ProfileID string `json:"profile_id"`
	State     string `json:"state"`
	UpdatedAt string `json:"updated_at"`
}

type Adoption struct {
	ID            string         `json:"id"`
	IdeaID        string         `json:"idea_id"`
	IdeaRevision  int            `json:"idea_revision"`
	ProfileID     string         `json:"profile_id"`
	CopyID        string         `json:"copy_id"`
	State         string         `json:"state"`
	Seed          map[string]any `json:"idea_seed"`
	PayloadSHA256 string         `json:"payload_sha256"`
	CreativeID    string         `json:"creative_id,omitempty"`
	Receipt       map[string]any `json:"receipt,omitempty"`
	CreatedAt     string         `json:"created_at"`
	CompletedAt   string         `json:"completed_at,omitempty"`
}

type ContextSnapshot struct {
	Scope         string         `json:"scope,omitempty"`
	Schema        string         `json:"schema"`
	ID            string         `json:"id"`
	ReportDate    string         `json:"report_date"`
	Profile       CreatorProfile `json:"profile"`
	ProfileSHA256 string         `json:"profile_sha256"`
	Subscription  Subscription   `json:"subscription"`
	Items         []SourceItem   `json:"items"`
	SourceResults []SourceResult `json:"source_results"`
	RecentIdeas   []string       `json:"recent_idea_titles"`
	CreatedAt     string         `json:"created_at"`
}

type DailyDigest struct {
	Scope       string            `json:"scope,omitempty"`
	Schema      string            `json:"schema"`
	ID          string            `json:"id"`
	ProfileID   string            `json:"profile_id"`
	ReportDate  string            `json:"report_date"`
	Revision    int               `json:"revision"`
	ContextID   string            `json:"context_id"`
	IdeaIDs     []string          `json:"idea_ids"`
	Ideas       []IdeaVersion     `json:"ideas"`
	Summary     string            `json:"summary"`
	GeneratedBy map[string]string `json:"generated_by"`
	CreatedAt   string            `json:"created_at"`
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func digest(value any) string {
	data, _ := json.Marshal(value)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func stableID(prefix string, value any) string { return prefix + "-" + digest(value)[:24] }

func validateID(id string) error {
	if !identifierPattern.MatchString(id) {
		return errors.New("标识需为1–80位小写字母、数字、下划线或连字符")
	}
	return nil
}

func validateSource(s Source) error {
	if err := validateID(s.ID); err != nil {
		return err
	}
	if strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.Kind) == "" || strings.TrimSpace(s.UpstreamID) == "" {
		return errors.New("来源需填写名称、内容类型和上游标识")
	}
	switch s.Connector {
	case "manual":
	case "rss", "html-links", "json":
		if err := validatePublicURL(s.URL); err != nil {
			return err
		}
	default:
		return errors.New("连接器必须为rss、html-links、json或manual")
	}
	if s.URLPattern != "" {
		if _, err := regexp.Compile(s.URLPattern); err != nil {
			return fmt.Errorf("链接匹配规则无效：%w", err)
		}
	}
	if s.MaxAgeDays < 0 || s.MaxAgeDays > 3660 {
		return errors.New("来源时效窗口需为0–3660天")
	}
	return nil
}

func validateProfile(p CreatorProfile) error {
	if err := validateID(p.ID); err != nil {
		return err
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Positioning) == "" {
		return errors.New("请填写创作配置名称与定位")
	}
	if p.DurationSeconds < 1 || p.DurationSeconds > 300 || p.DailyLimit < 1 || p.DailyLimit > 20 {
		return errors.New("时长需为1–300秒，每日推荐需为1–20条")
	}
	switch p.CreativePath {
	case "short_montage", "source_cut", "mv", "explainer", "drama", "style_transfer":
	default:
		return errors.New("创作路径无效")
	}
	return nil
}
