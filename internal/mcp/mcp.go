// Package mcp serves tools to an agent by the Model Context Protocol, over a pair of streams: one
// JSON-RPC message per line in, one per line out. It is a transport and nothing else. It opens
// no file, no port and no connection, and every tool it lists is declared read-only: there is
// no way to register one that is not (ADR 0011).
package mcp

import (
	"bufio"
	"io"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// MaxMessageBytes is the longest line the server reads. A longer one is refused and dropped
// without being held in memory.
const MaxMessageBytes = 1 << 20

// The revisions of the protocol this server speaks, latest first. Of each it uses only the
// lifecycle, ping and tools, which they share.
var protocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// JSON-RPC error codes.
const (
	parseError     = -32700
	invalidRequest = -32600
	methodNotFound = -32601
	invalidParams  = -32602
	internalError  = -32603
)

// Result is what a tool returns: text for the agent, and whether the tool failed. A failure of
// a tool is a result, so that the agent reads it and can try again; it is not an error of the
// protocol. An argument the tool refuses, or a record an argument names that is not there, is
// one: InvalidParams answers -32602 with Text as its message and Data as its data.
type Result struct {
	Text          string
	IsError       bool
	InvalidParams bool
	Data          jsonx.Object
}

// Tool is one thing an agent may call. A tool reads; it has no field that could say otherwise.
type Tool struct {
	Name        string
	Title       string
	Description string
	// The JSON Schema of the arguments.
	InputSchema jsonx.Object
	// Call checks the arguments itself: they come from an agent.
	Call func(arguments jsonx.Object) Result
}

// Server is a set of tools and what the server says about itself.
type Server struct {
	Name    string
	Version string
	// Told to the agent once, when the session starts.
	Instructions string
	Tools        []Tool
	// What the server says of a tool it does not have; English when empty.
	NoSuchTool string
	// What the server says of a message it refuses (NotJSON, NoSuchMethod, …) in the language of
	// the run, by what it says in English; English where it holds none.
	Say map[string]string
}

// What the server says of a message it refuses, in English.
const (
	MessageTooLong = "The message is longer than the server reads"
	NotJSON        = "The message is not valid JSON"
	NotOneObject   = "A message must be one JSON object; batches are not supported"
	BadID          = "The ID of a request must be a string or a number"
	NotARequest    = `A request needs "jsonrpc": "2.0" and a method`
	NoSuchMethod   = "This server has no such method. It serves initialize, ping, tools/list and tools/call."
)

// said is a response with the message of its error in the language of the run.
func (s *Server) said(response jsonx.Object) jsonx.Object {
	problem, failed := response.Get("error")
	described, ok := problem.(jsonx.Object)
	if !failed || !ok {
		return response
	}
	message, _ := described.Get("message")
	text, _ := message.(string)
	if localized, known := s.Say[text]; known {
		for i := range described {
			if described[i].Key == "message" {
				described[i].Value = localized
			}
		}
	}
	return response
}

// readOnly is what every tool declares: it changes nothing, repeating it changes nothing, and
// it reaches nothing beyond the project it was started in.
var readOnly = jsonx.Object{
	{Key: "readOnlyHint", Value: true},
	{Key: "destructiveHint", Value: false},
	{Key: "idempotentHint", Value: true},
	{Key: "openWorldHint", Value: false},
}

type failure struct {
	code    int
	message string
	data    jsonx.Object
}

// readLine returns the next line without its line break. tooLong is true for a line longer than
// MaxMessageBytes, of which nothing is returned.
func readLine(reader *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		fragment, isPrefix, readErr := reader.ReadLine()
		if readErr != nil {
			return line, tooLong, readErr
		}
		if !tooLong && len(line)+len(fragment) > MaxMessageBytes {
			tooLong, line = true, nil
		}
		if !tooLong {
			line = append(line, fragment...)
		}
		if !isPrefix {
			return line, tooLong, nil
		}
	}
}

// Serve answers requests from in on out until in ends. It returns the error of a write that
// failed, and nil when the input ended.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	reader := bufio.NewReaderSize(in, 64*1024)
	for {
		line, tooLong, err := readLine(reader)
		if err != nil {
			return nil
		}
		var response jsonx.Object
		switch {
		case tooLong:
			response = errorResponse(nil, failure{parseError, MessageTooLong, nil})
		case len(line) == 0:
			continue
		default:
			response = s.handle(string(line))
		}
		if response == nil {
			continue
		}
		if _, err := io.WriteString(out, jsonx.Stringify(s.said(response), 0)+"\n"); err != nil {
			return err
		}
	}
}

