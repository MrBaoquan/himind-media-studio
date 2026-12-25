package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"himind-plugin/media-workbench/internal/visual"
)

const (
	metadataDir = ".himind-media"
	jobDir      = "jobs"
	projectDir  = "projects"
	artifactDir = "artifacts"
	creativeDir = "creatives"
)

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)

type requestInput struct {
	Naming                    *deliveryNaming  `json:"naming,omitempty"`
	Studio                    studioChange     `json:"studio,omitempty"`
	Inspection                string           `json:"inspection,omitempty"`
	Action                    string           `json:"action,omitempty"`
	CreationAsset             creationRef      `json:"creation_asset,omitempty"`
	CreationQuery             creationQuery    `json:"creation_query,omitempty"`
	StyleIDOrAlias            string           `json:"style_id_or_alias,omitempty"`
	SelectionID               string           `json:"selection_id,omitempty"`
	BGMRef                    map[string]any   `json:"bgm_ref,omitempty"`
	MaterializedAssets        []map[string]any `json:"materialized_assets,omitempty"`
	keepCandidate             bool
	ContentSHA256             string `json:"content_sha256,omitempty"`
	Background                bool   `json:"background,omitempty"`
	ReuseCompleted            bool   `json:"reuse_completed,omitempty"`
	RenderRetention           string `json:"render_retention,omitempty"`
	ThumbnailOnly             bool   `json:"thumbnail_only,omitempty"`
	IncludeLibraryDetails     bool   `json:"include_library_details,omitempty"`
	renderControl             *timelineRenderControl
	WorkspaceRoot             string                          `json:"workspace_root"`
	IsolatedProject           bool                            `json:"isolated_project,omitempty"`
	NamingPolicyVersion       string                          `json:"naming_policy_version,omitempty"`
	ProjectSpace              *projectSpaceInput              `json:"space,omitempty"`
	ProjectLink               *projectLinkInput               `json:"link,omitempty"`
	ProjectNamingMigration    *projectNamingMigrationRequest  `json:"project_migration,omitempty"`
	ProjectRemoval            *projectRemovalInput            `json:"removal,omitempty"`
	ProjectID                 string                          `json:"project_id"`
	ProductionID              string                          `json:"production_id,omitempty"`
	WorkflowRunID             string                          `json:"workflow_run_id,omitempty"`
	WorkflowRunSnapshot       map[string]any                  `json:"workflow_run,omitempty"`
	RunID                     string                          `json:"run_id,omitempty"`
	RunOutput                 map[string]any                  `json:"run_output,omitempty"`
	CreativeID                string                          `json:"creative_id,omitempty"`
	SeriesID                  string                          `json:"series_id,omitempty"`
	Series                    map[string]any                  `json:"series,omitempty"`
	Episode                   map[string]any                  `json:"episode,omitempty"`
	CharacterID               string                          `json:"character_id,omitempty"`
	Character                 map[string]any                  `json:"character,omitempty"`
	Sample                    map[string]any                  `json:"sample,omitempty"`
	CharacterIDs              []string                        `json:"character_ids,omitempty"`
	GenerationID              string                          `json:"generation_id,omitempty"`
	GenerationMode            string                          `json:"generation_mode,omitempty"`
	TargetViews               []string                        `json:"target_views,omitempty"`
	Instruction               string                          `json:"instruction,omitempty"`
	TargetRef                 string                          `json:"target_ref,omitempty"`
	AIService                 string                          `json:"ai_service,omitempty"`
	SelectedNodeIDs           []string                        `json:"selected_node_ids,omitempty"`
	InstanceID                string                          `json:"instance_id,omitempty"`
	WorkflowID                string                          `json:"workflow_id,omitempty"`
	WorkflowVersion           string                          `json:"workflow_version,omitempty"`
	PackageDigest             string                          `json:"package_digest,omitempty"`
	InputSlots                []map[string]any                `json:"input_slots,omitempty"`
	InputBindings             map[string]any                  `json:"input_bindings,omitempty"`
	PreviewToken              string                          `json:"preview_token,omitempty"`
	TargetWorkflowID          string                          `json:"target_workflow_id,omitempty"`
	TargetWorkflowVersion     string                          `json:"target_workflow_version,omitempty"`
	TargetPackageDigest       string                          `json:"target_package_digest,omitempty"`
	RunStatus                 string                          `json:"run_status,omitempty"`
	RunArtifactRef            map[string]any                  `json:"run_artifact_ref,omitempty"`
	CreativeRevision          int                             `json:"creative_revision,omitempty"`
	CreativeHash              string                          `json:"creative_hash,omitempty"`
	CreativeSnapshot          map[string]any                  `json:"creative_snapshot,omitempty"`
	CandidateRefs             []map[string]any                `json:"candidate_refs,omitempty"`
	QARefs                    []map[string]any                `json:"qa_refs,omitempty"`
	ApprovalRefs              []map[string]any                `json:"approval_refs,omitempty"`
	ProductionRecord          map[string]any                  `json:"production_record,omitempty"`
	Name                      string                          `json:"name"`
	Description               string                          `json:"description"`
	License                   string                          `json:"license,omitempty"`
	Attribution               string                          `json:"attribution,omitempty"`
	ExpectedUpdatedAt         string                          `json:"expected_updated_at"`
	Adapter                   string                          `json:"adapter,omitempty"`
	SessionID                 string                          `json:"session_id,omitempty"`
	ExpectedTimelineSHA256    string                          `json:"expected_timeline_sha256,omitempty"`
	ThumbnailsBase64          string                          `json:"thumbnails_base64,omitempty"`
	ThumbnailMime             string                          `json:"thumbnail_mime,omitempty"`
	FrameBase64               string                          `json:"frame_base64,omitempty"`
	FrameMime                 string                          `json:"frame_mime,omitempty"`
	QASummary                 string                          `json:"qa_summary,omitempty"`
	GradePayload              map[string]any                  `json:"grade_payload,omitempty"`
	OTIOPath                  string                          `json:"otio_path,omitempty"`
	CreativeBrief             string                          `json:"creative_brief"`
	AdoptionID                string                          `json:"adoption_id,omitempty"`
	IdeaSeed                  map[string]any                  `json:"idea_seed,omitempty"`
	SourceProjectID           string                          `json:"source_project_id"`
	SourceWorkspaceRoot       string                          `json:"source_workspace_root"`
	SourceManifestRef         string                          `json:"source_manifest_ref,omitempty"`
	ExpectedManifestSHA256    string                          `json:"expected_manifest_sha256,omitempty"`
	StyleProfileID            string                          `json:"style_profile_id,omitempty"`
	StyleAuditID              string                          `json:"style_audit_id,omitempty"`
	ExpectedAuditSHA256       string                          `json:"expected_audit_sha256,omitempty"`
	ExpectedTargetVideoSHA256 string                          `json:"expected_target_video_sha256,omitempty"`
	WatchedFullSample         bool                            `json:"watched_full_sample,omitempty"`
	OriginalityRiskConfirmed  bool                            `json:"originality_risk_confirmed,omitempty"`
	RightsBoundaryConfirmed   bool                            `json:"rights_boundary_confirmed,omitempty"`
	StyleTransferDeclaration  *sourceStyleTransferDeclaration `json:"style_transfer_declaration,omitempty"`
	SourceAction              string                          `json:"source_action,omitempty"`
	TemplateID                string                          `json:"template_id"`
	StyleID                   string                          `json:"style_id"`
	Family                    string                          `json:"family"`
	Version                   string                          `json:"version"`
	Structure                 string                          `json:"structure"`
	CapabilityID              string                          `json:"capability_id"`
	Title                     string                          `json:"title"`
	Detail                    string                          `json:"detail,omitempty"`
	SourceTimeMS              *int64                          `json:"source_time_ms,omitempty"`
	Subtitle                  string                          `json:"subtitle"`
	Unit                      string                          `json:"unit"`
	Period                    string                          `json:"period"`
	Source                    string                          `json:"source"`
	Total                     any                             `json:"total"`
	Average                   any                             `json:"average"`
	Highlight                 any                             `json:"highlight"`
	Recipe                    map[string]any                  `json:"recipe"`
	Plan                      map[string]any                  `json:"plan"`
	EffectKey                 string                          `json:"effect_key,omitempty"`
	ExternalCanceled          bool                            `json:"external_canceled,omitempty"`
	PlanID                    string                          `json:"plan_id,omitempty"`
	Document                  map[string]any                  `json:"document,omitempty"`
	ContractKind              string                          `json:"contract_kind,omitempty"`
	Preview                   *bool                           `json:"preview"`
	Data                      map[string]any                  `json:"data"`
	Brief                     map[string]any                  `json:"brief"`
	NamePrefix                string                          `json:"name_prefix"`
	Items                     []seriesItem                    `json:"items"`
	WorkflowContext           map[string]any                  `json:"workflow_context"`
	PlanStep                  string                          `json:"plan_step"`
	ProjectStep               string                          `json:"project_step"`
	DataStep                  string                          `json:"data_step"`
	Path                      string                          `json:"path"`
	Cover                     *coverMetadata                  `json:"cover,omitempty"`
	CoverTemplate             *coverTemplateReference         `json:"cover_template,omitempty"`
	CoverTypography           *coverTypography                `json:"typography,omitempty"`
	CoverTitleLayout          *coverTitleLayout               `json:"title_layout,omitempty"`
	CoverSourceFrame          *coverSourceFrame               `json:"source_frame,omitempty"`
	CoverAdjustments          *coverAdjustments               `json:"adjustments,omitempty"`
	CoverStyleOverrides       *coverStyleOverrides            `json:"style_overrides,omitempty"`
	CoverRatio                string                          `json:"cover_ratio,omitempty"`
	CoverFocusX               *int                            `json:"cover_focus_x,omitempty"`
	CoverFocusY               *int                            `json:"cover_focus_y,omitempty"`
	VideoOnly                 bool                            `json:"video_only,omitempty"`
	CoverArtifactID           string                          `json:"cover_artifact_id,omitempty"`
	DeliveryBatch             *deliveryBatch                  `json:"delivery_batch,omitempty"`
	ArtifactRole              string                          `json:"artifact_role,omitempty"`
	ExternalAssetRef          *externalAssetRef               `json:"external_asset_ref,omitempty"`
	SourcePath                string                          `json:"source_path,omitempty"`
	Crop                      *canvasCropRect                 `json:"crop,omitempty"`
	Aspect                    string                          `json:"aspect,omitempty"`
	Content                   string                          `json:"content,omitempty"`
	Text                      string                          `json:"text,omitempty"`
	StartFrame                int                             `json:"start_frame,omitempty"`
	DurationFrames            int                             `json:"duration_frames,omitempty"`
	NameColumn                string                          `json:"name_column"`
	ValueColumn               string                          `json:"value_column"`
	JobID                     string                          `json:"job_id"`
	ArtifactID                string                          `json:"artifact_id"`
	Category                  string                          `json:"category"`
	Feedback                  string                          `json:"feedback"`
	FeedbackID                string                          `json:"feedback_id"`
	Note                      string                          `json:"note"`
	Accepted                  *bool                           `json:"accepted"`
	AcceptedOnly              bool                            `json:"accepted_only"`
	PreviewJobID              string                          `json:"preview_job_id"`
	CandidateID               string                          `json:"candidate_id"`
	CandidateType             string                          `json:"candidate_type"`
	AssetID                   string                          `json:"asset_id,omitempty"`
	ResourceID                string                          `json:"resource_id,omitempty"`
	ResourceAction            string                          `json:"resource_action,omitempty"`
	ConfirmedBy               string                          `json:"confirmed_by,omitempty"`
	SourceContext             map[string]any                  `json:"source_context,omitempty"`

	BaseTemplateID        string         `json:"base_template_id,omitempty"`
	BaseTemplateVersion   string         `json:"base_template_version,omitempty"`
	BaseStyleID           string         `json:"base_style_id,omitempty"`
	BaseStyleVersion      string         `json:"base_style_version,omitempty"`
	Changes               map[string]any `json:"changes"`
	Evidence              []any          `json:"evidence"`
	SourceFeedbackIDs     []string       `json:"source_feedback_ids"`
	SourceManifestRefs    []string       `json:"source_manifest_refs"`
	Status                string         `json:"status"`
	ArtifactPath          string         `json:"artifact_path"`
	ArtifactKind          string         `json:"artifact_kind"`
	Renderer              string         `json:"renderer"`
	Message               string         `json:"message"`
	OpenMode              string         `json:"mode"`
	PublishedArtifactPath string         `json:"published_path,omitempty"`
	Playback              bool           `json:"playback,omitempty"`
	Offset                int64          `json:"offset,omitempty"`
	MaxBytes              int64          `json:"max_bytes,omitempty"`
	Request               string         `json:"request,omitempty"`
	Platform              string         `json:"platform,omitempty"`
	StyleHint             string         `json:"style_hint,omitempty"`
	TargetDurationSeconds float64        `json:"target_duration_seconds,omitempty"`
	ReleaseIntent         string         `json:"release_intent,omitempty"`
	HasDataSource         *bool          `json:"has_data_source,omitempty"`
	WantsNarration        *bool          `json:"wants_narration,omitempty"`
	// code project fields
	SourceDir            string                      `json:"source_dir,omitempty"`
	Entry                string                      `json:"entry,omitempty"`
	StylePack            string                      `json:"style_pack,omitempty"`
	StyleVersion         string                      `json:"style_version,omitempty"`
	ReviewKind           string                      `json:"kind,omitempty"`
	Times                string                      `json:"times,omitempty"`
	Range                string                      `json:"range,omitempty"`
	Width                int                         `json:"width,omitempty"`
	Cols                 int                         `json:"cols,omitempty"`
	Workers              int                         `json:"workers,omitempty"`
	AudioPath            string                      `json:"audio_path,omitempty"`
	Timeline             timelineDoc                 `json:"timeline,omitempty"`
	Transcription        *timelineTranscriptionInput `json:"transcription,omitempty"`
	Commands             []timelineCommand           `json:"commands,omitempty"`
	History              timelineHistory             `json:"history,omitempty"`
	MediaPaths           map[string]string           `json:"media_paths,omitempty"`
	OutputPath           string                      `json:"output_path,omitempty"`
	OutputDir            string                      `json:"output_dir,omitempty"`
	Filename             string                      `json:"filename,omitempty"`
	LibraryID            string                      `json:"library_id,omitempty"`
	Tags                 []string                    `json:"tags,omitempty"`
	ExpectedRevision     int                         `json:"expected_revision,omitempty"`
	ExpectEmptyTimeline  bool                        `json:"expect_empty_timeline,omitempty"`
	TargetRevision       int                         `json:"target_revision,omitempty"`
	MediaIDs             []string                    `json:"media_ids,omitempty"`
	MusicPath            string                      `json:"music_path,omitempty"`
	NarrationPath        string                      `json:"narration_path,omitempty"`
	Transition           string                      `json:"transition,omitempty"`
	TransitionFrames     int                         `json:"transition_frames,omitempty"`
	DeliveryPreset       string                      `json:"delivery_preset,omitempty"`
	BurnSubtitles        bool                        `json:"burn_subtitles,omitempty"`
	SubtitlePath         string                      `json:"subtitle_path,omitempty"`
	SubtitleStyle        string                      `json:"subtitle_style,omitempty"`
	LoudnessTarget       float64                     `json:"loudness_target_lufs,omitempty"`
	ProxyWidth           int                         `json:"proxy_width,omitempty"`
	Limit                int                         `json:"limit,omitempty"`
	SkipQA               bool                        `json:"skip_qa,omitempty"`
	Query                string                      `json:"query,omitempty"`
	MatchMode            string                      `json:"match_mode,omitempty"`
	CueIndexes           []int                       `json:"cue_indexes,omitempty"`
	PaddingSeconds       float64                     `json:"padding_seconds,omitempty"`
	NoiseDB              float64                     `json:"noise_db,omitempty"`
	MinSilenceSeconds    float64                     `json:"min_silence_seconds,omitempty"`
	FitMode              string                      `json:"fit_mode,omitempty"`
	ClipID               string                      `json:"clip_id,omitempty"`
	PIPPlacementOnly     bool                        `json:"placement_only,omitempty"`
	BaseTimeline         timelineDoc                 `json:"base_timeline,omitempty"`
	TargetTimeline       timelineDoc                 `json:"target_timeline,omitempty"`
	CommandText          string                      `json:"command_text,omitempty"`
	SpeedKeyframes       []timelineSpeedKeyframe     `json:"speed_keyframes,omitempty"`
	VoiceProvider        string                      `json:"voice_provider,omitempty"`
	BeatID               string                      `json:"beat_id,omitempty"`
	Voice                string                      `json:"voice,omitempty"`
	VoiceModel           string                      `json:"voice_model,omitempty"`
	VoiceLicense         string                      `json:"voice_license,omitempty"`
	VoiceCommercialUse   *bool                       `json:"voice_commercial_use,omitempty"`
	VoiceSpeed           *float64                    `json:"voice_speed,omitempty"`
	VoiceFormat          string                      `json:"voice_format,omitempty"`
	ProviderOptions      map[string]any              `json:"provider_options,omitempty"`
	VoiceRate            *int                        `json:"voice_rate,omitempty"`
	VoiceVolume          *int                        `json:"voice_volume,omitempty"`
	AllowRestrictedVoice bool                        `json:"allow_restricted_voice,omitempty"`
	VoiceGainDB          *float64                    `json:"voice_gain_db,omitempty"`
	BGMPreset            string                      `json:"bgm_preset,omitempty"`
	BGMPath              string                      `json:"bgm_path,omitempty"`
	BGMGainDB            *float64                    `json:"bgm_gain_db,omitempty"`
	Ducking              *bool                       `json:"ducking,omitempty"`
	DurationSeconds      float64                     `json:"duration_seconds,omitempty"`
	MaxChars             int                         `json:"max_chars,omitempty"`
	MinCueSeconds        float64                     `json:"min_cue_seconds,omitempty"`
	ExpectedSeconds      float64                     `json:"expected_duration_seconds,omitempty"`
	VoiceClips           []voiceClipInput            `json:"voice_clips,omitempty"`
	Subtitles            []subtitleCue               `json:"subtitles,omitempty"`
	ImagePath            string                      `json:"image_path,omitempty"`
	VideoPath            string                      `json:"video_path,omitempty"`
	TimeSeconds          float64                     `json:"time,omitempty"`
	MaxRunRatio          float64                     `json:"max_run_ratio,omitempty"`
	MinLevels            int                         `json:"min_levels,omitempty"`
	TargetVersion        string                      `json:"target_version,omitempty"`
	HistoryID            string                      `json:"history_id,omitempty"`
	Section              string                      `json:"section,omitempty"`
	Value                map[string]any              `json:"value,omitempty"`
	Grid                 map[string]any              `json:"grid,omitempty"`
	Canvas               map[string]any              `json:"canvas,omitempty"`
	Intent               string                      `json:"intent,omitempty"`
	Operations           []map[string]any            `json:"operations,omitempty"`
	Preconditions        []string                    `json:"preconditions,omitempty"`
	ConfirmationToken    string                      `json:"confirmation_token,omitempty"`
	Confirmed            *bool                       `json:"confirmed,omitempty"`
	CostEstimate         *float64                    `json:"cost_estimate,omitempty"`
	CostCurrency         string                      `json:"cost_currency,omitempty"`
	CostBasis            string                      `json:"cost_basis,omitempty"`
	AgentSource          map[string]any              `json:"agent_source,omitempty"`
	RiskNotes            []string                    `json:"risk_notes,omitempty"`
	ProposalID           string                      `json:"proposal_id,omitempty"`
	Directions           []map[string]any            `json:"directions,omitempty"`
	CreativeFeedback     []map[string]any            `json:"creative_feedback,omitempty"`
	ShotID               string                      `json:"shot_id,omitempty"`
	ShotIDs              []string                    `json:"shot_ids,omitempty"`
	TakeID               string                      `json:"take_id,omitempty"`
	TakeAction           string                      `json:"take_action,omitempty"`
	PreviousShotID       string                      `json:"previous_shot_id,omitempty"`
	ReviewAction         string                      `json:"review_action,omitempty"`
	Reviewer             string                      `json:"reviewer,omitempty"`
	ReviewPolicy         string                      `json:"review_policy,omitempty"`
	CommitTimeline       bool                        `json:"commit_timeline,omitempty"`
	Progress             int                         `json:"progress,omitempty"`
	Error                string                      `json:"error,omitempty"`
	Provider             string                      `json:"provider,omitempty"`
	Technique            string                      `json:"technique,omitempty"`
	Prompt               string                      `json:"prompt,omitempty"`
	ReferenceAssets      []string                    `json:"reference_assets,omitempty"`
	FallbackProvider     string                      `json:"fallback_provider,omitempty"`
	MediaID              string                      `json:"media_id,omitempty"`
	SHA256               string                      `json:"sha256,omitempty"`
	Height               int                         `json:"height,omitempty"`
	Model                string                      `json:"model,omitempty"`
	Mock                 bool                        `json:"mock,omitempty"`
	Manifest             map[string]any              `json:"manifest,omitempty"`
	DryRun               bool                        `json:"dry_run,omitempty"`
	PackID               string                      `json:"pack_id"`
	RuntimeID            string                      `json:"runtime_id,omitempty"`
	AssetResourceID      string                      `json:"asset_resource_id"`
	TargetDir            string                      `json:"target_dir"`
	TypeFilter           string                      `json:"type"`
	Format               string                      `json:"format,omitempty"`
	Output               string                      `json:"output,omitempty"`
	PackagePath          string                      `json:"package_path,omitempty"`
	PackageSHA256        string                      `json:"package_sha256,omitempty"`
	ResourceIDs          []string                    `json:"resource_ids,omitempty"`
	Force                bool                        `json:"force,omitempty"`
	AllowFailed          bool                        `json:"allow_failed,omitempty"`

	// route.* 技法资产入参：批量轨迹 + 策略覆盖。
	Routes []routeInput `json:"routes"`
	Policy *routePolicy `json:"policy"`

	// label.place / label.validate
	Labels          []labelInput          `json:"labels"`
	Obstacles       []labelObstacle       `json:"obstacles"`
	Viewport        *labelViewport        `json:"viewport"`
	PlacementInputs []labelPlacementInput `json:"placements"`
}

