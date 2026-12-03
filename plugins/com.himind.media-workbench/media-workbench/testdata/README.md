# Integration test media fixtures

## Data chart

`data-chart-reel-r59-output.mp4` is a synthetic-data Browser-Code render produced by the isolated R59 development-Agent workflow. The source run ID is `render-1793209969825145100`; the original artifact SHA-256 is `3817676ea31498f0ec79049920577204cac6570da6d5394e0bd5ae9c0447a438`.

The data-chart integration test re-registers this output in a temporary workspace, runs the current `quality.visual` implementation, persists and reads back a Timeline, then carries the artifact digest and QA report through candidate promotion and reusable-asset materialization. The fixture contains no audio track and its source QA reported one freeze warning; it is suitable for lineage verification, not aesthetic approval.

## MV lyric visual

`mv-lyric-r90-no-audio.mp4` is the Browser-Code output from the isolated R90 lyric-cue render test. The source evidence ID is `round-90-mv-browser-render`; SHA-256 is `5dd3bdf278c8fcdb535dafb4364db81566e3e3de90d4b1e4ef803e6fa3205a2f`. It is 2.2 seconds, 66 frames, 1080x1920 at 30 fps, with no audio stream. Its fixture subtitles are "故乡啊" and "麦地".

The MV integration test checks the fixture digest, reruns visual QA, saves and reads back a Timeline, then carries source evidence, artifact digest, QA and Timeline lineage through candidate promotion and cross-project lyric-karaoke asset materialization. It contains no song audio and is for lineage verification, not an aesthetic approval of a finished MV.
