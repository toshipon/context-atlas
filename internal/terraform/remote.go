package terraform

import "strings"

// RemoteSource is where a module call written `git::<repository>//<path>?ref=<ref>` fetches its
// module from: the repository, the directory in it and the version it is fixed at. A source
// that is not fetched with `git::` is none.
type RemoteSource struct {
	Repository, Path, Ref string
}

// RemoteSourceOf reads the source of a module call as written.
func RemoteSourceOf(source string) (RemoteSource, bool) {
	rest, found := strings.CutPrefix(source, "git::")
	if !found || rest == "" {
		return RemoteSource{}, false
	}
	var out RemoteSource
	if before, query, cut := strings.Cut(rest, "?"); cut {
		rest = before
		for _, pair := range strings.Split(query, "&") {
			if ref, isRef := strings.CutPrefix(pair, "ref="); isRef {
				out.Ref = ref
			}
		}
	}
	// The path in the repository follows `//`, past the `//` of a scheme such as `https://`.
	scheme := 0
	if at := strings.Index(rest, "://"); at >= 0 {
		scheme = at + 3
	}
	out.Repository = rest
	if at := strings.Index(rest[scheme:], "//"); at >= 0 {
		out.Repository, out.Path = rest[:scheme+at], strings.Trim(rest[scheme+at+2:], "/")
	}
	return out, true
}