type style struct {
	ID          string         `json:"id"`
	Version     string         `json:"version"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Canvas      map[string]any `json:"canvas"`
	Palette     map[string]any `json:"palette"`
	Typography  map[string]any `json:"typography"`
	Motion      map[string]any `json:"motion"`
	Quality     []string       `json:"quality_rules"`
	// Tokens 是 DTCG 风格令牌（color.* / motion.* ...）。
	// 渲染器直接消费它 —— 因此**新增风格不需要改渲染器代码**，
	// 这是"风格是声明资产"这句话的实际含义。
	Tokens map[string]any `json:"tokens,omitempty"`
}

type videoTemplate struct {
	ID              string   `json:"id"`
	Version         string   `json:"version"`
	Family          string   `json:"family"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Adapter         string   `json:"adapter"`
	Composition     string   `json:"composition"`
	Slots           []string `json:"slots"`
	CompatibleStyle []string `json:"compatible_styles"`
	DurationSeconds int      `json:"duration_seconds"`
	Status          string   `json:"status"`
	// Status 说明这个模板"现在能不能真的出片"：
	//   ready       渲染器里有真实实现
	//   placeholder 能渲染，但画面是占位性质（不是成品质量）
	//   planned     仅登记，渲染器里还没有实现
	// 参考实现把"声明了但没实现"的模板与真实模板混在一起，
	// 用户选中后只会拿到一个渲染不出来的项目。
	// DataContract 指向该模板的 data JSON Schema（相对插件根）。
	DataContract string `json:"data_contract,omitempty"`
	// StoryboardShot 表示该模板可作为 Storyboard 的一个镜头；
	// 编辑器只消费这个声明，不硬编码任何题材 id。
	StoryboardShot bool `json:"storyboard_shot,omitempty"`
	// StoryboardOrder 是"添加镜头"下拉框的默认顺序。
	StoryboardOrder int `json:"storyboard_order,omitempty"`
}

type project struct {
	OwnerAccountID         string                  `json:"owner_account_id,omitempty"`
	AlbumID                string                  `json:"album_id,omitempty"`
	DefaultCover           *coverTemplateReference `json:"default_cover,omitempty"`
	DefaultDeliveryPreset  string                  `json:"default_delivery_preset,omitempty"`
	NamingPolicyVersion    string                  `json:"naming_policy_version,omitempty"`
	ProjectLinkState       string                  `json:"project_link_state,omitempty"`
	IndependentWorkspace   bool                    `json:"independent_workspace,omitempty"`
	RemovalKind            string                  `json:"removal_kind,omitempty"`
	CanDeleteLinkedProject bool                    `json:"can_delete_linked_project,omitempty"`
	ID                     string                  `json:"id"`
	Name                   string                  `json:"name"`
	Description            string                  `json:"description,omitempty"`
	CreativeBrief          string                  `json:"creative_brief,omitempty"`
	// Mode is "template" for Recipe/Shot projects and "code" for
	// Browser-Code style projects. Empty means template for compatibility.
	Mode string `json:"mode,omitempty"`
	// Renderer is "remotion" or "browser-code".
	Renderer string `json:"renderer,omitempty"`
	// Template/Style are used by template projects.
	Template string `json:"template_id,omitempty"`
	Style    string `json:"style_id,omitempty"`
	// StylePack/SourceDir/Entry are used by code projects.
	StylePack                    string  `json:"style_pack,omitempty"`
	StyleVersion                 string  `json:"style_version,omitempty"`
	SourceDir                    string  `json:"source_dir,omitempty"`
	Entry                        string  `json:"entry,omitempty"`
	SourceHash                   string  `json:"source_hash,omitempty"`
	VisualHash                   string  `json:"visual_hash,omitempty"`
	SourceStamp                  string  `json:"source_stamp,omitempty"`
	PreviewStatus                string  `json:"preview_status,omitempty"`
	PreviewHash                  string  `json:"preview_hash,omitempty"`
	VideoOut                     string  `json:"video_out,omitempty"`
	SheetOut                     string  `json:"sheet_out,omitempty"`
	StripOut                     string  `json:"strip_out,omitempty"`
	StillsOut                    string  `json:"stills_out,omitempty"`
	DurationSeconds              float64 `json:"duration_seconds,omitempty"`
	DeterminismStatus            string  `json:"determinism_status,omitempty"`
	DeterminismHash              string  `json:"determinism_hash,omitempty"`
	SourceCreativeID             string  `json:"source_creative_id,omitempty"`
	SourceCreativeRevision       int     `json:"source_creative_revision,omitempty"`
	SourceCreativeHash           string  `json:"source_creative_hash,omitempty"`
	RendererInputContractID      string  `json:"renderer_input_contract_id,omitempty"`
	RendererInputContractVersion string  `json:"renderer_input_contract_version,omitempty"`
	RendererInputProjection      string  `json:"renderer_input_projection,omitempty"`
	RendererInputDataSHA256      string  `json:"renderer_input_data_sha256,omitempty"`
	RendererInputValidation      string  `json:"renderer_input_validation,omitempty"`
	// WorkspaceRoot is response metadata populated by project.list. It is
	// intentionally omitted from project.json so projects stay portable.
	WorkspaceRoot string         `json:"workspace_root,omitempty"`
	HasTimeline   bool           `json:"has_timeline,omitempty"`
	ActivityAt    string         `json:"activity_at,omitempty"`
	LibraryMedia  *libraryMedia  `json:"library_media,omitempty"`
	CreatedAt     string         `json:"created_at"`
	UpdatedAt     string         `json:"updated_at"`
	Revision      int            `json:"revision"`
	Recipe        map[string]any `json:"recipe,omitempty"`
}

type job struct {
	Adapter       string         `json:"adapter,omitempty"`
	ID            string         `json:"job_id"`
	ProjectID     string         `json:"project_id"`
	Stage         string         `json:"stage"`
	Status        string         `json:"status"`
	Progress      int            `json:"progress"`
	ArtifactID    string         `json:"artifact_id,omitempty"`
	ArtifactPath  string         `json:"artifact_path,omitempty"`
	RecipePath    string         `json:"recipe_path,omitempty"`
	RecipeSHA256  string         `json:"recipe_sha256,omitempty"`
	Message       string         `json:"message,omitempty"`
	QualityStatus string         `json:"quality_status,omitempty"`
	QualityReport map[string]any `json:"quality_report,omitempty"`
	Cleanup       *renderCleanup `json:"cleanup,omitempty"`
	WorkerPID     int            `json:"worker_pid,omitempty"`
	CreatedAt     string         `json:"created_at"`
	UpdatedAt     string         `json:"updated_at"`
}

type candidate struct {
	ID                  string         `json:"candidate_id"`
	ProjectID           string         `json:"project_id"`
	CandidateType       string         `json:"candidate_type"`
	BaseTemplateID      string         `json:"base_template_id,omitempty"`
	BaseTemplateVersion string         `json:"base_template_version,omitempty"`
	BaseStyleID         string         `json:"base_style_id,omitempty"`
	BaseStyleVersion    string         `json:"base_style_version,omitempty"`
	Changes             map[string]any `json:"changes"`
	Evidence            []any          `json:"evidence"`
	SourceFeedbackIDs   []string       `json:"source_feedback_ids,omitempty"`
	SourceManifestRefs  []string       `json:"source_manifest_refs,omitempty"`
	Status              string         `json:"status"`
	PromotionState      string         `json:"promotion_state,omitempty"`
	PromotedAt          string         `json:"promoted_at,omitempty"`
	PromotedAssetPath   string         `json:"promoted_asset_path,omitempty"`
	CreatedAt           string         `json:"created_at"`
}

type externalAssetRef struct {
	FixedRef               map[string]any `json:"fixed_ref,omitempty"`
	MaterializationReceipt map[string]any `json:"materialization_receipt,omitempty"`
	UsageState             string         `json:"usage_state,omitempty"`
	UsageError             string         `json:"usage_error,omitempty"`
	Schema                 string         `json:"schema"`
	Source                 string         `json:"source"`
	SourceLibraryID        string         `json:"source_library_id"`
	SourceAssetID          string         `json:"source_asset_id"`
	SourceKind             string         `json:"source_kind"`
	SHA256                 string         `json:"sha256"`
	ContentKey             string         `json:"content_key,omitempty"`
	Title                  string         `json:"title"`
	RelativePath           string         `json:"relative_path,omitempty"`
	MaterializedPath       string         `json:"materialized_path"`
	MaterializationMode    string         `json:"materialization_mode"`
	SourceURL              string         `json:"source_url,omitempty"`
	Author                 string         `json:"author,omitempty"`
	LicenseName            string         `json:"license_name,omitempty"`
	LicenseURL             string         `json:"license_url,omitempty"`
	RedistributionAllowed  bool           `json:"redistribution_allowed"`
	RightsSnapshotAt       string         `json:"rights_snapshot_at"`
	Fingerprint            string         `json:"fingerprint"`
}

type publishedCoverOutput struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type deliveryPublication struct {
	Schema          string                 `json:"schema"`
	State           string                 `json:"state"`
	ProjectID       string                 `json:"project_id"`
	ArtifactID      string                 `json:"artifact_id"`
	BatchID         string                 `json:"batch_id,omitempty"`
	CoverArtifactID string                 `json:"cover_artifact_id,omitempty"`
	CoverState      string                 `json:"cover_state,omitempty"`
	CoverOutputs    []publishedCoverOutput `json:"cover_outputs,omitempty"`
	ManifestPath    string                 `json:"manifest_path,omitempty"`
	ManifestSHA256  string                 `json:"manifest_sha256,omitempty"`
	SourcePath      string                 `json:"source_path"`
	PublishedPath   string                 `json:"published_path,omitempty"`
	PublishedSHA256 string                 `json:"published_sha256,omitempty"`
	LibraryID       string                 `json:"library_id,omitempty"`
	MediaLibrary    map[string]any         `json:"media_library,omitempty"`
	MissingPaths    []string               `json:"missing_paths,omitempty"`
	PublishedAt     string                 `json:"published_at"`
	Error           string                 `json:"error,omitempty"`
}

