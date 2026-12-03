package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

var productionVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var productionSHA256Pattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

func contractValidateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	kind := strings.ToLower(strings.TrimSpace(in.ContractKind))
	doc := in.Document
	if kind == "" {
		return nil, himindjsonrpc.InvalidParams("contract_kind is required")
	}
	if len(doc) == 0 {
		return nil, himindjsonrpc.InvalidParams("document is required")
	}
	var issues []map[string]any
	schema := ""
	switch kind {
	case "workflow_manifest":
		schema = "schemas/workflow-manifest.schema.json"
		issues = validateWorkflowManifest(doc)
	case "production_record":
		schema = "schemas/production-record.schema.json"
		issues = validateProductionRecord(doc)
	case "source_manifest":
		schema = "schemas/source-manifest.schema.json"
		issues = validateSourceManifest(doc)
	default:
		return nil, himindjsonrpc.InvalidParams("contract_kind must be workflow_manifest, production_record or source_manifest")
	}
	state := "ready"
	if len(issues) > 0 {
		state = "blocked"
	}
	return map[string]any{
		"state": state, "valid": len(issues) == 0, "contract_kind": kind,
		"schema": schema, "issues": issues, "issue_count": len(issues),
	}, nil
}

func validateWorkflowManifest(doc map[string]any) []map[string]any {
	issues := make([]map[string]any, 0)
	contractRequireString(doc, "schema", "schema", &issues)
	if got := strings.TrimSpace(asString(doc["schema"])); got != "" && got != "himind.workflow-manifest.v1" {
		issues = append(issues, contractIssue("WORKFLOW_SCHEMA_UNSUPPORTED", "schema", "workflow manifest schema 必须是 himind.workflow-manifest.v1", "使用当前契约版本"))
	}
	contractRequireString(doc, "id", "id", &issues)
	contractRequireVersion(doc, "version", &issues)
	contractRequireString(doc, "name", "name", &issues)
	contractRequireString(doc, "family", "family", &issues)
	status := strings.TrimSpace(asString(doc["status"]))
	if !contractContainsString([]string{"draft", "ready", "deprecated"}, status) {
		issues = append(issues, contractIssue("WORKFLOW_STATUS_INVALID", "status", "status 必须是 draft/ready/deprecated", "修复 workflow.status"))
	}
	modes := asStringSlice(doc["modes"])
	if len(modes) == 0 {
		issues = append(issues, contractIssue("WORKFLOW_MODES_MISSING", "modes", "workflow 至少需要一个生产模式", "声明 deterministic/hybrid/atelier"))
	}
	seenModes := map[string]bool{}
	for _, mode := range modes {
		if !contractContainsString([]string{"deterministic", "hybrid", "atelier"}, mode) {
			issues = append(issues, contractIssue("WORKFLOW_MODE_INVALID", "modes", "不支持的生产模式: "+mode, "使用 deterministic/hybrid/atelier"))
		}
		if seenModes[mode] {
			issues = append(issues, contractIssue("WORKFLOW_MODE_DUPLICATE", "modes", "生产模式重复: "+mode, "去重"))
		}
		seenModes[mode] = true
	}
	stages := asMapSlice(doc["stages"])
	if len(stages) == 0 {
		issues = append(issues, contractIssue("WORKFLOW_STAGES_MISSING", "stages", "workflow 至少需要一个阶段", "补充 stages"))
	}
	seenStages := map[string]bool{}
	for index, stage := range stages {
		path := fmt.Sprintf("stages[%d]", index)
		id := strings.TrimSpace(asString(stage["id"]))
		if id == "" {
			issues = append(issues, contractIssue("WORKFLOW_STAGE_ID_MISSING", path+".id", "阶段缺少 id", "补充 stage.id"))
		} else if seenStages[id] {
			issues = append(issues, contractIssue("WORKFLOW_STAGE_ID_DUPLICATE", path+".id", "阶段 id 重复: "+id, "修正 stage.id"))
		}
		seenStages[id] = true
		if strings.TrimSpace(asString(stage["title"])) == "" {
			issues = append(issues, contractIssue("WORKFLOW_STAGE_TITLE_MISSING", path+".title", "阶段缺少 title", "补充 stage.title"))
		}
		stageKind := strings.TrimSpace(asString(stage["kind"]))
		if !contractContainsString([]string{"research", "creative", "script", "storyboard", "generate", "assemble", "review", "render", "deliver"}, stageKind) {
			issues = append(issues, contractIssue("WORKFLOW_STAGE_KIND_INVALID", path+".kind", "阶段类型无效: "+stageKind, "使用标准阶段类型"))
		}
	}
	if len(asStringSlice(doc["capabilities"])) == 0 {
		issues = append(issues, contractIssue("WORKFLOW_CAPABILITIES_MISSING", "capabilities", "workflow 至少需要一个能力", "补充 capabilities"))
	}
	quality := asMap(doc["quality_profile"])
	if len(asStringSlice(quality["universal_gates"])) == 0 {
		issues = append(issues, contractIssue("WORKFLOW_QUALITY_GATES_MISSING", "quality_profile.universal_gates", "workflow 至少需要一个通用质量门禁", "补充 quality_profile.universal_gates"))
	}
	promotion := asMap(doc["asset_promotion"])
	if len(asStringSlice(promotion["allowed_types"])) == 0 {
		issues = append(issues, contractIssue("WORKFLOW_ASSET_PROMOTION_MISSING", "asset_promotion.allowed_types", "workflow 必须声明允许沉淀的资产类型", "补充 asset_promotion.allowed_types"))
	}
	return issues
}

