package main

type alignmentInput struct {
	WorkspaceRoot string                 `json:"workspace_root"`
	CreativeID    string                 `json:"creative_id"`
	AlignmentPath string                 `json:"alignment_path,omitempty"`
	Script        string                 `json:"script,omitempty"`
	Transcript    string                 `json:"transcript,omitempty"`
	VoiceClips    []alignClip            `json:"voice_clips,omitempty"`
	Subtitles     []alignmentSubtitleCue `json:"subtitles,omitempty"`
	MaxChars      int                    `json:"max_chars,omitempty"`
}