type coverOutput struct {
	FileModified string `json:"file_modified,omitempty"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Path         string `json:"path"`
	SHA256       string `json:"sha256,omitempty"`
	Size         int64  `json:"size,omitempty"`
}

type coverMetadata struct {
	PackContentSHA256 string               `json:"pack_content_sha256,omitempty"`
	PackID            string               `json:"pack_id,omitempty"`
	PackVersion       string               `json:"pack_version,omitempty"`
	StyleID           string               `json:"style_id,omitempty"`
	BrandID           string               `json:"brand_id,omitempty"`
	TemplateSHA256    string               `json:"template_sha256,omitempty"`
	EngineVersion     string               `json:"engine_version,omitempty"`
	Schema            string               `json:"schema"`
	State             string               `json:"state"`
	VideoArtifactID   string               `json:"video_artifact_id"`
	TimelineRevision  int                  `json:"timeline_revision"`
	TimelineSHA256    string               `json:"timeline_sha256"`
	SourceTimeMS      int64                `json:"source_time_ms"`
	SourceFrameSHA256 string               `json:"source_frame_sha256,omitempty"`
	TemplateID        string               `json:"template_id"`
	Title             string               `json:"title"`
	TitleLayout       *coverTitleLayout    `json:"title_layout,omitempty"`
	Detail            string               `json:"detail,omitempty"`
	Typography        *coverTypography     `json:"typography,omitempty"`
	Adjustments       *coverAdjustments    `json:"adjustments,omitempty"`
	StyleOverrides    *coverStyleOverrides `json:"style_overrides,omitempty"`
	CopySHA256        string               `json:"copy_sha256"`
	TitleSafeScore    int                  `json:"title_safe_score"`
	FocusX            *float64             `json:"focus_x,omitempty"`
	FocusY            *float64             `json:"focus_y,omitempty"`
	Outputs           []coverOutput        `json:"outputs,omitempty"`
}

type artifact struct {
	Naming           *deliveryNaming       `json:"naming,omitempty"`
	ResolvedNaming   *deliveryNaming       `json:"resolved_naming,omitempty"`
	DisplayName      string                `json:"display_name,omitempty"`
	FileModified     string                `json:"file_modified,omitempty"`
	ID               string                `json:"artifact_id"`
	Kind             string                `json:"kind"`
	Title            string                `json:"title,omitempty"`
	Role             string                `json:"role,omitempty"`
	ExternalAssetRef *externalAssetRef     `json:"external_asset_ref,omitempty"`
	Path             string                `json:"path"`
	Size             int64                 `json:"size"`
	SHA256           string                `json:"sha256"`
	ProjectID        string                `json:"project_id"`
	CreatedAt        string                `json:"created_at"`
	Renderer         string                `json:"renderer,omitempty"`
	Ready            bool                  `json:"ready"`
	QualityStatus    string                `json:"quality_status,omitempty"`
	QualityReport    map[string]any        `json:"quality_report,omitempty"`
	Lineage          *renderLineage        `json:"lineage,omitempty"`
	Publications     []deliveryPublication `json:"publications,omitempty"`
	Cover            *coverMetadata        `json:"cover,omitempty"`
	RenderDraftJob   string                `json:"render_draft_job_id,omitempty"`
	DeliverySpec     *deliveryVideoSpec    `json:"delivery_spec,omitempty"`
}

type renderLineage struct {
	ProjectRevision              int    `json:"project_revision,omitempty"`
	SourceHash                   string `json:"source_hash,omitempty"`
	SourceCreativeID             string `json:"source_creative_id,omitempty"`
	SourceCreativeRevision       int    `json:"source_creative_revision,omitempty"`
	SourceCreativeHash           string `json:"source_creative_hash,omitempty"`
	RendererInputContractID      string `json:"renderer_input_contract_id,omitempty"`
	RendererInputContractVersion string `json:"renderer_input_contract_version,omitempty"`
	RendererInputProjection      string `json:"renderer_input_projection,omitempty"`
	RendererInputDataSHA256      string `json:"renderer_input_data_sha256,omitempty"`
	RendererInputValidation      string `json:"renderer_input_validation,omitempty"`
	TimelineRevision             int    `json:"timeline_revision,omitempty"`
	TimelineSHA256               string `json:"timeline_sha256,omitempty"`
}

type previewPage struct {
	ProjectName string
	Template    videoTemplate
	Style       style
	Recipe      map[string]any
	GeneratedAt string
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--render-job" {
		if err := runRenderJob(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "media workbench render worker stopped:", err)
			os.Exit(1)
		}
		return
	}
	if err := himindjsonrpc.Serve(os.Stdin, os.Stdout, handle); err != nil {
		fmt.Fprintln(os.Stderr, "media workbench plugin stopped:", err)
	}
}

func handle(request himindjsonrpc.Request) (any, *himindjsonrpc.Error) {
	switch request.Method {
	case "media.workbench.conversation.context", "media.workbench.conversation.proposal.stage":
		return creativeConversation(request)
	case "media.workbench.copilot.plan.list":
		var copilotIn requestInput
		if rpcError := himindjsonrpc.DecodeParams(request, &copilotIn); rpcError != nil {
			return nil, rpcError
		}
		return creativeCopilotPlanList(copilotIn)
	case "media.workbench.copilot.plan.apply":
		var copilotIn requestInput
		if rpcError := himindjsonrpc.DecodeParams(request, &copilotIn); rpcError != nil {
			return nil, rpcError
		}
		return creativeCopilotPlanApply(copilotIn)
	case "media.workbench.copilot.plan.undo":
		var copilotIn requestInput
		if rpcError := himindjsonrpc.DecodeParams(request, &copilotIn); rpcError != nil {
			return nil, rpcError
		}
		return creativeCopilotPlanUndo(copilotIn)
	case "media.workbench.copilot.plan.reject":
		var copilotIn requestInput
		if rpcError := himindjsonrpc.DecodeParams(request, &copilotIn); rpcError != nil {
			return nil, rpcError
		}
		return creativeCopilotPlanReject(copilotIn)
	case "media.workbench.sound.get", "media.workbench.sound.save":
		return projectSoundCapability(request)
	case "media.workbench.visual.reference.pack",
		"media.workbench.visual.reference.validate",
		"media.workbench.visual.character.consistency",
		"media.workbench.visual.reference.character.consistency",
		"media.workbench.visual.reference.style-profile",
		"media.workbench.visual.reference.style-compare",
		"media.workbench.visual.image.compare",
		"media.workbench.visual.image.qa",
		"media.workbench.visual.video.qa",
		"media.workbench.visual.video.scenes",
		"media.workbench.visual.video.contact-sheet",
		"media.workbench.visual.upscale":
		return visual.Handle(request)
	case "media.workbench.audio.align", "media.workbench.audio.alignment.get", "media.workbench.audio.subtitle.from-alignment", "media.workbench.audio.qa.sync", "media.workbench.audio.qa.intelligibility":
		var alignIn alignmentInput
		if rpcError := himindjsonrpc.DecodeParams(request, &alignIn); rpcError != nil {
			return nil, rpcError
		}
		switch request.Method {
		case "media.workbench.audio.align":
			return audioAlignCapability(alignIn)
		case "media.workbench.audio.alignment.get":
			return audioAlignmentGetCapability(alignIn)
		case "media.workbench.audio.subtitle.from-alignment":
			return audioSubtitleFromAlignmentCapability(alignIn)
		case "media.workbench.audio.qa.sync":
			return audioQASyncCapability(alignIn)
		default:
			return audioQAIntelligibilityCapability(alignIn)
		}
	}
	var in requestInput
	if rpcError := himindjsonrpc.DecodeParams(request, &in); rpcError != nil {
		return nil, rpcError
	}
	// Some capabilities operate on a creative and mutate it. Serializing the
	// entire capability keeps every read-modify-write sequence atomic even for
	// legacy handlers that predate the explicit mutation unlock helper.
	if creativeMutationCapability(request.Method) && strings.TrimSpace(in.CreativeID) != "" {
		if root, rootErr := workspace(in.WorkspaceRoot); rootErr == nil {
			unlock, lockErr := lockCreativeMutation(root, in.CreativeID)
			if lockErr != nil {
				return nil, himindjsonrpc.InternalError(lockErr.Error())
			}
			defer unlock()
		}
	}
	switch request.Method {
	case "media.workbench.archive.configure", "media.workbench.archive.status", "media.workbench.archive.retry", "media.workbench.archive.reconcile":
		return mediaArchiveCapability(strings.TrimPrefix(request.Method, "media.workbench.archive."), in)
	case "media.workbench.intent.plan":
		return intentPlan(in)
	case "media.workbench.catalog.list":
		return catalogList(in)
	case "media.workbench.library.list":
		return creationLibraryList(in)
	case "media.workbench.library.sample":
		return creationLibrarySample(in)
	case "media.workbench.library.apply":
		return creationLibraryApply(in)
	case "media.workbench.library.render":
		return creationLibraryRender(in)
	case "media.workbench.timeline.style.plan":
		return timelineStylePlanCapability(in)
	case "media.workbench.timeline.style.apply":
		return timelineStyleApplyCapability(in)
	case "media.workbench.capability.list":
		return capabilityList(in)
	case "media.workbench.capability.describe":
		return capabilityDescribe(in)
	case "media.workbench.capability.audit":
		return capabilityAudit(in)
	case "media.workbench.canvas-contribution.list":
		return canvasContributionRegistryCapability(in)
	case "media.workbench.contract.validate":
		return contractValidateCapability(in)
	case "media.workbench.production.record":
		return productionRecordCapability(in)
	case "media.workbench.production.get":
		return productionGetCapability(in)
	case "media.workbench.production.run.project":
		return productionRunProjectCapability(in)
	case "media.workbench.data.ingest":
		return dataIngest(in)
	case "media.workbench.data.bind":
		return dataBind(in)
	case "media.workbench.runtime.status":
		return runtimeStatus(in)
	case "media.workbench.style.list":
		return styleList()
	case "media.workbench.style.describe":
		return styleDescribe(in)
	case "media.workbench.template.list":
		return templateList(in)
	case "media.workbench.template.describe":
		return templateDescribe(in)
	case "media.workbench.template.schema":
		return templateSchema(in)
	case "media.workbench.project.create":
		return projectCreate(in)
	case "media.workbench.project.naming.rules":
		return projectNamingRulesCapability(in)
	case "__himind.maintenance.project_naming.plan":
		if os.Getenv("HIMIND_PROJECT_NAMING_MAINTENANCE") != "1" {
			return nil, himindjsonrpc.InvalidParams("项目命名迁移仅对本地一次性维护工具开放")
		}
		return projectNamingMigrationPlanCapability(in)
	case "__himind.maintenance.project_naming.apply":
		if os.Getenv("HIMIND_PROJECT_NAMING_MAINTENANCE") != "1" {
			return nil, himindjsonrpc.InvalidParams("项目命名迁移仅对本地一次性维护工具开放")
		}
		return projectNamingMigrationApply(in)
	case "media.workbench.ui.audit.save":
		return uiDiagnosticsSave(in)
	case "media.workbench.project.duplicate":
		return projectDuplicate(in)
	case "media.workbench.project.list":
		return projectList(in)
	case "media.workbench.project.preview":
		return projectPreviewSummary(in)
	case "media.workbench.project.space.save":
		return saveProjectSpace(in)
	case "media.workbench.project.link.save":
		return saveProjectLink(in)
	case "media.workbench.project.remove":
		return removeProject(in)
	case "media.workbench.project.cleanup.plan":
		return projectCleanupPlanCapability(in)
	case "media.workbench.project.cleanup.apply":
		return projectCleanupApplyCapability(in)
	case "media.workbench.project.location":
		return projectLocationCapability(in)
	case "media.workbench.project.location.set":
		return setProjectLocationCapability(in)
	case "media.workbench.project.get":
		return projectGet(in)
	case "media.workbench.project.duration.audit":
		return projectDurationAuditCapability(in)
	case "media.workbench.project.update":
		return projectUpdate(in)
	case "media.workbench.project.import":
		return projectImport(in)
	case "media.workbench.stylepack.validate":
		return stylePackValidate(in)
	case "media.workbench.project.rebuild.plan":
		return projectRebuildPlanCapability(in)
	case "media.workbench.project.rebuild.execute":
		return projectRebuildExecuteCapability(in)
	case "media.workbench.project.sync":
		return projectSync(in)
	case "media.workbench.project.data.write":
		return projectDataWrite(in)
	case "media.workbench.asset.list":
		return hostAssetRequest("list", in)
	case "media.workbench.asset.describe":
		return hostAssetRequest("describe", in)
	case "media.workbench.asset.read":
		return hostAssetRequest("read", in)
	case "media.workbench.asset.validate":
		return hostAssetRequest("validate", in)
	case "media.workbench.asset.materialize":
		return assetMaterialize(in)
	case "media.workbench.asset.pack":
		return hostAssetRequest("package", in)
	case "media.workbench.asset.media-pack.create":
		return mediaAssetPackCreate(in)
	case "media.workbench.asset.install":
		return hostAssetRequest("install", in)
	case "media.workbench.asset.uninstall":
		return hostAssetRequest("uninstall", in)
	case "media.workbench.asset.market.list":
		return hostAssetRequest("catalog.list", in)
	case "media.workbench.asset.market.install":
		return hostAssetRequest("catalog.install", in)
	case "media.workbench.stylepack.scaffold":
		return stylePackScaffold(in)
	case "media.workbench.project.continuity":
		return studioUpdate(in)
	case "media.workbench.project.context":
		return projectContext(in)
	case "media.workbench.creative.code-plan":
		return creativeCodePlanCapability(in)
	case "media.workbench.creative.ai-draft.plan":
		return creativeAIDraftPlan(in)
	case "media.workbench.creative.ai-draft.apply":
		return creativeAIDraftApply(in)
	case "media.workbench.creative.ai-draft.undo":
		return creativeAIDraftUndo(in)
	case "media.workbench.creative.create":
		return creativeCreate(in)
	case "media.workbench.creative.import-seed":
		return creativeImportSeed(in)
	case "media.workbench.creative.montage.prepare":
		return creativeMontagePrepare(in)
	case "media.workbench.creative.list":
		return creativeList(in)
	case "media.workbench.creative.get":
		return creativeGet(in)
	case "media.workbench.creative.update":
		return creativeUpdate(in)
	case "media.workbench.storyboard.grid.get":
		return storyboardGridGet(in)
	case "media.workbench.storyboard.grid.update":
		return storyboardGridUpdate(in)
	case "media.workbench.canvas.v2.migrate-v1":
		return canvasV2MigrateV1Capability(in)
	case "media.workbench.canvas.v2.get":
		return canvasV2GetCapability(in)
	case "media.workbench.canvas.v2.save":
		return canvasV2SaveCapability(in)
	case "media.workbench.canvas.v2.merge-shot-chain":
		return canvasV2MergeShotChainCapability(in)
	case "media.workbench.canvas.action-plan.apply":
		return canvasV2ActionPlanApplyCapability(in)
	case "media.workbench.canvas.action-plan.execute":
		return canvasV2ActionPlanExecuteCapability(in)
	case "media.workbench.canvas.action-plan.recover":
		return canvasV2ActionPlanRecoverCapability(in)
	case "media.workbench.canvas.action-plan.retry":
		return canvasV2ActionPlanRetryCapability(in)
	case "media.workbench.canvas.action-plan.cancel":
		return canvasV2ActionPlanCancelCapability(in)
	case "media.workbench.canvas.action-plan.undo":
		return canvasV2ActionPlanUndoCapability(in)
	case "media.workbench.canvas-instance.create":
		return canvasWorkflowInstanceCreateCapability(in)
	case "media.workbench.canvas-instance.preview":
		return canvasWorkflowInstanceUpdatePreviewCapability(in)
	case "media.workbench.canvas-instance.apply":
		return canvasWorkflowInstanceUpdateApplyCapability(in)
	case "media.workbench.canvas-instance.rollback":
		return canvasWorkflowInstanceRollbackCapability(in)
	case "media.workbench.canvas-run.update":
		return canvasWorkflowInstanceRecordRunCapability(in)
	case "media.workbench.canvas.recipe.compile":
		return canvasRecipeCompileCapability(in)
	case "media.workbench.canvas.recipe.apply":
		return canvasRecipeApplyCapability(in)
	case "media.workbench.canvas.v2.restore":
		return canvasV2RestoreCapability(in)
	case "media.workbench.canvas.v2.audit":
		return canvasV2AuditCapability(in)
	case "media.workbench.canvas.v2.auto-layout":
		return canvasV2AutoLayoutCapability(in)
	case "media.workbench.atelier.canvas.get":
		return atelierCanvasGet(in)
	case "media.workbench.source.integrity.verify":
		return sourceManifestIntegrityVerify(in)
	case "media.workbench.source.manifest.get":
		return sourceManifestGet(in)
	case "media.workbench.source.style-transfer.link":
		return sourceStyleTransferLink(in)
	case "media.workbench.style.review.get":
		return styleReviewGet(in)
	case "media.workbench.style.review.record":
		return styleReviewRecord(in)
	case "media.workbench.atelier.canvas.save":
		return atelierCanvasSave(in)
	case "media.workbench.atelier.proposal.create":
		return atelierProposalCreate(in)
	case "media.workbench.atelier.proposal.list":
		return atelierProposalList(in)
	case "media.workbench.atelier.proposal.apply":
		return atelierProposalApply(in)
	case "media.workbench.atelier.proposal.undo":
		return atelierProposalUndoCapability(in)
	case "media.workbench.atelier.proposal.reject":
		return atelierProposalReject(in)
	case "media.workbench.creative.continuity.audit":
		return creativeContinuityAuditCapability(in)
	case "media.workbench.visual-continuity.audit":
		return visualizeContinuityAuditCapability(in)
	case "media.workbench.continuity.review.update":
		return continuityReviewUpdateCapability(in)
	case "media.workbench.continuity.policy.set":
		return continuityPolicySetCapability(in)
	case "media.workbench.contact-sheet.create":
		return contactSheetCreateCapability(in)
	case "media.workbench.ai-provider.list":
		return mediaProviderListCapability(in)
	case "media.workbench.native-audio.import":
		return creativeNativeAudioExtractAllCapability(in)
	case "media.workbench.shot.identity.preflight":
		return shotIdentityPreflightCapability(in)
	case "media.workbench.shot.identity.confirm":
		return shotIdentityConfirmCapability(in)
	case "media.workbench.creative.review.run":
		return creativeReviewRunCapability(in)
	case "media.workbench.creative.validate":
		return creativeValidate(in)
	case "media.workbench.creative.approve":
		return creativeApprove(in)
	case "media.workbench.creative.materialize":
		return creativeMaterialize(in)
	case "media.workbench.shot.providers":
		return shotProvidersCapability(in)
	case "media.workbench.shot.assign":
		return shotAssign(in)
	case "media.workbench.timeline.plan":
		return timelinePlan(in)
	case "media.workbench.shot.produce":
		return shotProduce(in)
	case "media.workbench.shot.status":
		return shotStatus(in)
	case "media.workbench.shot.attach-asset":
		return shotAttachAsset(in)
	case "media.workbench.shot.source.link":
		return shotSourceLinkCapability(in)
	case "media.workbench.shot.resource.link":
		return shotResourceLinkCapability(in)
	case "media.workbench.shot.proposal.create":
		return shotResourceProposalCreate(in)
	case "media.workbench.shot.proposal.apply":
		return shotResourceProposalApply(in)
	case "media.workbench.shot.take":
		return shotTakeSelectCapability(in)
	case "media.workbench.shot.take.qa":
		return shotTakeQACapability(in)
	case "media.workbench.shot.qa-batch":
		return shotTakeQABatchCapability(in)
	case "media.workbench.shot.continuity.prepare":
		return shotContinuityPrepareCapability(in)
	case "media.workbench.audio.catalog":
		return audioCatalogCapability(in)
	case "media.workbench.audio.voice.list":
		return audioVoiceListCapability(in)
	case "media.workbench.audio.runtime.install":
		return audioRuntimeInstallCapability(in)
	case "media.workbench.audio.speech":
		return audioSpeechCapability(in)
	case "media.workbench.audio.clip.regenerate":
		return audioClipRegenerateCapability(in)
	case "media.workbench.timeline.templates.list":
		return editTemplateListCapability(), nil
	case "media.workbench.timeline.template.apply":
		return timelineTemplateApplyCapability(in)
	case "media.workbench.timeline.transcript.search":
		return timelineTranscriptSearchCapability(in), nil
	case "media.workbench.timeline.transcript.prepare":
		return timelineTranscriptionPrepareCapability(in)
	case "media.workbench.timeline.transcript.preview":
		return timelineTranscriptionPreviewCapability(in)
	case "media.workbench.timeline.ai-roughcut.plan":
		return timelineAIRoughCutPlanCapability(in)
	case "media.workbench.timeline.roughcut":
		return timelineRoughCutCapability(in)
	case "media.workbench.timeline.beats.detect":
		return timelineBeatDetectCapability(in)
	case "media.workbench.timeline.beats.markers":
		return timelineBeatMarkersCapability(in)
	case "media.workbench.timeline.command.plan":
		return timelineCommandPlanCapability(in), nil
	case "media.workbench.timeline.speed.curve":
		return timelineSpeedCurveCapability(in)
	case "media.workbench.timeline.pip.apply":
		return timelinePIPCapability(in)
	case "media.workbench.timeline.reframe.auto":
		return timelineAutoReframeCapability(in)
	case "media.workbench.timeline.reframe":
		return timelineReframeCapability(in)
	case "media.workbench.timeline.silence.detect":
		return timelineSilenceDetectCapability(in)
	case "media.workbench.timeline.silence.trim":
		return timelineSilenceTrimCapability(in)
	case "media.workbench.timeline.autoedit":
		return timelineAutoEditCapability(in)
	case "media.workbench.timeline.from-creative":
		return timelineFromCreativeCapability(in)
	case "media.workbench.timeline.subtitle.attach":
		return timelineSubtitleAttachCapability(in)
	case "media.workbench.timeline.subtitle.export":
		return timelineSubtitleExportCapability(in)
	case "media.workbench.font.list":
		return timelineFontList(), nil
	case "media.workbench.timeline.subtitle.update":
		return timelineSubtitleUpdateCapability(in)
	case "media.workbench.timeline.media.catalog":
		return timelineMediaCatalogCapability(in)
	case "media.workbench.timeline.proxy.build":
		return timelineProxyBuildCapability(in)
	case "media.workbench.media.facts":
		return mediaFactGraphCapability(in)
	case "media.workbench.timeline.qa":
		return timelineQACapability(in)
	case "media.workbench.timeline.rights.check":
		return timelineRightsCheckCapability(in)
	case "media.workbench.audio-bus.inspect":
		return timelineAudioBusInspectCapability(in)
	case "media.workbench.delivery.presets":
		return deliveryPresetCatalogCapability(in.Width, in.Height), nil
	case "media.workbench.delivery.qa":
		return deliveryQACapability(in)
	case "media.workbench.timeline.get":
		return timelineGetCapability(in)
	case "media.workbench.timeline.save":
		return timelineSaveCapability(in)
	case "media.workbench.delivery.rename":
		return renameDelivery(in)
	case "media.workbench.delivery.plan":
		return deliveryPlanCapability(in)
	case "media.workbench.delivery.publish":
		return deliveryPublishCapability(in)
	case "media.workbench.timeline.export":
		return timelineExportCapability(in)
	case "media.workbench.timeline.frame":
		return timelineFrameCapability(in)
	case "media.workbench.cover.frame.capture":
		return coverFrameCaptureCapability(in)
	case "media.workbench.timeline.preview.range":
		return timelineRangePreviewCapability(in)
	case "media.workbench.timeline.history.apply":
		return timelineHistoryApplyCapability(in)
	case "media.workbench.timeline.undo":
		return timelineHistoryUndoCapability(in)
	case "media.workbench.timeline.redo":
		return timelineHistoryRedoCapability(in)
	case "media.workbench.timeline.command.log":
		return timelineCommandLogCapability(in)
	case "media.workbench.timeline.apply":
		return timelineApply(in)
	case "media.workbench.timeline.diff":
		return timelineDiffCapability(in)
	case "media.workbench.nle.handoff.prepare":
		return nleHandoffPrepareCapability(in)
	case "media.workbench.nle.handoff.validate":
		return nleHandoffValidateCapability(in)
	case "media.workbench.nle.roundtrip.apply":
		return nleRoundtripApplyCapability(in)
	case "media.workbench.nle.qa.record":
		return nleQARecordCapability(in)
	case "media.workbench.timeline.interchange.export":
		return timelineInterchangeExportCapability(in)
	case "media.workbench.timeline.interchange.import":
		return timelineInterchangeImportCapability(in)
	case "media.workbench.timeline.semantic-search":
		return timelineSemanticSearchCapability(in)
	case "media.workbench.timeline.validate":
		return timelineValidate(in)
	case "media.workbench.timeline.comment.list":
		return timelineCommentListCapability(in)
	case "media.workbench.timeline.comment.add":
		return timelineCommentAddCapability(in)
	case "media.workbench.timeline.comment.resolve":
		return timelineCommentResolveCapability(in)
	case "media.workbench.subtitle.list":
		return subtitleList(in)
	case "media.workbench.subtitle.update":
		return subtitleUpdate(in)
	case "media.workbench.subtitle.generate":
		return subtitleGenerateCapability(in)
	case "media.workbench.audio.bgm":
		return audioBGMCapability(in)
	case "media.workbench.audio.mix":
		return audioMixCapability(in)
	case "media.workbench.audio.qa":
		return audioQACapability(in)
	case "media.workbench.audio.status":
		return audioStatusCapability(in)
	case "media.workbench.audio.build":
		return audioBuildCapability(in)
	case "media.workbench.source.register":
		return registerProjectSource(in)
	case "media.workbench.source.adopt":
		return adoptProjectSource(in)
	case "media.workbench.audio.dialogue.build":
		return audioDialogueBuildCapability(in)
	case "media.workbench.audio.attach":
		return audioAttachCapability(in)
	case "media.workbench.preview.review":
		return previewReview(in)
	case "media.workbench.preview.determinism":
		return previewDeterminism(in)
	case "media.workbench.plan.normalize":
		return planNormalize(in)
	case "media.workbench.plan.validate":
		return planValidate(in)
	case "media.workbench.plan.estimate":
		return planEstimateCapability(in)
	case "media.workbench.plan.from-recipe":
		return planFromRecipeCapability(in)
	case "media.workbench.recipe.validate":
		return recipeValidate(in)
	case "media.workbench.recipe.compile":
		return recipeCompile(in)
	case "media.workbench.generate.run":
		return generateRun(in)
	case "media.workbench.series.plan":
		return seriesPlanCapability(in)
	case "media.workbench.series.generate":
		return seriesGenerateCapability(in)
	case "media.workbench.drama.series.save":
		return dramaSeriesSaveCapability(in)
	case "media.workbench.drama.series.list":
		return dramaSeriesListCapability(in)
	case "media.workbench.drama.series.get":
		return dramaSeriesGetCapability(in)
	case "media.workbench.drama.episode.create":
		return dramaEpisodeCreateCapability(in)
	case "media.workbench.drama.character.sync":
		return dramaCharacterSyncCapability(in)
	case "media.workbench.character.plan":
		return characterPlanCapability(in)
	case "media.workbench.character.generate":
		return characterGenerateCapability(in)
	case "media.workbench.character.generation.qa":
		return characterGenerationQACapability(in)
	case "media.workbench.character.generation.get":
		return characterGenerationGetCapability(in)
	case "media.workbench.character.generation.list":
		return characterGenerationListCapability(in)
	case "media.workbench.character.generation.accept":
		return characterGenerationAcceptCapability(in)
	case "media.workbench.character.view.regenerate":
		return characterViewRegenerateCapability(in)
	case "media.workbench.character.voice.generate":
		return characterVoiceSampleGenerateCapability(in)
	case "media.workbench.character.voice.bind":
		return characterVoiceSampleBindCapability(in)
	case "media.workbench.character.library.list":
		return characterLibraryListCapability(in)
	case "media.workbench.character.library.get":
		return characterLibraryGetCapability(in)
	case "media.workbench.character.library.save":
		return characterLibrarySaveCapability(in)
	case "media.workbench.character.library.import":
		return characterLibraryImportCapability(in)
	case "media.workbench.character.library.sync":
		return characterLibrarySyncCapability(in)
	case "media.workbench.drama.production.board":
		return dramaProductionBoardCapability(in)
	case "media.workbench.preview.start":
		return previewStart(in)
	case "media.workbench.preview.player":
		return previewPlayer(in)
	case "media.workbench.preview.status":
		return jobStatus(in, "preview")
	case "media.workbench.preview.cancel":
		return jobCancel(in, "preview")
	case "media.workbench.feedback.record":
		return feedbackRecord(in)
	case "media.workbench.feedback.list":
		return feedbackList(in)
	case "media.workbench.feedback.resolve":
		return feedbackResolve(in)
	case "media.workbench.candidate.save":
		return candidateSave(in)
	case "media.workbench.candidate.list":
		return candidateList(in)
	case "media.workbench.candidate.get":
		return candidateGet(in)
	case "media.workbench.candidate.promote":
		return candidatePromote(in)
	case "media.workbench.reusable-asset.list":
		return reusableAssetList(in)
	case "media.workbench.reusable-asset.resolve":
		return reusableAssetResolve(in)
	case "media.workbench.reusable-asset.bind-payload":
		return reusableAssetPayloadBind(in)
	case "media.workbench.reusable-asset.materialize":
		return reusableAssetMaterialize(in)
	case "media.workbench.reusable-asset.uses":
		return reusableAssetUses(in)
	case "media.workbench.quality.artifact.record":
		return qualityArtifactRecord(in)
	case "media.workbench.quality.visual":
		return qualityVisual(in)
	case "media.workbench.label.place":
		return labelPlace(in)
	case "media.workbench.label.validate":
		return labelValidate(in)
	case "media.workbench.quality.banding":
		return qualityBanding(in)
	case "media.workbench.quality.check":
		return qualityCheck(in)
	case "media.workbench.project.upgrade-style":
		return projectUpgradeStyle(in)
	case "media.workbench.render.start":
		return renderStart(in)
	case "media.workbench.render.status":
		return jobStatus(in, "render")
	case "media.workbench.render.cancel":
		return jobCancel(in, "render")
	case "media.workbench.render.complete":
		return renderComplete(in)
	case "media.workbench.image.crop":
		return canvasImageCropCapability(in)
	case "media.workbench.cover.context":
		return coverContextCapability(in)
	case "media.workbench.cover.draft.save":
		return coverDraftSaveCapability(in)
	case "media.workbench.artifact.register":
		return artifactRegisterCapability(in)
	case "media.workbench.artifact.export":
		return artifactExport(in)
	case "media.workbench.artifact.open":
		return artifactOpen(in)
	case "media.workbench.media.preview.read":
		return timelinePreviewReadCapability(in)
	case "media.workbench.artifact.read":
		return artifactRead(in)
	case "media.workbench.route.repair":
		return routeRepair(in)
	case "media.workbench.route.validate":
		return routeValidate(in)
	case "media.workbench.constraint.list":
		return constraintList(in)
	default:
		return nil, himindjsonrpc.InvalidParams("unsupported media workbench capability")
	}
}

func catalogList(in requestInput) (any, *himindjsonrpc.Error) {
	templates := loadTemplates()
	styles := loadStyles()
	capabilities, _ := loadCapabilities()
	if in.Family != "" {
		filtered := templates[:0]
		for _, item := range templates {
			if item.Family == in.Family {
				filtered = append(filtered, item)
			}
		}
		templates = filtered
	}
	return map[string]any{
		"catalog_version": "1.1.0",
		"templates":       templates,
		"capabilities":    capabilities,
		"styles":          styles,
		"adapters":        adaptersWithRuntimeStatus(),
		"next":            "使用 template.list 和 style.list 选择资产，再调用 project.create",
	}, nil
}

func runtimeStatus(in requestInput) (any, *himindjsonrpc.Error) {
	nodePath, nodeErr := toolPath("node")
	npmPath, npmErr := toolPath("npm")
	available := nodeErr == nil && npmErr == nil
	state := map[bool]string{true: "available", false: "missing_runtime"}[available]
	initialized := false
	if strings.TrimSpace(in.WorkspaceRoot) != "" {
		if root, err := workspace(in.WorkspaceRoot); err == nil {
			initialized = remotionRuntimeReady(root)
			if available && initialized {
				state = "ready"
			}
		}
	}
	return map[string]any{
		"state": map[bool]string{true: "ready", false: "degraded"}[available],
		"renderers": []any{map[string]any{
			"id": "remotion", "role": "primary", "state": state, "available": available,
			"initialized": initialized, "node_path": nodePath, "npm_path": npmPath, "version": "4.0.521",
		}},
		"adapters": []any{
			map[string]any{"id": "remotion", "role": "primary", "state": state},
			map[string]any{"id": "hyperframes", "role": "pluggable", "state": "external"},
		},
		"limits": map[string]any{"max_duration_seconds": 300, "background_job": true},
	}, nil
}

func adaptersWithRuntimeStatus() []map[string]any {
	items := loadAdapters()
	_, nodeErr := toolPath("node")
	_, npmErr := toolPath("npm")
	remotionAvailable := nodeErr == nil && npmErr == nil
	for _, item := range items {
		switch asString(item["id"]) {
		case "remotion":
			item["status"] = "built_in"
			item["state"] = map[bool]string{true: "available", false: "missing_runtime"}[remotionAvailable]
			item["available"] = remotionAvailable
			item["version"] = "4.0.521"
		default:
			item["state"] = "external"
		}
	}
	return items
}

func styleList() (any, *himindjsonrpc.Error) {
	items := loadStyles()
	return map[string]any{"items": items, "total": len(items)}, nil
}

func styleDescribe(in requestInput) (any, *himindjsonrpc.Error) {
	for _, item := range loadStyles() {
		if item.ID == in.StyleID && (in.Version == "" || in.Version == item.Version) {
			return map[string]any{"style": item, "immutable": true}, nil
		}
	}
	return nil, himindjsonrpc.InvalidParams("style_id or version not found")
}

func templateList(in requestInput) (any, *himindjsonrpc.Error) {
	items := loadTemplates()
	filtered := make([]videoTemplate, 0, len(items))
	for _, item := range items {
		if in.Family != "" && item.Family != in.Family {
			continue
		}
		if in.StyleID != "" && !contains(item.CompatibleStyle, in.StyleID) {
			continue
		}
		filtered = append(filtered, item)
	}
	return map[string]any{"items": filtered, "total": len(filtered)}, nil
}

func templateDescribe(in requestInput) (any, *himindjsonrpc.Error) {
	for _, item := range loadTemplates() {
		if item.ID == in.TemplateID && (in.Version == "" || in.Version == item.Version) {
			return map[string]any{"template": item, "immutable": true}, nil
		}
	}
	return nil, himindjsonrpc.InvalidParams("template_id or version not found")
}

// templateSchema 返回镜头的数据契约与最小示例数据。
// 创作台用这份声明渲染表单和"添加镜头"的默认值，不硬编码任何题材字段。
func templateSchema(in requestInput) (any, *himindjsonrpc.Error) {
	templateID := strings.TrimSpace(in.TemplateID)
	if templateID == "" {
		return nil, himindjsonrpc.InvalidParams("template_id is required")
	}
	item, ok := findTemplate(templateID)
	if !ok {
		return nil, himindjsonrpc.InvalidParams("unknown template_id")
	}
	styleID := strings.TrimSpace(in.StyleID)
	if styleID == "" {
		styleID = "tech-blue"
	}
	if _, ok := findStyle(styleID); !ok {
		return nil, himindjsonrpc.InvalidParams("unknown style_id")
	}
	var schema any
	if item.DataContract != "" {
		path := filepath.Join(pluginRoot(), filepath.FromSlash(item.DataContract))
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, himindjsonrpc.InternalError("read data contract: " + err.Error())
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			return nil, himindjsonrpc.InternalError("parse data contract: " + err.Error())
		}
	}
	recipe := defaultRecipe(item.ID, styleID, nil)
	return map[string]any{
		"template":     item,
		"schema":       schema,
		"default_data": recipe["data"],
	}, nil
}

func projectCreate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := projectWorkspace(in.WorkspaceRoot, true)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.NamingPolicyVersion != "" && in.NamingPolicyVersion != "1" {
		return nil, himindjsonrpc.InvalidParams("不支持此项目命名规则版本")
	}
	name := strings.TrimSpace(in.Name)
	if in.NamingPolicyVersion == "1" {
		var nameErr error
		name, nameErr = normalizeProjectName(name)
		if nameErr != nil {
			return nil, himindjsonrpc.InvalidParams(nameErr.Error())
		}
		in.IsolatedProject = true
	} else if name == "" {
		return nil, himindjsonrpc.InvalidParams("请输入项目名称")
	}
	in.Name = name
	emptyProject := in.OpenMode == "source_cut" || in.OpenMode == "blank"
	if _, ok := findTemplate(in.TemplateID); !emptyProject && !ok {
		return nil, himindjsonrpc.InvalidParams("unknown template_id")
	}
	if _, ok := findStyle(in.StyleID); !emptyProject && !ok {
		return nil, himindjsonrpc.InvalidParams("unknown style_id")
	}
	id := projectIDForName(in.Name)
	finalRoot := root
	var ownerAccountID, albumID string
	var defaultCover *coverTemplateReference
	var defaultDeliveryPreset string
	if in.IsolatedProject {
		ownerAccountID, albumID, defaultCover, err = readCreationScope(root)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		accountRoot := root
		if albumID != "" {
			accountRoot = filepath.Dir(root)
		}
		if account, accountErr := readCreationAccount(accountRoot); accountErr == nil {
			defaultDeliveryPreset = account.DefaultDeliveryPreset
		}
		staged, stageErr := os.MkdirTemp(root, ".new-project-")
		if stageErr != nil {
			return nil, himindjsonrpc.InternalError(stageErr.Error())
		}
		defer os.RemoveAll(staged)
		if in.ProjectID != "" {
			if !idPattern.MatchString(in.ProjectID) {
				return nil, himindjsonrpc.InvalidParams("项目目录标识无效")
			}
			id = in.ProjectID
		} else {
			suffix := strings.TrimPrefix(filepath.Base(staged), ".new-project-")
			prefix := strings.TrimRight(id[:min(len(id), 48)], "-")
			id = prefix + "-" + suffix
		}
		folderName := id
		if in.NamingPolicyVersion == "1" {
			folderName = projectFolderName(in.Name)
		}
		finalRoot = filepath.Join(root, folderName)
		if _, statErr := os.Lstat(finalRoot); !os.IsNotExist(statErr) {
			if in.NamingPolicyVersion == "1" {
				return nil, himindjsonrpc.InvalidParams("已有同名项目文件夹，请补充主题或日期后重试")
			}
			return nil, himindjsonrpc.InvalidParams("项目目录已存在或不可用，请重新打开新建窗口")
		}
		root = staged
	}
	projectRoot := filepath.Join(root, metadataDir, projectDir, id)
	if _, statErr := os.Stat(projectRoot); statErr == nil {
		return nil, himindjsonrpc.InvalidParams("project already exists; use its project_id")
	}
	var recipe map[string]any
	if emptyProject {
		in.TemplateID, in.StyleID = "", ""
		recipe = map[string]any{"duration_seconds": 15, "canvas": map[string]any{"width": 1080, "height": 1920, "fps": 30}, "data": map[string]any{}}
	} else {
		recipe = defaultRecipe(in.TemplateID, in.StyleID, in.Data)
	}
	applyCreativeFields(recipe, in)
	nowValue := nextProjectTimestamp()
	item := project{ID: id, Name: in.Name, Description: in.Description, CreativeBrief: strings.TrimSpace(in.CreativeBrief), Template: in.TemplateID, Style: in.StyleID, CreatedAt: nowValue, UpdatedAt: nowValue, Revision: 1, Recipe: recipe}
	item.OwnerAccountID, item.AlbumID, item.DefaultCover = ownerAccountID, albumID, defaultCover
	item.IndependentWorkspace = in.IsolatedProject
	item.NamingPolicyVersion = in.NamingPolicyVersion
	item.DefaultDeliveryPreset = defaultDeliveryPreset
	if emptyProject {
		item.Mode = in.OpenMode
	}
	persisted := item
	persisted.WorkspaceRoot = ""
	if err := writeJSON(filepath.Join(projectRoot, "project.json"), persisted); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := writeJSON(filepath.Join(projectRoot, "recipe.json"), recipe); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if item.CreativeBrief != "" {
		if err := os.WriteFile(filepath.Join(projectRoot, "brief.md"), []byte(item.CreativeBrief+"\n"), 0644); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	if in.IsolatedProject {
		if err := os.Rename(root, finalRoot); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		projectRoot = filepath.Join(finalRoot, metadataDir, projectDir, id)
	}
	return map[string]any{
		"project":        item,
		"workspace_root": finalRoot,
		"project_folder": finalRoot,
		"project_path":   projectRoot,
		"next":           []string{"调用 recipe.validate", "调用 preview.start", "根据反馈修改 Recipe 后再次预览", "调用 quality.check 和 render.start"},
	}, nil
}

// projectDuplicate creates a new project from a proven project/Recipe. It is
// intentionally a capability rather than a UI-only shortcut so an AI tool can
// repeat the same template-first production workflow without copying files.
func projectDuplicate(in requestInput) (any, *himindjsonrpc.Error) {
	targetRoot, err := validateProjectLocation(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.SourceProjectID) {
		return nil, himindjsonrpc.InvalidParams("source_project_id is required")
	}
	sourceRoot := targetRoot
	if strings.TrimSpace(in.SourceWorkspaceRoot) != "" {
		sourceRoot, err = workspace(in.SourceWorkspaceRoot)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	source, err := loadProject(sourceRoot, in.SourceProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.NamingPolicyVersion != "" && in.NamingPolicyVersion != "1" {
		return nil, himindjsonrpc.InvalidParams("不支持此项目命名规则版本")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = projectCopyName(source.Name)
	}
	namingPolicyVersion := source.NamingPolicyVersion
	if in.NamingPolicyVersion == "1" {
		namingPolicyVersion = "1"
	}
	if namingPolicyVersion == "1" {
		name, err = normalizeProjectName(name)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	if projectMode(source) == "code" {
		return duplicateCode(sourceRoot, targetRoot, source, in, name)
	}
	id := slug(name)
	if id == "" || !idPattern.MatchString(id) {
		id = source.ID + "-copy"
	}
	if id == source.ID && filepath.Clean(targetRoot) == filepath.Clean(sourceRoot) {
		id = source.ID + "-copy"
	}
	if len(id) > 64 {
		id = id[:64]
	}
	projectPath := filepath.Join(targetRoot, metadataDir, projectDir, id)
	if _, statErr := os.Stat(projectPath); statErr == nil {
		return nil, himindjsonrpc.InvalidParams("duplicated project already exists; choose another name")
	}

	templateID := source.Template
	if strings.TrimSpace(in.TemplateID) != "" {
		templateID = in.TemplateID
	}
	styleID := source.Style
	if strings.TrimSpace(in.StyleID) != "" {
		styleID = in.StyleID
	}
	templateItem, ok := findTemplate(templateID)
	if !ok {
		return nil, himindjsonrpc.InvalidParams("unknown template_id")
	}
	styleItem, ok := findStyle(styleID)
	if !ok {
		return nil, himindjsonrpc.InvalidParams("unknown style_id")
	}
	recipe, err := cloneMap(source.Recipe)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	// A template/style switch keeps editorial data but refreshes the renderer,
	// canvas and immutable asset versions from the selected catalog entries.
	base := defaultRecipe(templateID, styleID, nil)
	recipe["template_id"] = templateID
	recipe["template_version"] = templateItem.Version
	recipe["style_id"] = styleID
	recipe["style_version"] = styleItem.Version
	if templateID != source.Template {
		for _, key := range []string{"adapter", "duration_seconds"} {
			recipe[key] = base[key]
		}
		if in.Data == nil {
			recipe["data"] = base["data"]
		}
	}
	if styleID != source.Style {
		recipe["canvas"] = base["canvas"]
		recipe["safe_area"] = base["safe_area"]
	}
	if in.Data != nil {
		recipe["data"] = in.Data
	}
	applyCreativeFields(recipe, in)
	brief := source.CreativeBrief
	if strings.TrimSpace(in.CreativeBrief) != "" {
		brief = strings.TrimSpace(in.CreativeBrief)
	}
	nowValue := nextProjectTimestamp()
	var item project
	if namingPolicyVersion == "1" {
		created, createErr := projectCreate(requestInput{
			WorkspaceRoot: targetRoot, ProjectID: id, Name: name, Description: source.Description,
			CreativeBrief: brief, IsolatedProject: true, NamingPolicyVersion: "1", OpenMode: "blank",
		})
		if createErr != nil {
			return nil, createErr
		}
		createdResult := asMap(created)
		item, _ = createdResult["project"].(project)
		targetRoot = asString(createdResult["workspace_root"])
		projectPath = asString(createdResult["project_path"])
	} else {
		item = project{ID: id, Name: name, Description: source.Description, CreativeBrief: brief, Template: templateID, Style: styleID, NamingPolicyVersion: namingPolicyVersion, CreatedAt: nowValue, UpdatedAt: nowValue, Revision: 1, Recipe: recipe}
	}
	item.ID, item.Name, item.Description = id, name, source.Description
	item.CreativeBrief, item.Template, item.Style = brief, templateID, styleID
	item.NamingPolicyVersion, item.CreatedAt, item.UpdatedAt, item.Revision, item.Recipe = namingPolicyVersion, nowValue, nowValue, 1, recipe
	if strings.TrimSpace(in.Description) != "" {
		item.Description = in.Description
	}
	if err := writeJSON(filepath.Join(projectPath, "project.json"), item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := writeJSON(filepath.Join(projectPath, "recipe.json"), recipe); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if brief != "" {
		if err := os.WriteFile(filepath.Join(projectPath, "brief.md"), []byte(brief+"\n"), 0644); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	return map[string]any{
		"project": item, "workspace_root": targetRoot, "project_path": projectPath,
		"source_project_id": source.ID, "source_workspace_root": sourceRoot,
		"next": []string{"调用 recipe.validate", "调用 preview.start", "根据反馈更新 Recipe 后再次预览", "调用 quality.check 和 render.start"},
	}, nil
}

// applyCreativeFields keeps the project API ergonomic: callers can provide
// common editorial fields without reconstructing the full versioned Recipe.
// Advanced callers can still use project.update with an explicit Recipe.
func applyCreativeFields(recipe map[string]any, in requestInput) {
	for key, value := range map[string]any{
		"title": in.Title, "subtitle": in.Subtitle, "unit": in.Unit,
		"period": in.Period, "source": in.Source, "total": in.Total,
		"average": in.Average, "highlight": in.Highlight,
	} {
		switch value := value.(type) {
		case string:
			if strings.TrimSpace(value) != "" {
				recipe[key] = value
			}
		case nil:
			continue
		default:
			recipe[key] = value
		}
	}
}

func projectList(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := projectWorkspace(in.WorkspaceRoot, false)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	items := make([]project, 0)
	projectRoots := discoverProjectRoots(root)
	for _, projectRoot := range projectRoots {
		entries, readErr := os.ReadDir(filepath.Join(projectRoot, metadataDir, projectDir))
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			return nil, himindjsonrpc.InternalError(readErr.Error())
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			var item project
			if err := readJSON(filepath.Join(projectRoot, metadataDir, projectDir, entry.Name(), "project.json"), &item); err == nil {
				if item.ID == "" {
					item.ID = entry.Name()
				}
				item.WorkspaceRoot = projectRoot
				// 列表只返回元数据：配方可能内联 GeoJSON（数百 KB），
				// 让列表携带全量配方会使 project.list 随项目数线性膨胀。
				// 需要完整配方时调用 project.get。
				item.Recipe = nil
				items = append(items, item)
			}
		}
	}
	accounts := discoverCreationAccounts(root)
	items = applyProjectLinks(items, accounts)
	discovered := make(map[string]bool, len(projectRoots))
	for _, projectRoot := range projectRoots {
		discovered[projectRootKey(projectRoot, "")] = true
	}
	for i := range items {
		item := &items[i]
		item.RemovalKind = ""
		item.CanDeleteLinkedProject = false
		if in.IncludeLibraryDetails {
			local := discovered[projectRootKey(item.WorkspaceRoot, "")] && idPattern.MatchString(item.ID)
			if item.ProjectLinkState != "" {
				item.RemovalKind = removeProjectLinkKind
				item.CanDeleteLinkedProject = local && item.ProjectLinkState == "linked"
			} else if independentProjectScope(root, *item, accounts) && checkDedicatedProjectRoot(item.WorkspaceRoot, item.ID) == nil {
				item.RemovalKind = removeProjectFolderKind
			} else if local {
				item.RemovalKind = removeProjectRecordsKind
			}
		}
		if item.ProjectLinkState == "missing" || !idPattern.MatchString(item.ID) {
			continue
		}
		info, statErr := os.Stat(timelineStorePath(item.WorkspaceRoot, item.ID))
		item.HasTimeline = statErr == nil && info.Mode().IsRegular()
		if in.IncludeLibraryDetails {
			item.ActivityAt = item.UpdatedAt
			if item.HasTimeline {
				updated, _ := time.Parse(time.RFC3339Nano, item.UpdatedAt)
				if info.ModTime().After(updated) {
					item.ActivityAt = info.ModTime().UTC().Format(time.RFC3339Nano)
				}
			}
			media := describeLibraryMedia(item.WorkspaceRoot, item.ID)
			item.LibraryMedia = &media
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		leftUpdated, leftErr := time.Parse(time.RFC3339Nano, items[i].UpdatedAt)
		rightUpdated, rightErr := time.Parse(time.RFC3339Nano, items[j].UpdatedAt)
		if leftErr == nil && rightErr == nil {
			if !leftUpdated.Equal(rightUpdated) {
				return leftUpdated.After(rightUpdated)
			}
		} else if items[i].UpdatedAt != items[j].UpdatedAt {
			return items[i].UpdatedAt > items[j].UpdatedAt
		}
		return items[i].Name < items[j].Name ||
			(items[i].Name == items[j].Name && (items[i].WorkspaceRoot < items[j].WorkspaceRoot ||
				(items[i].WorkspaceRoot == items[j].WorkspaceRoot && items[i].ID < items[j].ID)))
	})
	workspaceRoots := make([]string, 0, len(projectRoots))
	for _, projectRoot := range projectRoots {
		workspaceRoots = append(workspaceRoots, projectRoot)
	}
	return map[string]any{"items": items, "total": len(items), "workspace_root": root, "workspace_roots": workspaceRoots, "accounts": accounts}, nil
}

const projectDiscoveryMaxDepth = 4

var projectDiscoveryIgnoredDirs = map[string]bool{
	".git":          true,
	".himind-media": true,
	".cache":        true,
	".remotion":     true,
	"node_modules":  true,
	"dist":          true,
	"target":        true,
	"build":         true,
	"out":           true,
}

// discoverProjectRoots supports aggregate extension repositories where a
// project may live a few levels below the selected root (for example
// test-output/style-review). The depth limit and generated-directory filter
// keep project.list deterministic and cheap without searching the whole disk.
func discoverProjectRoots(root string) []string {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		absoluteRoot = root
	}
	roots := []string{absoluteRoot}
	seen := map[string]bool{absoluteRoot: true}
	var visit func(string, int)
	visit = func(current string, depth int) {
		if depth >= projectDiscoveryMaxDepth {
			return
		}
		entries, readErr := os.ReadDir(current)
		if readErr != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || projectDiscoveryIgnoredDirs[entry.Name()] || strings.HasPrefix(entry.Name(), ".new-project-") || strings.HasPrefix(entry.Name(), removedProjectPrefix) {
				continue
			}
			candidate := filepath.Join(current, entry.Name())
			candidate, err = filepath.Abs(candidate)
			if err != nil || seen[candidate] {
				continue
			}
			seen[candidate] = true
			if info, statErr := os.Stat(filepath.Join(candidate, metadataDir, projectDir)); statErr == nil && info.IsDir() {
				roots = append(roots, candidate)
			}
			visit(candidate, depth+1)
		}
	}
	visit(absoluteRoot, 0)
	sort.Strings(roots[1:])
	return roots
}

func projectGet(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	// project.json 不持久化工作区路径（项目可移植），但读取时返回当前根，
	// 让 UI 的写入操作不必再猜一次 workspace_root。
	item.WorkspaceRoot = root
	jobs := projectJobs(root, item.ID)
	artifacts := previewCoverArtifacts(root, item.ID, previewArtifactList(root, item.ID))
	for i := range artifacts {
		addPublicationAvailability(&artifacts[i])
	}
	storyboard := ""
	if projectMode(item) == "code" {
		if sourceRoot, sourceErr := sourceRootForProject(root, item); sourceErr == nil {
			storyboard = readTextExcerpt(filepath.Join(sourceRoot, "STORYBOARD.md"), 20000)
		}
	}
	return map[string]any{
		"project":         item,
		"mode":            projectMode(item),
		"workspace_root":  root,
		"project_path":    filepath.Join(root, metadataDir, projectDir, item.ID),
		"plan":            projectPlanForResponse(root, item),
		"brief":           projectBriefForResponse(root, item),
		"storyboard":      storyboard,
		"jobs":            jobs,
		"artifacts":       artifacts,
		"latest_job":      latestJob(jobs),
		"latest_video":    latestArtifact(artifacts, "video/"),
		"latest_preview":  latestArtifact(artifacts, "preview/"),
		"latest_cover":    latestCoverArtifact(artifacts),
		"delivery_bundle": projectDeliveryBundle(artifacts),
		"feedback":        feedbackEntriesWithStatus(root, item.ID),
	}, nil
}

// projectBriefForResponse exposes the structured creative brief used by code
// projects without mutating the project or inventing fields that are absent.
func projectBriefForResponse(root string, item project) any {
	if projectMode(item) == "code" {
		if sourceRoot, err := sourceRootForProject(root, item); err == nil {
			var brief map[string]any
			if readJSON(filepath.Join(sourceRoot, "input", "brief.json"), &brief) == nil && len(brief) > 0 {
				return brief
			}
		}
	}
	if goal := strings.TrimSpace(item.CreativeBrief); goal != "" {
		return map[string]any{"goal": goal}
	}
	return nil
}

// projectPlanForResponse 优先返回项目里的 plan.json；
// 旧项目没有 Plan 时，从 Recipe 反推一份兼容计划，保证 Plan 审阅页始终可用。
func projectPlanForResponse(root string, item project) any {
	if projectMode(item) != "template" {
		return nil
	}
	var plan map[string]any
	path := filepath.Join(root, metadataDir, projectDir, item.ID, "plan.json")
	if readJSON(path, &plan) == nil && len(plan) > 0 {
		return plan
	}
	if derived, err := planFromRecipe(item.Recipe); err == nil {
		raw, _ := json.Marshal(derived)
		var out map[string]any
		if json.Unmarshal(raw, &out) == nil {
			return out
		}
	}
	return nil
}

func projectJobs(root, projectID string) []job {
	entries, err := os.ReadDir(filepath.Join(root, metadataDir, jobDir))
	if err != nil {
		return []job{}
	}
	items := make([]job, 0)
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		// Workers, recipe snapshots and receipts live beside <job_id>.json.
		if entry.IsDir() || !ok || !idPattern.MatchString(id) {
			continue
		}
		var item job
		if readJSON(filepath.Join(root, metadataDir, jobDir, entry.Name()), &item) == nil && item.ID == id && item.ProjectID == projectID {
			items = append(items, item)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].UpdatedAt > items[j].UpdatedAt })
	return items
}

func projectArtifacts(root, projectID string) []artifact {
	dir := filepath.Join(root, metadataDir, artifactDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []artifact{}
	}
	items := make([]artifact, 0)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var item artifact
		sidecar := filepath.Join(dir, entry.Name())
		if readArtifactIndex(root, sidecar, &item) != nil || item.ProjectID != projectID {
			continue
		}
		if item.Path != "" && resolveArtifactRecord(root, &item) != nil {
			continue
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	items = visibleTimelineRenders(root, items)
	labelDeliveries(root, projectID, items)
	return items
}

func latestJob(items []job) any {
	if len(items) == 0 {
		return nil
	}
	return items[0]
}

func latestArtifact(items []artifact, prefix string) any {
	for _, item := range items {
		if strings.HasPrefix(item.Kind, prefix) && item.Ready {
			return item
		}
	}
	return nil
}

func projectUpdate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return map[string]any{
			"state":     "blocked",
			"blockers":  []map[string]any{issue("project_stale", "project", "项目已被其他会话更新", "重新调用 project.get 获取最新项目后重试")},
			"retryable": true,
			"project":   item,
		}, nil
	}
	if in.Name != "" {
		name := strings.TrimSpace(in.Name)
		if item.NamingPolicyVersion == "1" {
			var nameErr error
			name, nameErr = normalizeProjectName(name)
			if nameErr != nil {
				return nil, himindjsonrpc.InvalidParams(nameErr.Error())
			}
			if item.NamingPolicyVersion == "1" && name != item.Name {
				return nil, himindjsonrpc.InvalidParams("项目改名需通过命名迁移计划同步调整文件夹")
			}
		}
		item.Name = name
	}
	if in.Description != "" {
		item.Description = in.Description
	}
	if strings.TrimSpace(in.CreativeBrief) != "" {
		item.CreativeBrief = strings.TrimSpace(in.CreativeBrief)
	}
	if in.Recipe != nil {
		validationRecipe := in.Recipe
		if materialized, refErr := materializeRecipe(root, in.Recipe); refErr != nil {
			return map[string]any{
				"state":     "blocked",
				"blockers":  []map[string]any{issue("ref_unresolved", "recipe", refErr.Error(), "检查 $ref 的 scheme（plugin: / workspace:）与相对路径")},
				"retryable": true,
			}, nil
		} else {
			validationRecipe = materialized
		}
		issues := validateRecipe(validationRecipe, &item)
		if len(issues) > 0 {
			return map[string]any{"state": "blocked", "blockers": issues, "next_steps": []string{"修复 Recipe 后重新调用 project.update"}}, nil
		}
		item.Recipe = in.Recipe
		item.Template = asString(in.Recipe["template_id"])
		item.Style = asString(in.Recipe["style_id"])
	}
	if in.Name == "" && in.Description == "" && in.CreativeBrief == "" && in.Recipe == nil {
		return nil, himindjsonrpc.InvalidParams("至少提供 name、description、creative_brief 或 recipe")
	}
	item.Revision++
	item.UpdatedAt = now()
	projectPath := filepath.Join(root, metadataDir, projectDir, item.ID)
	if err := writeJSON(filepath.Join(projectPath, "project.json"), item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if in.Recipe != nil {
		if err := writeJSON(filepath.Join(projectPath, "recipe.json"), item.Recipe); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	if item.CreativeBrief != "" {
		if err := os.WriteFile(filepath.Join(projectPath, "brief.md"), []byte(item.CreativeBrief+"\n"), 0644); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	return map[string]any{"project": item, "workspace_root": root, "updated": true}, nil
}

func recipeValidate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	recipe, item, err := resolveRecipe(root, in)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	// 物化数据资产引用：作业快照里始终是完整数据。
	recipe, refErr := materializeRecipe(root, recipe)
	if refErr != nil {
		return map[string]any{
			"state": "blocked",
			"blockers": []map[string]any{
				issue("ref_unresolved", "recipe", refErr.Error(), "检查 $ref 的 scheme（plugin: / workspace:）与相对路径"),
			},
			"retryable": true,
		}, nil
	}
	issues := validateRecipe(recipe, item)
	result := map[string]any{"valid": len(issues) == 0, "issues": issues, "recipe": recipe}
	if item != nil {
		result["project_id"] = item.ID
	}
	return result, nil
}

func previewPlayer(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	recipe, item, err := resolveRecipe(root, in)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	// 物化数据资产引用：作业快照里始终是完整数据。
	recipe, refErr := materializeRecipe(root, recipe)
	if refErr != nil {
		return map[string]any{
			"state": "blocked",
			"blockers": []map[string]any{
				issue("ref_unresolved", "recipe", refErr.Error(), "检查 $ref 的 scheme（plugin: / workspace:）与相对路径"),
			},
			"retryable": true,
		}, nil
	}
	issues := validateRecipe(recipe, item)
	if len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues, "next_steps": []string{"修复 Recipe 后重新调用 preview.player"}}, nil
	}
	return startPlayerPreview(root, item, recipe)
}

func previewStart(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	recipe, item, err := resolveRecipe(root, in)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	// 物化数据资产引用：作业快照里始终是完整数据。
	recipe, refErr := materializeRecipe(root, recipe)
	if refErr != nil {
		return map[string]any{
			"state": "blocked",
			"blockers": []map[string]any{
				issue("ref_unresolved", "recipe", refErr.Error(), "检查 $ref 的 scheme（plugin: / workspace:）与相对路径"),
			},
			"retryable": true,
		}, nil
	}
	issues := validateRecipe(recipe, item)
	if len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues, "next_steps": []string{"修复 Recipe 后重新调用 preview.start"}}, nil
	}
	templateItem, _ := findTemplate(asString(recipe["template_id"]))
	styleItem, _ := findStyle(asString(recipe["style_id"]))
	jobID := newID("preview")
	jobRoot := filepath.Join(root, metadataDir, jobDir)
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(jobRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	artifactID := newID("preview-artifact")
	artifactPath := filepath.Join(artifactRoot, artifactID+".html")
	page := previewPage{ProjectName: item.Name, Template: templateItem, Style: styleItem, Recipe: recipe, GeneratedAt: now()}
	if err := writePreview(artifactPath, page); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	artifactItem, err := makeArtifact(artifactID, "preview/html", artifactPath, item.ID, "storyboard", true)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	jobItem := job{ID: jobID, ProjectID: item.ID, Stage: "preview", Status: "completed", Progress: 100, ArtifactID: artifactItem.ID, ArtifactPath: artifactPath, Message: "故事板预览已生成，可在浏览器中打开 path", CreatedAt: now(), UpdatedAt: now()}
	jobRecord := jobItem
	jobRecord.ArtifactPath = workspaceRelativePath(root, artifactPath)
	if err := writeJSON(filepath.Join(jobRoot, jobID+".json"), jobRecord); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"job": jobItem, "artifact": artifactItem, "preview": map[string]any{"adapter": "storyboard", "path": artifactPath, "openable": true}, "next": "记录反馈后可再次调用 preview.start"}, nil
}

func jobStatus(in requestInput, stage string) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.JobID) {
		return nil, himindjsonrpc.InvalidParams("job_id is required")
	}
	var item job
	if err := readJSON(filepath.Join(root, metadataDir, jobDir, in.JobID+".json"), &item); err != nil {
		return nil, himindjsonrpc.InvalidParams("job not found")
	}
	if item.Adapter == "artifact-inspection" && (item.Status == "queued" || item.Status == "quality") && !inspectionLive(item) {
		item.Status = "failed"
		item.Message = "检查进程中断，可对原文件复检"
	}
	if item.Stage != stage {
		return nil, himindjsonrpc.InvalidParams("job stage mismatch")
	}
	if item.ArtifactPath != "" {
		path, _ := resolveArtifactFile(root, item.ArtifactPath)
		item.ArtifactPath = path
	}
	if item.Adapter == "timeline-ffmpeg" {
		if item.Status != "completed" && item.Status != "failed" && item.Status != "cancelled" {
			updated, parseErr := time.Parse(time.RFC3339, item.UpdatedAt)
			if parseErr != nil || time.Since(updated) > 30*time.Second {
				item.Status, item.Message = "failed", "导出工作进程已中断，可重新导出。"
			}
		}
		result := map[string]any{"job": item, "state": item.Status}
		if item.Status == "completed" && idPattern.MatchString(item.ArtifactID) {
			artifactItem, _, err := findArtifactRecord(root, item.ProjectID, item.ArtifactID)
			if err != nil {
				return nil, himindjsonrpc.InternalError("导出产物记录不可用，请检查项目产物库。")
			}
			item.ArtifactPath = artifactItem.Path
			result["job"] = item
			result["artifact"] = artifactItem
			result["warnings"] = item.QualityReport["warnings"]
		}
		return result, nil
	}
	return map[string]any{"job": item}, nil
}

func jobCancel(in requestInput, stage string) (any, *himindjsonrpc.Error) {
	result, rpcError := jobStatus(in, stage)
	if rpcError != nil {
		return nil, rpcError
	}
	item := result.(map[string]any)["job"].(job)
	if item.Status == "completed" || item.Status == "failed" || item.Status == "cancelled" {
		return map[string]any{"job": item, "cancelled": false, "message": "任务已结束，无需取消"}, nil
	}
	if item.Adapter == "timeline-ffmpeg" || item.Adapter == "artifact-inspection" {
		root, _ := workspace(in.WorkspaceRoot)
		marker := filepath.Join(root, metadataDir, jobDir, item.ID+".json.cancel")
		if err := os.WriteFile(marker, []byte("cancel\n"), 0600); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"job": item, "cancelled": false, "cancel_requested": true, "message": "已请求取消，等待导出工作进程确认"}, nil
	}
	item.Status = "cancelled"
	item.UpdatedAt = now()
	root, _ := workspace(in.WorkspaceRoot)
	if err := writeJSON(filepath.Join(root, metadataDir, jobDir, in.JobID+".json"), item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"job": item, "cancelled": true}, nil
}

func feedbackRecord(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) || strings.TrimSpace(in.Category) == "" || strings.TrimSpace(in.Feedback) == "" {
		return nil, himindjsonrpc.InvalidParams("project_id, category and feedback are required")
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !contains([]string{"style", "layout", "motion", "data", "narrative", "quality"}, in.Category) {
		return nil, himindjsonrpc.InvalidParams("category must be one of style, layout, motion, data, narrative, quality")
	}
	if in.PreviewJobID != "" {
		var preview job
		if err := readJSON(filepath.Join(root, metadataDir, jobDir, in.PreviewJobID+".json"), &preview); err != nil || preview.Stage != "preview" || preview.ProjectID != item.ID {
			return nil, himindjsonrpc.InvalidParams("preview_job_id does not belong to project")
		}
	}
	accepted := false
	if in.Accepted != nil {
		accepted = *in.Accepted
	}
	entry := map[string]any{"id": newID("feedback"), "project_id": item.ID, "category": in.Category, "feedback": in.Feedback, "accepted": accepted, "preview_job_id": in.PreviewJobID, "created_at": now()}
	feedbackPath := filepath.Join(root, metadataDir, projectDir, item.ID, "feedback.jsonl")
	if err := appendJSONLine(feedbackPath, entry); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"recorded": true, "feedback": entry, "promotion": map[string]any{"eligible": accepted, "next": "重复反馈确认后交由 video-style-curator 生成模板变体候选"}}, nil
}

func feedbackList(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	if _, err := loadProject(root, in.ProjectID); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	entries := feedbackEntriesWithStatus(root, in.ProjectID)
	items := make([]any, 0, len(entries))
	pending := 0
	for _, entry := range entries {
		if in.AcceptedOnly && entry["accepted"] != true {
			continue
		}
		if entry["status"] == "open" {
			pending++
		}
		items = append(items, entry)
	}
	return map[string]any{"items": items, "total": len(items), "pending": pending, "project_id": in.ProjectID}, nil
}
func candidateSave(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) || strings.TrimSpace(in.CandidateType) == "" {
		return nil, himindjsonrpc.InvalidParams("project_id and candidate_type are required")
	}
	if _, err := loadProject(root, in.ProjectID); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !contains([]string{"template_variant", "style_pack", "quality_rule"}, in.CandidateType) {
		return nil, himindjsonrpc.InvalidParams("candidate_type must be template_variant, style_pack or quality_rule")
	}
	if len(in.Changes) == 0 {
		return nil, himindjsonrpc.InvalidParams("changes is required")
	}
	if len(in.Evidence) == 0 {
		return nil, himindjsonrpc.InvalidParams("evidence is required")
	}
	for _, ref := range in.SourceManifestRefs {
		if _, err := loadAtelierSourceManifest(root, ref); err != nil {
			return nil, himindjsonrpc.InvalidParams("source manifest not found: " + strings.TrimSpace(ref))
		}
	}
	if in.BaseTemplateID != "" {
		templateItem, ok := findTemplate(in.BaseTemplateID)
		if !ok || (in.BaseTemplateVersion != "" && in.BaseTemplateVersion != templateItem.Version) {
			return nil, himindjsonrpc.InvalidParams("base_template_id or version not found")
		}
	}
	if in.BaseStyleID != "" {
		version := strings.TrimSpace(in.BaseStyleVersion)
		if version == "" {
			if _, packExists := findAssetPack(root, in.BaseStyleID, ""); packExists {
				return nil, himindjsonrpc.InvalidParams("asset pack base_style_version is required")
			}
		}
		styleItem, styleOK := findStyle(in.BaseStyleID)
		if styleOK && version != "" && version != styleItem.Version {
			styleOK = false
		}
		if !styleOK {
			if version == "" {
				return nil, himindjsonrpc.InvalidParams("asset pack base_style_version is required")
			}
			if _, packOK := findAssetPack(root, in.BaseStyleID, version); !packOK {
				return nil, himindjsonrpc.InvalidParams("base_style_id or version not found")
			}
		}
	}
	item := candidate{
		ID:                  newID("candidate"),
		ProjectID:           in.ProjectID,
		CandidateType:       in.CandidateType,
		BaseTemplateID:      in.BaseTemplateID,
		BaseTemplateVersion: in.BaseTemplateVersion,
		BaseStyleID:         in.BaseStyleID,
		BaseStyleVersion:    in.BaseStyleVersion,
		Changes:             in.Changes,
		Evidence:            in.Evidence,
		SourceFeedbackIDs:   in.SourceFeedbackIDs,
		SourceManifestRefs:  append([]string(nil), in.SourceManifestRefs...),
		Status:              "proposed",
		CreatedAt:           now(),
	}
	path := filepath.Join(root, metadataDir, "candidates", item.ID+".json")
	if err := writeJSON(path, item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"candidate":      item,
		"candidate_path": path,
		"next":           []string{"调用 candidate.get 或 candidate.list 复核", "生成 Golden Preview 并通过 quality.check 后，再把候选变更提交到扩展源仓库"},
	}, nil
}

func candidateList(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	entries, readErr := os.ReadDir(filepath.Join(root, metadataDir, "candidates"))
	if readErr != nil && !os.IsNotExist(readErr) {
		return nil, himindjsonrpc.InternalError(readErr.Error())
	}
	items := make([]candidate, 0)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var item candidate
		if err := readJSON(filepath.Join(root, metadataDir, "candidates", entry.Name()), &item); err != nil {
			continue
		}
		if in.ProjectID != "" && item.ProjectID != in.ProjectID {
			continue
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	return map[string]any{"items": items, "total": len(items)}, nil
}

func candidateGet(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.CandidateID) {
		return nil, himindjsonrpc.InvalidParams("candidate_id is required")
	}
	var item candidate
	path := filepath.Join(root, metadataDir, "candidates", in.CandidateID+".json")
	if err := readJSON(path, &item); err != nil {
		return nil, himindjsonrpc.InvalidParams("candidate not found")
	}
	return map[string]any{"candidate": item, "candidate_path": path}, nil
}

func qualityCheck(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if item, loadErr := loadProject(root, in.ProjectID); loadErr == nil && projectMode(item) == "code" {
		return qualityCheckCode(root, item)
	}
	recipe, item, err := resolveRecipe(root, in)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	// 物化数据资产引用：作业快照里始终是完整数据。
	recipe, refErr := materializeRecipe(root, recipe)
	if refErr != nil {
		return map[string]any{
			"state": "blocked",
			"blockers": []map[string]any{
				issue("ref_unresolved", "recipe", refErr.Error(), "检查 $ref 的 scheme（plugin: / workspace:）与相对路径"),
			},
			"retryable": true,
		}, nil
	}
	issues := validateRecipe(recipe, item)
	checks := []map[string]any{
		{"id": "template", "passed": findTemplateValue(recipe["template_id"])},
		{"id": "style", "passed": findStyleValue(recipe["style_id"])},
		{"id": "duration", "passed": numberValue(recipe["duration_seconds"]) >= 1 && numberValue(recipe["duration_seconds"]) <= 300},
		{"id": "canvas", "passed": canvasValid(recipe)},
		{"id": "data", "passed": dataPresent(recipe)},
		{"id": "safe_area", "passed": safeAreaValid(recipe)},
	}
	passed := len(issues) == 0
	for _, check := range checks {
		if !check["passed"].(bool) {
			passed = false
		}
	}
	return map[string]any{"passed": passed, "checks": checks, "issues": issues, "project_id": item.ID, "next": map[string]any{"render": "passed 时可调用 render.start", "fix": "失败时修改 Recipe 后重新校验"}}, nil
}

func renderStart(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	hasTimeline := strings.TrimSpace(in.Timeline.Schema) != "" || len(in.Timeline.Tracks) > 0
	if in.RenderRetention != "" && (!hasTimeline || !in.Background) {
		return nil, himindjsonrpc.InvalidParams("render_retention requires a background timeline render")
	}
	if hasTimeline {
		if p, err := loadProject(root, in.ProjectID); err == nil {
			if blockers := checkDecisions(root, p, &in.Timeline, ""); len(blockers) > 0 {
				return map[string]any{"state": "blocked", "blockers": blockers}, nil
			}
		}
		if in.Background {
			return startTimelineBackgroundRender(root, in)
		}
		return renderTimeline(root, in)
	}
	if item, loadErr := loadProject(root, in.ProjectID); loadErr == nil && projectMode(item) == "code" {
		return startCodeRender(root, item, in)
	}
	recipe, item, err := resolveRecipe(root, in)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if item != nil && item.ID != "" {
		if blockers := checkDecisions(root, *item, nil, ""); len(blockers) > 0 {
			return map[string]any{"state": "blocked", "blockers": blockers}, nil
		}
	}
	// 物化数据资产引用：作业快照里始终是完整数据。
	recipe, refErr := materializeRecipe(root, recipe)
	if refErr != nil {
		return map[string]any{
			"state": "blocked",
			"blockers": []map[string]any{
				issue("ref_unresolved", "recipe", refErr.Error(), "检查 $ref 的 scheme（plugin: / workspace:）与相对路径"),
			},
			"retryable": true,
		}, nil
	}
	issues := validateRecipe(recipe, item)
	if len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues, "next_steps": []string{"先完成 recipe.validate 和 quality.check"}}, nil
	}
	adapter := asString(recipe["adapter"])
	if adapter == "" {
		adapter = "remotion"
	}
	if adapter == "remotion" {
		return startRemotionRender(root, item, recipe, in)
	}
	jobID := newID("render")
	jobRoot := filepath.Join(root, metadataDir, jobDir)
	if err := os.MkdirAll(jobRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	recipePath := filepath.Join(jobRoot, jobID+".recipe.json")
	if err := writeJSON(recipePath, recipe); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	recipeHash, err := fileSHA256(recipePath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	jobItem := job{ID: jobID, ProjectID: item.ID, Stage: "render", Status: "waiting_adapter", Progress: 0, RecipePath: recipePath, RecipeSHA256: recipeHash, Message: "等待已注册的渲染适配器接管", CreatedAt: now(), UpdatedAt: now()}
	if err := writeJSON(filepath.Join(jobRoot, jobID+".json"), jobItem); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"job": jobItem, "adapter": adapter, "recipe_path": recipePath, "next": "由对应 Renderer Adapter 读取 recipe_path 生成视频，再调用 render.complete 回写产物"}, nil
}

func renderComplete(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.JobID) {
		return nil, himindjsonrpc.InvalidParams("job_id is required")
	}
	var item job
	jobPath := filepath.Join(root, metadataDir, jobDir, in.JobID+".json")
	if err := readJSON(jobPath, &item); err != nil || item.Stage != "render" {
		return nil, himindjsonrpc.InvalidParams("render job not found")
	}
	if item.Status == "completed" || item.Status == "failed" || item.Status == "cancelled" {
		return map[string]any{"job": item, "updated": false, "message": "任务已结束"}, nil
	}
	status := in.Status
	if status == "" {
		status = "completed"
	}
	if status != "completed" && status != "failed" {
		return nil, himindjsonrpc.InvalidParams("status must be completed or failed")
	}
	if status == "failed" {
		if strings.TrimSpace(in.Message) == "" {
			return nil, himindjsonrpc.InvalidParams("message is required for failed render")
		}
		item.Status = status
		item.Progress = 100
		item.Message = in.Message
		item.UpdatedAt = now()
		if err := writeJSON(jobPath, item); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"job": item, "updated": true}, nil
	}
	if strings.TrimSpace(in.ArtifactPath) == "" {
		return nil, himindjsonrpc.InvalidParams("artifact_path is required for completed render")
	}
	artifactPath, err := workspaceFile(root, in.ArtifactPath)
	if err != nil {
		return map[string]any{
			"state":     "blocked",
			"blockers":  []map[string]any{issue("artifact_outside_workspace", "artifact", err.Error(), "将渲染产物写入 workspace_root 内后重试")},
			"retryable": false,
		}, nil
	}
	info, err := os.Stat(artifactPath)
	if err != nil || info.IsDir() {
		return nil, himindjsonrpc.InvalidParams("artifact_path must be an existing file inside workspace_root")
	}
	kind := in.ArtifactKind
	if kind == "" {
		kind = "video/mp4"
	}
	if !strings.HasPrefix(kind, "video/") {
		return nil, himindjsonrpc.InvalidParams("artifact_kind must start with video/")
	}
	artifactID := newID("video-artifact")
	archivedPath, err := archiveVideoArtifact(root, artifactID, kind, artifactPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	artifactItem, err := makeArtifact(artifactID, kind, archivedPath, item.ProjectID, in.Renderer, true)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.Status = "completed"
	item.Progress = 100
	item.ArtifactID = artifactItem.ID
	item.ArtifactPath = archivedPath
	item.Message = "最终视频已生成"
	item.UpdatedAt = now()
	jobRecord := item
	jobRecord.ArtifactPath = workspaceRelativePath(root, archivedPath)
	if err := writeJSON(jobPath, jobRecord); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"job": item, "artifact": artifactItem, "updated": true}, nil
}

func artifactExport(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ArtifactID) {
		return nil, himindjsonrpc.InvalidParams("artifact_id is required")
	}
	item, sidecar, lookupErr := findArtifactRecord(root, "", in.ArtifactID)
	if lookupErr == nil {
		if item.QualityStatus == "error" && !in.AllowFailed {
			return map[string]any{"state": "blocked", "artifact": item, "path": item.Path, "reason_code": "ARTIFACT_QUALITY_INCOMPLETE", "blockers": []map[string]any{issue("ARTIFACT_QUALITY_FAILED", "artifact", "检查未完成，原文件已保留", "对原件重新检查")}, "retryable": true, "next": "media.workbench.quality.artifact.record"}, nil
		}
		if item.QualityStatus == "failed" && !in.AllowFailed {
			return map[string]any{
				"state": "blocked", "artifact": item, "path": item.Path,
				"blockers":  []map[string]any{issue("ARTIFACT_QUALITY_FAILED", "artifact", "成片存在质量问题，请查看检查报告", "修复 quality_report 中的失败项并重新渲染；仅调试时可传 allow_failed=true")},
				"retryable": true, "next": "修复质量失败项后重新渲染，再调用 artifact.export",
			}, nil
		}
		if item.SHA256 != "" {
			if err := verifyArtifactDigest(item.Path, item.SHA256); err != nil {
				return nil, himindjsonrpc.InvalidParams(err.Error())
			}
		}
		addPublicationAvailability(&item)
		return map[string]any{"artifact": item, "path": item.Path, "exported": true}, nil
	}
	if sidecar != "" || !os.IsNotExist(lookupErr) {
		return nil, himindjsonrpc.InvalidParams(lookupErr.Error())
	}
	// Older exports could consist of a single unindexed file.
	dir := filepath.Join(root, metadataDir, artifactDir)
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.IsDir() || strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())) != in.ArtifactID ||
			filepath.Ext(entry.Name()) == ".json" {
			continue
		}
		path, err := workspaceFile(root, filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		if _, err := os.Lstat(path + ".json"); !os.IsNotExist(err) {
			return nil, himindjsonrpc.InvalidParams("artifact index is unavailable or invalid")
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return map[string]any{"artifact_id": in.ArtifactID, "path": path, "exported": true}, nil
		}
	}
	return nil, himindjsonrpc.InvalidParams("artifact not found")
}

func artifactOpen(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ArtifactID) {
		return nil, himindjsonrpc.InvalidParams("artifact_id is required")
	}
	item, _, err := findArtifactRecord(root, "", in.ArtifactID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("artifact unavailable: " + err.Error())
	}
	if !item.Ready && in.PublishedArtifactPath == "" {
		return nil, himindjsonrpc.InvalidParams("artifact not ready")
	}
	artifactPath := item.Path
	digest := item.SHA256
	if in.PublishedArtifactPath != "" {
		artifactPath, digest = recordedDeliveryFile(item, in.PublishedArtifactPath)
		if artifactPath == "" || digest == "" {
			return nil, himindjsonrpc.InvalidParams("未找到对应的导出文件记录")
		}
	}
	mode := strings.ToLower(strings.TrimSpace(in.OpenMode))
	if mode == "" {
		mode = "file"
	}
	if mode != "file" && mode != "folder" {
		return nil, himindjsonrpc.InvalidParams("mode must be file or folder")
	}
	target := artifactPath
	if mode == "folder" {
		target = filepath.Dir(artifactPath)
		if info, err := os.Stat(target); err != nil || !info.IsDir() {
			return nil, himindjsonrpc.InvalidParams("导出文件夹当前不可用")
		}
	} else if digest != "" {
		if err := verifyArtifactDigest(artifactPath, digest); err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		if mode == "folder" {
			command = exec.Command("explorer.exe", target)
		} else {
			command = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target)
		}
	case "darwin":
		command = exec.Command("open", target)
	default:
		command = exec.Command("xdg-open", target)
	}
	if err := command.Start(); err != nil {
		return map[string]any{
			"state":     "blocked",
			"blockers":  []map[string]any{issue("artifact_open_failed", "artifact", "系统未能打开产物", "确认当前系统存在文件管理器并手动打开返回的 path")},
			"retryable": true,
			"artifact":  item,
			"path":      artifactPath,
		}, nil
	}
	go func() { _ = command.Wait() }()
	return map[string]any{"opened": true, "mode": mode, "artifact": item, "path": artifactPath, "target": target}, nil
}

const (
	maxArtifactChunkBytes  int64 = 8 << 20
	maxInlineArtifactBytes int64 = 64 << 20
)

// artifactRead returns artifact content as base64 for inline preview/playback.
// Callers that may receive large artifacts request bounded chunks via
// offset/max_bytes so each JSON-RPC response stays below the host limit.
func artifactRead(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ArtifactID) {
		return nil, himindjsonrpc.InvalidParams("artifact_id is required")
	}
	if in.Offset < 0 {
		return nil, himindjsonrpc.InvalidParams("offset must be zero or greater")
	}
	if in.MaxBytes < 0 {
		return nil, himindjsonrpc.InvalidParams("max_bytes must be positive")
	}
	item, _, err := findArtifactRecord(root, "", in.ArtifactID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("artifact unavailable: " + err.Error())
	}
	if !item.Ready {
		return nil, himindjsonrpc.InvalidParams("artifact not ready")
	}
	artifactPath := item.Path
	if in.Playback && (in.Offset != 0 || in.MaxBytes != 0) {
		return nil, himindjsonrpc.InvalidParams("播放请求与分页读取不能同时使用")
	}
	if !in.Playback && in.Offset == 0 && item.SHA256 != "" {
		if err := verifyArtifactDigest(artifactPath, item.SHA256); err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	info, statErr := os.Stat(artifactPath)
	if statErr != nil || !info.Mode().IsRegular() {
		return nil, himindjsonrpc.InvalidParams("artifact file is missing")
	}

	if in.Playback {
		if item.Size > 0 && info.Size() != item.Size {
			return nil, himindjsonrpc.InvalidParams("视频大小已变化，请更新登记后重试")
		}
		return map[string]any{"stream_url": playbackURL(item), "size": info.Size(), "kind": item.Kind, "integrity": previewIntegrity(item, info)}, nil
	}
	paged := in.Offset != 0 || in.MaxBytes != 0
	if paged {
		maxBytes := in.MaxBytes
		if maxBytes == 0 {
			maxBytes = maxArtifactChunkBytes
		}
		if maxBytes > maxArtifactChunkBytes {
			return nil, himindjsonrpc.InvalidParams("max_bytes must not exceed 8 MiB")
		}
		if in.Offset > info.Size() {
			return nil, himindjsonrpc.InvalidParams("offset exceeds artifact size")
		}
		file, openErr := os.Open(artifactPath)
		if openErr != nil {
			return map[string]any{
				"state":     "blocked",
				"blockers":  []map[string]any{issue("artifact_read_failed", "artifact", "产物读取失败", "重试或使用 artifact.open 打开")},
				"retryable": true,
			}, nil
		}
		defer file.Close()
		if _, seekErr := file.Seek(in.Offset, io.SeekStart); seekErr != nil {
			return map[string]any{
				"state":     "blocked",
				"blockers":  []map[string]any{issue("artifact_read_failed", "artifact", "产物读取失败", "重试或使用 artifact.open 打开")},
				"retryable": true,
			}, nil
		}
		buffer := make([]byte, int(maxBytes))
		n, readErr := io.ReadFull(file, buffer)
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return map[string]any{
				"state":     "blocked",
				"blockers":  []map[string]any{issue("artifact_read_failed", "artifact", "产物读取失败", "重试或使用 artifact.open 打开")},
				"retryable": true,
			}, nil
		}
		content := buffer[:n]
		nextOffset := in.Offset + int64(n)
		return map[string]any{
			"artifact":    item,
			"kind":        item.Kind,
			"size":        info.Size(),
			"offset":      in.Offset,
			"next_offset": nextOffset,
			"eof":         nextOffset >= info.Size(),
			"base64":      base64.StdEncoding.EncodeToString(content),
		}, nil
	}

	if info.Size() > maxInlineArtifactBytes {
		return map[string]any{
			"state":     "blocked",
			"blockers":  []map[string]any{issue("artifact_too_large", "artifact", "产物超过 64MB，无法一次性内嵌", "使用分页参数 offset/max_bytes 读取，或调用 artifact.open 在系统应用中打开")},
			"retryable": false,
		}, nil
	}
	content, readErr := os.ReadFile(artifactPath)
	if readErr != nil {
		return map[string]any{
			"state":     "blocked",
			"blockers":  []map[string]any{issue("artifact_read_failed", "artifact", "产物读取失败", "重试或使用 artifact.open 打开")},
			"retryable": true,
		}, nil
	}
	return map[string]any{
		"artifact": item,
		"kind":     item.Kind,
		"size":     info.Size(),
		"offset":   int64(0),
		"eof":      true,
		"base64":   base64.StdEncoding.EncodeToString(content),
	}, nil
}

func resolveRecipe(root string, in requestInput) (map[string]any, *project, error) {
	projectID := projectIDFromInput(in)
	if in.Recipe != nil {
		if projectID == "" {
			return in.Recipe, &project{ID: "adhoc", Name: "未命名视频", Template: asString(in.Recipe["template_id"]), Style: asString(in.Recipe["style_id"])}, nil
		}
	}
	if !idPattern.MatchString(projectID) {
		return nil, nil, fmt.Errorf("project_id is required unless recipe is supplied")
	}
	item, err := loadProject(root, projectID)
	if err != nil {
		return nil, nil, err
	}
	if in.Recipe != nil {
		item.Recipe = in.Recipe
	}
	return item.Recipe, &item, nil
}

func validateRecipe(recipe map[string]any, item *project) []map[string]any {
	issues := make([]map[string]any, 0)
	templateID := asString(recipe["template_id"])
	styleID := asString(recipe["style_id"])
	templateItem, templateOK := findTemplate(templateID)
	styleItem, styleOK := findStyle(styleID)
	if !templateOK {
		issues = append(issues, issue("template_not_found", "recipe", "template_id 无效", "先调用 template.list 选择已注册模板"))
	}
	if !styleOK {
		issues = append(issues, issue("style_not_found", "recipe", "style_id 无效", "先调用 style.list 选择已注册风格"))
	}
	if templateOK && styleOK && !contains(templateItem.CompatibleStyle, styleItem.ID) {
		issues = append(issues, issue("style_incompatible", "recipe", "模板不支持该风格", "改用兼容风格或选择其他模板"))
	}
	if templateOK {
		if version := asString(recipe["template_version"]); version != "" && version != templateItem.Version {
			issues = append(issues, issue("template_version_not_found", "recipe", "template_version 不存在或已失效", "调用 template.describe 获取当前版本并更新 Recipe"))
		}
	}
	if styleOK {
		if version := asString(recipe["style_version"]); version != "" && version != styleItem.Version {
			issues = append(issues, issue("style_version_not_found", "recipe", "style_version 不存在或已失效", "调用 style.describe 获取当前版本并更新 Recipe"))
		}
	}
	adapter := asString(recipe["adapter"])
	if adapter == "" {
		adapter = "remotion"
	}
	if !adapterAvailable(adapter) {
		issues = append(issues, issue("adapter_not_found", "renderer", "未声明该渲染适配器", "调用 catalog.list 选择已声明的 adapter"))
	}
	duration := numberValue(recipe["duration_seconds"])
	if duration < 1 || duration > 300 {
		issues = append(issues, issue("duration_out_of_range", "recipe", "时长必须在 1 到 300 秒之间", "调整 duration_seconds"))
	}
	if !canvasValid(recipe) {
		issues = append(issues, issue("canvas_invalid", "recipe", "画布尺寸必须是正整数", "设置 width、height 和 fps"))
	}
	if !dataPresent(recipe) {
		issues = append(issues, issue("data_missing", "recipe", "缺少可渲染数据", "提供 data 对象或 items 数组"))
	} else if templateOK && templateItem.DataContract != "" {
		issues = append(issues, validateTemplateData(templateItem, recipe)...)
	}
	if !safeAreaValid(recipe) {
		issues = append(issues, issue("safe_area_invalid", "recipe", "安全区必须为非负数且位于画布内", "调整 safe_area 与 canvas"))
	}
	if templateOK {
		for _, slot := range templateItem.Slots {
			if slot == "items" || slot == "title" || slot == "subtitle" || slot == "voiceover" || slot == "captions" || slot == "media" || slot == "map_data" || slot == "trend" || slot == "logo" || slot == "legend" || slot == "callouts" {
				if !slotPresent(recipe, slot) && slotRequired(templateItem, slot) {
					issues = append(issues, issue("slot_missing", "recipe", fmt.Sprintf("缺少模板插槽 %s", slot), "在 Recipe 顶层或 data 中补齐该插槽"))
				}
			}
		}
	}
	if item == nil {
		issues = append(issues, issue("project_missing", "workspace", "项目不存在", "先调用 project.create"))
	}
	return issues
}

func issue(code, stage, message, remediation string) map[string]any {
	return map[string]any{"code": code, "stage": stage, "message": message, "remediation": remediation, "retryable": true}
}

func writePreview(path string, page previewPage) error {
	const source = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.ProjectName}}</title>
<style>body{margin:0;background:#09111f;color:#eef5ff;font:16px system-ui,"Microsoft YaHei",sans-serif}main{width:min(760px,calc(100% - 32px));margin:32px auto}header{display:flex;justify-content:space-between;gap:16px;align-items:end;border-bottom:1px solid #263854;padding-bottom:20px}h1{margin:0;font-size:30px}p{color:#a9b9d1}.stage{margin:24px auto;max-width:420px;aspect-ratio:9/16;border-radius:14px;background:{{palette "background"}};border:1px solid #385274;padding:28px;box-sizing:border-box;display:flex;flex-direction:column;justify-content:space-between}.eyebrow{color:{{palette "accent"}};font-size:13px;letter-spacing:.08em;text-transform:uppercase}.title{font-size:34px;font-weight:700;line-height:1.1}.bars{display:grid;gap:10px}.bar{display:grid;grid-template-columns:28px 1fr auto;gap:10px;align-items:center}.track{height:13px;border-radius:10px;background:#1d2d45;overflow:hidden}.fill{height:100%;background:{{palette "accent"}}}.meta{font-size:12px;color:#9eb2cc}.facts{display:grid;grid-template-columns:repeat(3,1fr);gap:10px}.fact{padding:12px;background:#102039;border:1px solid #27415f;border-radius:8px}.fact strong{display:block;font-size:20px}.fact span{font-size:12px;color:#9eb2cc}.recipe{background:#0d1b30;border:1px solid #263854;padding:16px;border-radius:8px;overflow:auto;font-size:12px;white-space:pre-wrap}</style></head>
<body><main><header><div><div class="eyebrow">预览 · {{.Template.Name}}</div><h1>{{.ProjectName}}</h1><p>{{.Style.Name}} · {{.Template.Adapter}} · {{.GeneratedAt}}</p></div><div class="meta">{{.Template.DurationSeconds}} 秒</div></header>
<section class="stage"><div><div class="eyebrow">{{.Template.Family}}</div><div class="title">{{value .Recipe "title"}}</div><p>{{value .Recipe "subtitle"}}</p></div><div class="bars">{{range $index, $item := items .Recipe}}<div class="bar"><span>{{$index | plusOne}}</span><div class="track"><div class="fill" style="width:{{percent $item}}%"></div></div><strong>{{value $item "name"}}</strong></div>{{end}}</div><div class="facts"><div class="fact"><strong>{{value .Recipe "duration_seconds"}}</strong><span>秒</span></div><div class="fact"><strong>{{lenItems .Recipe}}</strong><span>数据项</span></div><div class="fact"><strong>{{.Style.Name}}</strong><span>风格</span></div></div></section>
<h2>Recipe 快照</h2><div class="recipe">{{json .Recipe}}</div></main></body></html>`
	funcs := template.FuncMap{
		"palette": func(key string) string {
			if value, ok := page.Style.Palette[key].(string); ok {
				return value
			}
			return "#12233d"
		},
		"value": func(input any, key string) string {
			if object, ok := input.(map[string]any); ok {
				return asString(object[key])
			}
			return ""
		},
		"items": func(recipe map[string]any) []any {
			if values, ok := recipe["items"].([]any); ok {
				return values
			}
			if data, ok := recipe["data"].(map[string]any); ok {
				if values, ok := data["items"].([]any); ok {
					return values
				}
			}
			return []any{}
		},
		"lenItems": func(recipe map[string]any) int { return lenItems(recipe) },
		"plusOne":  func(value int) int { return value + 1 },
		"percent": func(input any) int {
			if object, ok := input.(map[string]any); ok {
				value := numberValue(object["value"])
				if value > 100 {
					value = 100
				}
				return value
			}
			return 0
		},
		"json": func(input any) string { data, _ := json.MarshalIndent(input, "", "  "); return string(data) },
	}
	tmpl, err := template.New("preview").Funcs(funcs).Parse(source)
	if err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return tmpl.Execute(file, page)
}

