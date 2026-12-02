package sourcehttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
)

// served is a local server that stands in for a remote API, and what it was asked.
type served struct {
	*httptest.Server
	mutex    sync.Mutex
	requests []*http.Request
}

func serve(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, n int)) *served {
	t.Helper()
	out := &served{}
	out.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out.mutex.Lock()
		out.requests = append(out.requests, r.Clone(context.Background()))
		n := len(out.requests)
		out.mutex.Unlock()
		handler(w, r, n)
	}))
	t.Cleanup(out.Close)
	return out
}

func (s *served) count() int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return len(s.requests)
}

// clock is a clock that only moves when something sleeps.
type clock struct {
	mutex sync.Mutex
	now   time.Time
	slept []time.Duration
}

func (c *clock) Now() time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.now
}

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.slept = append(c.slept, d)
	c.now = c.now.Add(d)
	return nil
}

func client(t *testing.T, server *served, change func(*Options)) (*Client, *clock) {
	t.Helper()
	ticks := &clock{now: time.Unix(1_800_000_000, 0)}
	options := Options{
		BaseURL:   server.URL + "/api",
		Authorize: func() (http.Header, error) { return http.Header{"Authorization": {"Bearer synthetic-token"}}, nil },
		Sleep:     ticks.Sleep,
		Now:       ticks.Now,
	}
	if change != nil {
		change(&options)
	}
	made, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	return made, ticks
}

func reasonOf(err error) string {
	if err == nil {
		return ""
	}
	return core.ReasonOf(err)
}

func TestGetJSON(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		w.Header().Set("X-Page", "1")
		_, _ = w.Write([]byte(`{"name": "orders", "count": 3}`))
	})
	made, _ := client(t, server, func(o *Options) { o.Headers = http.Header{"Accept": {"application/json"}} })
	var got struct {
		Name  string
		Count int
	}
	header, err := made.GetJSON(context.Background(), "/repos/acme/orders", url.Values{"page": {"2"}}, &got)
	if err != nil || got.Name != "orders" || got.Count != 3 || header.Get("X-Page") != "1" {
		t.Fatalf("got %+v, %v, %v", got, header, err)
	}
	asked := server.requests[0]
	if asked.Method != http.MethodGet || asked.URL.Path != "/api/repos/acme/orders" || asked.URL.RawQuery != "page=2" {
		t.Errorf("asked %s %s?%s", asked.Method, asked.URL.Path, asked.URL.RawQuery)
	}
	if asked.Header.Get("Authorization") != "Bearer synthetic-token" || asked.Header.Get("Accept") != "application/json" {
		t.Errorf("headers: %v", asked.Header)
	}
	if made.Requests() != 1 {
		t.Errorf("%d requests counted", made.Requests())
	}
}

func TestOnlyEverGet(t *testing.T) {
	// The client has one way to ask, and it reads. This holds the read-only rule for every
	// source built on it.
	server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte(`{}`)) })
	made, _ := client(t, server, nil)
	for _, path := range []string{"/a", "/b/c"} {
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), path, nil, &into); err != nil {
			t.Fatal(err)
		}
	}
	for _, asked := range server.requests {
		if asked.Method != http.MethodGet || asked.ContentLength > 0 {
			t.Errorf("asked with %s and a body of %d bytes", asked.Method, asked.ContentLength)
		}
	}
}

