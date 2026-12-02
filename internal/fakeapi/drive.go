package fakeapi

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The media types Drive gives to what is not a file with content of its own.
const (
	DriveFolder       = "application/vnd.google-apps.folder"
	DriveDocument     = "application/vnd.google-apps.document"
	DriveSpreadsheet  = "application/vnd.google-apps.spreadsheet"
	DrivePresentation = "application/vnd.google-apps.presentation"
	DriveShortcut     = "application/vnd.google-apps.shortcut"
)

// DriveFile is a file or a folder.
type DriveFile struct {
	ID       string
	Name     string
	MimeType string
	// The ID of the folder it is in. Empty for what is at the top.
	Parent string
	// When it was last changed, and the number Drive counts its changes with.
	Modified string
	Version  int
	// What a download or an export of it gives.
	Content string
	Trashed bool
	// The account may see the file and may not download it.
	CannotDownload bool
	// For a shortcut: the file it leads to.
	ShortcutTo string
	// The account may no longer see it: it is answered as a file that is not there.
	Hidden bool
}

// Drive is a made-up Google Drive behind the part of the REST API (version 3) that the source
// reads.
type Drive struct {
	// The token a request must carry.
	Token string
	Files []DriveFile
	// How many files a page of a list holds at most. Zero means what was asked for.
	PageSize int
	// Lets a test answer a request before the fake does. It returns true when it has.
	Intercept func(w http.ResponseWriter, r *http.Request) bool

	mutex    sync.Mutex
	requests []string
	// The IDs of the files that changed, in the order they did: what the changes API reads.
	changed []string
}

// Changed says that files changed, were removed or were hidden: the changes API names them from
// now on, in this order, as they are when it is asked.
func (d *Drive) Changed(ids ...string) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.changed = append(d.changed, ids...)
}

// Requests returns what was asked so far, as `GET /path?query`.
func (d *Drive) Requests() []string {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return append([]string{}, d.requests...)
}

// Count returns how many requests were made whose address holds the text.
func (d *Drive) Count(part string) int {
	count := 0
	for _, request := range d.Requests() {
		if strings.Contains(request, part) {
			count++
		}
	}
	return count
}

// What an export of each kind of document may be asked as.
var driveExports = map[string]string{
	DriveDocument:     "text/markdown",
	DriveSpreadsheet:  "text/csv",
	DrivePresentation: "text/plain",
}

func driveError(w http.ResponseWriter, status int, reason, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"code": status, "message": message, "errors": []any{map[string]any{"domain": "global", "reason": reason, "message": message}},
	}})
}

func (d *Drive) fileJSON(file DriveFile) map[string]any {
	out := map[string]any{
		"kind": "drive#file", "id": file.ID, "name": file.Name, "mimeType": file.MimeType, "modifiedTime": file.Modified,
		"version": strconv.Itoa(file.Version), "trashed": file.Trashed,
		"capabilities": map[string]any{"canDownload": !file.CannotDownload, "canEdit": true},
		// What the source must never copy, and never asks for: who a file belongs to.
		"owners":            []any{map[string]any{"displayName": "Someone Synthetic", "emailAddress": "someone@example.invalid"}},
		"lastModifyingUser": map[string]any{"displayName": "Someone Synthetic", "emailAddress": "someone@example.invalid"},
		"webViewLink":       "https://elsewhere.example.invalid/d/" + file.ID,
	}
	if file.Parent != "" {
		out["parents"] = []any{file.Parent}
	}
	if _, native := driveExports[file.MimeType]; !native && file.MimeType != DriveFolder && file.MimeType != DriveShortcut {
		out["size"] = strconv.Itoa(len(file.Content))
		out["md5Checksum"] = "md5-of-" + strconv.Itoa(len(file.Content)) + "-" + strconv.Itoa(file.Version)
	}
	if file.MimeType == DriveShortcut {
		out["shortcutDetails"] = map[string]any{"targetId": file.ShortcutTo, "targetMimeType": DriveDocument}
	}
	return out
}

// parentOf reads the folder a query names: `'<id>' in parents and trashed = false`.
func parentOf(query string) (string, bool) {
	rest, found := strings.CutPrefix(query, "'")
	if !found {
		return "", false
	}
	id, rest, found := strings.Cut(rest, "'")
	return id, found && rest == " in parents and trashed = false"
}

