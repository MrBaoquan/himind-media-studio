package cover

// Historical folder scanning is restricted to isolated rendering fixtures.
import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func init() {
	catalogProvider = func(in RenderInput) Catalog { return discoverLocalCatalog(in.WorkspaceRoot) }
}

// Discover uses the same roots and precedence as the general Asset Pack registry.
// Only declared cover-template resources are consumed; packs never execute code.
func discoverLocalCatalog(workspaceRoot string) Catalog {
	result := Catalog{Templates: []templateSpec{{ID: NeutralTemplateID, Name: "简洁标题 · 无品牌", Version: EngineVersion, EngineVersion: EngineVersion, BaseWidth: 1080, BaseHeight: 1440, Source: "builtin"}}, Warnings: []string{}}
	type rootSpec struct{ path, source string }
	roots := []rootSpec{}
	appendRoots := func(root, source string) {
		if root == "" {
			return
		}
		for _, sub := range []string{"asset-packs", "style-packs"} {
			roots = append(roots, rootSpec{filepath.Join(root, sub), source})
		}
	}
	appendRoots(workspaceRoot, "workspace")
	if exe, err := os.Executable(); err == nil {
		appendRoots(filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "..", "..", "..")), "repository")
	}
	if cwd, err := os.Getwd(); err == nil {
		for dir, i := cwd, 0; i < 5; dir, i = filepath.Dir(dir), i+1 {
			if _, err := os.Stat(filepath.Join(dir, "extensions.json")); err == nil {
				appendRoots(dir, "repository")
				break
			}
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		appendRoots(filepath.Join(local, "HiMindAgent"), "installed")
	}
	if custom := strings.TrimSpace(os.Getenv("HIMIND_ASSET_PACK_HOME")); custom != "" {
		roots = append(roots, rootSpec{custom, "installed"})
	}
	seen := map[string]bool{}
	for _, root := range roots {
		entries, _ := os.ReadDir(root.path)
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			base := filepath.Join(root.path, entry.Name())
			dirs := []string{base}
			if _, err := os.Stat(filepath.Join(base, "asset-pack.json")); err != nil {
				dirs = nil
				versions, _ := os.ReadDir(base)
				for _, v := range versions {
					if v.IsDir() {
						dirs = append(dirs, filepath.Join(base, v.Name()))
					}
				}
			}
			for _, dir := range dirs {
				var manifest struct {
					Schema    string `json:"schema"`
					ID        string `json:"id"`
					Version   string `json:"version"`
					Resources []struct {
						Type    string `json:"type"`
						Role    string `json:"role"`
						Runtime string `json:"runtime"`
						Path    string `json:"path"`
					} `json:"resources"`
				}
				data, err := readPackFile(dir, "asset-pack.json", 1<<20)
				if err != nil || json.Unmarshal(data, &manifest) != nil {
					continue
				}
				key := manifest.ID + "@" + manifest.Version
				if seen[key] {
					continue
				}
				for _, resource := range manifest.Resources {
					if resource.Type != "template" || resource.Role != "cover-template" {
						continue
					}
					seen[key] = true
					if manifest.Schema != "himind.asset-pack.v1" || !packIDPattern.MatchString(manifest.ID) || !versionPattern.MatchString(manifest.Version) || resource.Runtime != "himind-cover-v1" {
						result.Warnings = append(result.Warnings, key+"：封面素材包清单无效")
						break
					}
					items, loadErr := loadCoverPack(dir, resource.Path, data, manifest.ID, manifest.Version, root.source)
					if loadErr != nil {
						result.Warnings = append(result.Warnings, key+"："+loadErr.Error())
						break
					}
					result.Templates = append(result.Templates, items...)
					break
				}
			}
		}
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
