package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type deliveryBatch struct {
	ID          string `json:"id"`
	KeepVersion bool   `json:"keep_version,omitempty"`
	Replaces    string `json:"replaces,omitempty"`
}

type deliveryDestination struct {
	Root            string `json:"root"`
	Path            string `json:"path"`
	PreviousBatchID string `json:"previous_batch_id,omitempty"`
}

var deliveryBatchIDPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}_[0-9]{2}-[0-9]{2}-[0-9]{2}-[a-f0-9]{12}$`)

func planDeliveryDestination(root, projectID string, batch *deliveryBatch) (deliveryDestination, error) {
	if batch == nil || !deliveryBatchIDPattern.MatchString(batch.ID) {
		return deliveryDestination{}, fmt.Errorf("导出批次标识无效")
	}
	item, err := loadProject(root, projectID)
	if err != nil {
		return deliveryDestination{}, err
	}
	parent := filepath.Join(root, "成片")
	if !item.IndependentWorkspace {
		parent = filepath.Join(parent, projectOutputFolderName(item))
	}
	path := parent
	if batch.KeepVersion {
		historyFolder := batch.ID
		if item.NamingPolicyVersion == "1" {
			historyFolder = deliveryHistoryFolderName(batch.ID)
		}
		path = filepath.Join(parent, "历史版本", historyFolder)
	}
	destination := deliveryDestination{Root: parent, Path: path}
	if !batch.KeepVersion {
		receipt, err := loadProjectDeliveryReceipt(projectDeliveryRecordDir(root, projectID, *batch), projectID)
		if err != nil {
			return deliveryDestination{}, err
		}
		destination.PreviousBatchID = receipt.BatchID
	}
	return destination, nil
}

func deliveryHistoryFolderName(batchID string) string {
	parts := strings.SplitN(batchID, "_", 2)
	if len(parts) != 2 {
		return batchID
	}
	timeParts := strings.Split(parts[1], "-")
	if len(timeParts) < 4 || len(timeParts[3]) < 6 {
		return batchID
	}
	return fmt.Sprintf("%s_%s%s%s_%s", parts[0], timeParts[0], timeParts[1], timeParts[2], timeParts[3][:6])
}

func deliveryPlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	destination, err := planDeliveryDestination(root, in.ProjectID, in.DeliveryBatch)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	return destination, nil
}
