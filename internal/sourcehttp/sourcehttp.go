// Package sourcehttp is what the sources that read over HTTP share: one way to ask, which is a
// GET, with the caller's credential, within limits on time, size and the number of requests,
// and with a reason code for every failure. The answer is JSON, or text for a source whose
// documents are not handed over as JSON.
//
// It has no other way to ask. A source built on it cannot write.
package sourcehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
)

const (
	defaultTimeout          = 20 * time.Second
	defaultMaxResponseBytes = 8 * 1024 * 1024
	defaultMaxWait          = 60 * time.Second
	defaultMaxRequests      = 2000
	// How often one request is made again after the server asked to wait.
	maxAttempts = 3
	// What is waited when a server says "too many requests" and not for how long.
	unstatedWait = 60 * time.Second
	// What is waited before asking a server that failed for a moment once more.
	retryWait = time.Second
	// How much of a refusal is handed to Options.Throttled.
	maxRefusalBytes = 64 * 1024
	// No server is waited for longer than this, whatever it says and whatever the caller allows.
	longestWait = 24 * time.Hour
)

// Options configures a client.
type Options struct {
	// Where the API is: `https`, or `http` on this machine. The credential is sent nowhere
	// else, so this never comes from a file of the project that is read.
	BaseURL string
	// Returns the headers that carry the credential. Called once, when the first request is
	// made, so that nothing is read from the caller's surroundings before the caller allowed
	// the network. An error means there is no credential; its text is not passed on.
	Authorize func() (http.Header, error)
	// Sent with every request.
	Headers http.Header
	// For one request. Zero means 20 seconds.
	Timeout time.Duration
	// Of one answer. Zero means 8 MiB.
	MaxResponseBytes int64
	// The longest this client waits, in total, because servers asked it to. Zero means one
	// minute.
	MaxWait time.Duration
	// Zero means 2000.
	MaxRequests int
	// Says whether a refusal (403) is the server asking to be asked less often, for a service
	// that says so only in its answer. It is given the start of the answer, and what it returns
	// is all that is kept of it. Nil means no refusal is read.
	Throttled func(body []byte) bool
	// Stand-ins for the clock, for tests.
	Sleep func(ctx context.Context, d time.Duration) error
	Now   func() time.Time
}

// ErrRequestLimit is returned once a client has made as many requests as it may.
var ErrRequestLimit = errors.New("the limit of requests is reached")

var errFailed = errors.New("the request failed")

// Client asks one API.
type Client struct {
	base             *url.URL
	authorize        func() (http.Header, error)
	headers          http.Header
	timeout          time.Duration
	maxResponseBytes int64
	maxRequests      int
	throttled        func(body []byte) bool
	sleep            func(ctx context.Context, d time.Duration) error
	now              func() time.Time
	http             *http.Client

	once       sync.Once
	credential http.Header
	denied     bool

	mutex    sync.Mutex
	requests int
	// What is left of the time this client may wait.
	waitLeft time.Duration
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// New returns a client, or an error for an address a credential may not be sent to. The error
// does not repeat the address, which can hold one.
func New(options Options) (*Client, error) {
	base, err := url.Parse(options.BaseURL)
	if err != nil || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || base.Opaque != "" {
		return nil, errors.New("the address of the API is not a plain URL")
	}
	if base.Scheme != "https" && (base.Scheme != "http" || !loopback(base.Hostname())) {
		return nil, errors.New("the address of the API must be https, or http on this machine")
	}
	if options.Authorize == nil {
		return nil, errors.New("there is no way to get a credential")
	}
	orDefault := func(value, fallback time.Duration) time.Duration {
		if value <= 0 {
			return fallback
		}
		return value
	}
	client := &Client{
		base:             base,
		authorize:        options.Authorize,
		headers:          options.Headers.Clone(),
		timeout:          orDefault(options.Timeout, defaultTimeout),
		maxResponseBytes: options.MaxResponseBytes,
		maxRequests:      options.MaxRequests,
		throttled:        options.Throttled,
		sleep:            options.Sleep,
		now:              options.Now,
		waitLeft:         orDefault(options.MaxWait, defaultMaxWait),
		// A redirect is an address the server chose. It is not followed.
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	if client.maxResponseBytes <= 0 {
		client.maxResponseBytes = defaultMaxResponseBytes
	}
	if client.maxRequests <= 0 {
		client.maxRequests = defaultMaxRequests
	}
	if client.sleep == nil {
		client.sleep = func(ctx context.Context, d time.Duration) error {
			timer := time.NewTimer(d)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		}
	}
	if client.now == nil {
		client.now = time.Now
	}
	return client, nil
}

// Requests returns how many requests this client has made.
func (c *Client) Requests() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.requests
}

func reason(code string) error { return &core.SourceError{Reason: code} }

// address returns the URL of a path beneath the base. A path is `/segment/segment`: it cannot
// climb, name another host or carry a query of its own.
func (c *Client) address(path string, query url.Values) (string, bool) {
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#\\") {
		return "", false
	}
	for _, segment := range strings.Split(path[1:], "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", false
		}
	}
	target := *c.base
	target.Path = strings.TrimSuffix(c.base.Path, "/") + path
	target.RawPath = ""
	target.RawQuery = query.Encode()
	return target.String(), true
}