func validateProductionRecord(doc map[string]any) []map[string]any {
	issues := make([]map[string]any, 0)
	contractRequireString(doc, "schema", "schema", &issues)
	if got := strings.TrimSpace(asString(doc["schema"])); got != "" && got != "himind.production-record.v1" {
		issues = append(issues, contractIssue("PRODUCTION_SCHEMA_UNSUPPORTED", "schema", "production record schema 必须是 himind.production-record.v1", "使用当前契约版本"))
	}
	contractRequireString(doc, "id", "id", &issues)
	if numberFloat(doc["revision"]) < 1 {
		issues = append(issues, contractIssue("PRODUCTION_REVISION_INVALID", "revision", "revision 必须是大于 0 的整数", "修复 revision"))
	}
	contractRequireString(doc, "created_at", "created_at", &issues)
	status := strings.TrimSpace(asString(doc["status"]))
	allowedStatus := []string{"draft", "planned", "validated", "previewing", "previewed", "approved", "rendering", "rendered", "reviewed", "failed"}
	if !contractContainsString(allowedStatus, status) {
		issues = append(issues, contractIssue("PRODUCTION_STATUS_INVALID", "status", "production record 状态无效", "使用标准状态"))
	}
	workflow := asMap(doc["workflow"])
	for _, key := range []string{"id", "version", "family", "mode"} {
		if strings.TrimSpace(asString(workflow[key])) == "" {
			issues = append(issues, contractIssue("PRODUCTION_WORKFLOW_FIELD_MISSING", "workflow."+key, "workflow."+key+" 不能为空", "补充 workflow."+key))
		}
	}
	if mode := strings.TrimSpace(asString(workflow["mode"])); mode != "" && !contractContainsString([]string{"deterministic", "hybrid", "atelier"}, mode) {
		issues = append(issues, contractIssue("PRODUCTION_MODE_INVALID", "workflow.mode", "生产模式无效: "+mode, "使用 deterministic/hybrid/atelier"))
	}
	if runID := strings.TrimSpace(asString(doc["workflow_run_id"])); runID != "" && !idPattern.MatchString(runID) {
		issues = append(issues, contractIssue("PRODUCTION_WORKFLOW_RUN_ID_INVALID", "workflow_run_id", "workflow_run_id 格式无效", "使用稳定的 Agent WorkflowRun ID"))
	}
	timeline := asMap(doc["timeline"])
	if strings.TrimSpace(asString(timeline["id"])) == "" || strings.TrimSpace(asString(timeline["version"])) == "" {
		issues = append(issues, contractIssue("PRODUCTION_TIMELINE_ID_MISSING", "timeline", "timeline 必须有 id 和 version", "补充 timeline.id/version"))
	}
	if numberFloat(timeline["revision"]) < 1 {
		issues = append(issues, contractIssue("PRODUCTION_TIMELINE_REVISION_INVALID", "timeline.revision", "timeline revision 必须大于 0", "修复 timeline.revision"))
	}
	if !productionSHA256Pattern.MatchString(asString(timeline["sha256"])) {
		issues = append(issues, contractIssue("PRODUCTION_TIMELINE_HASH_INVALID", "timeline.sha256", "timeline.sha256 必须是 64 位十六进制", "重新计算时间线哈希"))
	}
	for index, asset := range asMapSlice(doc["assets"]) {
		path := fmt.Sprintf("assets[%d]", index)
		for _, key := range []string{"id", "kind", "path", "source_manifest"} {
			if strings.TrimSpace(asString(asset[key])) == "" {
				issues = append(issues, contractIssue("PRODUCTION_ASSET_FIELD_MISSING", path+"."+key, "素材字段不能为空", "补充 asset."+key))
			}
		}
		if !productionSHA256Pattern.MatchString(asString(asset["sha256"])) {
			issues = append(issues, contractIssue("PRODUCTION_ASSET_HASH_INVALID", path+".sha256", "素材 sha256 无效", "重新计算素材哈希"))
		}
	}
	deliverables := asMapSlice(doc["deliverables"])
	for index, deliverable := range deliverables {
		path := fmt.Sprintf("deliverables[%d]", index)
		for _, key := range []string{"id", "kind", "path"} {
			if strings.TrimSpace(asString(deliverable[key])) == "" {
				issues = append(issues, contractIssue("PRODUCTION_DELIVERABLE_FIELD_MISSING", path+"."+key, "交付物字段不能为空", "补充 deliverable."+key))
			}
		}
		if !productionSHA256Pattern.MatchString(asString(deliverable["sha256"])) {
			issues = append(issues, contractIssue("PRODUCTION_DELIVERABLE_HASH_INVALID", path+".sha256", "交付物 sha256 无效", "重新计算交付物哈希"))
		}
	}
	qaReports := asMapSlice(doc["qa_reports"])
	approvals := asMapSlice(doc["approvals"])
	if contractContainsString([]string{"rendered", "reviewed"}, status) && len(deliverables) == 0 {
		issues = append(issues, contractIssue("PRODUCTION_DELIVERABLE_MISSING", "deliverables", "已渲染或已审片的 production 必须有交付物", "登记 deliverables"))
	}
	if contractContainsString([]string{"rendered", "reviewed"}, status) && !hasPassingQA(qaReports) {
		issues = append(issues, contractIssue("PRODUCTION_QA_MISSING", "qa_reports", "已渲染或已审片的 production 必须有通过的 QA 报告", "补充 qa_reports"))
	}
	if contractContainsString([]string{"approved", "rendering", "rendered", "reviewed"}, status) && len(approvals) == 0 {
		issues = append(issues, contractIssue("PRODUCTION_APPROVAL_MISSING", "approvals", "已批准或已渲染的 production 必须有审批记录", "补充 approvals"))
	}
	for index, approval := range approvals {
		if numberFloat(approval["revision"]) > numberFloat(doc["revision"]) {
			issues = append(issues, contractIssue("PRODUCTION_APPROVAL_REVISION_AHEAD", fmt.Sprintf("approvals[%d].revision", index), "审批 revision 不能超前于 production revision", "修正审批 revision"))
		}
	}

	if _, ok := doc["lineage"]; !ok {
		issues = append(issues, contractIssue("PRODUCTION_LINEAGE_MISSING", "lineage", "production 必须记录 lineage", "补充 lineage"))
	}
	if _, ok := doc["costs"]; !ok {
		issues = append(issues, contractIssue("PRODUCTION_COSTS_MISSING", "costs", "production 必须记录成本快照", "补充 costs"))
	}
	return issues
}

