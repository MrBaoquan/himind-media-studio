package canvascontract

import (
	"strings"
	"testing"
)

func validDocument() Document {
	return Document{
		Schema: DocumentSchema, Revision: 3,
		Views:       []View{{ID: "free", Kind: "free", Label: "自由画布", Viewport: Viewport{X: 0, Y: 0, Zoom: 1}}},
		DefaultView: "free",
		Nodes: []Node{
			{ID: "shot", Kind: "domain_ref", Title: "镜头", Width: 300, Height: 180, DomainRef: &DomainRef{Type: "shot", ID: "shot-1"}, Ports: []Port{{ID: "out", Direction: "output", DataType: "text"}}},
			{ID: "prompt", Kind: "annotation", Title: "提示词", Width: 280, Height: 160, Ports: []Port{{ID: "in", Direction: "input", DataType: "text"}, {ID: "out", Direction: "output", DataType: "text"}}},
		},
		Edges: []Edge{{ID: "e1", SourceNodeID: "shot", SourcePortID: "out", TargetNodeID: "prompt", TargetPortID: "in", DataType: "text", Relation: "informs"}},
	}
}

func TestDocumentV2Validation(t *testing.T) {
	if err := validDocument().Validate(); err != nil {
		t.Fatal(err)
	}
	doc := validDocument()
	doc.Nodes[0].Kind = "unknown"
	doc.Edges[0].DataType = "image"
	doc.Nodes[1].Ports[0].DataType = "image"
	err := doc.Validate()
	if err == nil || !strings.Contains(err.Error(), "invalid kind") || !strings.Contains(err.Error(), "type mismatch") {
		t.Fatalf("expected kind and type errors, got %v", err)
	}
}

func validPlan() ActionPlan {
	return ActionPlan{
		Schema: ActionSchema, PlanID: "p1", CanvasID: "c1", BaseCanvasRevision: 2, Intent: "generate still", Status: "pending_confirmation",
		Mutations: []Mutation{
			{ID: "m1", Action: "node.create", Node: map[string]any{"id": "gen1"}},
			{ID: "m2", Action: "edge.create", Edge: map[string]any{"id": "e1"}},
		},
		Invocations:    []Invocation{{EffectKey: "shot1:image:v1", CapabilityID: "media.image.generate", Input: map[string]any{"prompt": "x"}, ApprovalRequired: true, Cost: 0.2, Currency: "CNY"}},
		OutputBindings: []OutputBinding{{EffectKey: "shot1:image:v1", NodeID: "gen1", PortID: "image"}},
		Approval:       Approval{Required: true},
		Cost:           &Cost{Amount: 0.2, Currency: "CNY"},
		Source:         &Source{Kind: "agent", Label: "test"},
	}
}

func TestActionPlanValidation(t *testing.T) {
	if err := validPlan().Validate(); err != nil {
		t.Fatal(err)
	}
	plan := validPlan()
	plan.OutputBindings[0].NodeID = "missing"
	plan.Invocations[0].ApprovalRequired = false
	err := plan.Validate()
	if err == nil || !strings.Contains(err.Error(), "unknown effect") && !strings.Contains(err.Error(), "not created by plan") {
		t.Fatalf("expected binding error, got %v", err)
	}
	if !strings.Contains(err.Error(), "must require approval") {
		t.Fatalf("expected cost approval error, got %v", err)
	}
}

func TestBuiltinRegistryHasNoExtensionContributions(t *testing.T) {
	nodes := BuiltinNodeDefinitions()
	tools := BuiltinToolDefinitions()
	if err := ValidateBuiltinRegistry(nodes, tools); err != nil {
		t.Fatal(err)
	}
	if got := RegistrySummary(nodes, tools); got != "builtin_nodes=6 builtin_tools=5" {
		t.Fatalf("unexpected summary: %s", got)
	}
	nodes[0].BuiltIn = false
	if err := ValidateBuiltinRegistry(nodes, tools); err == nil || !strings.Contains(err.Error(), "extensions are disabled") {
		t.Fatalf("expected extension rejection, got %v", err)
	}
}

func TestArtifactNodeCanRepresentPendingExecutionBinding(t *testing.T) {
	doc := validDocument()
	doc.Nodes = append(doc.Nodes, Node{
		ID: "result", Kind: "artifact", Title: "生成结果", Width: 280, Height: 180,
		Ports:    []Port{{ID: "in", Direction: "input", DataType: "image"}},
		Metadata: map[string]any{"execution_status": "pending", "expected_effect_key": "shot1:image:v1"},
	})
	doc.Edges = nil
	if err := doc.Validate(); err != nil {
		t.Fatalf("pending artifact node should be valid: %v", err)
	}
	delete(doc.Nodes[2].Metadata, "expected_effect_key")
	if err := doc.Validate(); err == nil || !strings.Contains(err.Error(), "pending execution binding") {
		t.Fatalf("artifact without artifact_ref/run_binding/effect must fail: %v", err)
	}
}
