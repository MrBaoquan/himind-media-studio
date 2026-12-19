package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMetroLongReadOnly(t *testing.T) {
	path := os.Getenv("HIMIND_METRO_REGRESSION_VIDEO")
	if path == "" {
		t.Skip("提供合肥第四版只读文件可运行长片计帧")
	}
	p, e := probeVideoHeader(path)
	if e != nil {
		t.Fatal(e)
	}
	if p.Width != 2160 || p.Height != 3840 || inspectionBudget(p) <= time.Minute {
		t.Fatal(p)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := inspectStream(requestInput{renderControl: &timelineRenderControl{ctx: ctx}}, path, p); err == nil {
		t.Fatal("取消失效")
	}
	t.Log("budget", inspectionBudget(p), "metadata", p)
	report, e2 := qualityVisual(requestInput{WorkspaceRoot: os.Getenv("HIMIND_METRO_ROOT"), VideoPath: path, Inspection: "deep"})
	if e2 != nil {
		t.Fatal(e2)
	}
	r := report.(visualReport)
	t.Log(r.Metrics, r.Checks)
	if r.Metrics["frames"] != 9000 {
		t.Fatal("帧数不一致")
	}
}
func TestInspectionHeaderAndFailure(t *testing.T) {
	if inspectionMode("") != "deep" || inspectionBudget(visualMediaProbe{Duration: 300, Width: 2160, Height: 3840, FPS: 30}) <= time.Minute*2 {
		t.Fatal("budget")
	}
	f := t.TempDir() + "/invalid.mp4"
	os.WriteFile(f, []byte("invalid"), 0600)
	if _, e := probeVideoHeader(f); e == nil || !strings.Contains(e.Error(), "QA_HEADER") {
		t.Fatal(e)
	}
}
