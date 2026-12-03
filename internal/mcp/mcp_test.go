package mcp

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

var echo = Tool{
	Name:        "echo",
	Title:       "Echo",
	Description: "Says what it was given.",
	InputSchema: jsonx.Object{{Key: "type", Value: "object"}},
	Call: func(arguments jsonx.Object) Result {
		if text, _ := arguments.Get("fail"); text == true {
			return Result{Text: "it failed", IsError: true}
		}
		if text, _ := arguments.Get("panic"); text == true {
			panic("a secret path: /Users/someone")
		}
		return Result{Text: jsonx.Stringify(arguments, 0)}
	},
}

func server() *Server {
	return &Server{Name: "test-server", Version: "1.2.3", Instructions: "Read only.", Tools: []Tool{echo}}
}

// exchange sends lines to a server and returns what it answered, one parsed message per line.
func exchange(t *testing.T, s *Server, lines ...string) []any {
	t.Helper()
	var out strings.Builder
	if err := s.Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var messages []any
	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		message, err := jsonx.Parse(line)
		if err != nil {
			t.Fatalf("the server wrote a line that is not JSON: %q", line)
		}
		messages = append(messages, message)
	}
	return messages
}

// at reads a value by a path such as `result.tools.0.name`.
func at(value any, path string) any {
	for _, key := range strings.Split(path, ".") {
		switch v := value.(type) {
		case jsonx.Object:
			value, _ = v.Get(key)
		case []any:
			position := int(key[0] - '0')
			if len(key) != 1 || position >= len(v) {
				return nil
			}
			value = v[position]
		default:
			return nil
		}
	}
	return value
}

func one(t *testing.T, s *Server, line string) any {
	t.Helper()
	messages := exchange(t, s, line)
	if len(messages) != 1 {
		t.Fatalf("%d messages for %s, want 1: %v", len(messages), line, messages)
	}
	return messages[0]
}

func TestInitializeAgreesOnAVersionAndSaysWhatTheServerIs(t *testing.T) {
	for requested, want := range map[string]string{
		"2025-06-18": "2025-06-18",
		"2025-03-26": "2025-03-26",
		"2024-11-05": "2024-11-05",
		// A version this server does not know is answered with the latest it does.
		"2099-01-01": "2025-06-18",
	} {
		got := one(t, server(), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+requested+`","capabilities":{},"clientInfo":{"name":"c","version":"0"}}}`)
		want := jsonx.Object{
			{Key: "jsonrpc", Value: "2.0"},
			{Key: "id", Value: 1.0},
			{Key: "result", Value: jsonx.Object{
				{Key: "protocolVersion", Value: want},
				{Key: "capabilities", Value: jsonx.Object{{Key: "tools", Value: jsonx.Object{{Key: "listChanged", Value: false}}}}},
				{Key: "serverInfo", Value: jsonx.Object{{Key: "name", Value: "test-server"}, {Key: "version", Value: "1.2.3"}}},
				{Key: "instructions", Value: "Read only."},
			}},
		}
		if !reflect.DeepEqual(got, any(want)) {
			t.Errorf("%s: got %v", requested, got)
		}
	}
}

func TestToolsAreListedWithTheirSchemaAndAsReadOnly(t *testing.T) {
	got := one(t, server(), `{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)
	want := jsonx.Object{
		{Key: "jsonrpc", Value: "2.0"},
		{Key: "id", Value: "a"},
		{Key: "result", Value: jsonx.Object{{Key: "tools", Value: []any{jsonx.Object{
			{Key: "name", Value: "echo"},
			{Key: "title", Value: "Echo"},
			{Key: "description", Value: "Says what it was given."},
			{Key: "inputSchema", Value: jsonx.Object{{Key: "type", Value: "object"}}},
			{Key: "annotations", Value: jsonx.Object{
				{Key: "readOnlyHint", Value: true},
				{Key: "destructiveHint", Value: false},
				{Key: "idempotentHint", Value: true},
				{Key: "openWorldHint", Value: false},
			}},
		}}}}},
	}
	if !reflect.DeepEqual(got, any(want)) {
		t.Errorf("got %v", got)
	}
}

func TestACallReturnsTheToolsTextAndWhetherItFailed(t *testing.T) {
	got := one(t, server(), `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"a":1}}}`)
	if text := at(got, "result.content.0.text"); text != `{"a":1}` || at(got, "result.content.0.type") != "text" || at(got, "result.isError") != false {
		t.Errorf("got %v", got)
	}
	// No arguments is an empty object.
	got = one(t, server(), `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo"}}`)
	if text := at(got, "result.content.0.text"); text != `{}` {
		t.Errorf("got %v", got)
	}
	// A tool that fails says so in its result; the protocol did not fail.
	got = one(t, server(), `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"fail":true}}}`)
	if at(got, "result.isError") != true || at(got, "result.content.0.text") != "it failed" || at(got, "error") != nil {
		t.Errorf("got %v", got)
	}
}

