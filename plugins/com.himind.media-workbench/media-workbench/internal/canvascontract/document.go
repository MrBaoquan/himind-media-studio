package canvascontract

import (
	"fmt"
	"strings"
)

const (
	DocumentSchema = "himind.video.atelier-canvas.v2"
	ActionSchema   = "himind.video.canvas-action-plan.v2"
)

type ValidationError struct {
	Issues []string
}

func (e *ValidationError) Error() string {
	return strings.Join(e.Issues, "; ")
}

func newValidationError() *ValidationError { return &ValidationError{Issues: []string{}} }

func (e *ValidationError) add(format string, args ...any) {
	e.Issues = append(e.Issues, fmt.Sprintf(format, args...))
}

func (e *ValidationError) err() error {
	if len(e.Issues) == 0 {
		return nil
	}
	return e
}

type Viewport struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type View struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"`
	Label    string         `json:"label"`
	Viewport Viewport       `json:"viewport"`
	Layout   map[string]any `json:"layout,omitempty"`
}

type DomainRef struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Revision int    `json:"revision,omitempty"`
}

type ArtifactRef struct {
	ArtifactID string `json:"artifact_id"`
	URI        string `json:"uri,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	MIMEType   string `json:"mime_type,omitempty"`
}

type RunBinding struct {
	RunID        string `json:"run_id"`
	StepID       string `json:"step_id"`
	EffectKey    string `json:"effect_key"`
	ArtifactPort string `json:"artifact_port,omitempty"`
}

type Port struct {
	ID        string `json:"id"`
	Direction string `json:"direction"`
	DataType  string `json:"data_type"`
	Required  bool   `json:"required,omitempty"`
	Multiple  bool   `json:"multiple,omitempty"`
}

type Node struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Title       string         `json:"title"`
	X           float64        `json:"x"`
	Y           float64        `json:"y"`
	Width       float64        `json:"width"`
	Height      float64        `json:"height"`
	Ports       []Port         `json:"ports"`
	DomainRef   *DomainRef     `json:"domain_ref,omitempty"`
	ArtifactRef *ArtifactRef   `json:"artifact_ref,omitempty"`
	RunBinding  *RunBinding    `json:"run_binding,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

type Edge struct {
	ID           string         `json:"id"`
	SourceNodeID string         `json:"source_node_id"`
	SourcePortID string         `json:"source_port_id"`
	TargetNodeID string         `json:"target_node_id"`
	TargetPortID string         `json:"target_port_id"`
	DataType     string         `json:"data_type"`
	Relation     string         `json:"relation"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

type CreativeRef struct {
	CreativeID string `json:"creative_id"`
	Revision   int    `json:"revision"`
}

type Document struct {
	Schema      string         `json:"schema"`
	Revision    int            `json:"revision"`
	CreativeRef *CreativeRef   `json:"creative_ref,omitempty"`
	Views       []View         `json:"views"`
	DefaultView string         `json:"default_view"`
	Nodes       []Node         `json:"nodes"`
	Edges       []Edge         `json:"edges"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

var nodeKinds = map[string]bool{
	"domain_ref": true, "artifact": true, "operation": true,
	"generator": true, "workflow": true, "annotation": true,
}

var viewKinds = map[string]bool{"free": true, "story": true, "production": true, "storyboard": true}

func validDataType(value string) bool {
	switch value {
	case "text", "image", "video", "audio", "artifact", "table", "any", "control":
		return true
	default:
		return false
	}
}

func (d Document) Validate() error {
	e := newValidationError()
	if d.Schema != DocumentSchema {
		e.add("schema must be %s", DocumentSchema)
	}
	if d.Revision < 0 {
		e.add("revision must be >= 0")
	}
	if len(d.Views) == 0 {
		e.add("at least one view is required")
	}
	viewIDs := map[string]bool{}
	for i, view := range d.Views {
		if strings.TrimSpace(view.ID) == "" {
			e.add("views[%d].id is required", i)
		} else if viewIDs[view.ID] {
			e.add("duplicate view id %q", view.ID)
		}
		viewIDs[view.ID] = true
		if !viewKinds[view.Kind] {
			e.add("views[%d].kind is invalid: %q", i, view.Kind)
		}
		if view.Viewport.Zoom < 0.06 || view.Viewport.Zoom > 3 {
			e.add("views[%d].viewport.zoom must be 0.06..3", i)
		}
	}
	if d.DefaultView != "" && !viewIDs[d.DefaultView] {
		e.add("default_view %q does not reference a view", d.DefaultView)
	}

	nodes := map[string]Node{}
	for i, node := range d.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			e.add("nodes[%d].id is required", i)
			continue
		}
		if _, exists := nodes[node.ID]; exists {
			e.add("duplicate node id %q", node.ID)
		}
		nodes[node.ID] = node
		if !nodeKinds[node.Kind] {
			e.add("node %s has invalid kind %q", node.ID, node.Kind)
		}
		if node.Width < 120 || node.Height < 80 {
			e.add("node %s is smaller than 120x80", node.ID)
		}
		if node.Kind == "domain_ref" && (node.DomainRef == nil || node.DomainRef.Type == "" || node.DomainRef.ID == "") {
			e.add("domain_ref node %s requires domain_ref.type and domain_ref.id", node.ID)
		}
		if node.Kind == "artifact" && node.ArtifactRef == nil && node.RunBinding == nil {
			status := ""
			expectedEffect := ""
			if node.Metadata != nil {
				status, _ = node.Metadata["execution_status"].(string)
				expectedEffect, _ = node.Metadata["expected_effect_key"].(string)
			}
			pending := map[string]bool{"pending": true, "queued": true, "running": true, "recovering": true, "failed": true, "canceled": true}[status]
			if !pending || strings.TrimSpace(expectedEffect) == "" {
				e.add("artifact node %s requires artifact_ref, run_binding, or a pending execution binding", node.ID)
			}
		}
		if node.RunBinding != nil {
			if node.RunBinding.RunID == "" || node.RunBinding.StepID == "" || node.RunBinding.EffectKey == "" {
				e.add("node %s run_binding requires run_id, step_id and effect_key", node.ID)
			}
		}
		ports := map[string]bool{}
		for j, port := range node.Ports {
			if strings.TrimSpace(port.ID) == "" {
				e.add("node %s ports[%d].id is required", node.ID, j)
			} else if ports[port.ID] {
				e.add("node %s has duplicate port %q", node.ID, port.ID)
			}
			ports[port.ID] = true
			if port.Direction != "input" && port.Direction != "output" {
				e.add("node %s port %s direction is invalid", node.ID, port.ID)
			}
			if !validDataType(port.DataType) {
				e.add("node %s port %s data_type is invalid: %q", node.ID, port.ID, port.DataType)
			}
		}
	}

	edges := map[string]bool{}
	for i, edge := range d.Edges {
		if edge.ID == "" {
			e.add("edges[%d].id is required", i)
		} else if edges[edge.ID] {
			e.add("duplicate edge id %q", edge.ID)
		}
		edges[edge.ID] = true
		source, sourceOK := nodes[edge.SourceNodeID]
		target, targetOK := nodes[edge.TargetNodeID]
		if !sourceOK || !targetOK {
			e.add("edge %s references missing node", edge.ID)
			continue
		}
		if edge.SourceNodeID == edge.TargetNodeID {
			e.add("edge %s cannot connect a node to itself", edge.ID)
		}
		sourcePort, sourceOK := findPort(source.Ports, edge.SourcePortID)
		targetPort, targetOK := findPort(target.Ports, edge.TargetPortID)
		if !sourceOK || sourcePort.Direction != "output" {
			e.add("edge %s source port is not an output", edge.ID)
		}
		if !targetOK || targetPort.Direction != "input" {
			e.add("edge %s target port is not an input", edge.ID)
		}
		if sourceOK && targetOK && sourcePort.DataType != "any" && targetPort.DataType != "any" && sourcePort.DataType != targetPort.DataType {
			e.add("edge %s type mismatch: %s -> %s", edge.ID, sourcePort.DataType, targetPort.DataType)
		}
		if !validDataType(edge.DataType) || edge.DataType != sourcePort.DataType && edge.DataType != targetPort.DataType {
			e.add("edge %s data_type does not match its ports", edge.ID)
		}
	}
	return e.err()
}

func findPort(ports []Port, id string) (Port, bool) {
	for _, port := range ports {
		if port.ID == id {
			return port, true
		}
	}
	return Port{}, false
}