func validateSourceManifest(doc map[string]any) []map[string]any {
	issues := make([]map[string]any, 0)
	contractRequireString(doc, "schema", "schema", &issues)
	if got := strings.TrimSpace(asString(doc["schema"])); got != "" && got != "himind.source-manifest.v1" {
		issues = append(issues, contractIssue("SOURCE_SCHEMA_UNSUPPORTED", "schema", "source manifest schema 必须是 himind.source-manifest.v1", "使用当前契约版本"))
	}
	contractRequireString(doc, "asset_id", "asset_id", &issues)
	kind := strings.TrimSpace(asString(doc["kind"]))
	if !contractContainsString([]string{"video", "image", "audio", "music", "sfx", "font", "data", "model", "document"}, kind) {
		issues = append(issues, contractIssue("SOURCE_KIND_INVALID", "kind", "素材类型无效: "+kind, "使用标准素材类型"))
	}
	path := strings.TrimSpace(asString(doc["path"]))
	if path == "" {
		issues = append(issues, contractIssue("SOURCE_PATH_MISSING", "path", "素材 path 不能为空", "补充 workspace 相对路径"))
	} else if !isWorkspaceRelativePath(path) {
		issues = append(issues, contractIssue("SOURCE_PATH_NOT_RELATIVE", "path", "素材 path 必须是 workspace 相对路径", "改用相对路径"))
	}
	source := asMap(doc["source"])
	sourceType := strings.TrimSpace(asString(source["type"]))
	if !contractContainsString([]string{"local", "user", "download", "stock", "generator", "reference"}, sourceType) {
		issues = append(issues, contractIssue("SOURCE_TYPE_INVALID", "source.type", "来源类型无效: "+sourceType, "使用标准来源类型"))
	}
	if contractContainsString([]string{"download", "stock", "reference"}, sourceType) {
		rawURL := strings.TrimSpace(asString(source["url"]))
		if rawURL == "" {
			issues = append(issues, contractIssue("SOURCE_URL_MISSING", "source.url", "缺少原始素材地址；来源页面可单独登记", "补充 source.url（原始素材地址），source.page_url 用于来源页面"))
		} else if parsed, err := url.Parse(rawURL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			issues = append(issues, contractIssue("SOURCE_URL_INVALID", "source.url", "原始素材地址必须是 HTTP 或 HTTPS URL", "修复 source.url"))
		}
	}
	if contractContainsString([]string{"download", "stock"}, sourceType) && strings.TrimSpace(asString(source["retrieved_at"])) == "" {
		issues = append(issues, contractIssue("SOURCE_RETRIEVED_AT_MISSING", "source.retrieved_at", "下载或素材库来源必须记录抓取时间", "补充 source.retrieved_at"))
	}
	if sourceType == "stock" && strings.TrimSpace(asString(source["query"])) == "" {
		issues = append(issues, contractIssue("SOURCE_QUERY_MISSING", "source.query", "素材库来源必须记录检索词", "补充 source.query"))
	}
	rights := asMap(doc["rights"])
	rightsStatus := strings.TrimSpace(asString(rights["status"]))
	if !contractContainsString([]string{"verified", "declared", "unknown", "restricted"}, rightsStatus) {
		issues = append(issues, contractIssue("SOURCE_RIGHTS_STATUS_INVALID", "rights.status", "许可状态无效", "使用 verified/declared/unknown/restricted"))
	}
	if _, ok := rights["commercial_use"].(bool); !ok {
		issues = append(issues, contractIssue("SOURCE_COMMERCIAL_USE_MISSING", "rights.commercial_use", "必须明确 commercial_use", "设置 true 或 false"))
	} else if commercialUse, _ := rights["commercial_use"].(bool); commercialUse && contractContainsString([]string{"unknown", "restricted"}, rightsStatus) {
		issues = append(issues, contractIssue("SOURCE_COMMERCIAL_USE_UNVERIFIED", "rights.commercial_use", "许可未知或受限时不能声明商用", "补齐许可或关闭商用"))
	}
	attributionRequired, attributionOK := rights["attribution_required"].(bool)
	if !attributionOK {
		issues = append(issues, contractIssue("SOURCE_ATTRIBUTION_REQUIRED_MISSING", "rights.attribution_required", "必须明确是否需要署名", "设置 true 或 false"))
	} else if attributionRequired && strings.TrimSpace(asString(rights["attribution"])) == "" {
		issues = append(issues, contractIssue("SOURCE_ATTRIBUTION_MISSING", "rights.attribution", "需要署名但 attribution 为空", "补充 attribution"))
	}
	permissionsRaw, hasPermissions := rights["permissions"]
	if hasPermissions {
		permissions, ok := permissionsRaw.(map[string]any)
		if !ok {
			issues = append(issues, contractIssue("SOURCE_PERMISSIONS_INVALID", "rights.permissions", "permissions 必须是对象", "按来源使用范围填写 permissions"))
		} else {
			for _, scope := range sourcePermissionScopes {
				if raw, exists := permissions[scope]; exists {
					state := strings.ToLower(strings.TrimSpace(asString(raw)))
					if state != "allowed" && state != "denied" && state != "unknown" {
						issues = append(issues, contractIssue("SOURCE_PERMISSION_INVALID", "rights.permissions."+scope, "来源使用范围必须是 allowed/denied/unknown", "修正该权限范围"))
					} else if state == "allowed" && rightsStatus != "verified" {
						issues = append(issues, contractIssue("SOURCE_PERMISSION_UNVERIFIED", "rights.permissions."+scope, "未核验的来源不能声明该范围已允许", "核验来源许可，或将该范围设为 unknown/denied"))
					}
				}
			}
		}
	}
	integrity := asMap(doc["integrity"])
	if !productionSHA256Pattern.MatchString(asString(integrity["sha256"])) {
		issues = append(issues, contractIssue("SOURCE_HASH_INVALID", "integrity.sha256", "素材 sha256 必须是 64 位十六进制", "重新计算哈希"))
	}
	if numberFloat(integrity["size_bytes"]) <= 0 {
		issues = append(issues, contractIssue("SOURCE_SIZE_INVALID", "integrity.size_bytes", "素材大小必须大于 0", "记录真实 size_bytes"))
	}
	if strings.TrimSpace(asString(integrity["mime"])) == "" {
		issues = append(issues, contractIssue("SOURCE_MIME_MISSING", "integrity.mime", "素材必须记录 MIME", "补充 integrity.mime"))
	}
	usage := asMap(doc["usage"])
	if strings.TrimSpace(asString(usage["purpose"])) == "" {
		issues = append(issues, contractIssue("SOURCE_PURPOSE_MISSING", "usage.purpose", "素材用途不能为空", "补充 usage.purpose"))
	}
	if _, ok := usage["transformations"].([]any); !ok {
		if _, ok := usage["transformations"].([]string); !ok {
			issues = append(issues, contractIssue("SOURCE_TRANSFORMATIONS_MISSING", "usage.transformations", "必须记录素材变换列表，可为空数组", "补充 usage.transformations=[]"))
		}
	}
	if sourceType == "reference" && strings.TrimSpace(asString(asMap(doc["reference"])["reference_id"])) == "" {
		issues = append(issues, contractIssue("SOURCE_REFERENCE_ID_MISSING", "reference.reference_id", "参考素材必须记录 reference_id", "补充 reference.reference_id"))
	}
	if rawDeclaration, exists := asMap(doc["reference"])["style_transfer_declaration"]; exists {
		declaration, ok := rawDeclaration.(map[string]any)
		if !ok {
			issues = append(issues, contractIssue("SOURCE_STYLE_DECLARATION_INVALID", "reference.style_transfer_declaration", "风格迁移声明必须是对象", "重新保存完整的风格迁移声明"))
		} else {
			for _, key := range []string{"commercial_use", "reference_rights_confirmed", "risk_items_reviewed", "has_brand_assets", "has_people", "has_third_party_music"} {
				if _, ok := declaration[key].(bool); !ok {
					issues = append(issues, contractIssue("SOURCE_STYLE_DECLARATION_FIELD_MISSING", "reference.style_transfer_declaration."+key, "风格迁移声明缺少布尔值: "+key, "重新核对并保存声明"))
				}
			}
			if reviewed, ok := declaration["risk_items_reviewed"].(bool); ok && !reviewed {
				issues = append(issues, contractIssue("SOURCE_STYLE_RISKS_UNREVIEWED", "reference.style_transfer_declaration.risk_items_reviewed", "品牌、人物和音乐风险尚未核对", "先完成风险项核对"))
			}
		}
	}
	return issues
}

func contractRequireString(doc map[string]any, key, path string, issues *[]map[string]any) {
	if strings.TrimSpace(asString(doc[key])) == "" {
		*issues = append(*issues, contractIssue("CONTRACT_STRING_REQUIRED", path, path+" 不能为空", "补充 "+path))
	}
}

func contractRequireVersion(doc map[string]any, key string, issues *[]map[string]any) {
	if !productionVersionPattern.MatchString(strings.TrimSpace(asString(doc[key]))) {
		*issues = append(*issues, contractIssue("CONTRACT_VERSION_INVALID", key, key+" 必须是 x.y.z", "修复版本号"))
	}
}

func contractIssue(code, path, message, remediation string) map[string]any {
	return issue(code, path, message, remediation)
}

func contractContainsString(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func hasPassingQA(reports []map[string]any) bool {
	for _, report := range reports {
		if strings.TrimSpace(asString(report["status"])) == "passed" && numberFloat(report["blocking_count"]) == 0 {
			return true
		}
	}
	return false
}

func isWorkspaceRelativePath(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "." || clean == "" || filepath.IsAbs(clean) {
		return false
	}
	parent := ".." + string(filepath.Separator)
	return clean != ".." && !strings.HasPrefix(clean, parent)
}