func TestFailuresBecomeReasonCodes(t *testing.T) {
	for name, check := range map[string]struct {
		status int
		header map[string]string
		reason string
	}{
		// Not knowing who asks is another thing than not letting them: the first is about the
		// credential, the second about what was asked for.
		"no credential accepted":       {status: 401, reason: core.ReasonCredentialRefused},
		"not allowed":                  {status: 403, reason: core.ReasonPermissionDenied},
		"not there":                    {status: 404, reason: core.ReasonNotFound},
		"gone":                         {status: 410, reason: core.ReasonNotFound},
		"a server that fails":          {status: 500, reason: "adapter_error"},
		"a redirect, which is refused": {status: 302, header: map[string]string{"Location": "/elsewhere"}, reason: "adapter_error"},
	} {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			for key, value := range check.header {
				w.Header().Set(key, value)
			}
			w.WriteHeader(check.status)
			_, _ = w.Write([]byte(`{"message": "token=abc123 at /home/someone"}`))
		})
		made, _ := client(t, server, nil)
		var into map[string]any
		_, err := made.GetJSON(context.Background(), "/x", nil, &into)
		if reasonOf(err) != check.reason {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && (strings.Contains(err.Error(), "abc123") || strings.Contains(err.Error(), server.URL) || strings.Contains(err.Error(), "127.0.0.1")) {
			t.Errorf("%s: the error repeats what the server said or where it is: %v", name, err)
		}
		if check.status == 302 && server.count() != 1 {
			t.Errorf("a redirect was followed: %d requests", server.count())
		}
	}
}

func TestRateLimits(t *testing.T) {
	t.Run("waits as long as the server asks, then asks again", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, n int) {
			if n == 1 {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(429)
				return
			}
			_, _ = w.Write([]byte(`{"ok": true}`))
		})
		made, ticks := client(t, server, nil)
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), "/x", nil, &into); err != nil || into["ok"] != true {
			t.Fatal(err, into)
		}
		if len(ticks.slept) != 1 || ticks.slept[0] != 7*time.Second {
			t.Errorf("slept %v", ticks.slept)
		}
	})

	t.Run("waits until the time a quota resets, given in seconds or as a date", func(t *testing.T) {
		for name, reset := range map[string]func(now time.Time) string{
			"seconds": func(now time.Time) string { return strconv.FormatInt(now.Add(12*time.Second).Unix(), 10) },
			"date":    func(now time.Time) string { return now.Add(12 * time.Second).UTC().Format(time.RFC3339) },
		} {
			var ticks *clock
			server := serve(t, func(w http.ResponseWriter, _ *http.Request, n int) {
				if n == 1 {
					w.Header().Set("X-RateLimit-Remaining", "0")
					w.Header().Set("X-RateLimit-Reset", reset(ticks.Now()))
					w.WriteHeader(403)
					return
				}
				_, _ = w.Write([]byte(`{}`))
			})
			var made *Client
			made, ticks = client(t, server, nil)
			var into map[string]any
			if _, err := made.GetJSON(context.Background(), "/x", nil, &into); err != nil {
				t.Fatal(name, err)
			}
			if len(ticks.slept) != 1 || ticks.slept[0] < 12*time.Second || ticks.slept[0] > 14*time.Second {
				t.Errorf("%s: slept %v", name, ticks.slept)
			}
		}
	})

	t.Run("gives up with rate_limited when the wait is longer than it may wait", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(429)
		})
		made, ticks := client(t, server, nil)
		var into map[string]any
		_, err := made.GetJSON(context.Background(), "/x", nil, &into)
		if reasonOf(err) != core.ReasonRateLimited || len(ticks.slept) != 0 || server.count() != 1 {
			t.Errorf("%v, slept %v, %d requests", err, ticks.slept, server.count())
		}
	})

	t.Run("a reset further away than a duration can hold is still a rate limit", func(t *testing.T) {
		for _, reset := range []string{"99999999999", "9999-12-31T23:59:59Z", "9223372036854775807"} {
			server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", reset)
				w.WriteHeader(403)
			})
			made, ticks := client(t, server, nil)
			var into map[string]any
			_, err := made.GetJSON(context.Background(), "/x", nil, &into)
			if reasonOf(err) != core.ReasonRateLimited || len(ticks.slept) != 0 {
				t.Errorf("%s: %v, slept %v", reset, err, ticks.slept)
			}
		}
	})

	t.Run("waits no longer in total than it may, however often it is told to", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("Retry-After", "20")
			w.WriteHeader(429)
		})
		made, ticks := client(t, server, func(o *Options) { o.MaxWait = 50 * time.Second })
		var into map[string]any
		for i := 0; i < 5; i++ {
			if _, err := made.GetJSON(context.Background(), "/x", nil, &into); reasonOf(err) != core.ReasonRateLimited {
				t.Fatalf("request %d: %v", i, err)
			}
		}
		total := time.Duration(0)
		for _, d := range ticks.slept {
			total += d
		}
		if total > 50*time.Second {
			t.Errorf("slept %v in total", total)
		}
	})

	t.Run("a refusal without a quota header is a permission failure, not a rate limit", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("X-RateLimit-Remaining", "4999")
			w.WriteHeader(403)
		})
		made, ticks := client(t, server, nil)
		var into map[string]any
		_, err := made.GetJSON(context.Background(), "/x", nil, &into)
		if reasonOf(err) != core.ReasonPermissionDenied || len(ticks.slept) != 0 {
			t.Errorf("%v, slept %v", err, ticks.slept)
		}
	})
}

