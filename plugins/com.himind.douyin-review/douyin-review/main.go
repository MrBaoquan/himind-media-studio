package main

import (
	"context"
	"errors"
	"os"
	"time"

	"himind-plugin/douyin-review/internal/himindjsonrpc"
)

type input struct {
	Days       int    `json:"days"`
	AccountKey string `json:"account_key"`
	WorkID     string `json:"work_id"`
	Cursor     string `json:"cursor"`
	Resume     bool   `json:"resume"`
}

func main() {
	_ = himindjsonrpc.Serve(os.Stdin, os.Stdout, handle)
}

func handle(request himindjsonrpc.Request) (any, *himindjsonrpc.Error) {
	var in input
	if len(request.Params) != 0 {
		if err := himindjsonrpc.DecodeParams(request, &in); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 85*time.Second)
	defer cancel()
	app := reviewService{cli: runCLI, dataRoot: os.Getenv("HIMIND_PLUGIN_DATA_ROOT"), now: time.Now}
	value, err := app.call(ctx, request.Method, in)
	if err != nil {
		var failure *reviewError
		if errors.As(err, &failure) {
			return map[string]any{"state": "error", "code": failure.code, "message": failure.message}, nil
		}
		return nil, &himindjsonrpc.Error{Code: -32000, Message: "作品复盘暂不可用"}
	}
	return value, nil
}