func workspace(input string) (string, error) {
	if strings.TrimSpace(input) == "" {
		return "", fmt.Errorf("workspace_root is required")
	}
	root, err := filepath.Abs(input)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("workspace_root must be an existing directory")
	}
	return root, nil
}

func workspaceFile(root, input string) (string, error) {
	if strings.TrimSpace(input) == "" {
		return "", fmt.Errorf("file path is required")
	}
	path := input
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("file path must stay inside workspace_root")
	}
	// A lexical path can still escape through a symlink. Render outputs are
	// existing files, so resolve both sides before accepting the artifact.
	if resolvedRoot, rootErr := filepath.EvalSymlinks(root); rootErr == nil {
		if resolvedPath, pathErr := filepath.EvalSymlinks(path); pathErr == nil {
			resolvedRel, relErr := filepath.Rel(resolvedRoot, resolvedPath)
			if relErr != nil || resolvedRel == ".." || strings.HasPrefix(resolvedRel, ".."+string(filepath.Separator)) || filepath.IsAbs(resolvedRel) {
				return "", fmt.Errorf("file path must stay inside workspace_root")
			}
		}
	}
	return path, nil
}

func loadProject(root, id string) (project, error) {
	if !idPattern.MatchString(id) {
		return project{}, fmt.Errorf("invalid project_id")
	}
	var item project
	if err := readJSON(filepath.Join(root, metadataDir, projectDir, id, "project.json"), &item); err != nil {
		return project{}, fmt.Errorf("project not found: %s", id)
	}
	return item, nil
}