// waitOf says how long a server asks to wait before the next request; zero when it does not
// ask. It asks with 429, or with 403 or 503 together with a header that says how long or that
// the quota is used up.
func (c *Client) waitOf(response *http.Response) time.Duration {
	header, status := response.Header, response.StatusCode
	if seconds, err := strconv.Atoi(strings.TrimSpace(header.Get("Retry-After"))); err == nil && seconds >= 0 &&
		(status == http.StatusTooManyRequests || status == http.StatusForbidden || status == http.StatusServiceUnavailable) {
		return max(time.Duration(min(seconds, int(longestWait/time.Second)))*time.Second, time.Millisecond)
	}
	quotaUsedUp := status == http.StatusForbidden && strings.TrimSpace(header.Get("X-RateLimit-Remaining")) == "0"
	if status != http.StatusTooManyRequests && !quotaUsedUp {
		return 0
	}
	// The time the quota is given back: seconds since 1970, or a date.
	wait := unstatedWait
	reset := strings.TrimSpace(header.Get("X-RateLimit-Reset"))
	if seconds, err := strconv.ParseInt(reset, 10, 64); err == nil {
		// Compared as numbers: a time that far away is not one a clock can subtract.
		if ahead := seconds - c.now().Unix(); ahead > int64(longestWait/time.Second) {
			wait = longestWait
		} else {
			wait = time.Duration(ahead) * time.Second
		}
	} else if at, err := time.Parse(time.RFC3339, reset); err == nil {
		wait = at.Sub(c.now())
	}
	// The two clocks need not agree to the second. A time too far away for a duration to hold
	// is still a wait, and longer than any this client makes.
	return min(max(wait, 0), longestWait) + time.Second
}

// spend takes a wait out of what this client may still wait, or says that it may not.
func (c *Client) spend(wait time.Duration) bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if wait > c.waitLeft {
		return false
	}
	c.waitLeft -= wait
	return true
}

// GetJSON requests a path beneath the base URL and decodes the answer, which must be JSON.
//
// An error names a reason when there is one (core.ReasonOf): credential_refused when there is
// no credential or the server does not accept it (401), permission_denied (403), not_found,
// rate_limited or timeout. It never holds what the server said, the address or the credential.
func (c *Client) GetJSON(ctx context.Context, path string, query url.Values, into any) (http.Header, error) {
	return c.get(ctx, path, query, c.maxResponseBytes, func(data []byte, more bool) error {
		if more || json.Unmarshal(data, into) != nil {
			return errFailed
		}
		return nil
	})
}

// GetText requests a path beneath the base URL and returns the answer as it is: at most
// maxBytes of it, and never more than this client reads of any answer. The second result says
// that the answer went on. Nothing is made of the text here; it is text from outside. Errors
// are those of GetJSON.
func (c *Client) GetText(ctx context.Context, path string, query url.Values, maxBytes int64) (string, bool, error) {
	if maxBytes <= 0 {
		return "", false, errFailed
	}
	var text string
	var cut bool
	_, err := c.get(ctx, path, query, min(maxBytes, c.maxResponseBytes), func(data []byte, more bool) error {
		text, cut = string(data), more
		return nil
	})
	if err != nil {
		return "", false, err
	}
	return text, cut, nil
}

