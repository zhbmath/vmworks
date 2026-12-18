package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/zhbmath/vmworks/internal/auth"
	"github.com/zhbmath/vmworks/internal/store"
)

// 只读 MCP 端点：让 Claude Code 之类的工具直接查询集群状态。
// 默认关闭，通过 --mcp 开启，并使用 Bearer Token 鉴权。

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.MCPEnabled {
		http.NotFound(w, r)
		return
	}
	authed := s.cfg.MCPToken != "" && auth.Bearer(r) == s.cfg.MCPToken
	if !authed {
		if _, err := s.st.SessionUser(auth.SessionID(r)); err == nil {
			authed = true
		}
	}
	if !authed {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var req rpcRequest
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0", ID: json.RawMessage("null"),
			Error: &rpcError{Code: -32700, Message: "解析请求失败"},
		})
		return
	}
	if len(req.ID) == 0 { // 通知类消息
		w.WriteHeader(http.StatusAccepted)
		return
	}

	reply := func(result any) {
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
	}
	fail := func(code int, msg string) {
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: code, Message: msg}})
	}

	switch req.Method {
	case "initialize":
		reply(map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "vmworks", "version": s.cfg.Version},
		})
	case "ping":
		reply(map[string]any{})
	case "tools/list":
		reply(map[string]any{"tools": mcpTools()})
	case "tools/call":
		var call toolCallParams
		if err := json.Unmarshal(req.Params, &call); err != nil {
			fail(-32602, "参数错误")
			return
		}
		text, err := s.mcpCall(call, s.currentUser(r))
		if err != nil {
			fail(-32000, err.Error())
			return
		}
		reply(map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": false,
		})
	default:
		fail(-32601, "不支持的方法: "+req.Method)
	}
}

func mcpTools() []map[string]any {
	return []map[string]any{
		{
			"name":        "list_nodes",
			"description": "列出全部节点及其在线状态、硬件信息",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "list_vms",
			"description": "列出全部虚拟机（可按节点过滤）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"node_id": map[string]any{"type": "string", "description": "节点 ID，可选"},
				},
			},
		},
		{
			"name":        "get_vm",
			"description": "查询单个虚拟机详情与 SSH/RDP/VNC/SPICE/RustDesk 连接配置",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"id": map[string]any{"type": "string"}},
				"required":   []string{"id"},
			},
		},
		{
			"name":        "get_overview",
			"description": "获取集群总览统计（节点数、在线数、虚机数、运行中虚机数）",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "list_events",
			"description": "获取最近的操作与状态事件",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit": map[string]any{"type": "integer", "description": "条数，默认 50"},
				},
			},
		},
	}
}

func marshalText(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (s *Server) mcpCall(call toolCallParams, u *store.User) (string, error) {
	var args struct {
		ID     string `json:"id"`
		NodeID string `json:"node_id"`
		Limit  int    `json:"limit"`
	}
	if len(call.Arguments) > 0 {
		_ = json.Unmarshal(call.Arguments, &args)
	}
	switch call.Name {
	case "list_nodes":
		views, err := s.nodeViews(u)
		if err != nil {
			return "", err
		}
		return marshalText(views)
	case "list_vms":
		views, err := s.vmViews(args.NodeID, u)
		if err != nil {
			return "", err
		}
		return marshalText(views)
	case "get_vm":
		if args.ID == "" {
			return "", fmt.Errorf("缺少参数 id")
		}
		vm, node, err := s.loadVM(args.ID)
		if err == nil && !userNodeAllowed(u, vm.NodeID) {
			err = store.ErrNotFound
		}
		if err != nil {
			return "", fmt.Errorf("虚拟机不存在: %s", args.ID)
		}
		return marshalText(map[string]any{
			"vm":          vm,
			"node":        node,
			"node_online": s.h.Online(node.ID),
			"protocols":   buildProtocols(vm, node),
		})
	case "get_overview":
		stats, err := s.st.Stats()
		if err != nil {
			return "", err
		}
		return marshalText(stats)
	case "list_events":
		limit := args.Limit
		if limit <= 0 {
			limit = 50
		}
		var events []*store.Event
		events, err := s.st.ListEvents(limit)
		if err != nil {
			return "", err
		}
		return marshalText(events)
	default:
		return "", fmt.Errorf("未知工具: %s", call.Name)
	}
}
