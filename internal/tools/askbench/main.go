// Command askbench measures how long `atlas serve` takes to answer a question, and where the
// time goes (docs/measurements/ask-speed.md):
//
//	go run ./internal/tools/askbench -dir <project> -questions <file> [-runs 3] [-command "claude -p" [-json-output]] [-lang ja]
//
// It serves the project in this process, as `atlas serve` does, and asks each question of the
// file (one a line) in a conversation of its own, -runs times, reading the answer as the page
// does, a line at a time. The model is the one atlas asks when none is named (ATLAS_MODEL names
// its model), or the program of -command, asked through a provider that times every request
// and when the first piece of each answer arrived; with -json-output the program is asked to
// print JSON (`claude -p --output-format json`), and the time the program says it spent is told
// apart from the time it took to start.
//
// What it prints is a line of JSON per answer and, at the end, the median and the range of each
// part. It sends the text of the project to the model the command names: run it only on a
// synthetic project.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/agentcmd"
	"github.com/toshipon/context-atlas/internal/agenthttp"
	"github.com/toshipon/context-atlas/internal/cli"
)

func main() {
	dir := flag.String("dir", "", "the project, indexed")
	questionsFile := flag.String("questions", "", "a file of questions, one a line")
	runs := flag.Int("runs", 3, "how many times each question is asked")
	command := flag.String("command", "", "the program that answers; atlas's default when it is empty")
	jsonOutput := flag.Bool("json-output", false, "append --output-format json and read the durations the program reports")
	anthropic := flag.Bool("anthropic", false, "ask the Messages API instead of a program (ANTHROPIC_API_KEY)")
	lang := flag.String("lang", "ja", "the language of the answers")
	calls := flag.String("calls", "", "a file to write every request of the model to, with its answer")
	extra := flag.String("extra", "", "arguments added to atlas's default program, split on spaces, to compare one setting with another")
	flag.Parse()
	if err := measure(*dir, *questionsFile, *runs, *command, *jsonOutput, *anthropic, *lang, *calls, strings.Fields(*extra)); err != nil {
		fmt.Fprintln(os.Stderr, "askbench:", err)
		os.Exit(1)
	}
}

// call is one request of the model.
type call struct {
	Start, End time.Time
	// What the program reported, with -json-output: its whole run, and the part of it that was
	// the API.
	ReportedMS, APIMS float64
	OutputTokens      int
	// When the first piece of the answer arrived, for a provider that streams.
	FirstPiece  time.Time
	Rewrite     bool
	Retry       bool
	PromptBytes int
	Answer      string
}

// timed is a provider that keeps when each request started and ended.
type timed struct {
	inner      agent.Provider
	argv       []string
	jsonOutput bool
	// Where each request is written, with the answer, when it is not nil.
	log   io.Writer
	mu    sync.Mutex
	calls []call
}

func (t *timed) ProviderID() string { return t.inner.ProviderID() }

func (t *timed) Capabilities() agent.Capabilities { return t.inner.Capabilities() }

func (t *timed) Generate(ctx context.Context, request agent.Request) (string, error) {
	return t.Stream(ctx, request, nil)
}

// Stream asks the provider as atlas would: streaming when it can and someone listens.
func (t *timed) Stream(ctx context.Context, request agent.Request, written func(string)) (string, error) {
	record := call{Start: time.Now(), Rewrite: strings.Contains(request.Prompt, "# Some of your sentences could not be checked"),
		Retry: strings.Contains(request.Prompt, "Your answer could not be used ("), PromptBytes: len(request.Prompt)}
	var text string
	var err error
	streamer, streams := t.inner.(agent.Streamer)
	switch {
	case t.jsonOutput:
		text, err = t.reported(ctx, request, &record)
	case streams && written != nil:
		text, err = streamer.Stream(ctx, request, func(piece string) {
			if record.FirstPiece.IsZero() {
				record.FirstPiece = time.Now()
			}
			written(piece)
		})
	default:
		text, err = t.inner.Generate(ctx, request)
	}
	record.End = time.Now()
	record.Answer = text
	if t.log != nil {
		firstPiece := 0.0
		if !record.FirstPiece.IsZero() {
			firstPiece = ms(record.FirstPiece.Sub(record.Start))
		}
		line, _ := json.Marshal(map[string]any{"ms": ms(record.End.Sub(record.Start)), "firstPieceMs": firstPiece, "reportedMs": record.ReportedMS, "apiMs": record.APIMS, "outputTokens": record.OutputTokens,
			"rewrite": record.Rewrite, "retry": record.Retry, "promptBytes": record.PromptBytes, "answer": text, "error": fmt.Sprint(err)})
		t.mu.Lock()
		fmt.Fprintln(t.log, string(line))
		t.mu.Unlock()
	}
	t.mu.Lock()
	t.calls = append(t.calls, record)
	t.mu.Unlock()
	return text, err
}

