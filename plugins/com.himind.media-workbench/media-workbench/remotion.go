package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const remotionVersion = "4.0.521"

type remotionWorkerSpec struct {
	WorkspaceRoot  string  `json:"workspace_root"`
	JobPath        string  `json:"job_path"`
	RecipePath     string  `json:"recipe_path"`
	ArtifactID     string  `json:"artifact_id"`
	ArtifactPath   string  `json:"artifact_path"`
	RuntimeRoot    string  `json:"runtime_root"`
	ProjectID      string  `json:"project_id"`
	Composition    string  `json:"composition"`
	AudioPath      string  `json:"audio_path,omitempty"`
	SubtitlePath   string  `json:"subtitle_path,omitempty"`
	SubtitleStyle  string  `json:"subtitle_style,omitempty"`
	BurnSubtitles  bool    `json:"burn_subtitles,omitempty"`
	LoudnessTarget float64 `json:"loudness_target_lufs,omitempty"`
}

func startRemotionRender(root string, item *project, recipe map[string]any, in requestInput) (any, *himindjsonrpc.Error) {
	if _, err := toolPath("node"); err != nil {
		return rendererRuntimeBlocked("Node.js")
	}
	if _, err := toolPath("npm"); err != nil {
		return rendererRuntimeBlocked("npm")
	}
	jobRoot := filepath.Join(root, metadataDir, jobDir)
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(jobRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	jobID := newID("render")
	recipePath := filepath.Join(jobRoot, jobID+".recipe.json")
	audioPath := ""
	if strings.TrimSpace(in.AudioPath) != "" {
		resolved, resolveErr := workspaceFile(root, in.AudioPath)
		if resolveErr != nil {
			return nil, himindjsonrpc.InvalidParams("audio_path: " + resolveErr.Error())
		}
		audioPath = resolved
	}
	subtitlePath := ""
	if strings.TrimSpace(in.SubtitlePath) != "" {
		resolved, resolveErr := workspaceFile(root, in.SubtitlePath)
		if resolveErr != nil {
			return nil, himindjsonrpc.InvalidParams("subtitle_path: " + resolveErr.Error())
		}
		subtitlePath = resolved
	}
	if err := writeJSON(recipePath, recipe); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	recipeHash, err := fileSHA256(recipePath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	artifactID := newID("video-artifact")
	artifactPath := filepath.Join(artifactRoot, artifactID+".mp4")
	jobPath := filepath.Join(jobRoot, jobID+".json")
	jobItem := job{ID: jobID, ProjectID: item.ID, Stage: "render", Status: "queued", Progress: 0, RecipePath: recipePath, RecipeSHA256: recipeHash, Message: "等待 Remotion 渲染", CreatedAt: now(), UpdatedAt: now()}
	if err := writeJSON(jobPath, jobItem); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	templateItem, _ := findTemplate(asString(recipe["template_id"]))
	composition := templateItem.Composition
	if composition == "" {
		composition = "LeaderboardTech"
	}
	spec := remotionWorkerSpec{WorkspaceRoot: root, JobPath: jobPath, RecipePath: recipePath, ArtifactID: artifactID, ArtifactPath: artifactPath, RuntimeRoot: filepath.Join(root, metadataDir, "runtime", "remotion-"+remotionVersion), ProjectID: item.ID, Composition: composition, AudioPath: audioPath, SubtitlePath: subtitlePath, SubtitleStyle: in.SubtitleStyle, BurnSubtitles: in.BurnSubtitles, LoudnessTarget: in.LoudnessTarget}
	specPath := filepath.Join(jobRoot, jobID+".worker.json")
	if err := writeJSON(specPath, spec); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	logFile, err := os.OpenFile(filepath.Join(jobRoot, jobID+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	command := exec.Command(executable, "--render-job", specPath)
	command.Dir = root
	command.Stdout = logFile
	command.Stderr = logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		return nil, himindjsonrpc.InternalError("无法启动 Remotion 渲染任务: " + err.Error())
	}
	_ = logFile.Close()
	jobItem.Status = "preparing"
	jobItem.Progress = 5
	jobItem.WorkerPID = command.Process.Pid
	jobItem.Message = "正在准备 Remotion 运行时"
	jobItem.UpdatedAt = now()
	_ = writeJSON(jobPath, jobItem)
	_ = command.Process.Release()
	return map[string]any{"job": jobItem, "adapter": "remotion", "recipe_path": recipePath, "next": "调用 render.status 查询后台任务；完成后使用 artifact.export 或 artifact.open"}, nil
}

func rendererRuntimeBlocked(name string) (any, *himindjsonrpc.Error) {
	return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("renderer_runtime_missing", "runtime", "Remotion 运行时缺少 "+name, "安装 Node.js LTS（含 npm）后重试 runtime.status 和 render.start")}, "retryable": true}, nil
}

func remotionRuntimeReady(root string) bool {
	path := filepath.Join(root, metadataDir, "runtime", "remotion-"+remotionVersion, "node_modules", "@remotion", "cli", "remotion-cli.js")
	_, err := os.Stat(path)
	return err == nil
}

func runRemotionWorker(specPath string) error {
	var spec remotionWorkerSpec
	if err := readJSON(specPath, &spec); err != nil {
		return err
	}
	root, err := workspace(spec.WorkspaceRoot)
	if err != nil {
		return err
	}
	for _, candidate := range []string{spec.JobPath, spec.RecipePath, spec.ArtifactPath, spec.RuntimeRoot, specPath} {
		if _, err := workspaceFile(root, candidate); err != nil {
			return err
		}
	}
	var jobItem job
	if err := readJSON(spec.JobPath, &jobItem); err != nil {
		return err
	}
	update := func(status string, progress int, message string) {
		jobItem.Status = status
		jobItem.Progress = progress
		jobItem.Message = message
		jobItem.UpdatedAt = now()
		_ = writeJSON(spec.JobPath, jobItem)
	}
	fail := func(err error) error {
		update("failed", 100, "Remotion 渲染失败: "+err.Error())
		return err
	}
	update("preparing", 10, "正在准备固定版本 Remotion 运行时")
	if err := ensureRemotionRuntime(spec.RuntimeRoot); err != nil {
		return fail(err)
	}
	update("rendering", 35, "Remotion 正在生成视频")
	renderOutput := spec.ArtifactPath
	muxNeeded := spec.AudioPath != "" || spec.SubtitlePath != ""
	if muxNeeded {
		renderOutput = spec.ArtifactPath + ".render.mp4"
	}
	if err := invokeRemotion(spec.RuntimeRoot, spec.RecipePath, renderOutput, spec.Composition); err != nil {
		return fail(err)
	}
	if muxNeeded {
		update("muxing", 82, "正在混流旁白、音乐与字幕")
		if err := muxRemotionOutput(spec, renderOutput); err != nil {
			return fail(err)
		}
		_ = os.Remove(renderOutput)
	}
	artifactItem, err := makeArtifact(spec.ArtifactID, "video/mp4", spec.ArtifactPath, spec.ProjectID, "remotion", true)
	if err != nil {
		return fail(err)
	}
	jobItem.Status = "completed"
	jobItem.Progress = 100
	jobItem.ArtifactID = artifactItem.ID
	jobItem.ArtifactPath = workspaceRelativePath(spec.WorkspaceRoot, artifactItem.Path)
	jobItem.Message = "Remotion 视频已生成"
	jobItem.UpdatedAt = now()
	return writeJSON(spec.JobPath, jobItem)
}

func muxRemotionOutput(spec remotionWorkerSpec, renderOutput string) error {
	ffmpegPath, err := toolPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("混流需要 ffmpeg: %w", err)
	}
	args := []string{"-y", "-i", renderOutput}
	audioInput := -1
	subtitleInput := -1
	nextInput := 1
	if spec.AudioPath != "" {
		audioInput = nextInput
		nextInput++
		args = append(args, "-i", spec.AudioPath)
	}
	if spec.SubtitlePath != "" && !spec.BurnSubtitles {
		subtitleInput = nextInput
		args = append(args, "-i", spec.SubtitlePath)
	}
	args = append(args, "-map", "0:v:0")
	if audioInput >= 0 {
		args = append(args, "-map", fmt.Sprintf("%d:a:0", audioInput), "-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2")
		target := spec.LoudnessTarget
		if target == 0 {
			target = -16
		}
		args = append(args, "-af", fmt.Sprintf("loudnorm=I=%.1f:TP=-1.5:LRA=11", target))
	} else {
		args = append(args, "-an")
	}
	if subtitleInput >= 0 {
		args = append(args, "-map", fmt.Sprintf("%d:s:0", subtitleInput), "-c:s", "mov_text")
	}
	if spec.BurnSubtitles && spec.SubtitlePath != "" {
		subtitleFilterPath := strings.ReplaceAll(filepath.ToSlash(spec.SubtitlePath), ":", `\:`)
		forceStyle := "FontName=Microsoft YaHei,FontSize=15,MarginV=28,Alignment=2,Outline=1,Shadow=0,PrimaryColour=&H00FFFFFF,OutlineColour=&H80000000"
		args = append(args,
			"-vf", "subtitles=\x27"+subtitleFilterPath+"\x27:force_style=\x27"+forceStyle+"\x27",
			"-c:v", "libx264", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p",
		)
	} else {
		args = append(args, "-c:v", "copy")
	}
	args = append(args, "-shortest", "-movflags", "+faststart", spec.ArtifactPath)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, ffmpegPath, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg mux: %s", conciseProcessOutput(output, err))
	}
	info, err := os.Stat(spec.ArtifactPath)
	if err != nil || info.Size() == 0 {
		return fmt.Errorf("ffmpeg 未生成有效 MP4")
	}
	return nil
}

