package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type projectSoundRequest struct {
	WorkspaceRoot    string          `json:"workspace_root"`
	ProjectID        string          `json:"project_id"`
	ExpectedRevision int             `json:"expected_revision"`
	Plan             json.RawMessage `json:"plan"`
}

type projectSoundDocument struct {
	Revision int             `json:"revision"`
	Plan     json.RawMessage `json:"plan"`
}

func projectSoundCapability(request himindjsonrpc.Request) (any, *himindjsonrpc.Error) {
	var in projectSoundRequest
	if rpcErr := himindjsonrpc.DecodeParams(request, &in); rpcErr != nil {
		return nil, rpcErr
	}
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	path, err := workspaceFile(root, filepath.Join(metadataDir, projectDir, item.ID, "sound.json"))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	save := request.Method == "media.workbench.sound.save"
	if save {
		if len(in.Plan) < 2 || len(in.Plan) > 512*1024 || in.Plan[0] != '{' {
			return nil, himindjsonrpc.InvalidParams("声音编排数据必须是 512 KiB 以内的对象")
		}
		unlock, lockErr := lockTimelineMutation(root, item.ID)
		if lockErr != nil {
			return nil, himindjsonrpc.InternalError(lockErr.Error())
		}
		defer unlock()
	}
	doc := projectSoundDocument{Plan: json.RawMessage(`{}`)}
	if err := readJSON(path, &doc); err != nil && !os.IsNotExist(err) {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if !save {
		return doc, nil
	}
	if in.ExpectedRevision != doc.Revision {
		return nil, himindjsonrpc.InvalidParams("声音编排已在其他窗口更新，请重新打开项目")
	}
	doc.Revision++
	doc.Plan = in.Plan
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".sound-*")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return doc, nil
}