// ServeHTTP answers the requests the source makes, and nothing else.
func (d *Drive) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mutex.Lock()
	asked := r.Method + " " + r.URL.Path
	if r.URL.RawQuery != "" {
		asked += "?" + r.URL.RawQuery
	}
	d.requests = append(d.requests, asked)
	d.mutex.Unlock()

	if d.Intercept != nil && d.Intercept(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		driveError(w, http.StatusMethodNotAllowed, "methodNotAllowed", "this fake only reads")
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+d.Token {
		driveError(w, http.StatusUnauthorized, "authError", "Invalid Credentials")
		return
	}
	rest, found := strings.CutPrefix(r.URL.Path, "/drive/v3/")
	if !found {
		driveError(w, http.StatusNotFound, "notFound", "Not Found")
		return
	}
	var files []DriveFile
	for _, file := range d.Files {
		if !file.Hidden {
			files = append(files, file)
		}
	}
	sort.Slice(files, func(a, b int) bool { return files[a].ID < files[b].ID })
	byID := func(id string) (DriveFile, bool) {
		for _, file := range files {
			if file.ID == id {
				return file, true
			}
		}
		return DriveFile{}, false
	}
	query := r.URL.Query()
	segments := strings.Split(rest, "/")
	// What is in a shared drive is only found by a request that says it knows of them.
	if query.Get("supportsAllDrives") != "true" {
		driveError(w, http.StatusNotFound, "notFound", "File not found")
		return
	}

	switch {
	case rest == "changes/startPageToken":
		d.mutex.Lock()
		at := len(d.changed)
		d.mutex.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"kind": "drive#startPageToken", "startPageToken": "c" + strconv.Itoa(at)})
	case rest == "changes":
		d.mutex.Lock()
		changed := append([]string{}, d.changed...)
		d.mutex.Unlock()
		start, err := strconv.Atoi(strings.TrimPrefix(query.Get("pageToken"), "c"))
		if !strings.HasPrefix(query.Get("pageToken"), "c") || err != nil || start < 0 || start > len(changed) {
			driveError(w, http.StatusBadRequest, "invalid", "Invalid Value")
			return
		}
		size, _ := strconv.Atoi(query.Get("pageSize"))
		if size <= 0 {
			size = 100
		}
		end := min(start+size, len(changed))
		listed := []any{}
		for _, id := range changed[start:end] {
			change := map[string]any{"kind": "drive#change", "changeType": "file", "fileId": id}
			if file, found := byID(id); found {
				change["removed"], change["file"] = false, d.fileJSON(file)
			} else {
				change["removed"] = true
			}
			listed = append(listed, change)
		}
		answer := map[string]any{"kind": "drive#changeList", "changes": listed}
		if end < len(changed) {
			answer["nextPageToken"] = "c" + strconv.Itoa(end)
		} else {
			answer["newStartPageToken"] = "c" + strconv.Itoa(len(changed))
		}
		writeJSON(w, http.StatusOK, answer)
	case rest == "files":
		parent, ok := parentOf(query.Get("q"))
		if !ok || query.Get("includeItemsFromAllDrives") != "true" {
			driveError(w, http.StatusBadRequest, "invalid", "Invalid Value")
			return
		}
		var matching []DriveFile
		for _, file := range files {
			if file.Parent == parent && !file.Trashed {
				matching = append(matching, file)
			}
		}
		size, _ := strconv.Atoi(query.Get("pageSize"))
		if size <= 0 {
			size = 100
		}
		size = min(size, 1000)
		if d.PageSize > 0 {
			size = min(size, d.PageSize)
		}
		start, _ := strconv.Atoi(strings.TrimPrefix(query.Get("pageToken"), "at-"))
		start = min(max(start, 0), len(matching))
		end := min(start+size, len(matching))
		found := []any{}
		for _, file := range matching[start:end] {
			found = append(found, d.fileJSON(file))
		}
		answer := map[string]any{"kind": "drive#fileList", "incompleteSearch": false, "files": found}
		if end < len(matching) {
			answer["nextPageToken"] = "at-" + strconv.Itoa(end)
		}
		writeJSON(w, http.StatusOK, answer)
	case len(segments) == 2 && segments[0] == "files":
		file, found := byID(segments[1])
		if !found {
			driveError(w, http.StatusNotFound, "notFound", "File not found: "+segments[1])
			return
		}
		if query.Get("alt") != "media" {
			writeJSON(w, http.StatusOK, d.fileJSON(file))
			return
		}
		_, native := driveExports[file.MimeType]
		switch {
		case native || file.MimeType == DriveFolder || file.MimeType == DriveShortcut:
			driveError(w, http.StatusForbidden, "fileNotDownloadable", "Only files with binary content can be downloaded.")
		case file.CannotDownload:
			driveError(w, http.StatusForbidden, "cannotDownloadFile", "This file cannot be downloaded by the user.")
		default:
			w.Header().Set("Content-Type", file.MimeType)
			_, _ = w.Write([]byte(file.Content))
		}
	case len(segments) == 3 && segments[0] == "files" && segments[2] == "export":
		file, found := byID(segments[1])
		switch wanted, native := driveExports[file.MimeType]; {
		case !found:
			driveError(w, http.StatusNotFound, "notFound", "File not found: "+segments[1])
		case !native || query.Get("mimeType") != wanted:
			driveError(w, http.StatusBadRequest, "badRequest", "Export only supports Docs Editors files.")
		case file.CannotDownload:
			driveError(w, http.StatusForbidden, "cannotDownloadFile", "This file cannot be downloaded by the user.")
		default:
			w.Header().Set("Content-Type", wanted)
			_, _ = w.Write([]byte(file.Content))
		}
	default:
		driveError(w, http.StatusNotFound, "notFound", "Not Found")
	}
}
