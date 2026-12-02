// Package serve is the server of `atlas serve` (ADR 0048, 0052, 0073): the explorer page, answers
// to the questions it sends, the threads of questions it holds, and word of a new page with its
// data, on this machine only. It listens on the loopback address and nowhere else, serves the
// page and five kinds of request, and opens no connection: what a question is answered with and
// what the page is are handed in. It serves one project at the root, or several, each under a path
// of its own, whose requests go under that path and reach that project alone (ADR 0083).
//
// A page of another site can reach the loopback address from the same browser. A request is
// refused when its Host is not this server (a name rebound to this machine), when its Origin is
// another site's, or when it does not carry the key of the run in KeyHeader, which the page
// alone holds; a header of its own also means a page of another origin cannot send the request
// without asking first, and nothing here answers that asking.
package serve

import (
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// Host is the address the server listens on. It is not an option.
const Host = "127.0.0.1"

// KeyHeader carries the key of the run in a question.
const KeyHeader = "X-Atlas-Key"

// AskPath is where a question is sent; ThreadsPath lists the threads the server holds, and
// ForgetPath forgets one. EventsPath is the stream of what the server does (ADR 0073), and
// DataPath the data document of the page it serves now.
const (
	AskPath     = "/api/ask"
	ThreadsPath = "/api/threads"
	ForgetPath  = "/api/forget"
	EventsPath  = "/api/events"
	DataPath    = "/api/data"
)

const (
	maxRequestBytes       = 16 << 10
	maxQuestionCharacters = 1_000
)

// Site is what the server serves of one project: its page, its data and the answers to its
// questions.
type Site struct {
	// The explorer page and its data document, as they are now: asked at each request.
	Page func() string
	Data func() string
	// What the server says of itself to the page. Nil: the stream says only that it is off.
	Events *Events
	// Answers a question of a conversation ("" for a new one). What it hands to emit is sent at
	// once, a line of JSON each, and what it returns is the last line. One question is answered
	// at a time, of every project.
	Ask func(conversation, question string, emit func(jsonx.Object)) jsonx.Object
	// The threads the server holds, as they are sent.
	Threads func() jsonx.Object
	// Forgets a conversation.
	Forget func(conversation string)
}

// Project is a site under a name (ADR 0083): it is served at ProjectPath(Name), and its requests
// go under it.
type Project struct {
	Name string
	Site Site
}

// ProjectPath is where the page of a project is served when the server serves several.
func ProjectPath(name string) string { return "/p/" + name + "/" }

// Options say what the server serves: one site at the root, or several projects, each under its
// own path, with the root sending a browser to the first.
type Options struct {
	// 0 for any free port.
	Port int
	Site Site
	// When there are any, Site is not served.
	Projects []Project
	// The key of the run, which the page holds.
	Key string
	// Told the address once the server listens.
	Ready func(address string)
	// Closed to stop the server. Nil: until the process ends.
	Stop <-chan struct{}
}

// What a page may send: a question, and the conversation to forget.
var (
	conversationSchema = schema.String().Min(1).Max(64).Pattern(`^[A-Za-z0-9-]+$`, "must be letters, digits and hyphens")
	requestSchema      = schema.Object(
		schema.Field{Key: "question", Schema: schema.String().Max(maxQuestionCharacters).Refine(func(text string) bool { return !jstext.IsBlank(text) }, "must not be blank")},
		schema.Field{Key: "conversation", Schema: schema.Optional(conversationSchema)},
	)
	forgetSchema = schema.Object(schema.Field{Key: "conversation", Schema: conversationSchema})
)

// How many ports after one in use FreePortAfter tries.
const portsTried = 20

// FreePortAfter is the first port after the one given on which this machine can listen now, or
// false. It listens on each for a moment and closes it again.
func FreePortAfter(port int) (int, bool) {
	for next := port + 1; next <= min(port+portsTried, 65535); next++ {
		if listener, err := listen(next); err == nil {
			listener.Close()
			return next, true
		}
	}
	return 0, false
}

// listen is the one place the server listens: on the loopback address, on a port.
func listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort(Host, strconv.Itoa(port)))
}

