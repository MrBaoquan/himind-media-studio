package himindjsonrpc

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestServeAcceptsCombinedWorkflowContext(t *testing.T) {
	request := Request{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "capture", Params: json.RawMessage(`{"context":"` + strings.Repeat("x", 1024*1024) + `"}`)}
	data, _ := json.Marshal(request)
	var output bytes.Buffer
	called := false
	err := Serve(bytes.NewReader(append(data, '\n')), &output, func(r Request) (any, *Error) {
		called = true
		return map[string]bool{"saved": true}, nil
	})
	if err != nil || !called || !strings.Contains(output.String(), `"saved":true`) {
		t.Fatalf("large workflow frame lost: called=%v err=%v output=%s", called, err, output.String())
	}
}

func TestServeRejectsUnboundedFrame(t *testing.T) {
	var output bytes.Buffer
	called := false
	err := Serve(strings.NewReader(strings.Repeat("x", 8*1024*1024+1)), &output, func(r Request) (any, *Error) {
		called = true
		return nil, nil
	})
	if err == nil || called {
		t.Fatal("unbounded input was accepted")
	}
}
