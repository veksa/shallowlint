package main

import (
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/jsjson"
)

// mcpFolder is the folder the MCP server runs in: the field-leak fixtures, with `fires` and `clean` inside.
func mcpFolder(t *testing.T) string { return fixture(t, "rules/field-leak") }

// send hands the server one message, written as JSON, and returns its reply as plain values, nil for none.
func send(t *testing.T, message string) any {
	t.Helper()
	parsed, err := jsjson.Parse([]byte(message))
	if err != nil {
		t.Fatal(err)
	}
	reply := handleMessage(mcpFolder(t), parsed.(*jsjson.Object))
	if reply == nil {
		return nil
	}
	data, err := jsjson.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	return decode(t, string(data))
}

func useTool(t *testing.T, name, arguments string) (string, bool) {
	t.Helper()
	result := field(send(t, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"`+name+`","arguments":`+arguments+`}}`), "result")
	text, _ := field(result, "content", 0, "text").(string)
	isError, _ := field(result, "isError").(bool)
	return text, isError
}

func TestMcpAnswersInitializePingAndToolsList(t *testing.T) {
	initialized := field(send(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`), "result")
	equal(t, "protocolVersion", field(initialized, "protocolVersion"), "2025-03-26")
	equal(t, "capabilities", field(initialized, "capabilities"), map[string]any{"tools": map[string]any{}})
	equal(t, "serverInfo.name", field(initialized, "serverInfo", "name"), "shallowlint")
	equal(t, "unknown protocol",
		field(send(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`), "result", "protocolVersion"),
		"2025-06-18")
	equal(t, "ping", field(send(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`), "result"), map[string]any{})
	tools, _ := field(send(t, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`), "result", "tools").([]any)
	var names []any
	for _, tool := range tools {
		names = append(names, field(tool, "name"))
	}
	equal(t, "tools", names, []any{"shallowlint_check", "shallowlint_explain"})
	equal(t, "notification", send(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`), nil)
	equal(t, "unknown method", field(send(t, `{"jsonrpc":"2.0","id":4,"method":"resources/list"}`), "error", "code"), float64(-32601))
	equal(t, "unknown tool", field(send(t, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope"}}`), "error", "code"), float64(-32602))
}

func TestMcpChecksAFolderAndExplainsARule(t *testing.T) {
	fires, isError := useTool(t, "shallowlint_check", `{"path":"fires"}`)
	equal(t, "fires isError", isError, false)
	if !strings.Contains(fires, "error[field-leak]: RunQueue.items") || !strings.Contains(fires, "\n  - `field-leak`, `shallow-module`: why do") {
		t.Errorf("fires:\n%s", fires)
	}
	clean, _ := useTool(t, "shallowlint_check", `{"path":"clean"}`)
	equal(t, "clean", clean, "shallowlint: clean\n")
	unparsed, isError := useTool(t, "shallowlint_check", `{"path":"../../unparsed"}`)
	equal(t, "unparsed isError", isError, false)
	if !strings.HasPrefix(unparsed, "warning: web/src/panel.ts:16:1 does not parse, so nothing in it is checked: ") {
		t.Errorf("unparsed:\n%s", unparsed)
	}
	_, isError = useTool(t, "shallowlint_check", `{"path":"no-such-folder"}`)
	equal(t, "missing folder isError", isError, true)
	explained, _ := useTool(t, "shallowlint_explain", `{"rule":"tangle"}`)
	if !strings.HasPrefix(explained, "# `tangle`") {
		t.Errorf("explain:\n%s", explained)
	}
	_, isError = useTool(t, "shallowlint_explain", `{"rule":"nope"}`)
	equal(t, "unknown rule isError", isError, true)
}

func TestMcpServesLineDelimitedJSONRPCUntilTheInputCloses(t *testing.T) {
	var lines []any
	input := "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n\nnot json\n{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"
	serveMcp(mcpFolder(t), strings.NewReader(input), func(line string) { lines = append(lines, decode(t, line)) })
	equal(t, "lines", lines, []any{
		map[string]any{"jsonrpc": "2.0", "id": float64(1), "result": map[string]any{}},
		map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": float64(-32700), "message": "parse error"}},
	})
}
