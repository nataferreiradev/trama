// Package mcp implementa um servidor Model Context Protocol mínimo sobre
// stdio (JSON-RPC 2.0, uma mensagem por linha), expondo apenas ferramentas.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
)

// LatestProtocol é a versão usada quando o cliente pede uma desconhecida.
const LatestProtocol = "2025-06-18"

var supportedProtocols = map[string]bool{
	"2025-06-18": true,
	"2025-03-26": true,
	"2024-11-05": true,
}

// Tool é uma ferramenta exposta ao cliente.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
	ReadOnly    bool
	Handler     func(args map[string]any) (string, error)
}

// Server responde requisições MCP.
type Server struct {
	Name, Version string
	Tools         []Tool

	mu  sync.Mutex
	out io.Writer
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve lê requisições de r até EOF e escreve respostas em w.
func (s *Server) Serve(r io.Reader, w io.Writer) error {
	s.out = w
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			s.handleLine(line)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *Server) handleLine(line []byte) {
	line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")) // BOM (ex: pipes do PowerShell)
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		s.send(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	isNotification := len(req.ID) == 0
	result, rerr := s.dispatch(req)
	if isNotification {
		return
	}
	resp := response{JSONRPC: "2.0", ID: req.ID}
	if rerr != nil {
		resp.Error = rerr
	} else {
		resp.Result = result
	}
	s.send(resp)
}

func (s *Server) dispatch(req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := LatestProtocol
		if supportedProtocols[p.ProtocolVersion] {
			version = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
			"instructions": "trama é um vault de notas Markdown ligadas por [[wiki links]], com anexos de qualquer formato. " +
				"Use search (com 'from' para restringir à vizinhança no grafo), context para ler uma nota junto com o que ela referencia, " +
				"e graph/links/backlinks para navegar.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		tools := make([]map[string]any, 0, len(s.Tools))
		for _, t := range s.Tools {
			tools = append(tools, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": t.Schema,
				"annotations": map[string]any{"readOnlyHint": t.ReadOnly},
			})
		}
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "parâmetros inválidos"}
		}
		for _, t := range s.Tools {
			if t.Name == p.Name {
				return callTool(t, p.Arguments), nil
			}
		}
		return nil, &rpcError{-32602, fmt.Sprintf("ferramenta desconhecida: %s", p.Name)}
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		return nil, nil
	}
	return nil, &rpcError{-32601, "método não suportado: " + req.Method}
}

func callTool(t Tool, args map[string]any) (result map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			result = toolResult(fmt.Sprintf("erro interno: %v", r), true)
		}
	}()
	if args == nil {
		args = map[string]any{}
	}
	text, err := t.Handler(args)
	if err != nil {
		if text != "" {
			text += "\n"
		}
		return toolResult(text+"erro: "+err.Error(), text == "")
	}
	if text == "" {
		text = "(sem resultado)"
	}
	return toolResult(text, false)
}

func toolResult(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}
}

func (s *Server) send(resp response) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out.Write(append(data, '\n'))
}
