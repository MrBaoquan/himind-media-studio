package main

import (
	"fmt"
	"testing"
	"time"

	"himind-plugin/media-workbench/internal/canvascontract"
)

func TestCanvasV2LargeDocumentValidationBudget(t *testing.T) {
	const nodeCount = 512
	document := canvascontract.Document{
		Schema: canvascontract.DocumentSchema, Revision: 1, DefaultView: "free",
		Views: []canvascontract.View{{ID: "free", Kind: "free", Label: "Free", Viewport: canvascontract.Viewport{Zoom: 1}}},
		Nodes: make([]canvascontract.Node, 0, nodeCount),
		Edges: make([]canvascontract.Edge, 0, nodeCount-1),
	}
	for index := 0; index < nodeCount; index++ {
		document.Nodes = append(document.Nodes, canvascontract.Node{
			ID: fmt.Sprintf("node-%03d", index), Kind: "annotation", Title: fmt.Sprintf("Node %d", index),
			X: float64(index * 32), Y: float64(index % 8 * 48), Width: 240, Height: 120,
			Ports: []canvascontract.Port{
				{ID: "in", Direction: "input", DataType: "any"},
				{ID: "out", Direction: "output", DataType: "any"},
			},
		})
		if index > 0 {
			document.Edges = append(document.Edges, canvascontract.Edge{
				ID: fmt.Sprintf("edge-%03d", index), SourceNodeID: fmt.Sprintf("node-%03d", index-1), SourcePortID: "out",
				TargetNodeID: fmt.Sprintf("node-%03d", index), TargetPortID: "in", DataType: "any", Relation: "test",
			})
		}
	}
	started := time.Now()
	if err := document.Validate(); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(started)
	t.Logf("validated %d nodes and %d edges in %s", nodeCount, len(document.Edges), elapsed)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("large canvas validation exceeded budget: %s", elapsed)
	}
}
