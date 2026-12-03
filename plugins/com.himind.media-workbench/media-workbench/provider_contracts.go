package main

import "himind-plugin/media-workbench/internal/himindjsonrpc"

func mediaProviderListCapability(in requestInput) (any, *himindjsonrpc.Error) {
	return map[string]any{
		"schema": "himind.external-capabilities.v1",
		"policy": map[string]any{
			"heavy_models_local": false,
			"credential_access":  false,
			"paid_calls_enabled": false,
			"notes":              "本轮只返回能力状态和候选供应商，不读取凭据、不发起外部请求。",
		},
		"items": []map[string]any{
			{
				"capability":     "face_embedding",
				"status":         "not_configured",
				"availability":   "cloud_optional",
				"license_status": "license_required",
				"providers":      []string{"InsightFace/ONNX self-host", "Gemini/OpenAI/Qwen-VL evaluation"},
				"recommended":    "轻量 CPU 指标先行；人脸 embedding 必须逐项审计代码与权重许可。",
			},
			{
				"capability":     "vision_review",
				"status":         "not_configured",
				"availability":   "cloud_optional",
				"license_status": "provider_terms_required",
				"providers":      []string{"Gemini", "OpenAI vision", "Qwen-VL"},
				"recommended":    "用于联系表审片和结构化告警，不作为最终身份认证。",
			},
			{
				"capability":     "tts",
				"status":         "available",
				"availability":   "local",
				"license_status": "mixed",
				"providers":      []string{"Windows SAPI", "Piper"},
				"recommended":    "SAPI 可用于开发；Piper 权重和数据许可需审计；正式商用优先云 TTS。",
			},
			{
				"capability":     "lip_sync",
				"status":         "not_configured",
				"availability":   "cloud_only_for_current_product",
				"license_status": "provider_terms_required",
				"providers":      []string{"Sync.so", "HeyGen", "Runway Act-Two", "D-ID", "Hedra", "MuseTalk/Wav2Lip on cloud GPU"},
				"recommended":    "本地不部署重模型；先接一个付费 provider，保留可替换适配器。",
			},
		},
	}, nil
}