// get asks until there is an answer or a reason to stop. An answer is handed to accept: its
// first limit bytes, and whether there were more.
func (c *Client) get(ctx context.Context, path string, query url.Values, limit int64, accept func(data []byte, more bool) error) (http.Header, error) {
	address, ok := c.address(path, query)
	if !ok {
		return nil, errFailed
	}
	c.once.Do(func() {
		credential, err := c.authorize()
		c.credential, c.denied = credential, err != nil
	})
	if c.denied {
		return nil, reason(core.ReasonCredentialRefused)
	}

	retried := false
	for attempt := 1; ; attempt++ {
		c.mutex.Lock()
		if c.requests >= c.maxRequests {
			c.mutex.Unlock()
			return nil, ErrRequestLimit
		}
		c.requests++
		c.mutex.Unlock()

		header, status, wait, err := c.request(ctx, address, limit, accept)
		switch {
		case err != nil:
			return nil, err
		case status >= 200 && status < 300:
			return header, nil
		case wait > 0:
			if attempt >= maxAttempts || !c.spend(wait) {
				return nil, reason(core.ReasonRateLimited)
			}
			if err := c.sleep(ctx, wait); err != nil {
				return nil, reason(core.ReasonTimeout)
			}
		case status == http.StatusUnauthorized:
			// The server does not know who is asking: the credential is not one it accepts.
			return nil, reason(core.ReasonCredentialRefused)
		case status == http.StatusForbidden:
			// It knows, and this is not for them. Whether that is one thing or everything is
			// for whoever asked to say.
			return nil, reason(core.ReasonPermissionDenied)
		case status == http.StatusNotFound || status == http.StatusGone:
			return nil, reason(core.ReasonNotFound)
		case (status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout) && !retried:
			retried = true
			if !c.spend(retryWait) || c.sleep(ctx, retryWait) != nil {
				return nil, errFailed
			}
		default:
			return nil, errFailed
		}
	}
}

// request makes one request. It returns the status and, for an answer that asks to wait, for how
// long. The error is one to return as it is.
func (c *Client) request(ctx context.Context, address string, limit int64, accept func(data []byte, more bool) error) (http.Header, int, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, 0, 0, errFailed
	}
	for name, values := range c.headers {
		request.Header[name] = values
	}
	for name, values := range c.credential {
		request.Header[name] = values
	}
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, 0, reason(core.ReasonTimeout)
		}
		return nil, 0, 0, errFailed
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		// What a server says about a failure is not read: it is not needed, and it is text
		// from outside. The one exception is a refusal of a service that says only there that
		// it is asked too often; its source says which answers mean that, and nothing else is
		// made of them.
		wait := c.waitOf(response)
		if wait == 0 && response.StatusCode == http.StatusForbidden && c.throttled != nil {
			if said, err := io.ReadAll(io.LimitReader(response.Body, maxRefusalBytes)); err == nil && c.throttled(said) {
				wait = unstatedWait
			}
		}
		return nil, response.StatusCode, wait, nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, 0, reason(core.ReasonTimeout)
		}
		return nil, 0, 0, errFailed
	}
	more := int64(len(data)) > limit
	if more {
		data = data[:limit]
	}
	if err := accept(data, more); err != nil {
		return nil, 0, 0, err
	}
	return response.Header, response.StatusCode, 0, nil
}

// DateOf is when a server said it answered (its `Date`), as RFC 3339 in UTC to the second:
// the mark of a listing that began with that answer (ADR 0078). Empty when it said nothing that
// can be read.
func DateOf(header http.Header) string {
	if header == nil {
		return ""
	}
	at, err := http.ParseTime(header.Get("Date"))
	if err != nil {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

// IsDate reports whether text is a mark DateOf gives.
func IsDate(text string) bool {
	at, err := time.Parse(time.RFC3339, text)
	return err == nil && at.UTC().Format(time.RFC3339) == text
}

// DateBefore is a mark as a site's search reads a time in the timezone of the account, which a
// token does not say: a day earlier, as `yyyy/MM/dd HH:mm`. What it finds that did not change is
// read and found the same.
func DateBefore(mark string) string {
	at, err := time.Parse(time.RFC3339, mark)
	if err != nil {
		return ""
	}
	return at.UTC().Add(-24 * time.Hour).Format("2006/01/02 15:04")
}
