package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const browserRenderProbePrefix = "__HIMIND_RENDER_DATA__="

type browserRenderVideoStream struct {
	CodecType string `json:"codec_type"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

type browserRenderVideoInfo struct {
	Streams        []browserRenderVideoStream `json:"streams"`
	DurationSecond string                     `json:"duration_seconds"`
}

func TestCreativeSceneScheduleLyricCueBrowserRenderIntegration(t *testing.T) {
	node, err := toolPath("node")
	if err != nil {
		t.Skip("node is required for the Browser-Code renderer integration test")
	}
	chrome := findBrowserRenderChrome()
	if chrome == "" {
		t.Skip("Chrome or Edge is required for the Browser-Code renderer integration test")
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is required for the Browser-Code renderer integration test")
	}
	ffprobe, err := toolPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is required for the Browser-Code renderer integration test")
	}

	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve Browser-Code renderer integration test location")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", "..", ".."))
	sampleRoot := filepath.Join(repoRoot, "tea-flower-hometown-mv")
	if !fileExists(filepath.Join(sampleRoot, "render.mjs")) || !fileExists(filepath.Join(sampleRoot, "node_modules", "puppeteer-core", "package.json")) {
		t.Skip("tea-flower-hometown-mv renderer and its local puppeteer-core dependency are required")
	}

	resolvePuppeteer := exec.Command(node, "--input-type=module", "-e", "console.log(import.meta.resolve('puppeteer-core'))")
	resolvePuppeteer.Dir = sampleRoot
	puppeteerOutput, err := resolvePuppeteer.CombinedOutput()
	if err != nil {
		t.Fatalf("resolve puppeteer-core from the MV sample: %v\n%s", err, puppeteerOutput)
	}
	puppeteerURL := strings.TrimSpace(string(puppeteerOutput))
	if !strings.HasPrefix(puppeteerURL, "file:") {
		t.Fatalf("puppeteer-core resolved to an unexpected module URL: %q", puppeteerURL)
	}

	root := t.TempDir()
	source := writeCodeDemo(t, root)
	installMVBrowserRendererFixture(t, sampleRoot, source, puppeteerURL)
	writeSceneScheduleLyricCueInputContract(t, source)

	const duration = 2.2
	scenes := []any{
		map[string]any{"id": "scene-return-station", "start": 0.0, "end": 1.2, "label": "站台"},
		map[string]any{"id": "scene-winter-field", "start": 0.9, "end": duration, "label": "麦地"},
	}
	cues := []any{
		map[string]any{"start": 0.0, "end": 1.0, "text": "故乡啊"},
		map[string]any{"start": 1.0, "end": duration, "text": "麦地"},
	}
	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-browser-render-fixture", Revision: 1, Status: "draft", Title: "Browser render fixture",
		Production: map[string]any{
			"duration_seconds": duration,
			"data":             map[string]any{"scene_schedule": scenes, "lyric_cues": cues},
		},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatalf("write isolated CreativePackage: %v", err)
	}
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "mv-browser-render-fixture", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("import isolated Browser-Code fixture: %s", rpcErr.Message)
	}
	projectItem := imported.(map[string]any)["project"].(project)
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatalf("hash isolated CreativePackage revision: %v", err)
	}
	projected, err := projectCreativeRendererInput(creative, codeDataProjectionSceneScheduleLyricCues)
	if err != nil {
		t.Fatalf("project combined renderer input: %v", err)
	}
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: projected,
	})
	if rpcErr != nil {
		t.Fatalf("validate and write projected renderer input: %s", rpcErr.Message)
	}
	updated := written.(map[string]any)["project"].(project)
	if updated.RendererInputValidation != "verified" || updated.RendererInputProjection != codeDataProjectionSceneScheduleLyricCues || updated.SourceCreativeID != creative.ID || updated.SourceCreativeRevision != creative.Revision || updated.SourceCreativeHash != creativeHash {
		t.Fatalf("combined projection lineage is incomplete: %+v", updated)
	}

	inputPath := filepath.Join(source, "input", "data.json")
	inputBytes, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read projected Browser-Code input: %v", err)
	}
	var writtenInput map[string]any
	if err := json.Unmarshal(inputBytes, &writtenInput); err != nil {
		t.Fatalf("decode projected Browser-Code input: %v", err)
	}
	if !jsonValuesEqual(writtenInput, projected) {
		t.Fatalf("Browser-Code input differs from CreativePackage projection: got %#v, want %#v", writtenInput, projected)
	}

	childEnv := setEnvironmentVariable(os.Environ(), "CHROME_PATH", chrome)
	childEnv = setEnvironmentVariable(childEnv, "FFMPEG_PATH", ffmpeg)
	childEnv = setEnvironmentVariable(childEnv, "HIMIND_CHROME_ARGS_JSON", "[]")
	runRenderer := func(args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		commandArgs := append([]string{filepath.Join(source, "render.mjs")}, args...)
		command := exec.CommandContext(ctx, node, commandArgs...)
		command.Dir = source
		command.Env = childEnv
		output, runErr := command.CombinedOutput()
		if runErr != nil {
			t.Fatalf("Browser-Code renderer failed (%v): node %s\n%s", runErr, strings.Join(args, " "), output)
		}
		return output
	}

	stillsOutput := runRenderer("--stills=0.45,1.65", "--out=out/stills")
	browserInput, err := browserRenderInputFromOutput(stillsOutput)
	if err != nil {
		t.Fatalf("read Browser-Code runtime input probe: %v\n%s", err, stillsOutput)
	}
	wantBrowserInput := map[string]any{
		"duration": duration,
		"scenes": []any{
			map[string]any{"id": "scene-return-station", "start": 0.0, "end": 1.2},
			map[string]any{"id": "scene-winter-field", "start": 0.9, "end": duration},
		},
		"subtitles": cues,
	}
	if !jsonValuesEqual(browserInput, wantBrowserInput) {
		t.Fatalf("Browser-Code runtime did not load the projected scene schedule and lyric cues: got %#v, want %#v", browserInput, wantBrowserInput)
	}

	stillPaths := []string{
		filepath.Join(source, "out", "stills", "still-0001.png"),
		filepath.Join(source, "out", "stills", "still-0002.png"),
	}
	stillHashes := make([]string, len(stillPaths))
	for index, stillPath := range stillPaths {
		stillBytes, readErr := os.ReadFile(stillPath)
		if readErr != nil {
			t.Fatalf("read browser-rendered still %d: %v", index+1, readErr)
		}
		if len(stillBytes) < 4096 {
			t.Fatalf("browser-rendered still %d is unexpectedly small: %d bytes", index+1, len(stillBytes))
		}
		digest := sha256.Sum256(stillBytes)
		stillHashes[index] = hex.EncodeToString(digest[:])
	}
	if stillHashes[0] == stillHashes[1] {
		t.Fatal("station and wheat-field Browser-Code frames are pixel-identical")
	}

	contactSheet := filepath.Join(source, "out", "check", "scene-lyric-contact.jpg")
	runRenderer("--sheet=0.45,1.65", "--cols=2", "--out=out/check/scene-lyric-contact.jpg")
	framesOutput := runRenderer("--frames", "--workers=1", "--duration=2.2", "--frames-dir=out/frames")
	if !strings.Contains(string(framesOutput), "66/66 frames") {
		t.Fatalf("renderer did not produce the expected 66 frames: %s", framesOutput)
	}
	videoPath := filepath.Join(source, "out", "mv-no-audio.mp4")
	runRenderer("--encode", "--out=out/mv-no-audio.mp4")
	videoInfo := probeBrowserRenderVideo(t, ffprobe, videoPath)
	videoBytes, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatalf("read encoded no-audio video: %v", err)
	}
	videoHash := sha256.Sum256(videoBytes)

	if evidenceDir := strings.TrimSpace(os.Getenv("HIMIND_RENDER_EVIDENCE_DIR")); evidenceDir != "" {
		if _, statErr := os.Stat(evidenceDir); statErr == nil || !os.IsNotExist(statErr) {
			t.Fatalf("refusing to overwrite existing render evidence directory %s", evidenceDir)
		}
		if err := os.MkdirAll(evidenceDir, 0755); err != nil {
			t.Fatalf("create render evidence directory: %v", err)
		}
		copyBrowserRenderEvidence(t, evidenceDir, inputPath, contactSheet, stillPaths, videoPath)
		evidence := map[string]any{
			"creative_id": creative.ID, "creative_revision": creative.Revision, "creative_hash": creativeHash,
			"projection": codeDataProjectionSceneScheduleLyricCues, "renderer_input_validation": updated.RendererInputValidation,
			"renderer_runtime_input": browserInput, "renderer_input_sha256": digestHex(inputBytes),
			"still_sha256": stillHashes, "video": videoInfo, "video_sha256": hex.EncodeToString(videoHash[:]),
			"audio_argument_supplied": false,
		}
		report, marshalErr := json.MarshalIndent(evidence, "", "  ")
		if marshalErr != nil {
			t.Fatalf("encode render evidence: %v", marshalErr)
		}
		if err := os.WriteFile(filepath.Join(evidenceDir, "round-90-mv-browser-render.json"), append(report, '\n'), 0644); err != nil {
			t.Fatalf("write render evidence report: %v", err)
		}
	}

	t.Logf("projection verified; browser loaded %d scenes and %d lyric cues; rendered 66 frames to %d-byte video with %d stream(s), duration %.3fs",
		len(scenes), len(cues), len(videoBytes), len(videoInfo.Streams), mustParseBrowserDuration(t, videoInfo.DurationSecond))
}

func installMVBrowserRendererFixture(t *testing.T, sampleRoot, sourceRoot, puppeteerURL string) {
	t.Helper()
	renderBytes, err := os.ReadFile(filepath.Join(sampleRoot, "render.mjs"))
	if err != nil {
		t.Fatalf("read MV Browser-Code renderer: %v", err)
	}
	renderSource := strings.ReplaceAll(string(renderBytes), "\r\n", "\n")
	importLine := "import puppeteer from 'puppeteer-core';"
	if !strings.Contains(renderSource, importLine) {
		t.Fatal("MV renderer no longer has the expected puppeteer-core import")
	}
	renderSource = strings.Replace(renderSource, importLine, fmt.Sprintf("import puppeteer from %q;", puppeteerURL), 1)
	// Windows can allocate low ephemeral ports that Chromium refuses to navigate.
	// Select a temporary high port for this fixture without browser overrides.
	portNeedle := "  return new Promise((resolve) => {\n    server.listen(0, '127.0.0.1', () => {\n      const address = server.address();\n      resolve({server, port: address.port});\n    });\n  });"
	portReplacement := `  return new Promise((resolve, reject) => {
    const bind = (attempt = 0) => {
      const onListening = () => {
        server.removeListener('error', onError);
        resolve({server, port: server.address().port});
      };
      const onError = (error) => {
        server.removeListener('listening', onListening);
        if (error.code === 'EADDRINUSE' && attempt < 32) bind(attempt + 1);
        else reject(error);
      };
      server.once('error', onError);
      server.once('listening', onListening);
      server.listen(20000 + ((process.pid + attempt) % 40000), '127.0.0.1');
    };
    bind();
  });`
	if !strings.Contains(renderSource, portNeedle) {
		t.Fatal("MV renderer temporary server binding changed")
	}
	renderSource = strings.Replace(renderSource, portNeedle, portReplacement, 1)
	probeNeedle := "  return page;\n}\n\nasync function shot(page, time"
	probeReplacement := "  const rendererInput = await page.evaluate(() => ({duration: window.__DURATION__, scenes: window.__SCENE_SCHEDULE__, subtitles: window.__SUBTITLE_CUES__}));\n" +
		"  console.log('" + browserRenderProbePrefix + "' + JSON.stringify(rendererInput));\n" +
		probeNeedle
	if !strings.Contains(renderSource, probeNeedle) {
		t.Fatal("MV renderer openPage probe insertion point changed")
	}
	renderSource = strings.Replace(renderSource, probeNeedle, probeReplacement, 1)
	if err := os.WriteFile(filepath.Join(sourceRoot, "render.mjs"), []byte(renderSource), 0644); err != nil {
		t.Fatalf("write isolated MV renderer: %v", err)
	}

	for _, relative := range []string{"reel/index.html", "reel/reel.js", "reel/project-data.js"} {
		copyTestFile(t, filepath.Join(sampleRoot, filepath.FromSlash(relative)), filepath.Join(sourceRoot, filepath.FromSlash(relative)))
	}
	copyTestTree(t, filepath.Join(sampleRoot, "assets", "anhui-reference"), filepath.Join(sourceRoot, "assets", "anhui-reference"))
}

func browserRenderInputFromOutput(output []byte) (map[string]any, error) {
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, browserRenderProbePrefix) {
			continue
		}
		var input map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, browserRenderProbePrefix)), &input); err != nil {
			return nil, err
		}
		return input, nil
	}
	return nil, fmt.Errorf("renderer did not emit its runtime input probe")
}

func findBrowserRenderChrome() string {
	if configured := strings.TrimSpace(os.Getenv("CHROME_PATH")); configured != "" && fileExists(configured) {
		return configured
	}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
		if root == "" {
			continue
		}
		for _, relative := range []string{
			filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
		} {
			candidate := filepath.Join(root, relative)
			if fileExists(candidate) {
				return candidate
			}
		}
	}
	return ""
}

func probeBrowserRenderVideo(t *testing.T, ffprobe, videoPath string) browserRenderVideoInfo {
	t.Helper()
	command := exec.Command(ffprobe,
		"-v", "error", "-show_entries", "stream=codec_type,width,height", "-show_entries", "format=duration", "-of", "json", videoPath,
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe failed: %v\n%s", err, output)
	}
	var result struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("decode ffprobe output: %v\n%s", err, output)
	}
	if len(result.Streams) != 1 || result.Streams[0].CodecType != "video" {
		t.Fatalf("no-audio render must contain exactly one video stream: %s", output)
	}
	if result.Streams[0].Width != 1080 || result.Streams[0].Height != 1920 {
		t.Fatalf("unexpected output dimensions: %dx%d", result.Streams[0].Width, result.Streams[0].Height)
	}
	duration, err := time.ParseDuration(strings.TrimSpace(result.Format.Duration) + "s")
	if err != nil || duration < 2100*time.Millisecond || duration > 2300*time.Millisecond {
		t.Fatalf("unexpected no-audio video duration %q: %v", result.Format.Duration, err)
	}
	return browserRenderVideoInfo{
		Streams: []browserRenderVideoStream{{
			CodecType: result.Streams[0].CodecType,
			Width:     result.Streams[0].Width,
			Height:    result.Streams[0].Height,
		}},
		DurationSecond: result.Format.Duration,
	}
}

func mustParseBrowserDuration(t *testing.T, value string) float64 {
	t.Helper()
	var duration float64
	if _, err := fmt.Sscanf(value, "%f", &duration); err != nil {
		t.Fatalf("parse ffprobe duration %q: %v", value, err)
	}
	return duration
}

func copyBrowserRenderEvidence(t *testing.T, evidenceDir, inputPath, contactSheet string, stillPaths []string, videoPath string) {
	t.Helper()
	files := map[string]string{
		inputPath:    "projected-input.json",
		contactSheet: "round-90-mv-scene-lyric-contact.jpg",
		videoPath:    "round-90-mv-no-audio.mp4",
	}
	for index, path := range stillPaths {
		files[path] = fmt.Sprintf("round-90-mv-still-%02d.png", index+1)
	}
	for source, name := range files {
		copyTestFile(t, source, filepath.Join(evidenceDir, name))
	}
}

func copyTestFile(t *testing.T, source, destination string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read test fixture file %s: %v", source, err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		t.Fatalf("create fixture directory for %s: %v", destination, err)
	}
	if err := os.WriteFile(destination, data, 0644); err != nil {
		t.Fatalf("write test fixture file %s: %v", destination, err)
	}
}

func copyTestTree(t *testing.T, source, destination string) {
	t.Helper()
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatalf("read test fixture directory %s: %v", source, err)
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(source, entry.Name())
		destinationPath := filepath.Join(destination, entry.Name())
		if entry.IsDir() {
			copyTestTree(t, sourcePath, destinationPath)
			continue
		}
		copyTestFile(t, sourcePath, destinationPath)
	}
}

func digestHex(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}
