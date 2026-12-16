package mcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"thesisloom/internal/paths"
	"thesisloom/internal/tools"
)

const ProtocolVersion = "2024-11-05"

type ThesisLoomMCPServer struct {
	ProjectRoot string
	Stage       string
	Registry    *tools.ToolRegistry
	Executor    *tools.ToolExecutor
}

func NewMCPServer(reg *tools.ToolRegistry, stage, projectRoot string) *ThesisLoomMCPServer {
	if stage == "" {
		stage = "mcp"
	}
	if reg == nil {
		reg = tools.BuildDefaultRegistry(tools.BuiltinDeps{ProjectRoot: projectRoot})
	}
	return &ThesisLoomMCPServer{
		ProjectRoot: projectRoot,
		Stage:       stage,
		Registry:    reg,
		Executor:    tools.NewToolExecutor(reg, 4),
	}
}

func (s *ThesisLoomMCPServer) resolveRoot() string {
	if strings.TrimSpace(s.ProjectRoot) != "" {
		return s.ProjectRoot
	}
	return paths.GetActiveProjectRoot()
}

func (s *ThesisLoomMCPServer) listResources() []map[string]any {
	inputsDir := filepath.Join(s.resolveRoot(), "inputs")
	entries, err := os.ReadDir(inputsDir)
	if err != nil {
		return []map[string]any{}
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	items := make([]map[string]any, 0, len(names))
	for _, name := range names {
		items = append(items, map[string]any{
			"uri":         "thesisloom://inputs/" + name,
			"name":        name,
			"mimeType":    "text/markdown",
			"description": "Project input document: " + name,
		})
	}
	return items
}

func (s *ThesisLoomMCPServer) readResource(uri string) (map[string]any, error) {
	const prefix = "thesisloom://inputs/"
	if !strings.HasPrefix(uri, prefix) {
		return nil, fmt.Errorf("unsupported resource URI: %s", uri)
	}
	name := filepath.Base(strings.TrimPrefix(uri, prefix))
	root := s.resolveRoot()
	target := filepath.Join(root, "inputs", name)
	if !paths.IsSubpath(target, root) {
		return nil, fmt.Errorf("sandbox violation: %s", uri)
	}
	txt, err := paths.ReadFileText(target)
	if err != nil {
		return nil, fmt.Errorf("resource not found: %s", uri)
	}
	return map[string]any{
		"contents": []map[string]any{{
			"uri": uri, "mimeType": "text/markdown", "text": txt,
		}},
	}, nil
}

func (s *ThesisLoomMCPServer) HandleJSONRPC(ctx context.Context, req map[string]any) map[string]any {
	if req == nil {
		return map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32600, "message": "Invalid Request"}}
	}
	reqID := req["id"]
	method, _ := req["method"].(string)
	method = strings.TrimSpace(method)
	params, _ := req["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	if strings.HasPrefix(method, "notifications/") {
		return nil
	}
	var result any
	switch method {
	case "initialize":
		result = map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}, "resources": map[string]any{"subscribe": false}},
			"serverInfo":      map[string]any{"name": "thesisloom-mcp-server", "version": "2.0.0"},
		}
	case "ping":
		result = map[string]any{}
	case "tools/list":
		stage := s.Stage
		if st, ok := params["stage"].(string); ok && st != "" {
			stage = st
		}
		q, _ := params["query"].(string)
		result = map[string]any{"tools": s.Registry.ExportMCPTools(stage, q)}
	case "tools/call":
		name, _ := params["name"].(string)
		args, _ := params["arguments"].(map[string]any)
		if args == nil {
			args = map[string]any{}
		}
		res := s.Executor.ExecuteOne(ctx, strings.TrimSpace(name), args, fmt.Sprintf("%v", reqID))
		result = map[string]any{
			"content": []map[string]any{{"type": "text", "text": res.SerializedOutput}},
			"isError": !res.OK,
		}
	case "resources/list":
		result = map[string]any{"resources": s.listResources()}
	case "resources/read":
		uri, _ := params["uri"].(string)
		r, err := s.readResource(uri)
		if err != nil {
			return map[string]any{"jsonrpc": "2.0", "id": reqID, "error": map[string]any{"code": -32000, "message": err.Error()}}
		}
		result = r
	default:
		return map[string]any{"jsonrpc": "2.0", "id": reqID, "error": map[string]any{"code": -32601, "message": "Method not found: " + method}}
	}
	return map[string]any{"jsonrpc": "2.0", "id": reqID, "result": result}
}

func (s *ThesisLoomMCPServer) RunStdio(ctx context.Context, in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req map[string]any
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			errResp := map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": fmt.Sprintf("Parse error: %v", err)}}
			b, _ := json.Marshal(errResp)
			_, _ = out.Write(append(b, '\n'))
			continue
		}
		if resp := s.HandleJSONRPC(ctx, req); resp != nil {
			b, _ := json.Marshal(resp)
			_, _ = out.Write(append(b, '\n'))
		}
	}
}

func (s *ThesisLoomMCPServer) NewSSEHandler() http.Handler {
	var mu sync.Mutex
	sessions := make(map[string]chan string)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"server":"thesisloom-mcp-server"}`))
	})
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		sid := hex.EncodeToString(b)
		ch := make(chan string, 32)
		mu.Lock()
		sessions[sid] = ch
		mu.Unlock()
		defer func() {
			mu.Lock()
			delete(sessions, sid)
			mu.Unlock()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		_, _ = fmt.Fprintf(w, "event: endpoint\ndata: /messages?session_id=%s\n\n", sid)
		fl.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", msg)
				fl.Flush()
			}
		}
	})
	mux.HandleFunc("/messages", func(w http.ResponseWriter, r *http.Request) {
		handleMCPPost(s, w, r, &mu, sessions)
	})
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		handleMCPPost(s, w, r, &mu, sessions)
	})
	return mux
}

func handleMCPPost(s *ThesisLoomMCPServer, w http.ResponseWriter, r *http.Request, mu *sync.Mutex, sessions map[string]chan string) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": err.Error()}})
		_, _ = w.Write(b)
		return
	}
	resp := s.HandleJSONRPC(r.Context(), req)
	sid := r.URL.Query().Get("session_id")
	if resp != nil && sid != "" {
		b, _ := json.Marshal(resp)
		mu.Lock()
		ch := sessions[sid]
		mu.Unlock()
		if ch != nil {
			select {
			case ch <- string(b):
			default:
			}
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if resp == nil {
		_, _ = w.Write([]byte(`{"ok":true}`))
		return
	}
	b, _ := json.Marshal(resp)
	_, _ = w.Write(b)
}