func TestBounds(t *testing.T) {
	t.Run("a server that does not answer in time", func(t *testing.T) {
		release := make(chan struct{})
		server := serve(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		})
		defer close(release)
		made, _ := client(t, server, func(o *Options) { o.Timeout = 30 * time.Millisecond })
		var into map[string]any
		started := time.Now()
		_, err := made.GetJSON(context.Background(), "/x", nil, &into)
		if reasonOf(err) != core.ReasonTimeout || time.Since(started) > 5*time.Second {
			t.Errorf("%v after %v", err, time.Since(started))
		}
	})

	t.Run("an answer larger than it reads", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			_, _ = w.Write([]byte(`{"text": "` + strings.Repeat("x", 4096) + `"}`))
		})
		made, _ := client(t, server, func(o *Options) { o.MaxResponseBytes = 1024 })
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), "/x", nil, &into); reasonOf(err) != "adapter_error" {
			t.Errorf("%v", err)
		}
	})

	t.Run("an answer that is not JSON", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte(`<html>`)) })
		made, _ := client(t, server, nil)
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), "/x", nil, &into); reasonOf(err) != "adapter_error" {
			t.Errorf("%v", err)
		}
	})

	t.Run("no more requests than it may make", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte(`{}`)) })
		made, _ := client(t, server, func(o *Options) { o.MaxRequests = 3 })
		var into map[string]any
		var last error
		for i := 0; i < 5; i++ {
			_, last = made.GetJSON(context.Background(), "/x", nil, &into)
		}
		if !errors.Is(last, ErrRequestLimit) || server.count() != 3 {
			t.Errorf("%v after %d requests", last, server.count())
		}
	})

	t.Run("a server that fails for a moment is asked once more", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, n int) {
			if n == 1 {
				w.WriteHeader(503)
				return
			}
			_, _ = w.Write([]byte(`{}`))
		})
		made, ticks := client(t, server, nil)
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), "/x", nil, &into); err != nil || server.count() != 2 || len(ticks.slept) != 1 {
			t.Errorf("%v, %d requests, slept %v", err, server.count(), ticks.slept)
		}
	})
}

func TestTheCredential(t *testing.T) {
	t.Run("is asked for once, and only when a request is made", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte(`{}`)) })
		asked := 0
		made, _ := client(t, server, func(o *Options) {
			o.Authorize = func() (http.Header, error) {
				asked++
				return http.Header{"Authorization": {"Bearer synthetic-token"}}, nil
			}
		})
		if asked != 0 {
			t.Fatal("the credential was read before any request")
		}
		var into map[string]any
		for i := 0; i < 3; i++ {
			if _, err := made.GetJSON(context.Background(), "/x", nil, &into); err != nil {
				t.Fatal(err)
			}
		}
		if asked != 1 {
			t.Errorf("asked %d times", asked)
		}
	})

	t.Run("no request is made without one", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte(`{}`)) })
		made, _ := client(t, server, func(o *Options) {
			o.Authorize = func() (http.Header, error) { return nil, errors.New("GITHUB_TOKEN=abc123 is not set") }
		})
		var into map[string]any
		_, err := made.GetJSON(context.Background(), "/x", nil, &into)
		if reasonOf(err) != core.ReasonCredentialRefused || server.count() != 0 || strings.Contains(err.Error(), "abc123") {
			t.Errorf("%v, %d requests", err, server.count())
		}
	})
}

