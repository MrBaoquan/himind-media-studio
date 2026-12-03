package main

import "strings"

func creativeSceneSourceManifestRefs(item creativePackage, shot map[string]any) []string {
	sceneID := strings.TrimSpace(asString(shot["scene_id"]))
	if sceneID == "" {
		return nil
	}
	refs := make([]string, 0)
	for _, scene := range asMapSlice(asMap(item.Scenes)["items"]) {
		if strings.TrimSpace(asString(scene["id"])) != sceneID {
			continue
		}
		for _, assetID := range asStringSlice(scene["reference_assets"]) {
			assetID = strings.TrimSpace(assetID)
			if assetID == "" {
				continue
			}
			// SourceManifest refs look like src-... IDs. Asset references in the
			// scene list go through the creative asset registry elsewhere; they
			// are not direct SourceManifest manifest keys, so we skip them and
			// let per-take lineage handle rights when it actually exists.
			if !strings.HasPrefix(assetID, "src-") {
				continue
			}
			refs = append(refs, assetID)
		}
		break
	}
	return normalizeSourceManifestRefs(refs)
}
func sourceManifestRefsForTake(take map[string]any) []string {
	manifest := asMap(take["generation_manifest"])
	refs := append([]string(nil), asStringSlice(manifest["source_manifest_refs"])...)
	if ref := strings.TrimSpace(asString(manifest["source_manifest_ref"])); ref != "" {
		refs = append(refs, ref)
	}
	return normalizeSourceManifestRefs(refs)
}

func timelineMediaSourceManifestRefs(media timelineMediaRef) []string {
	refs := append([]string(nil), media.SourceManifestRefs...)
	if ref := strings.TrimSpace(media.SourceManifestRef); ref != "" {
		refs = append(refs, ref)
	}
	return normalizeSourceManifestRefs(refs)
}

func timelineDocumentSourceManifestRefs(doc timelineDoc) []string {
	usedMedia := map[string]bool{}
	for _, track := range doc.Tracks {
		if track.Muted || track.Kind == "subtitle" {
			continue
		}
		for _, clip := range track.Clips {
			if id := strings.TrimSpace(clip.MediaID); id != "" {
				usedMedia[id] = true
			}
		}
	}
	refs := make([]string, 0)
	for _, media := range doc.Media {
		if usedMedia[media.ID] {
			refs = append(refs, timelineMediaSourceManifestRefs(media)...)
		}
	}
	return normalizeSourceManifestRefs(refs)
}

func normalizeSourceManifestRefs(refs []string) []string {
	seen := map[string]bool{}
	normalized := make([]string, 0, len(refs))
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		normalized = append(normalized, ref)
	}
	return normalized
}

func timelineSourceRightsSummary(root string, refs []string) (string, string, *bool, error) {
	status := "verified"
	statusRank := 0
	license := ""
	allCommercialKnown := len(refs) > 0
	allCommercialAllowed := len(refs) > 0
	anyCommercialDenied := false
	for _, ref := range refs {
		manifest, err := loadAtelierSourceManifest(root, ref)
		if err != nil {
			return "", "", nil, err
		}
		rights := asMap(manifest["rights"])
		rightsStatus := strings.ToLower(strings.TrimSpace(asString(rights["status"])))
		rank := 2
		if rightsStatus == "restricted" {
			rank = 3
		} else if rightsStatus == "declared" {
			rank = 1
		} else if rightsStatus == "verified" {
			rank = 0
		} else {
			rightsStatus = "unknown"
		}
		if rank > statusRank {
			status, statusRank = rightsStatus, rank
		}
		commercial, ok := rights["commercial_use"].(bool)
		if !ok {
			allCommercialKnown = false
			allCommercialAllowed = false
		} else if commercial {
			if !anyCommercialDenied {
				allCommercialAllowed = allCommercialAllowed && commercial
			}
		} else {
			anyCommercialDenied = true
			allCommercialAllowed = false
		}
		if len(refs) == 1 {
			license = strings.TrimSpace(asString(rights["license"]))
		}
	}
	var commercialUse *bool
	if anyCommercialDenied {
		commercialUse = new(bool)
	} else if allCommercialKnown && allCommercialAllowed {
		allowed := true
		commercialUse = &allowed
	}
	return status, license, commercialUse, nil
}