// copyRendererSources 把插件自带的渲染器源码整棵树复制到工作区运行时目录。
//
// 必须递归：渲染器含 techniques/ 与 compositions/ 子目录。
// 参考实现只复制 3 个固定文件名（package.json/index.jsx/player.jsx），
// 新增子目录后会被**静默漏掉** —— 表现为工作区渲染的是旧代码，很难排查。
func copyRendererSources(dst string) error {
	src := filepath.Join(pluginRoot(), "renderer", "remotion")
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(src, path)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		name := filepath.Base(path)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			if name == "node_modules" {
				return filepath.SkipDir
			}
			return os.MkdirAll(target, 0755)
		}
		// 运行时生成物与锁文件不应被源码覆盖。
		if name == "package-lock.json" || name == "player.bundle.js" {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return fmt.Errorf("读取渲染器资源 %s: %w", rel, readErr)
		}
		if mkErr := os.MkdirAll(filepath.Dir(target), 0755); mkErr != nil {
			return mkErr
		}
		return os.WriteFile(target, content, 0644)
	})
}

func ensureRemotionRuntime(root string) error {
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	if err := copyRendererSources(root); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "node_modules", "@remotion", "cli", "remotion-cli.js")); err == nil {
		return nil
	}
	npmPath, err := toolPath("npm")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, npmPath, "install", "--no-audit", "--no-fund")
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("npm install: %s", conciseProcessOutput(output, err))
	}
	return nil
}

