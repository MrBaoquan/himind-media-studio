package canvascontract

import "strings"

type Mutation struct {
	ID       string         `json:"id"`
	Action   string         `json:"action"`
	Node     map[string]any `json:"node,omitempty"`
	NodeID   string         `json:"node_id,omitempty"`
	Edge     map[string]any `json:"edge,omitempty"`
	EdgeID   string         `json:"edge_id,omitempty"`
	ViewID   string         `json:"view_id,omitempty"`
	Viewport map[string]any `json:"viewport,omitempty"`
}

type Invocation struct {
	EffectKey        string         `json:"effect_key"`
	CapabilityID     string         `json:"capability_id"`
	Input            map[string]any `json:"input"`
	DependsOn        []string       `json:"depends_on,omitempty"`
	ApprovalRequired bool           `json:"approval_required,omitempty"`
	Cost             float64        `json:"cost,omitempty"`
	Currency         string         `json:"currency,omitempty"`
}

type OutputBinding struct {
	EffectKey string `json:"effect_key"`
	NodeID    string `json:"node_id"`
	PortID    string `json:"port_id"`
}

type Approval struct {
	Required          bool   `json:"required"`
	ConfirmationToken string `json:"confirmation_token,omitempty"`
	Reason            string `json:"reason,omitempty"`
}

type Cost struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	Basis    string  `json:"basis,omitempty"`
}

type Undo struct {
	Kind             string           `json:"kind"`
	ReverseMutations []map[string]any `json:"reverse_mutations,omitempty"`
}

type Source struct {
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	RunID      string `json:"run_id,omitempty"`
	WorkflowID string `json:"workflow_id,omitempty"`
}

type ActionPlan struct {
	Schema             string          `json:"schema"`
	PlanID             string          `json:"plan_id"`
	CanvasID           string          `json:"canvas_id"`
	BaseCanvasRevision int             `json:"base_canvas_revision"`
	Intent             string          `json:"intent"`
	Preconditions      []string        `json:"preconditions,omitempty"`
	Mutations          []Mutation      `json:"mutations"`
	Invocations        []Invocation    `json:"invocations"`
	OutputBindings     []OutputBinding `json:"output_bindings"`
	Approval           Approval        `json:"approval"`
	Cost               *Cost           `json:"cost,omitempty"`
	Undo               *Undo           `json:"undo,omitempty"`
	Source             *Source         `json:"source,omitempty"`
	Status             string          `json:"status"`
}

var mutationActions = map[string]bool{
	"node.create": true, "node.update": true, "node.move": true, "node.delete": true,
	"edge.create": true, "edge.delete": true, "view.set": true,
}

var planStatuses = map[string]bool{
	"draft": true, "pending_confirmation": true, "applied": true,
	"rejected": true, "expired": true, "undone": true, "failed": true,
}

func (p ActionPlan) Validate() error {
	e := newValidationError()
	if p.Schema != ActionSchema {
		e.add("schema must be %s", ActionSchema)
	}
	if p.PlanID == "" || p.CanvasID == "" || p.Intent == "" {
		e.add("plan_id, canvas_id and intent are required")
	}
	if p.BaseCanvasRevision < 0 {
		e.add("base_canvas_revision must be >= 0")
	}
	if len(p.Mutations) == 0 {
		e.add("at least one mutation is required")
	}
	mutationIDs := map[string]bool{}
	nodeIDs := map[string]bool{}
	for i, mutation := range p.Mutations {
		if mutation.ID == "" {
			e.add("mutations[%d].id is required", i)
		} else if mutationIDs[mutation.ID] {
			e.add("duplicate mutation id %q", mutation.ID)
		}
		mutationIDs[mutation.ID] = true
		if !mutationActions[mutation.Action] {
			e.add("mutation %s has invalid action %q", mutation.ID, mutation.Action)
		}
		if mutation.Action == "node.create" {
			id, _ := mutation.Node["id"].(string)
			if id == "" {
				e.add("mutation %s node.create requires node.id", mutation.ID)
			} else {
				nodeIDs[id] = true
			}
		}
		if mutation.Action == "node.update" || mutation.Action == "node.move" || mutation.Action == "node.delete" {
			if mutation.NodeID == "" {
				e.add("mutation %s requires node_id", mutation.ID)
			}
		}
		if mutation.Action == "edge.create" && mutation.Edge == nil {
			e.add("mutation %s requires edge", mutation.ID)
		}
		if mutation.Action == "edge.delete" && mutation.EdgeID == "" {
			e.add("mutation %s requires edge_id", mutation.ID)
		}
	}

	effectKeys := map[string]bool{}
	for i, invocation := range p.Invocations {
		if invocation.EffectKey == "" || invocation.CapabilityID == "" {
			e.add("invocations[%d] requires effect_key and capability_id", i)
		}
		if effectKeys[invocation.EffectKey] {
			e.add("duplicate effect_key %q", invocation.EffectKey)
		}
		effectKeys[invocation.EffectKey] = true
		if invocation.Cost > 0 && !invocation.ApprovalRequired {
			e.add("invocation %s has cost and must require approval", invocation.EffectKey)
		}
	}
	for _, dependency := range allDependencies(p.Invocations) {
		if !effectKeys[dependency] {
			e.add("invocation dependency %q does not exist", dependency)
		}
	}
	for i, binding := range p.OutputBindings {
		if binding.EffectKey == "" || binding.NodeID == "" || binding.PortID == "" {
			e.add("output_bindings[%d] requires effect_key, node_id and port_id", i)
		}
		if !effectKeys[binding.EffectKey] {
			e.add("output binding references unknown effect_key %q", binding.EffectKey)
		}
		if !nodeIDs[binding.NodeID] {
			e.add("output binding references node %q not created by plan", binding.NodeID)
		}
	}
	if p.Cost != nil && p.Cost.Amount > 0 {
		if p.Cost.Currency == "" {
			e.add("cost.currency is required")
		}
		if !p.Approval.Required {
			e.add("positive cost requires approval")
		}
	}
	if p.Source != nil && !map[string]bool{"user": true, "agent": true, "workflow": true}[p.Source.Kind] {
		e.add("source.kind is invalid: %q", p.Source.Kind)
	}
	if !planStatuses[p.Status] {
		e.add("status is invalid: %q", p.Status)
	}
	return e.err()
}

func allDependencies(invocations []Invocation) []string {
	var result []string
	for _, invocation := range invocations {
		for _, dependency := range invocation.DependsOn {
			if strings.TrimSpace(dependency) != "" {
				result = append(result, dependency)
			}
		}
	}
	return result
}