func errorResponse(id any, problem failure) jsonx.Object {
	described := jsonx.Object{{Key: "code", Value: problem.code}, {Key: "message", Value: problem.message}}
	if problem.data != nil {
		described = append(described, jsonx.Member{Key: "data", Value: problem.data})
	}
	return jsonx.Object{
		{Key: "jsonrpc", Value: "2.0"},
		{Key: "id", Value: id},
		{Key: "error", Value: described},
	}
}

// handle answers one message. Nil means there is nothing to answer.
func (s *Server) handle(line string) jsonx.Object {
	parsed, err := jsonx.Parse(line)
	if err != nil {
		return errorResponse(nil, failure{parseError, NotJSON, nil})
	}
	message, isObject := parsed.(jsonx.Object)
	if !isObject {
		return errorResponse(nil, failure{invalidRequest, NotOneObject, nil})
	}
	// An answer to a request this server never makes.
	if message.Has("result") || message.Has("error") {
		return nil
	}
	id, hasID := message.Get("id")
	if !hasID {
		// A notification is never answered, whatever it says.
		return nil
	}
	switch id.(type) {
	case string, float64:
	default:
		return errorResponse(nil, failure{invalidRequest, BadID, nil})
	}
	version, _ := message.Get("jsonrpc")
	name, _ := message.Get("method")
	method, named := name.(string)
	if version != "2.0" || !named {
		return errorResponse(id, failure{invalidRequest, NotARequest, nil})
	}
	params, _ := message.Get("params")
	result, problem := s.answer(method, params)
	if problem != nil {
		return errorResponse(id, *problem)
	}
	return jsonx.Object{{Key: "jsonrpc", Value: "2.0"}, {Key: "id", Value: id}, {Key: "result", Value: result}}
}

func (s *Server) answer(method string, params any) (jsonx.Object, *failure) {
	given, _ := params.(jsonx.Object)
	switch method {
	case "initialize":
		version := protocolVersions[0]
		requested, _ := given.Get("protocolVersion")
		for _, known := range protocolVersions {
			if requested == known {
				version = known
			}
		}
		return jsonx.Object{
			{Key: "protocolVersion", Value: version},
			{Key: "capabilities", Value: jsonx.Object{{Key: "tools", Value: jsonx.Object{{Key: "listChanged", Value: false}}}}},
			{Key: "serverInfo", Value: jsonx.Object{{Key: "name", Value: s.Name}, {Key: "version", Value: s.Version}}},
			{Key: "instructions", Value: s.Instructions},
		}, nil
	case "ping":
		return jsonx.Object{}, nil
	case "tools/list":
		tools := make([]any, len(s.Tools))
		for i, tool := range s.Tools {
			tools[i] = jsonx.Object{
				{Key: "name", Value: tool.Name},
				{Key: "title", Value: tool.Title},
				{Key: "description", Value: tool.Description},
				{Key: "inputSchema", Value: tool.InputSchema},
				{Key: "annotations", Value: readOnly},
			}
		}
		return jsonx.Object{{Key: "tools", Value: tools}}, nil
	case "tools/call":
		return s.call(given)
	}
	return nil, &failure{methodNotFound, NoSuchMethod, nil}
}

func (s *Server) call(params jsonx.Object) (result jsonx.Object, problem *failure) {
	name, _ := params.Get("name")
	arguments := jsonx.Object{}
	if given, present := params.Get("arguments"); present {
		object, isObject := given.(jsonx.Object)
		if !isObject {
			return nil, &failure{invalidParams, "The arguments of a tool must be a JSON object", nil}
		}
		arguments = object
	}
	for _, tool := range s.Tools {
		if tool.Name != name {
			continue
		}
		// What a tool panicked with may name a path of this machine, so it is not repeated.
		defer func() {
			if recover() != nil {
				result, problem = nil, &failure{internalError, "The tool stopped unexpectedly", nil}
			}
		}()
		answer := tool.Call(arguments)
		if answer.InvalidParams {
			return nil, &failure{invalidParams, answer.Text, answer.Data}
		}
		return jsonx.Object{
			{Key: "content", Value: []any{jsonx.Object{{Key: "type", Value: "text"}, {Key: "text", Value: answer.Text}}}},
			{Key: "isError", Value: answer.IsError},
		}, nil
	}
	if s.NoSuchTool != "" {
		return nil, &failure{invalidParams, s.NoSuchTool, nil}
	}
	return nil, &failure{invalidParams, "This server has no such tool. tools/list names the tools it has.", nil}
}