// Run listens and serves until Stop is closed. Its error says only that it could not listen or
// serve.
func Run(options Options) error {
	listener, err := listen(options.Port)
	if err != nil {
		return err
	}
	address := listener.Addr().String()
	server := &http.Server{Handler: handler(options, address), ReadHeaderTimeout: 10 * time.Second}
	if options.Stop != nil {
		go func() {
			<-options.Stop
			server.Close()
		}()
	}
	if options.Ready != nil {
		options.Ready(address)
	}
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func handler(options Options, address string) http.Handler {
	port := address[strings.LastIndexByte(address, ':')+1:]
	hosts := map[string]bool{address: true, "localhost:" + port: true}
	one := &sync.Mutex{}
	sites := map[string]Site{}
	for _, project := range options.Projects {
		sites[project.Name] = project.Site
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !hosts[r.Host] {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if len(options.Projects) == 0 {
			serveSite(w, r, options.Site, options.Key, one, r.URL.Path)
			return
		}
		// Several projects: each under its own path, and nothing of one at the path of another.
		if r.URL.Path == "/" {
			// What the address asks of the page, such as ?lang=ja, goes with it.
			to := ProjectPath(options.Projects[0].Name)
			if r.URL.RawQuery != "" {
				to += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		name, rest, under := strings.Cut(strings.TrimPrefix(r.URL.Path, "/p/"), "/")
		site, known := sites[name]
		if strings.HasPrefix(r.URL.Path, "/p/") && !under && known {
			// The address of a project without the slash after it: its page.
			to := ProjectPath(name)
			if r.URL.RawQuery != "" {
				to += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/p/") || !under || !known {
			http.NotFound(w, r)
			return
		}
		serveSite(w, r, site, options.Key, one, "/"+rest)
	})
}

// serveSite answers a request of one site at a path of the site.
func serveSite(w http.ResponseWriter, r *http.Request, options Site, key string, one *sync.Mutex, path string) {
	switch path {
	case "/":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, options.Page())
	case DataPath:
		if !allowed(w, r, key, http.MethodGet) {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		io.WriteString(w, options.Data())
	case EventsPath:
		if !allowed(w, r, key, http.MethodGet) {
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		send := func(line jsonx.Object) {
			io.WriteString(w, jsonx.Stringify(line, 0)+"\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
		if options.Events == nil {
			send(jsonx.Object{{Key: "type", Value: "status"}, {Key: "state", Value: "off"}})
			return
		}
		heard, last, done := options.Events.listen()
		defer done()
		send(last)
		for {
			select {
			case event := <-heard:
				send(event)
			case <-r.Context().Done():
				return
			}
		}
	case AskPath:
		object, refused := read(w, r, key, requestSchema)
		if refused {
			return
		}
		question, _ := object.Get("question")
		conversation, _ := object.Get("conversation")
		id, _ := conversation.(string)
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		send := func(line jsonx.Object) {
			io.WriteString(w, jsonx.Stringify(line, 0)+"\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
		one.Lock()
		answer := options.Ask(id, jstext.Trim(question.(string)), send)
		one.Unlock()
		send(answer)
	case ThreadsPath:
		if !allowed(w, r, key, http.MethodGet) {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		io.WriteString(w, jsonx.Stringify(options.Threads(), 0))
	case ForgetPath:
		object, refused := read(w, r, key, forgetSchema)
		if refused {
			return
		}
		conversation, _ := object.Get("conversation")
		options.Forget(conversation.(string))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		io.WriteString(w, jsonx.Stringify(jsonx.Object{{Key: "forgotten", Value: conversation}}, 0))
	default:
		http.NotFound(w, r)
	}
}

// allowed says whether a request of the page may be answered: by its method, its origin and the
// key of the run. It has said why not when it is not.
func allowed(w http.ResponseWriter, r *http.Request, key, method string) bool {
	if r.Method != method {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		http.Error(w, "another origin", http.StatusForbidden)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(KeyHeader)), []byte(key)) != 1 {
		http.Error(w, "no key", http.StatusForbidden)
		return false
	}
	return true
}

// read is the JSON a page posted, checked against what it may send; true when the request was
// refused, and has been answered with why.
func read(w http.ResponseWriter, r *http.Request, key string, shape schema.Schema) (jsonx.Object, bool) {
	if !allowed(w, r, key, http.MethodPost) {
		return nil, true
	}
	if media := r.Header.Get("Content-Type"); media != "application/json" && !strings.HasPrefix(media, "application/json;") {
		http.Error(w, "not JSON", http.StatusUnsupportedMediaType)
		return nil, true
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return nil, true
	}
	value, err := jsonx.Parse(jstext.BufferToString(data))
	if err != nil {
		http.Error(w, "not JSON", http.StatusBadRequest)
		return nil, true
	}
	valid, issues := schema.Parse(shape, value)
	if len(issues) > 0 {
		http.Error(w, schema.Prettify(issues), http.StatusBadRequest)
		return nil, true
	}
	return valid.(jsonx.Object), false
}

// Events is what the server says of itself to the pages that listen (ADR 0073): its state, which a
// page that comes later hears first, and the events in between.
type Events struct {
	mu        sync.Mutex
	status    jsonx.Object
	listeners map[chan jsonx.Object]bool
}

// eventsKept is how many events a page that does not read may fall behind by. What does not fit
// is not sent to it.
const eventsKept = 64

// NewEvents is the events of a server whose state is the one given.
func NewEvents(status jsonx.Object) *Events {
	return &Events{status: status, listeners: map[chan jsonx.Object]bool{}}
}

// Status is a new state of the server, sent to every page and kept for the ones that come later.
func (e *Events) Status(status jsonx.Object) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.status = status
	e.send(status)
}

// Send sends an event to every page that listens now.
func (e *Events) Send(event jsonx.Object) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.send(event)
}

func (e *Events) send(event jsonx.Object) {
	for listener := range e.listeners {
		select {
		case listener <- event:
		default:
		}
	}
}

// listen is the events of a page from now on, the state of the server now, and what ends it.
func (e *Events) listen() (<-chan jsonx.Object, jsonx.Object, func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	listener := make(chan jsonx.Object, eventsKept)
	e.listeners[listener] = true
	return listener, e.status, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		delete(e.listeners, listener)
	}
}