func invokeRemotion(runtimeRoot, recipePath, outputPath, composition string) error {
	nodePath, err := toolPath("node")
	if err != nil {
		return err
	}
	cli := filepath.Join(runtimeRoot, "node_modules", "@remotion", "cli", "remotion-cli.js")
	if strings.TrimSpace(composition) == "" {
		composition = "LeaderboardTech"
	}
	// A single browser page keeps local Agent renders deterministic. Multiple
	// concurrent tabs can exceed Chrome's startup/render budget on first run
	// and surface a misleading delayRender timeout even when the composition
	// itself is valid.
	args := []string{cli, "render", filepath.Join(runtimeRoot, "index.jsx"), composition, outputPath, "--props=" + recipePath, "--codec=h264", "--crf=18", "--concurrency=1", "--log=error", "--overwrite"}
	if browserPath := findRemotionBrowser(); browserPath != "" {
		args = append(args, "--browser-executable="+browserPath)
	}
	logPath := outputPath + ".log"
	logFile, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("remotion log: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	stdinReader, stdinWriter, pipeErr := os.Pipe()
	if pipeErr != nil {
		_ = logFile.Close()
		return fmt.Errorf("remotion stdin: %w", pipeErr)
	}
	tempRoot := filepath.Join(filepath.Dir(outputPath), ".remotion-tmp")
	if mkdirErr := os.MkdirAll(tempRoot, 0755); mkdirErr != nil {
		_ = stdinReader.Close()
		_ = stdinWriter.Close()
		_ = logFile.Close()
		return fmt.Errorf("remotion temp dir: %w", mkdirErr)
	}
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		upper := strings.ToUpper(entry)
		if strings.HasPrefix(upper, "TEMP=") || strings.HasPrefix(upper, "TMP=") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "TEMP="+tempRoot, "TMP="+tempRoot)
	command := exec.CommandContext(ctx, nodePath, args...)
	command.Dir = runtimeRoot
	command.Env = env
	command.Stdin = stdinReader
	command.Stdout = logFile
	command.Stderr = logFile
	runErr := command.Run()
	_ = stdinReader.Close()
	_ = stdinWriter.Close()
	_ = logFile.Close()
	output, readErr := os.ReadFile(logPath)
	if readErr != nil {
		return fmt.Errorf("remotion log read: %w", readErr)
	}
	if runErr != nil {
		return fmt.Errorf("remotion render: %s", conciseProcessOutput(output, runErr))
	}
	info, err := os.Stat(outputPath)
	if err != nil || info.Size() == 0 {
		return fmt.Errorf("Remotion 未生成有效 MP4")
	}
	return nil
}

func findRemotionBrowser() string {
	// Agent 注入的浏览器优先：Chrome 是外部应用，由宿主探测并告知，插件不猜。
	if injected := injectedTool("chrome"); injected != "" {
		return injected
	}
	candidates := make([]string, 0, 6)
	switch runtime.GOOS {
	case "windows":
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
			if root == "" {
				continue
			}
			candidates = append(candidates, filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"), filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	case "darwin":
		candidates = append(candidates, "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge")
	default:
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge"} {
			if path, err := toolPath(name); err == nil {
				return path
			}
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func conciseProcessOutput(output []byte, fallback error) string {
	text := strings.TrimSpace(string(output))
	if text == "" {
		return fallback.Error()
	}
	runes := []rune(text)
	if len(runes) > 800 {
		return string(runes[len(runes)-800:])
	}
	return text
}
