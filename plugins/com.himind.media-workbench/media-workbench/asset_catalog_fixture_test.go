package main

// Legacy folder discovery exists only in isolated consumer fixtures. Runtime
// discovery always uses the Agent service through its authenticated broker.
import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func init() { loadAssetPacks = loadLocalAssetFixture }

type assetPackCandidate struct {
	dir    string
	source string
}

func assetPackRoots(workspaceRoot string) []assetPackCandidate {
	candidates := []assetPackCandidate{}
	appendRoot := func(root, source string) {
		if root == "" {
			return
		}
		for _, name := range []string{"asset-packs", "style-packs"} {
			dir := filepath.Join(root, name)
			if stat, err := os.Stat(dir); err == nil && stat.IsDir() {
				candidates = append(candidates, assetPackCandidate{dir: dir, source: source})
			}
		}
	}
	appendRoot(workspaceRoot, "workspace")
	repoRoot := filepath.Clean(filepath.Join(pluginRoot(), "..", "..", ".."))
	appendRoot(repoRoot, "repository")
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		appendRoot(filepath.Join(local, "HiMindAgent"), "installed")
	}
	if custom := strings.TrimSpace(os.Getenv("HIMIND_ASSET_PACK_HOME")); custom != "" {
		if stat, err := os.Stat(custom); err == nil && stat.IsDir() {
			candidates = append(candidates, assetPackCandidate{dir: custom, source: "installed"})
		}
	}
	return candidates
}

func loadLocalAssetFixture(workspaceRoot string) ([]assetPack, error) {
	seen := map[string]bool{}
	items := []assetPack{}
	installedPaths := installedAssetPackPaths()
	appendPack := func(pack assetPack) {
		key := pack.ID + "@" + pack.Version
		if path, ok := installedPaths[key]; ok {
			pack.Installed = true
			pack.InstallPath = path
		}
		if pack.ID == "" || seen[key] {
			return
		}
		seen[key] = true
		items = append(items, pack)
	}
	for _, candidate := range assetPackRoots(workspaceRoot) {
		entries, err := os.ReadDir(candidate.dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			base := filepath.Join(candidate.dir, entry.Name())
			if pack, loadErr := loadAssetPackAt(base, candidate.source); loadErr == nil {
				appendPack(pack)
				continue
			}
			// Installed packs use <pack-id>/<version>/ so multiple versions can
			// coexist and an older version can be selected explicitly.
			versions, versionErr := os.ReadDir(base)
			if versionErr != nil {
				continue
			}
			for _, versionEntry := range versions {
				if !versionEntry.IsDir() {
					continue
				}
				pack, loadErr := loadAssetPackAt(filepath.Join(base, versionEntry.Name()), candidate.source)
				if loadErr == nil {
					appendPack(pack)
				}
			}
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}