func TestWhereACredentialMayBeSent(t *testing.T) {
	authorize := func() (http.Header, error) { return http.Header{}, nil }
	for address, allowed := range map[string]bool{
		"https://api.example.invalid":         true,
		"https://example.invalid/api/v3":      true,
		"http://127.0.0.1:8080":               true,
		"http://localhost:8080/api":           true,
		"http://[::1]:8080":                   true,
		"http://api.example.invalid":          false,
		"http://127.0.0.1.example.invalid":    false,
		"ftp://example.invalid":               false,
		"https://user:secret@example.invalid": false,
		"https://example.invalid/api?x=1":     false,
		"https://example.invalid/api#x":       false,
		"example.invalid":                     false,
		"":                                    false,
	} {
		_, err := New(Options{BaseURL: address, Authorize: authorize})
		if (err == nil) != allowed {
			t.Errorf("%q: %v", address, err)
		}
		if err != nil && address != "" && strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: the error repeats the address", address)
		}
	}
	if _, err := New(Options{BaseURL: "https://example.invalid"}); err == nil {
		t.Error("a client without a way to authorize was made")
	}
}

func TestAPathStaysBeneathTheBase(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte(`{}`)) })
	made, _ := client(t, server, nil)
	var into map[string]any
	for _, path := range []string{"x", "/../admin", "/a/../../b", "//other.example.invalid/x", "/a?b=1", "/a#b", "/a/./b", ""} {
		if _, err := made.GetJSON(context.Background(), path, nil, &into); err == nil {
			t.Errorf("%q was requested", path)
		}
	}
	if server.count() != 0 {
		t.Errorf("%d requests were made", server.count())
	}
}

func TestGetText(t *testing.T) {
	t.Run("an answer that is text, whatever it is", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("Content-Type", "text/markdown")
			_, _ = w.Write([]byte("# Retention\n\nKeep 35 days.\n"))
		})
		made, _ := client(t, server, nil)
		text, more, err := made.GetText(context.Background(), "/files/abc/export", url.Values{"mimeType": {"text/markdown"}}, 1024)
		if err != nil || more || text != "# Retention\n\nKeep 35 days.\n" {
			t.Fatalf("got %q, more %v, %v", text, more, err)
		}
		asked := server.requests[0]
		if asked.Method != http.MethodGet || asked.URL.Path != "/api/files/abc/export" || asked.URL.RawQuery != "mimeType=text%2Fmarkdown" {
			t.Errorf("asked %s %s?%s", asked.Method, asked.URL.Path, asked.URL.RawQuery)
		}
		if asked.Header.Get("Authorization") != "Bearer synthetic-token" || made.Requests() != 1 {
			t.Errorf("headers %v, %d requests", asked.Header, made.Requests())
		}
	})

	t.Run("no more of an answer than was asked for, and that there was more", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			_, _ = w.Write([]byte(strings.Repeat("0123456789", 100_000)))
		})
		made, _ := client(t, server, nil)
		text, more, err := made.GetText(context.Background(), "/x", nil, 25)
		if err != nil || !more || text != "0123456789012345678901234" {
			t.Fatalf("got %d bytes, more %v, %v", len(text), more, err)
		}
		// An answer of exactly the size is whole.
		text, more, err = made.GetText(context.Background(), "/x", nil, 1_000_000)
		if err != nil || more || len(text) != 1_000_000 {
			t.Fatalf("got %d bytes, more %v, %v", len(text), more, err)
		}
	})

	t.Run("never more than the client reads of any answer", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte(strings.Repeat("x", 4096))) })
		made, _ := client(t, server, func(o *Options) { o.MaxResponseBytes = 1024 })
		text, more, err := made.GetText(context.Background(), "/x", nil, 1<<30)
		if err != nil || !more || len(text) != 1024 {
			t.Fatalf("got %d bytes, more %v, %v", len(text), more, err)
		}
		if _, _, err := made.GetText(context.Background(), "/x", nil, 0); err == nil {
			t.Error("a size of nothing was accepted")
		}
	})

	t.Run("failures are the reasons they are for JSON", func(t *testing.T) {
		for status, want := range map[int]string{401: core.ReasonCredentialRefused, 403: core.ReasonPermissionDenied, 404: core.ReasonNotFound, 500: "adapter_error"} {
			server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte("what the server says is not read"))
			})
			made, _ := client(t, server, nil)
			text, _, err := made.GetText(context.Background(), "/x", nil, 1024)
			if reasonOf(err) != want || text != "" {
				t.Errorf("%d: %q, %v", status, text, err)
			}
			if err != nil && strings.Contains(err.Error(), "server says") {
				t.Errorf("%d: the error repeats the server: %v", status, err)
			}
		}
	})

	t.Run("the limit of requests counts for it too", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte("text")) })
		made, _ := client(t, server, func(o *Options) { o.MaxRequests = 2 })
		var last error
		for i := 0; i < 4; i++ {
			_, _, last = made.GetText(context.Background(), "/x", nil, 16)
		}
		if !errors.Is(last, ErrRequestLimit) || server.count() != 2 {
			t.Errorf("%v after %d requests", last, server.count())
		}
	})
}