func TestWhatTheServerCannotDoIsAnErrorOfTheProtocol(t *testing.T) {
	for name, check := range map[string]struct {
		line string
		code float64
		id   any
	}{
		"not JSON":              {`{"jsonrpc":"2.0",`, -32700, nil},
		"not an object":         {`7`, -32600, nil},
		"a batch":               {`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, -32600, nil},
		"another version":       {`{"jsonrpc":"1.0","id":1,"method":"ping"}`, -32600, 1.0},
		"no method":             {`{"jsonrpc":"2.0","id":1}`, -32600, 1.0},
		"an ID that is neither": {`{"jsonrpc":"2.0","id":{},"method":"ping"}`, -32600, nil},
		"an unknown method":     {`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`, -32601, 1.0},
		"a method that writes":  {`{"jsonrpc":"2.0","id":1,"method":"tools/write"}`, -32601, 1.0},
		"an unknown tool":       {`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_index"}}`, -32602, 1.0},
		"no tool named":         {`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`, -32602, 1.0},
		"no parameters":         {`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`, -32602, 1.0},
		"arguments in a list":   {`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":[1]}}`, -32602, 1.0},
		"a tool that panics":    {`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"panic":true}}}`, -32603, 1.0},
	} {
		got := one(t, server(), check.line)
		if at(got, "error.code") != check.code || !reflect.DeepEqual(at(got, "id"), check.id) || at(got, "result") != nil {
			t.Errorf("%s: got %v", name, got)
		}
		if message, _ := at(got, "error.message").(string); message == "" || strings.Contains(message, "/Users") {
			t.Errorf("%s: the message is %q", name, message)
		}
	}
}

func TestANotificationIsNeverAnswered(t *testing.T) {
	messages := exchange(t, server(),
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
		// Also when it names something the server would refuse as a request.
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"nothing"}}`,
		// A response to a request the server never made.
		`{"jsonrpc":"2.0","id":5,"result":{}}`,
		``,
		`{"jsonrpc":"2.0","id":9,"method":"ping"}`,
	)
	want := []any{jsonx.Object{{Key: "jsonrpc", Value: "2.0"}, {Key: "id", Value: 9.0}, {Key: "result", Value: jsonx.Object{}}}}
	if !reflect.DeepEqual(messages, want) {
		t.Errorf("got %v", messages)
	}
}

func TestEveryMessageIsOneLineAndALongLineIsRefusedWithoutBeingKept(t *testing.T) {
	long := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"a":"` + strings.Repeat("x", MaxMessageBytes) + `"}}}`
	var out strings.Builder
	input := strings.Join([]string{
		long,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"a":"one\ntwo\u2028three"}}}`,
		// The last line may end without a line break.
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
	}, "\n")
	if err := server().Serve(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("%d lines, want 3:\n%.500s", len(lines), out.String())
	}
	first, _ := jsonx.Parse(lines[0])
	if at(first, "error.code") != -32700.0 || at(first, "id") != nil {
		t.Errorf("the long line was answered with %s", lines[0])
	}
	second, _ := jsonx.Parse(lines[1])
	if at(second, "id") != 2.0 || at(second, "result.isError") != false {
		t.Errorf("the line after the long one was answered with %s", lines[1])
	}
	third, _ := jsonx.Parse(lines[2])
	if at(third, "id") != 3.0 {
		t.Errorf("the last line was answered with %s", lines[2])
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestServingEndsWhenNothingCanBeWritten(t *testing.T) {
	err := server().Serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"), brokenWriter{})
	if err == nil {
		t.Error("no error")
	}
}

// A call with an argument missing or of the wrong kind, or naming a record that is not there, was
// answered as a tool that failed or, with --lang ja, as -32603 "The tool stopped unexpectedly"
// (the interviews of 2026-12-03). An argument the tool refuses is an error of the parameters,
// -32602, said in the words the server was given, with what the tool said in its data.
func TestAnArgumentAToolRefusesIsAnErrorOfTheParameters(t *testing.T) {
	refusing := Tool{Name: "inspect", InputSchema: jsonx.Object{{Key: "type", Value: "object"}},
		Call: func(jsonx.Object) Result {
			return Result{Text: "エンティティ x はありません。", InvalidParams: true, Data: jsonx.Object{{Key: "code", Value: "unknown_entity"}}}
		}}
	s := &Server{Name: "t", Tools: []Tool{refusing}, NoSuchTool: "そのような tool はありません。"}
	got := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"inspect","arguments":{}}}`)
	if at(got, "error.code") != -32602.0 || at(got, "error.message") != "エンティティ x はありません。" || at(got, "error.data.code") != "unknown_entity" || at(got, "result") != nil {
		t.Errorf("got %v", got)
	}
	got = one(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"nothing"}}`)
	if at(got, "error.code") != -32602.0 || at(got, "error.message") != "そのような tool はありません。" {
		t.Errorf("an unknown tool: %v", got)
	}
}
