package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestServe(t *testing.T) {
	srv := &Server{Name: "teste", Version: "0", Tools: []Tool{
		{Name: "eco", Schema: map[string]any{"type": "object"}, Handler: func(a map[string]any) (string, error) {
			return "eco: " + a["msg"].(string), nil
		}},
		{Name: "falha", Schema: map[string]any{"type": "object"}, Handler: func(map[string]any) (string, error) {
			return "", errors.New("deu ruim")
		}},
	}}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"eco","arguments":{"msg":"oi"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"falha"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"inexistente"}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("esperava 5 respostas (notificação não responde), obteve %d:\n%s", len(lines), out.String())
	}
	var resps []map[string]any
	for _, l := range lines {
		var r map[string]any
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatal(err)
		}
		resps = append(resps, r)
	}
	if v := resps[0]["result"].(map[string]any)["protocolVersion"]; v != "2025-03-26" {
		t.Errorf("versão negociada: %v", v)
	}
	if n := len(resps[1]["result"].(map[string]any)["tools"].([]any)); n != 2 {
		t.Errorf("esperava 2 ferramentas, obteve %d", n)
	}
	if !strings.Contains(lines[2], `"text":"eco: oi"`) || !strings.Contains(lines[2], `"isError":false`) {
		t.Errorf("tools/call eco: %s", lines[2])
	}
	if !strings.Contains(lines[3], "deu ruim") || !strings.Contains(lines[3], `"isError":true`) {
		t.Errorf("tools/call falha: %s", lines[3])
	}
	if resps[4]["error"].(map[string]any)["code"].(float64) != -32601 {
		t.Errorf("método inexistente deveria dar -32601: %s", lines[4])
	}
}
