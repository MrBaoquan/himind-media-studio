export type TimelineTransform = {scale?: number; position_x?: number; position_y?: number; rotation?: number; fit?: 'cover' | 'contain' | string};
export type TimelineTransition = {type: string; duration_frames?: number; alignment?: 'start' | 'center' | 'end'; from_clip_id?: string};
export type TimelineColorKeyframe = {frame: number; brightness?: number; contrast?: number; saturation?: number; gamma?: number};
export type TimelineColor = {brightness?: number; contrast?: number; saturation?: number; gamma?: number; lut?: string; keyframes?: TimelineColorKeyframe[]};
/** Text size is measured on a 1080px-wide canvas; positions are normalized center anchors. */
export type CaptionAlignment = 'left' | 'center' | 'right';
export type TimelineTextStyle = {font_family?: string; font_size?: number; color?: string; bold?: boolean; position_x?: number; position_y?: number; caption_align?: CaptionAlignment};
export type TimelineClip = {
  id: string; media_id?: string; track_id: string;
  start_frame: number; duration_frames: number;
  source_in_frame?: number; source_out_frame?: number;
  speed?: number; linked_group?: string; locked?: boolean; text?: string; text_style?: TimelineTextStyle;
  transform?: TimelineTransform; color?: TimelineColor; transition_in?: TimelineTransition; transition_out?: TimelineTransition;
  volume_db?: number; opacity?: number;
  source_creative_id?: string; source_scene_id?: string; source_shot_id?: string; source_take_id?: string;
  source_asset_id?: string; source_anchor_id?: string; source_artifact_id?: string;
};
export type TimelineTrack = {id: string; kind: string; index: number; role?: string; font_family?: string; muted?: boolean; locked?: boolean; height?: number; name?: string; color?: string; solo?: boolean; volume_db?: number; clips: TimelineClip[]};
export type TimelineMediaRef = {id: string; kind: string; uri: string; duration_frames?: number; video_duration_seconds?: number; audio_duration_seconds?: number; width?: number; height?: number; fps?: string; color_space?: string; sha256?: string};
export type TimelineMarker = {id?: string; frame?: number; end_frame?: number; label?: string; kind?: string; source?: string};
export type Timeline = {
  schema: string; revision: number;
  timebase: {num: number; den: number};
  duration_frames: number;
  canvas: {width: number; height: number};
  tracks: TimelineTrack[];
  media?: TimelineMediaRef[];
  markers?: TimelineMarker[];
  music_ducking?: {depth_db: number; attack_seconds: number; release_seconds: number};
};
export type StudioMode = 'easy' | 'pro' | 'deliver';
export type TimelineTool = 'select' | 'blade' | 'trim' | 'ripple';
export type CoverOutput = {width: number; height: number; path: string; sha256?: string; size?: number};
export type CoverMetadata = {pack_id?: string; pack_version?: string; pack_content_sha256?: string; style_id?: string; brand_id?: string; template_sha256?: string; engine_version?: string; schema?: string; state?: 'draft' | 'approved' | 'stale' | string; video_artifact_id: string; timeline_revision: number; timeline_sha256: string; source_time_ms: number; source_frame_sha256?: string; template_id: string; title: string; title_layout?: import('../../utils/cover-preview').CoverTitleLayout; detail?: string; typography?: import('../../utils/cover-preview').CoverTypography; adjustments?: import('../../utils/cover-preview').CoverAdjustments; style_overrides?: import('../../utils/cover-preview').CoverStyleOverrides; copy_sha256?: string; title_safe_score: number; focus_x?: number; focus_y?: number; outputs: CoverOutput[]};
export type Artifact = {display_name?: string; resolved_naming?: import('../../types').DeliveryNaming; artifact_id: string; kind: string; title?: string; role?: 'source' | 'delivery' | 'media' | 'artifact' | 'cover' | string; renderer?: string; path: string; size?: number; created_at?: string; quality_status?: string; sha256?: string; ready?: boolean; cover?: CoverMetadata; lineage?: {timeline_revision?: number; timeline_sha256?: string}; render_draft_job_id?: string; delivery_spec?: import('../../types').DeliveryVideoSpec; publications?: import('../../types').DeliveryPublication[]};
export type DiffItem = {track_id: string; clip_id: string; kind: string};
export type TimelineDiff = {from_revision: number; to_revision: number; added: DiffItem[]; removed: DiffItem[]; changed: DiffItem[]; summary: {added: number; removed: number; changed: number}};
export type SemanticHit = {kind: string; clip_id?: string; track_id?: string; media_id?: string; start_frame?: number; duration_frames?: number; text?: string; score: number; reason: string};
export type HistoryEntry = {id: string; label: string; revision: number; timeline: Timeline; createdAt: number; diff?: TimelineDiff | null};