func makeArtifact(id, kind, path, projectID, renderer string, ready bool) (artifact, error) {
	return makeArtifactWithLineage(id, kind, path, projectID, renderer, ready, nil)
}

func makeArtifactWithLineage(id, kind, path, projectID, renderer string, ready bool, lineage *renderLineage) (artifact, error) {
	item, err := describeArtifact(id, kind, path, projectID, renderer, ready, lineage)
	if err != nil {
		return artifact{}, err
	}
	if err := writeArtifactRecord(path+".json", item); err != nil {
		return artifact{}, err
	}
	return item, nil
}

func describeArtifact(id, kind, path, projectID, renderer string, ready bool, lineage *renderLineage) (artifact, error) {
	info, err := os.Stat(path)
	if err != nil {
		return artifact{}, err
	}
	hash, err := fileSHA256(path)
	if err != nil {
		return artifact{}, err
	}
	role := "artifact"
	switch {
	case strings.HasPrefix(strings.ToLower(renderer), "source"):
		role = "source"
	case strings.HasPrefix(kind, "video/"):
		role = "delivery"
	case strings.HasPrefix(kind, "image/"), strings.HasPrefix(kind, "audio/"):
		role = "media"
	}
	item := artifact{ID: id, Kind: kind, Title: filepath.Base(path), Role: role, Path: path, Size: info.Size(), FileModified: mediaModified(info), SHA256: hash, ProjectID: projectID, CreatedAt: now(), Renderer: renderer, Ready: ready}
	if lineage != nil {
		lineageSnapshot := *lineage
		item.Lineage = &lineageSnapshot
	}
	return item, nil
}

