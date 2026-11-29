package main

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/report"
	"github.com/veksa/shallowlint/internal/rules"
)

// `shallowlint mcp`: a Model Context Protocol server over stdio — JSON-RPC 2.0, one message per line, two tools.

var protocols = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

func object(pairs ...any) *jsjson.Object {
	o := jsjson.NewObject()
	for i := 0; i < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

func toolList() []jsjson.Value {
	ruleNames := make([]jsjson.Value, len(rules.RULES))
	for i, rule := range rules.RULES {
		ruleNames[i] = string(rule)
	}
	return []jsjson.Value{
		object(
			"name", "shallowlint_check",
			"description", "Check the structure of a TypeScript repository: module cycles, tangles, leaky fields, shallow modules. "+
				"With a baseline only new and worse findings are listed; with `base`, findings new since that git revision.",
			"inputSchema", object(
				"type", "object",
				"properties", object(
					"path", object("type", "string", "description", "Folder to check, relative to the server start folder (default \".\")"),
					"base", object("type", "string", "description", "Git revision to compare with instead of the baseline file"),
					"all", object("type", "boolean", "description", "Also list the findings the baseline covers"),
				),
				"additionalProperties", false,
			),
		),
		object(
			"name", "shallowlint_explain",
			"description", "Explain a shallowlint rule: what it finds, why it matters and how to fix it at the root.",
			"inputSchema", object(
				"type", "object",
				"properties", object("rule", object("type", "string", "enum", ruleNames)),
				"required", []jsjson.Value{"rule"},
				"additionalProperties", false,
			),
		),
	}
}

func toolText(body string, isError bool) *jsjson.Object {
	return object("content", []jsjson.Value{object("type", "text", "text", body)}, "isError", isError)
}

func mcpCheck(cwd string, args *jsjson.Object) (result *jsjson.Object) {
	folder := "."
	if value, ok := args.Get("path"); ok {
		if text, ok := value.(string); ok {
			folder = text
		}
	}
	root := folder
	if !strings.HasPrefix(root, "/") {
		root = cwd + "/" + folder
	}
	root = resolvePath(root)
	errorsText := ""
	defer func() {
		if failure := recover(); failure != nil {
			result = toolText(fmt.Sprintf("shallowlint failed: %v", failure), true)
		}
	}()
	loaded, err := config.Load(root)
	if err != nil {
		if configError, ok := err.(*config.ConfigError); ok {
			return toolText("config error: "+configError.Message, true)
		}
		return toolText("shallowlint failed: "+err.Error(), true)
	}
	var base *string
	if value, ok := args.Get("base"); ok {
		if text, ok := value.(string); ok && text != "" {
			base = &text
		}
	}
	checked, _ := checkFolder(root, loaded.Config, Io{Out: func(string) {}, Err: func(line string) { errorsText += line }},
		checkOptions{cache: true, base: base, action: ratchet.Check})
	if checked == nil {
		if errorsText == "" {
			errorsText = "shallowlint: the check could not run"
		}
		return toolText(errorsText, true)
	}
	all, _ := args.Get("all")
	text := report.FormatComparison(checked.Comparison, checked.Baselined, all == true)
	blocking := 0
	for _, finding := range checked.Comparison.Findings {
		if ratchet.Failing(finding) {
			blocking++
		}
	}
	if blocking > 0 {
		text += "\nFix these at the root; `shallowlint_explain` tells how.\n"
	}
	return toolText(text, false)
}

type toolError struct{ message string }

func callTool(cwd string, params *jsjson.Object) (*jsjson.Object, *toolError) {
	args := jsjson.NewObject()
	if value, ok := params.Get("arguments"); ok {
		if o, ok := value.(*jsjson.Object); ok {
			args = o
		}
	}
	name, _ := params.Get("name")
	switch name {
	case "shallowlint_check":
		return mcpCheck(cwd, args), nil
	case "shallowlint_explain":
		rule := ""
		if value, ok := args.Get("rule"); ok {
			if text, ok := value.(string); ok {
				rule = text
			}
		}
		docs, ok := explain(rule)
		if !ok {
			return toolText("unknown rule; one of: "+ruleList(), true), nil
		}
		return toolText(docs, false), nil
	}
	return nil, &toolError{"unknown tool: " + jsString(name)}
}

// jsString is String(value) for a parsed JSON value.
func jsString(value jsjson.Value) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return jsjson.FormatNumber(v)
	case []jsjson.Value:
		parts := make([]string, len(v))
		for i, element := range v {
			if element != nil {
				parts[i] = jsString(element)
			}
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

// handleMessage is the reply to one message, nil for a notification.
func handleMessage(cwd string, message *jsjson.Object) *jsjson.Object {
	id, ok := message.Get("id")
	if !ok || id == nil {
		return nil
	}
	params := jsjson.NewObject()
	if value, ok := message.Get("params"); ok && value != nil {
		if o, ok := value.(*jsjson.Object); ok {
			params = o
		}
	}
	reply := func(result jsjson.Value) *jsjson.Object { return object("jsonrpc", "2.0", "id", id, "result", result) }
	fail := func(code int, text string) *jsjson.Object {
		return object("jsonrpc", "2.0", "id", id, "error", object("code", float64(code), "message", text))
	}
	method, hasMethod := message.Get("method")
	switch method {
	case "initialize":
		protocol := protocols[0]
		if asked, ok := params.Get("protocolVersion"); ok {
			if text, ok := asked.(string); ok && slices.Contains(protocols, text) {
				protocol = text
			}
		}
		return reply(object(
			"protocolVersion", protocol,
			"capabilities", object("tools", jsjson.NewObject()),
			"serverInfo", object("name", "shallowlint", "version", version),
		))
	case "ping":
		return reply(jsjson.NewObject())
	case "tools/list":
		return reply(object("tools", toolList()))
	case "tools/call":
		result, err := callTool(cwd, params)
		if err != nil {
			return fail(-32602, err.message)
		}
		return reply(result)
	}
	shown := "undefined"
	if hasMethod {
		shown = jsString(method)
	}
	return fail(-32601, "method not found: "+shown)
}

func serveMcp(cwd string, input io.Reader, write func(string)) {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 1<<30)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if jsjson.Trim(line) == "" {
			continue
		}
		parsed, err := jsjson.Parse([]byte(line))
		if err != nil {
			write(`{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"parse error"}}` + "\n")
			continue
		}
		message, ok := parsed.(*jsjson.Object)
		if !ok {
			// A JSON value that is not an object has no id: no reply, as for a notification.
			continue
		}
		if reply := handleMessage(cwd, message); reply != nil {
			out, err := jsjson.Marshal(reply)
			if err != nil {
				panic(err)
			}
			write(string(out) + "\n")
		}
	}
}