func TestARefusalThatOnlyItsAnswerCallsARateLimit(t *testing.T) {
	// Some services answer "forbidden" both for what a credential may not read and for asking
	// too often, and say which only in the answer. A source can name the answers that mean the
	// second. Nothing else is done with what the server said.
	throttled := func(body []byte) bool { return strings.Contains(string(body), `"reason": "rateLimitExceeded"`) }

	t.Run("it is waited for and asked again", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, n int) {
			if n == 1 {
				w.WriteHeader(403)
				_, _ = w.Write([]byte(`{"error": {"errors": [{"reason": "rateLimitExceeded"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"ok": true}`))
		})
		made, ticks := client(t, server, func(o *Options) { o.Throttled = throttled })
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), "/x", nil, &into); err != nil || into["ok"] != true {
			t.Fatal(err, into)
		}
		if len(ticks.slept) != 1 || ticks.slept[0] != unstatedWait {
			t.Errorf("slept %v", ticks.slept)
		}
	})

	t.Run("it is a rate limit when it does not end", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"error": {"errors": [{"reason": "rateLimitExceeded"}]}}`))
		})
		made, _ := client(t, server, func(o *Options) { o.Throttled = throttled })
		if _, _, err := made.GetText(context.Background(), "/x", nil, 64); reasonOf(err) != core.ReasonRateLimited {
			t.Errorf("%v", err)
		}
	})

	t.Run("any other refusal is what it was", func(t *testing.T) {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"error": {"errors": [{"reason": "insufficientFilePermissions"}]}}`))
		})
		made, ticks := client(t, server, func(o *Options) { o.Throttled = throttled })
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), "/x", nil, &into); reasonOf(err) != core.ReasonPermissionDenied || len(ticks.slept) != 0 {
			t.Errorf("%v, slept %v", err, ticks.slept)
		}
	})

	t.Run("only so much of a refusal is read, and a client that names none reads nothing", func(t *testing.T) {
		var given int
		server := serve(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(strings.Repeat("x", 1<<20)))
		})
		made, _ := client(t, server, func(o *Options) {
			o.Throttled = func(body []byte) bool { given = len(body); return false }
		})
		var into map[string]any
		if _, err := made.GetJSON(context.Background(), "/x", nil, &into); reasonOf(err) != core.ReasonPermissionDenied || given != maxRefusalBytes {
			t.Errorf("%v, %d bytes given", err, given)
		}
	})
}