// archiveVideoArtifact gives every renderer the same durable artifact contract.
// Adapters may write anywhere inside the selected workspace, but project.get,
// export and open only index files under .himind-media/artifacts.
func archiveVideoArtifact(root, artifactID, kind, sourcePath string) (string, error) {
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		return "", err
	}
	extension := strings.ToLower(filepath.Ext(sourcePath))
	if extension == "" || strings.ContainsAny(extension, `/\\`) {
		if kind == "video/webm" {
			extension = ".webm"
		} else {
			extension = ".mp4"
		}
	}
	destination := filepath.Join(artifactRoot, artifactID+extension)
	sourceAbs, err := filepath.Abs(sourcePath)
	if err != nil {
		return "", err
	}
	destinationAbs, err := filepath.Abs(destination)
	if err != nil {
		return "", err
	}
	if sourceAbs != destinationAbs {
		input, err := os.Open(sourceAbs)
		if err != nil {
			return "", err
		}
		defer input.Close()
		output, err := os.Create(destinationAbs)
		if err != nil {
			return "", err
		}
		if _, err = io.Copy(output, input); err != nil {
			_ = output.Close()
			return "", err
		}
		if err = output.Close(); err != nil {
			return "", err
		}
	}
	return destinationAbs, nil
}

// transitRecipeData 把示例数据集转成 route-growth 模板的 data 负载。
//
// 这是"数据资产 → 配方"的唯一转换点。渲染器不做数据加工，
// 它只负责把已经合格的几何画出来。
func transitRecipeData(dataset transitDataset) map[string]any {
	lines := make([]any, 0, len(dataset.Lines))
	total := 0.0
	for _, line := range dataset.Lines {
		coords := line.bestCoords()
		if len(coords) < 2 {
			continue
		}
		total += line.LengthKm
		stations := make([]any, 0, len(line.Stations))
		for _, station := range line.Stations {
			entry := map[string]any{
				"name":   station.Name,
				"lonLat": []any{station.LonLat[0], station.LonLat[1]},
			}
			if station.IsMain {
				entry["isMain"] = true
			}
			if station.LabelPos != "" {
				entry["labelPos"] = station.LabelPos
			}
			stations = append(stations, entry)
		}
		coordsOut := make([]any, 0, len(coords))
		for _, c := range coords {
			coordsOut = append(coordsOut, []any{c[0], c[1]})
		}
		lines = append(lines, map[string]any{
			"id":       line.ID,
			"name":     line.Name,
			"color":    line.Color,
			"openYear": line.OpenYear,
			"lengthKm": line.LengthKm,
			"stations": stations,
			"coords":   coordsOut,
		})
	}
	return map[string]any{
		"region":       dataset.Region,
		"lines":        lines,
		"totalMileage": total,
		"attribution":  "© OpenStreetMap contributors",
	}
}

