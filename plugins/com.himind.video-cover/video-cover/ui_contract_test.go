package main

import (
	"os"
	"strings"
	"testing"
)

func TestUIContract(t *testing.T) {
	data, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, id := range []string{"pick-video", "image-dropzone", "replace-image", "source-image-tab", "source-video-tab", "pick-output-directory", "reset-output-directory", "output-directory", "open-output-directory", "recent-export", "load-frames", "title", "detail", "render-cover", "cover-preview", "retry-preview", "frame-grid"} {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Fatalf("missing UI control %s", id)
		}
	}
	js, err := os.ReadFile("ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	script := string(js)
	css, err := os.ReadFile("ui/style.css")
	if err != nil {
		t.Fatal(err)
	}
	normalizedCSS := strings.NewReplacer(" ", "", "\n", "", "\r", "", "\t", "").Replace(string(css))
	if !strings.Contains(normalizedCSS, "[hidden]{display:none!important;}") {
		t.Fatal("hidden elements must not be overridden by component display rules")
	}
	for _, capability := range []string{"media.toolkit.files.pick", "media.toolkit.probe", "media.toolkit.frames.contact-sheet", "media.toolkit.frames.extract", "media.toolkit.preview.image", "media.cover.layout.render"} {
		if !strings.Contains(script, capability) {
			t.Fatalf("missing capability integration %s", capability)
		}
	}
	for _, contract := range []string{"mode: 'image'", "paths.slice(0, 1)", "tauri://drag-drop", "configure_plugin_storage_directory", "resolve_plugin_output_directory", "pick_workspace_directory", "outputDirectoryPreferenceKey", "defaultOutputDirectory()", "open_folder", "output_dir: state.outputDir", "outputFilename(sourceName)", "preview_only: true", "composePreview(result)", "result.preview_layers", "revision !== state.previewRevision"} {
		if !strings.Contains(script, contract) {
			t.Fatalf("missing image-source contract %q", contract)
		}
	}
	if !strings.Contains(normalizedCSS, "@media(max-width:820px)") {
		t.Fatal("desktop three-column workspace must remain active above 820 CSS px")
	}
}
