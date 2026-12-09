package cover

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

func invokeAssetHost(capability string, input map[string]any) (map[string]any, error) {
	url, token := strings.TrimSpace(os.Getenv("HIMIND_CAPABILITY_BROKER_URL")), strings.TrimSpace(os.Getenv("HIMIND_CAPABILITY_BROKER_TOKEN"))
	if url == "" || token == "" {
		return nil, fmt.Errorf("Agent素材包服务不可用：%s", capability)
	}
	body, err := json.Marshal(map[string]any{"capability": capability, "input": input})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("Agent素材包请求失败：%w", err)
	}
	defer res.Body.Close()
	var decoded struct {
		Result  map[string]any `json:"result"`
		Message string         `json:"message"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&decoded); err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("Agent素材包服务拒绝请求：%s", decoded.Message)
	}
	if decoded.Result == nil {
		return nil, fmt.Errorf("Agent素材包服务返回空结果")
	}
	return decoded.Result, nil
}

func discoverHostCatalog(in RenderInput) Catalog {
	result := Catalog{Templates: []templateSpec{{ID: NeutralTemplateID, Name: "简洁标题 · 无品牌", Version: EngineVersion, EngineVersion: EngineVersion, BaseWidth: 1080, BaseHeight: 1440, Source: "builtin"}}, Warnings: []string{}}
	appendHostTemplates(&result, in, "cover-template", "himind-cover-v1")
	if in.PackID == "" || in.PackID == originalCoverPackID {
		appendHostTemplates(&result, in, "cover-layout", "browser-html")
	}
	sort.SliceStable(result.Templates[1:], func(i, j int) bool {
		a, b := result.Templates[i+1], result.Templates[j+1]
		if a.PackID != b.PackID {
			return a.PackID < b.PackID
		}
		if a.PackVersion != b.PackVersion {
			return versionGreater(a.PackVersion, b.PackVersion)
		}
		return false
	})
	return result
}

func appendHostTemplates(result *Catalog, in RenderInput, role, runtime string) {
	input := map[string]any{"role": role, "runtime": runtime}
	if runtime == "browser-html" {
		input["pack_id"] = originalCoverPackID
	}
	if in.WorkspaceRoot != "" {
		input["workspace_root"] = in.WorkspaceRoot
	}
	if in.PackID != "" {
		input["pack_id"] = in.PackID
	}
	if in.PackVersion != "" {
		input["version"] = in.PackVersion
	}
	listed, err := invokeAssetHost("asset.pack.list", input)
	if err != nil {
		result.Warnings = append(result.Warnings, err.Error())
		return
	}
	var list struct {
		Items []struct {
			ID            string `json:"id"`
			Version       string `json:"version"`
			ContentSHA256 string `json:"content_sha256"`
			Conflicted    bool   `json:"conflicted"`
			Integrity     string `json:"integrity"`
			Resources     []struct {
				ID      string `json:"id"`
				Type    string `json:"type"`
				Role    string `json:"role"`
				Runtime string `json:"runtime"`
				Path    string `json:"path"`
			} `json:"resources"`
			Locations []struct {
				ContentSHA256 string `json:"content_sha256"`
			} `json:"locations"`
		} `json:"items"`
		Warnings []struct {
			Message string `json:"message"`
		} `json:"warnings"`
	}
	raw, _ := json.Marshal(listed)
	if err := json.Unmarshal(raw, &list); err != nil {
		result.Warnings = append(result.Warnings, err.Error())
		return
	}
	for _, warning := range list.Warnings {
		result.Warnings = append(result.Warnings, warning.Message)
	}
	for _, pack := range list.Items {
		digests := []string{pack.ContentSHA256}
		if in.PackContentSHA256 != "" {
			digests = []string{in.PackContentSHA256}
		} else if pack.Conflicted {
			if in.TemplateSHA256 == "" {
				result.Warnings = append(result.Warnings, pack.ID+"：同一版本存在内容冲突")
				continue
			}
			digests = nil
			for _, location := range pack.Locations {
				digests = append(digests, location.ContentSHA256)
			}
		}
		seen := map[string]bool{}
		for _, digest := range digests {
			if runtime == "browser-html" && (pack.ID != originalCoverPackID || pack.Version != originalCoverPackVersion || digest != originalCoverPackSHA) {
				continue
			}
			if seen[digest] {
				continue
			}
			seen[digest] = true
			for _, resource := range pack.Resources {
				if resource.Type != "template" || resource.Role != role || resource.Runtime != runtime ||
					(runtime == "browser-html" && (resource.ID != "cover-layout" || resource.Path != "cover.html")) {
					continue
				}
				ref := map[string]any{"pack_id": pack.ID, "version": pack.Version, "content_sha256": digest, "resource_id": resource.ID, "runtime": runtime}
				if in.WorkspaceRoot != "" {
					ref["workspace_root"] = in.WorkspaceRoot
				}
				resolved, err := invokeAssetHost("asset.pack.resolve", ref)
				if err != nil {
					result.Warnings = append(result.Warnings, err.Error())
					continue
				}
				dir, _ := resolved["pack_path"].(string)
				source, _ := resolved["source"].(string)
				items, err := loadHostCoverTemplates(dir, resource.Path, pack.ID, pack.Version, source, runtime)
				if err != nil {
					result.Warnings = append(result.Warnings, err.Error())
					continue
				}
				// Recheck the full resource identity after loading fonts/config.
				if _, err := invokeAssetHost("asset.pack.resolve", ref); err != nil {
					result.Warnings = append(result.Warnings, err.Error())
					continue
				}
				for _, item := range items {
					if pack.Conflicted && in.TemplateSHA256 != "" && item.TemplateSHA256 != in.TemplateSHA256 {
						continue
					}
					item.PackContentSHA256 = digest
					result.Templates = append(result.Templates, item)
				}
				break
			}
		}
	}
}

func loadHostCoverTemplates(dir, path, id, version, source, runtime string) ([]templateSpec, error) {
	if runtime == "browser-html" {
		item, err := loadOriginalCoverTemplate(dir, source)
		if err != nil {
			return nil, err
		}
		return []templateSpec{item}, nil
	}
	manifest, err := readPackFile(dir, "asset-pack.json", 1<<20)
	if err != nil {
		return nil, err
	}
	return loadCoverPack(dir, path, manifest, id, version, source)
}