// yearSeries 把一串数值按年份展开成 valueByYear 映射（默认配方用）。
func yearSeries(startYear int, values ...float64) map[string]any {
	out := make(map[string]any, len(values))
	for i, value := range values {
		out[fmt.Sprintf("%d", startYear+i)] = value
	}
	return out
}

func defaultRecipe(templateID, styleID string, data map[string]any) map[string]any {
	if data == nil {
		switch item, ok := findTemplate(templateID); {
		case ok && item.ID == "leaderboard-tech":
			// Keep the first render useful and visually representative of the
			// Video Flow baseline, even when the caller only supplies IDs.
			data = map[string]any{"items": []any{
				map[string]any{"name": "黄山风景区", "value": 3860, "sub_value": "+12.5%", "icon": "🏔️"},
				map[string]any{"name": "九华山", "value": 2940, "sub_value": "+8.3%", "icon": "⛩️"},
				map[string]any{"name": "天柱山", "value": 2510, "sub_value": "+15.2%", "icon": "🗻"},
				map[string]any{"name": "西递宏村", "value": 2280, "sub_value": "+6.7%", "icon": "🏘️"},
				map[string]any{"name": "三河古镇", "value": 1950, "sub_value": "+9.1%", "icon": "🏯"},
				map[string]any{"name": "芜湖方特", "value": 1820, "sub_value": "+22.4%", "icon": "🎢"},
				map[string]any{"name": "琅琊山", "value": 1560, "sub_value": "+4.8%", "icon": "🌿"},
				map[string]any{"name": "万佛湖", "value": 1340, "sub_value": "+11.6%", "icon": "🌊"},
				map[string]any{"name": "八里河", "value": 1180, "sub_value": "+7.2%", "icon": "🌸"},
				map[string]any{"name": "太平湖", "value": 980, "sub_value": "+13.9%", "icon": "💧"},
			}}
		case ok && item.Family == "photo-narrative":
			data = map[string]any{"media": []any{map[string]any{"kind": "placeholder", "label": "待添加图片"}}}
		case ok && item.Family == "map-story":
			data = map[string]any{
				"map_data": map[string]any{"points": []any{}, "region": "待添加地区数据"},
				"legend":   []any{map[string]any{"label": "待添加指标", "value": 0}},
			}
		case ok && item.Family == "map-transit":
			// 用随插件分发的示例数据集填充：新建项目即可直接渲染出成片，
			// 而不是看到一片空地图。与 ComfyUI 的 example_workflows 同一思路。
			if dataset, loadErr := loadTransitDataset(); loadErr == nil && len(dataset.Lines) > 0 {
				data = transitRecipeData(dataset)
			} else {
				data = map[string]any{"lines": []any{}, "region": map[string]any{"name": "待添加区域"}, "totalMileage": 0}
			}
		case ok && item.Family == "stat":
			data = map[string]any{
				"value": 2972,
				"unit":  "公里",
				"label": "安徽高铁总里程",
				"delta": "+12.4%",
				"note":  "截至 2025 年底",
			}
		case ok && item.Family == "compare":
			data = map[string]any{
				"unit":    "亿元",
				"left":    map[string]any{"label": "合肥", "value": 12674, "note": "2025 年"},
				"right":   map[string]any{"label": "芜湖", "value": 5121, "note": "2025 年"},
				"verdict": "合肥约为芜湖的 2.5 倍",
			}
		case ok && item.Family == "quote":
			data = map[string]any{
				"text":   "交通运输是国民经济的基础性、先导性、战略性产业。",
				"author": "《交通强国建设纲要》",
				"role":   "2019",
				"source": "示例引用",
			}
		case ok && item.Family == "storyboard":
			data = map[string]any{
				"storyboard": []any{
					map[string]any{"shot": "big-number", "duration_seconds": 3, "data": map[string]any{
						"value": 2972, "unit": "公里", "label": "安徽高铁总里程", "delta": "+12.4%"}},
					map[string]any{"shot": "compare", "duration_seconds": 4, "data": map[string]any{
						"unit":    "亿元",
						"left":    map[string]any{"label": "合肥", "value": 12674, "note": "2025 年"},
						"right":   map[string]any{"label": "芜湖", "value": 5121, "note": "2025 年"},
						"verdict": "合肥约为芜湖的 2.5 倍"}},
					map[string]any{"shot": "quote", "duration_seconds": 4, "data": map[string]any{
						"text":   "交通运输是国民经济的基础性、先导性、战略性产业。",
						"author": "《交通强国建设纲要》", "role": "2019"}},
					map[string]any{"shot": "big-number", "duration_seconds": 3, "data": map[string]any{
						"value": 16, "unit": "市", "label": "市市通高铁"}},
				},
			}
		case ok && item.Family == "race":
			data = map[string]any{
				"unit":  "亿元",
				"years": map[string]any{"start": 2015, "end": 2025},
				"items": []any{
					map[string]any{"id": "hefei", "name": "合肥", "color": "#E74C3C", "valueByYear": yearSeries(2015, 5660, 6274, 7213, 7822, 9409, 10045, 11412, 12013, 12674, 13507, 14210)},
					map[string]any{"id": "wuhu", "name": "芜湖", "color": "#2ECC71", "valueByYear": yearSeries(2015, 2457, 2692, 3065, 3278, 3618, 3752, 4302, 4502, 4741, 5010, 5290)},
					map[string]any{"id": "chuzhou", "name": "滁州", "color": "#3498DB", "valueByYear": yearSeries(2015, 1305, 1428, 1607, 1801, 2909, 3032, 3402, 3610, 3782, 4021, 4230)},
					map[string]any{"id": "fuyang", "name": "阜阳", "color": "#F39C12", "valueByYear": yearSeries(2015, 1267, 1401, 1571, 1759, 2705, 2805, 3070, 3233, 3390, 3610, 3800)},
					map[string]any{"id": "anqing", "name": "安庆", "color": "#9B59B6", "valueByYear": yearSeries(2015, 1417, 1533, 1708, 1902, 2380, 2467, 2650, 2760, 2850, 2980, 3100)},
				},
			}
		case ok && item.Family == "timeline":
			data = map[string]any{
				"unit": "年",
				"events": []any{
					map[string]any{"year": 2008, "title": "合宁客专开通", "description": "安徽首条高速铁路"},
					map[string]any{"year": 2011, "title": "京沪高铁通车", "description": "宿州、蚌埠、滁州进入高铁时代"},
					map[string]any{"year": 2015, "title": "合福高铁开通", "description": "皖南接入全国高铁网"},
					map[string]any{"year": 2020, "title": "商合杭全线贯通", "description": "皖北与长三角直连"},
					map[string]any{"year": 2023, "title": "杭昌高铁开通", "description": "黄山接入杭州都市圈"},
					map[string]any{"year": 2025, "title": "市市通高铁", "description": "16 个地级市全部通高铁"},
				},
			}
		case ok && item.Family == "composition":
			data = map[string]any{
				"unit":        "亿元",
				"total_label": "文旅消费",
				"categories": []any{
					map[string]any{"label": "交通", "value": 2860},
					map[string]any{"label": "住宿", "value": 2450},
					map[string]any{"label": "餐饮", "value": 2200},
					map[string]any{"label": "景区", "value": 1680},
					map[string]any{"label": "购物", "value": 1020},
				},
			}
		case ok && item.Family == "flow":
			data = map[string]any{
				"conclusion": "一条流水线，从想法到成片",
				"steps": []any{
					map[string]any{"label": "洞察", "description": "从数据里找出值得讲的改变"},
					map[string]any{"label": "脚本", "description": "把改变写成三句话的叙事"},
					map[string]any{"label": "分镜", "description": "为每句话选择画面与节奏"},
					map[string]any{"label": "成片", "description": "渲染、检查安全区与可读性"},
					map[string]any{"label": "分发", "description": "按平台节奏发布并回收反馈"},
				},
			}
		case ok && item.Family == "flow-distribution":
			data = map[string]any{
				"unit":        "亿元",
				"total_label": "文旅消费",
				"links": []any{
					map[string]any{"source": "文旅消费", "target": "交通", "value": 2860},
					map[string]any{"source": "文旅消费", "target": "住宿", "value": 2450},
					map[string]any{"source": "文旅消费", "target": "餐饮", "value": 2200},
					map[string]any{"source": "文旅消费", "target": "景区", "value": 1680},
					map[string]any{"source": "文旅消费", "target": "购物", "value": 1020},
				},
			}
		case ok && item.Family == "promo":
			data = map[string]any{
				"brand":   "HiMind",
				"tagline": "让 AI 成为你的创作团队",
				"cta":     map[string]any{"title": "HiMind", "subtitle": "让 AI 和你一起，把作品做完", "url": "himind.ai"},
			}
		case ok && item.Family == "choropleth":
			values := map[string]any{
				"合肥市": 14210, "芜湖市": 5290, "滁州市": 4230, "阜阳市": 3800,
				"安庆市": 3100, "马鞍山市": 2900, "宿州市": 2600, "亳州市": 2500,
				"六安市": 2300, "蚌埠市": 2200, "宣城市": 2100, "淮南市": 1800,
				"淮北市": 1500, "铜陵市": 1400, "池州市": 1200, "黄山市": 1100,
			}
			// 只存引用：GeoJSON 有 124 KB，内联进每个项目会让配方膨胀。
			data = map[string]any{
				"geo":      map[string]any{"$ref": "plugin:catalog/data/geo/anhui-cities.geojson"},
				"values":   values,
				"unit":     "亿元",
				"subtitle": "2025 年各地市 GDP",
			}
		default:
			data = map[string]any{"items": []any{map[string]any{"name": "项目 A", "value": 92}, map[string]any{"name": "项目 B", "value": 78}, map[string]any{"name": "项目 C", "value": 64}}}
		}
	}
	templateVersion, styleVersion := "", ""
	adapter := "remotion"
	duration := 12
	title := "数据排行榜"
	if item, ok := findTemplate(templateID); ok {
		templateVersion = item.Version
		duration = item.DurationSeconds
		if item.Adapter == "remotion" || item.Adapter == "hyperframes" {
			adapter = item.Adapter
		}
		switch item.Family {
		case "photo-narrative":
			title = "图片叙事"
		case "map-story":
			title = "地图数据故事"
		case "map-transit":
			title = "路网生长"
		case "stat":
			title = "数字冲击"
		case "compare":
			title = "数据对比"
		case "quote":
			title = "引语"
		case "storyboard":
			title = "多镜头成片"
		case "race":
			title = "时序竞速"
		case "timeline":
			title = "时间线"
		case "choropleth":
			title = "区域数据地图"
			duration = item.DurationSeconds
		case "composition":
			title = "消费构成占比"
			duration = item.DurationSeconds
		case "flow":
			title = "内容生产流程"
			duration = item.DurationSeconds
		case "promo":
			title = "产品宣传片"
			duration = item.DurationSeconds
		case "flow-distribution":
			title = "文旅消费流向"
			duration = item.DurationSeconds
		}
		if templateID == "leaderboard-tech" {
			title = "安徽省热门景区\n游客量排行榜"
		}
	}
	if templateID == "storyboard" {
		// 让 recipe.duration_seconds 与镜头求和一致；渲染侧还有 storyboardMetadata 兜底。
		if storyboard, ok := data["storyboard"].([]any); ok {
			total := 0
			for _, rawShot := range storyboard {
				if shot, ok := rawShot.(map[string]any); ok {
					total += numberValue(shot["duration_seconds"])
				}
			}
			if total > 0 {
				duration = total
			}
		}
	}
	if item, ok := findStyle(styleID); ok {
		styleVersion = item.Version
		canvas := item.Canvas
		width, height, fps := numberValue(canvas["width"]), numberValue(canvas["height"]), numberValue(canvas["fps"])
		if width == 0 {
			width = 1080
		}
		if height == 0 {
			height = 1920
		}
		if fps == 0 {
			fps = 30
		}
		subtitle := "基于已沉淀模板快速生成"
		if templateID == "leaderboard-tech" {
			subtitle = "统计周期：2025年1月 - 2025年12月 · 单位：万人次"
		}
		safeArea := map[string]any{"top": height / 20, "right": width / 15, "bottom": height / 10, "left": width / 15}
		if templateID == "route-growth" {
			// 竖屏 9:16 的地图类安全区：顶部留给标题+里程+年份条，底部留给来源。
			safeArea = map[string]any{"top": (height * 12) / 100, "right": (width * 5) / 100, "bottom": (height * 7) / 100, "left": (width * 5) / 100}
		}
		if templateID == "leaderboard-tech" && styleID == "tech-blue" && width == 2160 && height == 3840 {
			// These are the reference safe-area tokens used by Video Flow's
			// DataRanking composition. Keeping them in the Recipe makes the
			// baseline deterministic for both the UI and headless rendering.
			safeArea = map[string]any{"top": 325, "right": 265, "bottom": 450, "left": 265}
		}
		recipe := map[string]any{"template_id": templateID, "template_version": templateVersion, "style_id": styleID, "style_version": styleVersion, "adapter": adapter, "title": title, "subtitle": subtitle, "duration_seconds": duration, "canvas": map[string]any{"width": width, "height": height, "fps": fps}, "safe_area": safeArea, "data": data}
		if len(item.Tokens) > 0 {
			// 把风格令牌内联进配方：渲染器直接消费令牌，新增风格无需改代码。
			recipe["style_tokens"] = item.Tokens
		}
		switch templateID {
		case "storyboard":
			recipe["source"] = "多镜头组合 · 示例数据"
		case "bar-race":
			recipe["source"] = "数据来源：示例数据"
		case "timeline":
			recipe["source"] = "数据来源：示例数据"
		case "choropleth":
			recipe["source"] = "数据来源：示例数据 · 高德行政区划"
		case "big-number":
			recipe["source"] = "数据来源：示例数据"
		case "compare":
			recipe["source"] = "数据来源：示例数据"
		case "quote":
			recipe["source"] = "示例引用"
		case "composition":
			recipe["source"] = "数据来源：示例数据"
		case "flow":
			recipe["source"] = "方法示例"
		case "flow-distribution":
			recipe["source"] = "数据来源：示例数据"
		}
		if templateID == "leaderboard-tech" {
			recipe["period"] = "2025年度"
			recipe["unit"] = "万人次"
			recipe["source"] = "数据来源：安徽省文化和旅游厅（示例数据）"
			recipe["total"] = "2.04 亿"
			recipe["average"] = "+11.2%"
			recipe["highlight"] = "芜湖方特"
		}
		if templateID == "route-growth" {
			recipe["title"] = "安徽省高铁网络"
			recipe["subtitle"] = "17 条线路 · 市市通高铁"
			recipe["period"] = "2008 - 2025"
			recipe["unit"] = "公里"
			recipe["source"] = "数据来源：中国铁路上海局集团 / OSM（示例数据）"
		}
		return recipe
	}
	return map[string]any{"template_id": templateID, "template_version": templateVersion, "style_id": styleID, "style_version": styleVersion, "adapter": adapter, "title": title, "subtitle": "基于已沉淀模板快速生成", "duration_seconds": duration, "canvas": map[string]any{"width": 1080, "height": 1920, "fps": 30}, "safe_area": map[string]any{"top": 96, "right": 72, "bottom": 180, "left": 72}, "data": data}
}