// reported runs the program with --output-format json and reads what it says it spent.
func (t *timed) reported(ctx context.Context, request agent.Request, record *call) (string, error) {
	argv := append(slices.Clone(t.argv), "--output-format", "json")
	command := exec.CommandContext(ctx, argv[0], argv[1:]...)
	command.Stdin = strings.NewReader(request.Prompt)
	var stdout bytes.Buffer
	command.Stdout = &stdout
	if err := command.Run(); err != nil {
		return "", errors.New("the program failed")
	}
	var parsed struct {
		Result        string  `json:"result"`
		DurationMS    float64 `json:"duration_ms"`
		DurationAPIMS float64 `json:"duration_api_ms"`
		Usage         struct {
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return "", errors.New("the program printed no JSON")
	}
	record.ReportedMS, record.APIMS, record.OutputTokens = parsed.DurationMS, parsed.DurationAPIMS, parsed.Usage.OutputTokens
	return parsed.Result, nil
}

// sample is one answer and where its time went, in milliseconds.
type sample struct {
	Question string `json:"question"`
	Run      int    `json:"run"`
	// From the request to the end of the answer, and to the first sentence the page could show.
	TotalMS         float64 `json:"totalMs"`
	FirstSentenceMS float64 `json:"firstSentenceMs"`
	// From the request to the first request of the model: search, the walk, the excerpts.
	RetrievalMS float64 `json:"retrievalMs"`
	// The first answer: all of it, and, with -json-output, the time before the program began
	// its work and the time it says it spent.
	ModelMS float64 `json:"modelMs"`
	// From the request of the first answer to its first piece, for a provider that streams.
	ModelFirstPieceMS float64 `json:"modelFirstPieceMs"`
	ModelStartMS      float64 `json:"modelStartMs"`
	ModelWorkMS       float64 `json:"modelWorkMs"`
	OutputTokens      int     `json:"outputTokens"`
	CheckMS           float64 `json:"checkMs"`
	RewriteMS         float64 `json:"rewriteMs"`
	Requests          int     `json:"requests"`
	Sentences         int     `json:"sentences"`
	Dropped           int     `json:"dropped"`
	Partial           bool    `json:"partial"`
	Found             bool    `json:"found"`
	Failed            string  `json:"failed,omitempty"`
	ResponseEvents    int     `json:"responseEvents"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func measure(dir, questionsFile string, runs int, command string, jsonOutput, anthropic bool, lang, callsFile string, extra []string) error {
	if dir == "" || questionsFile == "" {
		return errors.New("-dir and -questions are required")
	}
	data, err := os.ReadFile(questionsFile)
	if err != nil {
		return err
	}
	var questions []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			questions = append(questions, line)
		}
	}
	provider := &timed{argv: strings.Fields(command), jsonOutput: jsonOutput}
	if callsFile != "" {
		file, err := os.Create(callsFile)
		if err != nil {
			return err
		}
		defer file.Close()
		provider.log = file
	}
	if anthropic {
		inner, err := agenthttp.New(os.Getenv)
		if err != nil {
			return err
		}
		provider.inner, provider.jsonOutput = inner, false
	} else if command == "" {
		argv := append(cli.DefaultAgentArgs(os.Getenv("ATLAS_MODEL")), extra...)
		inner, _ := agentcmd.Args(argv)
		provider.inner, provider.argv, provider.jsonOutput = inner, argv, false
	} else {
		inner, err := agentcmd.New(command)
		if err != nil {
			return err
		}
		provider.inner = inner
	}

	const key = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	var mu sync.Mutex
	counter := 0
	// The first key is that of the server; the others name conversations.
	newKey := func() (string, error) {
		mu.Lock()
		defer mu.Unlock()
		counter++
		if counter == 1 {
			return key, nil
		}
		return fmt.Sprintf("%064x", counter), nil
	}
	served := regexp.MustCompile(`http://127\.0\.0\.1:\d+/`)
	ready := make(chan string, 1)
	stop := make(chan struct{})
	ended := make(chan int, 1)
	go func() {
		atlasIO := cli.DefaultIO()
		atlasIO.Cwd = dir
		atlasIO.Stdout = func(text string) {
			if found := served.FindString(text); found != "" {
				select {
				case ready <- found:
				default:
				}
			}
		}
		atlasIO.Provider, atlasIO.Stop, atlasIO.NewKey = provider, stop, newKey
		ended <- cli.Main([]string{"serve", "--dir", dir, "--port", "0", "--allow-network", "--lang", lang, "--timeout", "600"}, atlasIO)
	}()
	var address string
	select {
	case address = <-ready:
	case code := <-ended:
		return fmt.Errorf("atlas serve ended with %d", code)
	case <-time.After(5 * time.Minute):
		return errors.New("atlas serve did not start")
	}
	defer close(stop)

	var samples []sample
	for run := 1; run <= runs; run++ {
		for _, question := range questions {
			s, err := ask(address, key, question, provider)
			if err != nil {
				return err
			}
			s.Run = run
			line, _ := json.Marshal(s)
			fmt.Println(string(line))
			samples = append(samples, s)
		}
	}
	summarize(samples, questions)
	return nil
}

// ask sends one question in a conversation of its own and reads the answer, as the page does:
// a stream of lines of JSON when the server streams, one document otherwise.
func ask(address, key, question string, provider *timed) (sample, error) {
	provider.mu.Lock()
	before := len(provider.calls)
	provider.mu.Unlock()
	body, _ := json.Marshal(map[string]string{"question": question})
	request, _ := http.NewRequest(http.MethodPost, strings.TrimSuffix(address, "/")+"/api/ask", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Atlas-Key", key)
	start := time.Now()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return sample{}, err
	}
	defer response.Body.Close()
	s := sample{Question: question}
	var final map[string]any
	reader := bufio.NewReaderSize(response.Body, 1<<20)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			s.ResponseEvents++
			var event map[string]any
			if json.Unmarshal(line, &event) != nil {
				return sample{}, fmt.Errorf("not JSON: %.200s", line)
			}
			if kind, _ := event["type"].(string); kind == "sentence" && s.FirstSentenceMS == 0 {
				s.FirstSentenceMS = ms(time.Since(start))
			} else if kind == "" || kind == "answer" {
				final = event
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return sample{}, err
		}
	}
	end := time.Now()
	s.TotalMS = ms(end.Sub(start))
	if answer, ok := final["answer"].(map[string]any); ok {
		final = answer
	}
	sentences, _ := final["sentences"].([]any)
	s.Sentences = len(sentences)
	if s.FirstSentenceMS == 0 && len(sentences) > 0 {
		s.FirstSentenceMS = s.TotalMS
	}
	s.Found, _ = final["found"].(bool)
	s.Partial, _ = final["partial"].(bool)
	s.Failed, _ = final["failed"].(string)
	if dropped, ok := final["dropped"].(map[string]any); ok {
		for _, n := range dropped {
			count, _ := n.(float64)
			s.Dropped += int(count)
		}
	}
	provider.mu.Lock()
	calls := slices.Clone(provider.calls[before:])
	provider.mu.Unlock()
	s.Requests = len(calls)
	if len(calls) == 0 {
		s.RetrievalMS = s.TotalMS
		return s, nil
	}
	slices.SortFunc(calls, func(a, b call) int { return a.Start.Compare(b.Start) })
	s.RetrievalMS = ms(calls[0].Start.Sub(start))
	lastEnd := start
	for _, c := range calls {
		if c.End.After(lastEnd) {
			lastEnd = c.End
		}
	}
	firstAnswerEnd := calls[0].Start
	for _, c := range calls {
		if c.Rewrite {
			s.RewriteMS += ms(c.End.Sub(c.Start))
			continue
		}
		s.ModelMS += ms(c.End.Sub(c.Start))
		s.OutputTokens += c.OutputTokens
		if !c.FirstPiece.IsZero() && s.ModelFirstPieceMS == 0 {
			s.ModelFirstPieceMS = ms(c.FirstPiece.Sub(c.Start))
		}
		if c.ReportedMS > 0 {
			s.ModelStartMS += ms(c.End.Sub(c.Start)) - c.ReportedMS
			s.ModelWorkMS += c.ReportedMS
		}
		if c.End.After(firstAnswerEnd) {
			firstAnswerEnd = c.End
		}
	}
	// What is not the model nor retrieval: parsing, the check, the prompt of the rewrite, the
	// answer as JSON.
	s.CheckMS = s.TotalMS - s.RetrievalMS - s.ModelMS - s.RewriteMS
	return s, nil
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	if len(sorted)%2 == 1 {
		return sorted[len(sorted)/2]
	}
	return (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
}

func summarize(samples []sample, questions []string) {
	parts := []struct {
		name string
		of   func(sample) float64
		// Only over the answers that showed a sentence.
		shown bool
	}{
		{"total", func(s sample) float64 { return s.TotalMS }, false},
		{"first sentence (answers with one)", func(s sample) float64 { return s.FirstSentenceMS }, true},
		{"  first piece of the model", func(s sample) float64 { return s.ModelFirstPieceMS }, true},
		{"retrieval", func(s sample) float64 { return s.RetrievalMS }, false},
		{"model (first answer)", func(s sample) float64 { return s.ModelMS }, false},
		{"  model start", func(s sample) float64 { return s.ModelStartMS }, false},
		{"  model work", func(s sample) float64 { return s.ModelWorkMS }, false},
		{"check and the rest", func(s sample) float64 { return s.CheckMS }, false},
		{"rewrite", func(s sample) float64 { return s.RewriteMS }, false},
	}
	fmt.Fprintln(os.Stderr, "\n| part | median ms | min ms | max ms |")
	fmt.Fprintln(os.Stderr, "| --- | ---: | ---: | ---: |")
	for _, part := range parts {
		var values []float64
		for _, s := range samples {
			if !part.shown || s.Sentences > 0 {
				values = append(values, part.of(s))
			}
		}
		if len(values) == 0 {
			continue
		}
		fmt.Fprintf(os.Stderr, "| %s | %.0f | %.0f | %.0f |\n", part.name, median(values), slices.Min(values), slices.Max(values))
	}
	fmt.Fprintln(os.Stderr, "\n| question | total median ms | min | max | first sentence median ms | requests | sentences | dropped |")
	fmt.Fprintln(os.Stderr, "| --- | ---: | ---: | ---: | ---: | --- | --- | --- |")
	for _, question := range questions {
		var totals, firsts []float64
		var requests, sentences, dropped []string
		for _, s := range samples {
			if s.Question == question {
				totals = append(totals, s.TotalMS)
				if s.Sentences > 0 {
					firsts = append(firsts, s.FirstSentenceMS)
				}
				requests = append(requests, fmt.Sprint(s.Requests))
				sentences = append(sentences, fmt.Sprint(s.Sentences))
				dropped = append(dropped, fmt.Sprint(s.Dropped))
			}
		}
		fmt.Fprintf(os.Stderr, "| %s | %.0f | %.0f | %.0f | %.0f | %s | %s | %s |\n", question, median(totals), slices.Min(totals), slices.Max(totals), median(firsts),
			strings.Join(requests, "/"), strings.Join(sentences, "/"), strings.Join(dropped, "/"))
	}
}
