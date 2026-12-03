package himindjsonrpc

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestServeAcceptsRequestLargerThanScannerDefault(t *testing.T) {
	params, err := json.Marshal(map[string]string{"payload": strings.Repeat("x", 80*1024)})
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(Request{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "echo", Params: params})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := Serve(strings.NewReader(string(request)+"\n"), &output, func(req Request) (any, *Error) {
		return len(req.Params), nil
	}); err != nil {
		t.Fatalf("Serve rejected a >64 KiB request: %v", err)
	}
	var response struct {
		Result int `json:"result"`
	}
	if err := json.Unmarshal(output.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Result != len(params) {
		t.Fatalf("result = %d, want %d", response.Result, len(params))
	}
}