func loadStyles() []style {
	var items []style
	if err := readJSON(filepath.Join(pluginRoot(), "catalog", "styles.json"), &items); err == nil && len(items) > 0 {
		return items
	}
	return []style{{ID: "tech-blue", Version: "1.1.0", Name: "科技蓝", Description: "深色科技蓝底、渐变强调和视频流式数据层级。", Canvas: map[string]any{"width": 2160, "height": 3840, "fps": 30}, Palette: map[string]any{"background": "#080c1a", "accent": "#ff6b6b", "accent_secondary": "#4fc3f7", "text": "#ffffff"}, Typography: map[string]any{"font_family": "Microsoft YaHei", "title_weight": 800}, Motion: map[string]any{"entrance": "spring-stagger", "duration_ms": 520}, Quality: []string{"使用 2160×3840 竖屏安全区", "前三名使用奖牌式层级"}}, {ID: "minimal-white", Version: "1.0.0", Name: "极简白", Description: "明亮留白、低噪声排版、突出数据和叙事。", Canvas: map[string]any{"width": 1080, "height": 1920, "fps": 30}, Palette: map[string]any{"background": "#f7f9fc", "accent": "#1769aa", "text": "#10233d"}, Typography: map[string]any{"font_family": "Microsoft YaHei", "title_weight": 700}, Motion: map[string]any{"entrance": "fade", "duration_ms": 360}, Quality: []string{"正文与背景有足够对比度", "保持四周留白"}}, {ID: "promo-cinema", Version: "1.0.0", Name: "产品宣传片 · Cinema", Description: "16:9 深色电影感，真实产品界面与克制的大字叙事。", Canvas: map[string]any{"width": 1920, "height": 1080, "fps": 30}, Palette: map[string]any{"background": "#071018", "accent": "#4fd1c5", "accent_secondary": "#5aa9ff", "text": "#f5f7fa"}, Typography: map[string]any{"font_family": "Microsoft YaHei", "title_weight": 820}, Motion: map[string]any{"entrance": "cinematic-reveal", "duration_ms": 700}, Quality: []string{"16:9 安全区", "3 秒内给出核心卖点", "真实产品界面优先"}}}
}

func loadTemplates() []videoTemplate {
	var items []videoTemplate
	if err := readJSON(filepath.Join(pluginRoot(), "catalog", "templates.json"), &items); err == nil && len(items) > 0 {
		return items
	}
	return loadTemplatesFromFallback()
}

// loadTemplatesFromFallback 返回随包分发的兜底模板清单。
//
// 仅在 catalog/templates.json 缺失或损坏时使用。参考实现的兜底与正式目录
// **不一致**（少了 gdp-map-story），导致"目录读不到"时行为静默改变。
// 这里保持与 catalog/templates.json 完全一致，并由 TestFallbackTemplatesMatchCatalog 守住。
func loadTemplatesFromFallback() []videoTemplate {
	return []videoTemplate{
		{ID: "leaderboard-tech", Version: "1.1.0", Family: "leaderboard", Name: "排行榜 · 科技蓝", Description: "参考 Video Flow 数据排行榜结构的可复用 Remotion 模板。", Adapter: "remotion", Composition: "LeaderboardTech", Slots: []string{"title", "subtitle", "items", "logo", "voiceover"}, CompatibleStyle: []string{"tech-blue", "minimal-white"}, DurationSeconds: 12, Status: "ready"},
		{ID: "leaderboard-map-trend", Version: "1.0.0", Family: "leaderboard", Name: "排行榜 · 地图趋势", Description: "排行榜与地图、地区标签和趋势箭头组合。", Adapter: "remotion", Composition: "LeaderboardMapTrend", Slots: []string{"title", "items", "map_data", "trend", "voiceover"}, CompatibleStyle: []string{"tech-blue"}, DurationSeconds: 15, Status: "placeholder"},
		{ID: "photo-narrative", Version: "1.0.0", Family: "photo-narrative", Name: "图片叙事", Description: "图片、标题和旁白组成的节奏化故事模板。", Adapter: "hyperframes", Composition: "PhotoNarrative", Slots: []string{"title", "subtitle", "media", "voiceover", "captions"}, CompatibleStyle: []string{"tech-blue", "minimal-white"}, DurationSeconds: 20, Status: "planned"},
		{ID: "gdp-map-story", Version: "1.0.0", Family: "map-story", Name: "地图数据故事", Description: "将地区数据映射到地图并配合标题、标注和趋势动画。", Adapter: "remotion", Composition: "GDPMapStory", Slots: []string{"title", "map_data", "legend", "callouts", "voiceover"}, CompatibleStyle: []string{"tech-blue"}, DurationSeconds: 18, Status: "placeholder"},
		{ID: "route-growth", Version: "1.0.0", Family: "map-transit", Name: "路网生长", Description: "按开通年份逐条生长地理线路，带站点锚定与标签避让。", Adapter: "remotion", Composition: "RouteGrowth", Slots: []string{"title", "subtitle", "period", "lines", "region", "source"}, CompatibleStyle: []string{"tech-blue", "culture-ink"}, DurationSeconds: 18, Status: "ready", StoryboardShot: true, StoryboardOrder: 90},
		{ID: "big-number", Version: "1.0.0", Family: "stat", Name: "数字冲击", Description: "让一个数字成为画面主体，用于钩子与结论。", Adapter: "remotion", Composition: "BigNumber", Slots: []string{"title", "subtitle", "value", "unit", "delta"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 5, Status: "ready", StoryboardShot: true, StoryboardOrder: 10, DataContract: "catalog/contracts/big-number.schema.json"},
		{ID: "compare", Version: "1.0.0", Family: "compare", Name: "数据对比", Description: "上下两栏对比两个数值，给出一句话结论。", Adapter: "remotion", Composition: "Compare", Slots: []string{"title", "subtitle", "left", "right", "verdict"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 7, Status: "ready", StoryboardShot: true, StoryboardOrder: 20, DataContract: "catalog/contracts/compare.schema.json"},
		{ID: "quote", Version: "1.0.0", Family: "quote", Name: "引语卡", Description: "大字引语逐行揭示，用于观点与官方表述。", Adapter: "remotion", Composition: "Quote", Slots: []string{"title", "author", "role"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 6, Status: "ready", StoryboardShot: true, StoryboardOrder: 30, DataContract: "catalog/contracts/quote.schema.json"},
		{ID: "storyboard", Version: "1.0.0", Family: "storyboard", Name: "多镜头成片", Description: "把若干镜头串成一条片子，支持交叉淡入淡出。", Adapter: "remotion", Composition: "Storyboard", Slots: []string{"title", "storyboard"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 14, Status: "ready", DataContract: "catalog/contracts/storyboard.schema.json"},
		{ID: "bar-race", Version: "1.0.0", Family: "race", Name: "时序竞速", Description: "按年份播放的排名竞速，名次平滑过渡。", Adapter: "remotion", Composition: "BarRace", Slots: []string{"title", "items", "years"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 12, Status: "ready", StoryboardShot: true, StoryboardOrder: 40, DataContract: "catalog/contracts/bar-race.schema.json"},
		{ID: "timeline", Version: "1.0.0", Family: "timeline", Name: "时间线", Description: "纵向事件时间线，标签自动避让。", Adapter: "remotion", Composition: "Timeline", Slots: []string{"title", "events"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 12, Status: "ready", StoryboardShot: true, StoryboardOrder: 50, DataContract: "catalog/contracts/timeline.schema.json"},
		{ID: "choropleth", Version: "1.0.0", Family: "choropleth", Name: "分级填色地图", Description: "按数值给区域填色，带图例与标签避让。", Adapter: "remotion", Composition: "Choropleth", Slots: []string{"title", "geo", "values", "legend"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 10, Status: "ready", StoryboardShot: true, StoryboardOrder: 60, DataContract: "catalog/contracts/choropleth.schema.json"},
		{ID: "composition", Version: "1.0.0", Family: "composition", Name: "占比构成", Description: "用环形图、百分比堆叠条与自动图例回答整体由什么组成。", Adapter: "remotion", Composition: "ShareBreakdown", Slots: []string{"title", "subtitle", "categories", "total_label", "unit", "source"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 10, Status: "ready", StoryboardShot: true, StoryboardOrder: 70, DataContract: "catalog/contracts/composition.schema.json"},
		{ID: "flow", Version: "1.0.0", Family: "flow", Name: "流程链路", Description: "按步骤展示流程、链路与方法论，节点之间用生长的主轴连接。", Adapter: "remotion", Composition: "Flow", Slots: []string{"title", "subtitle", "steps", "conclusion", "source"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 10, Status: "ready", StoryboardShot: true, StoryboardOrder: 80, DataContract: "catalog/contracts/flow.schema.json"},
		{ID: "sankey-flow", Version: "1.0.0", Family: "flow-distribution", Name: "桑基流向图", Description: "用节点与流向带展示总量如何分配到各个部分。", Adapter: "remotion", Composition: "SankeyFlow", Slots: []string{"title", "subtitle", "links", "unit", "total_label", "source"}, CompatibleStyle: []string{"tech-blue", "minimal-white", "culture-ink"}, DurationSeconds: 10, Status: "ready", StoryboardShot: true, StoryboardOrder: 85, DataContract: "catalog/contracts/sankey.schema.json"},
		{ID: "promo-video", Version: "1.0.0", Family: "promo", Name: "产品宣传片", Description: "用真实产品界面、分镜与旁白把产品卖点讲成一支商业宣传片。", Adapter: "remotion", Composition: "PromoVideo", Slots: []string{"brand", "tagline", "scenes", "cta", "voiceover"}, CompatibleStyle: []string{"promo-cinema"}, DurationSeconds: 35, Status: "ready", DataContract: "catalog/contracts/promo-video.schema.json"},
	}
}

func loadAdapters() []map[string]any {
	var items []map[string]any
	if err := readJSON(filepath.Join(pluginRoot(), "catalog", "adapters.json"), &items); err == nil && len(items) > 0 {
		return items
	}
	return []map[string]any{
		{"id": "remotion", "preview": true, "render": true, "status": "built_in", "description": "内置主渲染引擎，按固定版本准备运行时并在后台生成 MP4。"},
		{"id": "hyperframes", "preview": true, "render": true, "status": "external", "description": "与 Remotion 同级的可插拔渲染引擎，通过 Renderer Adapter 协议接入。"},
	}
}

func findStyle(id string) (style, bool) {
	for _, item := range loadStyles() {
		if item.ID == id {
			return item, true
		}
	}
	return style{}, false
}
func findTemplate(id string) (videoTemplate, bool) {
	for _, item := range loadTemplates() {
		if item.ID == id {
			return item, true
		}
	}
	return videoTemplate{}, false
}
func findTemplateValue(value any) bool { _, ok := findTemplate(asString(value)); return ok }
func findStyleValue(value any) bool    { _, ok := findStyle(asString(value)); return ok }
func canvasValid(recipe map[string]any) bool {
	canvas, ok := recipe["canvas"].(map[string]any)
	fps := numberValue(canvas["fps"])
	return ok && numberValue(canvas["width"]) > 0 && numberValue(canvas["height"]) > 0 && fps > 0 && fps <= 120
}
func safeAreaValid(recipe map[string]any) bool {
	area, ok := recipe["safe_area"].(map[string]any)
	if !ok {
		return false
	}
	for _, key := range []string{"top", "right", "bottom", "left"} {
		if numberValue(area[key]) < 0 {
			return false
		}
	}
	canvas, ok := recipe["canvas"].(map[string]any)
	if !ok {
		return false
	}
	width, height := numberValue(canvas["width"]), numberValue(canvas["height"])
	return numberValue(area["left"])+numberValue(area["right"]) < width && numberValue(area["top"])+numberValue(area["bottom"]) < height
}

func adapterAvailable(id string) bool {
	for _, item := range loadAdapters() {
		if asString(item["id"]) == id {
			return true
		}
	}
	return false
}

func slotPresent(recipe map[string]any, slot string) bool {
	if value, ok := recipe[slot]; ok && value != nil && asString(value) != "" {
		return true
	}
	if data, ok := recipe["data"].(map[string]any); ok {
		value, exists := data[slot]
		if exists && value != nil {
			if slot == "items" {
				return lenItems(recipe) > 0
			}
			return asString(value) != ""
		}
	}
	return slot == "items" && lenItems(recipe) > 0
}

func slotRequired(item videoTemplate, slot string) bool {
	// These slots carry the primary render payload. Branding, voiceover and
	// captions may be added incrementally during the creative pass.
	if slot == "items" || slot == "media" || slot == "map_data" {
		return true
	}
	return item.Family == "map-story" && slot == "legend"
}
func dataPresent(recipe map[string]any) bool {
	if lenItems(recipe) > 0 {
		return true
	}
	data, ok := recipe["data"].(map[string]any)
	return ok && len(data) > 0
}
func lenItems(recipe map[string]any) int {
	if values, ok := recipe["items"].([]any); ok {
		return len(values)
	}
	if data, ok := recipe["data"].(map[string]any); ok {
		if values, ok := data["items"].([]any); ok {
			return len(values)
		}
	}
	return 0
}
func pluginRoot() string {
	executable, err := os.Executable()
	if err != nil {
		return "."
	}
	root := filepath.Dir(filepath.Dir(executable))
	if _, err := os.Stat(filepath.Join(root, "catalog")); err == nil {
		return root
	}
	// `go test` places the temporary executable outside the source tree. Use
	// the current module directory in that case so tests exercise real assets.
	if workingDir, err := os.Getwd(); err == nil {
		if _, err := os.Stat(filepath.Join(workingDir, "catalog")); err == nil {
			return workingDir
		}
	}
	return root
}
func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}
func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
func appendJSONLine(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(append(data, '\n'))
	return err
}
func fileSHA256(path string) (string, error) {
	return fileSHA256Stream(path)
}

var projectTimestampMu sync.Mutex
var lastProjectTimestamp time.Time

func nextProjectTimestamp() string {
	projectTimestampMu.Lock()
	defer projectTimestampMu.Unlock()
	current := time.Now().UTC()
	if !current.After(lastProjectTimestamp) {
		current = lastProjectTimestamp.Add(time.Nanosecond)
	}
	lastProjectTimestamp = current
	return current.Format(time.RFC3339Nano)
}
func now() string                { return time.Now().UTC().Format(time.RFC3339Nano) }
func newID(prefix string) string { return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano()) }
func slug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
func asString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	return fmt.Sprint(value)
}

func numberInt(value any) int {
	return numberValue(value)
}

func escHTML(value string) string {
	var buf bytes.Buffer
	template.HTMLEscape(&buf, []byte(value))
	return buf.String()
}

func cloneMap(input map[string]any) (map[string]any, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	var output map[string]any
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, err
	}
	return output, nil
}
func numberValue(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case int64:
		return int(number)
	case float64:
		return int(number)
	case json.Number:
		parsed, _ := number.Int64()
		return int(parsed)
	default:
		return 0
	}
}
func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
func sortStrings(values []string) []string { sort.Strings(values); return values }
