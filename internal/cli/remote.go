package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/sourceconfluence"
	"github.com/toshipon/context-atlas/internal/sourcegdrive"
	"github.com/toshipon/context-atlas/internal/sourcegithub"
	"github.com/toshipon/context-atlas/internal/sourcehttp"
	"github.com/toshipon/context-atlas/internal/sourcejira"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// ---------------------------------------------------------------------------------------------
// Sources that are read over the network
// ---------------------------------------------------------------------------------------------
//
// The configuration of a project says what to read: which repository, which project of a
// tracker. It never says where a credential is sent or where one is found: the configuration is
// a file of the project, and a project can come from someone else. Both come from the
// environment of whoever runs the command, and are read only by a command that was given
// `--allow-network`.

const (
	adapterGitHub     = "github"
	adapterJira       = "jira"
	adapterConfluence = "confluence"
	adapterGDrive     = "gdrive"

	// Where the API of the code host is, when it is not the public one.
	envGitHubURL     = "ATLAS_GITHUB_API_URL"
	defaultGitHubURL = "https://api.github.com"
	// The site of the tracker, as in `https://example.atlassian.net`, and the account and the
	// API token to read it with.
	envJiraURL   = "ATLAS_JIRA_URL"
	envJiraEmail = "ATLAS_JIRA_EMAIL"
	envJiraToken = "ATLAS_JIRA_TOKEN"
	// The site of the wiki, as in `https://example.atlassian.net`, and the account and the API
	// token to read it with. An Atlassian token serves Jira and Confluence alike; it is given to
	// each by its own variables, so that one is never sent where the other was meant to go.
	envConfluenceURL   = "ATLAS_CONFLUENCE_URL"
	envConfluenceEmail = "ATLAS_CONFLUENCE_EMAIL"
	envConfluenceToken = "ATLAS_CONFLUENCE_TOKEN"
	// Where the API of the drive is, when it is not the public one.
	envDriveURL     = "ATLAS_GDRIVE_API_URL"
	defaultDriveURL = "https://www.googleapis.com"

	sourceNotConfigured = "source_not_configured"
)

// Where the token for the code host is looked for, in this order. After these, the command
// line of the host is asked for the one it holds.
var envGitHubTokens = []string{"ATLAS_GITHUB_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"}

// Where the OAuth access token for the drive is looked for, in this order. After these, the
// command line of the cloud is asked for one of its application default credentials. Either
// way the token must carry the scope drive.readonly: export and download need it.
var envDriveTokens = []string{"ATLAS_GDRIVE_TOKEN", "GOOGLE_OAUTH_ACCESS_TOKEN"}

func isRemote(adapter string) bool {
	return adapter == adapterGitHub || adapter == adapterJira || adapter == adapterConfluence || adapter == adapterGDrive
}

// One line of visible characters: what a token or an account name is. Anything else in a
// variable is a mistake, and is not sent anywhere.
func isCredential(value string) bool {
	if len(value) == 0 || len(value) > 4096 {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '!' || value[i] > '~' {
			return false
		}
	}
	return true
}

func (io IO) getenv(name string) string {
	if io.Getenv == nil {
		return ""
	}
	return strings.TrimSpace(io.Getenv(name))
}

func joined(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// remoteSource is a source that is read over the network. It is built when it is first read or
// when a command is about to read it, so that a command that does not use the network takes
// nothing from the environment and starts no program.
type remoteSource struct {
	config sourceConfig
	io     IO
	// What the last run kept of the documents of the project, when a command is making an
	// update. Nil otherwise.
	remembered func() []pipeline.Item

	// For a run of `atlas sync` (ADR 0078): whether it lists with a mark, the listing a run
	// before ended with (nil lists everything), whether a document the last run knew and the
	// source lists no more is kept, and what this run listed and found gone.
	syncing  bool
	since    *core.Listing
	keepGone bool
	listed   *core.Listing
	gone     []string

	once    sync.Once
	adapter core.SourceAdapter
	// Why it cannot be read, in words for whoever runs the command. Names of variables only,
	// never what they hold.
	problem string
}

func (r *remoteSource) AdapterID() string { return r.config.adapter }

func (r *remoteSource) Capabilities() core.SourceCapabilities {
	return core.SourceCapabilities{Network: true}
}

var errNotConfigured = errors.New("the source is not configured")

func (r *remoteSource) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	adapter, problem := r.prepared()
	if problem != "" {
		return errNotConfigured
	}
	lister, can := adapter.(core.Lister)
	if !r.syncing || !can {
		return adapter.Discover(ctx, yield)
	}
	r.listed, r.gone = nil, nil
	seen := map[string]bool{}
	var places []string
	stopped := false
	listing, err := lister.List(ctx, r.since, func(item core.SourceItem) bool {
		if item.Unlisted != "" {
			places = append(places, item.Locator.Path+"/")
		}
		seen[item.Locator.Path] = true
		if !yield(item) {
			stopped = true
		}
		return !stopped
	})
	if err != nil || stopped {
		return err
	}
	r.listed = &listing
	if !r.keepGone || r.remembered == nil {
		return nil
	}
	// A document the last run knew that the source lists no more was deleted, or may not be
	// seen any more: the service answers the same for both. What was made of it is kept, its
	// evidence inaccessible (ADR 0078). A gap is not a document: one that is gone was put right.
	// Of one with a secret nothing was remembered that could be kept.
	for _, item := range r.remembered() {
		path := item.Locator.Path
		if item.Locator.SourceID != r.config.id || seen[path] || item.MediaType == workitem.GapMediaType || item.Withheld {
			continue
		}
		beneath := false
		for _, place := range places {
			beneath = beneath || strings.HasPrefix(path, place)
		}
		if beneath {
			continue
		}
		r.gone = append(r.gone, path)
		if !yield(core.SourceItem{Locator: core.Locator{SourceID: r.config.id, Path: path}, Unlisted: core.ReasonNotFound}) {
			return nil
		}
	}
	return nil
}

func (r *remoteSource) Fetch(ctx context.Context, locator core.Locator, maxBytes int) (core.SourceFetchResult, error) {
	adapter, problem := r.prepared()
	if problem != "" {
		return core.SourceFetchResult{}, errNotConfigured
	}
	return adapter.Fetch(ctx, locator, maxBytes)
}

func (r *remoteSource) prepared() (core.SourceAdapter, string) {
	r.once.Do(func() {
		switch r.config.adapter {
		case adapterGitHub:
			r.adapter, r.problem = r.github()
		case adapterJira:
			r.adapter, r.problem = r.jira()
		case adapterConfluence:
			r.adapter, r.problem = r.confluence()
		default:
			r.adapter, r.problem = r.drive()
		}
	})
	return r.adapter, r.problem
}

// missing names the variables a source needs and that are not set. It reads no value into
// anything and starts no program, so `atlas doctor` can say it; a token that is not in the
// environment may still be in the keychain, which is asked only by a command that reads.
func (r *remoteSource) missing() []string {
	var needed []string
	switch r.config.adapter {
	case adapterJira:
		needed = []string{envJiraURL, envJiraEmail, envJiraToken}
	case adapterConfluence:
		needed = []string{envConfluenceURL, envConfluenceEmail, envConfluenceToken}
	}
	var names []string
	for _, name := range needed {
		if r.io.getenv(name) == "" {
			names = append(names, name)
		}
	}
	return names
}

// isToken reports whether a variable holds a token, which may be kept in the keychain instead.
func isToken(name string) bool {
	return name == envJiraToken || name == envConfluenceToken || name == envGitHubTokens[0] || name == envDriveTokens[0]
}

// keychain asks the keychain of the system for a token kept under the name of its variable
// (ADR 0078): `security` on macOS, `secret-tool` of the Secret Service elsewhere, each with
// fixed arguments and no shell. Empty when there is none, or when no program may be run.
func (r *remoteSource) keychain(variable string) string {
	if r.io.Output == nil {
		return ""
	}
	program, arguments := "secret-tool", []string{"lookup", "service", variable}
	if runtime.GOOS == "darwin" {
		program, arguments = "security", []string{"find-generic-password", "-s", variable, "-w"}
	}
	printed, err := r.io.Output(program, arguments...)
	if value := strings.TrimSpace(printed); err == nil && isCredential(value) {
		return value
	}
	return ""
}

// secret is a token from the environment, else from the keychain. The second result names what
// is wrong with what the environment holds.
func (r *remoteSource) secret(variable string) (string, string) {
	if value := r.io.getenv(variable); value != "" {
		if !isCredential(value) {
			return "", variable + " is set and does not hold a token"
		}
		return value, ""
	}
	return r.keychain(variable), ""
}

// settingsMissing is missing without the tokens, which may come from the keychain.
func (r *remoteSource) settingsMissing() []string {
	var names []string
	for _, name := range r.missing() {
		if !isToken(name) {
			names = append(names, name)
		}
	}
	return names
}

func (r *remoteSource) client(address, variable string, headers http.Header, authorization string, throttled func([]byte) bool) (*sourcehttp.Client, string) {
	client, err := sourcehttp.New(sourcehttp.Options{
		BaseURL:   address,
		Headers:   headers,
		Authorize: func() (http.Header, error) { return http.Header{"Authorization": {authorization}}, nil },
		Throttled: throttled,
	})
	if err != nil {
		// The address is not repeated: an address can hold a credential.
		return nil, variable + " must be an https address, or an http address on this machine, without a user, a query or a fragment"
	}
	return client, ""
}

func (r *remoteSource) github() (core.SourceAdapter, string) {
	address := r.io.getenv(envGitHubURL)
	if address == "" {
		address = defaultGitHubURL
	}
	token := ""
	for _, name := range envGitHubTokens {
		if value := r.io.getenv(name); value != "" {
			if !isCredential(value) {
				return nil, name + " is set and does not hold a token"
			}
			token = value
			break
		}
	}
	if token == "" {
		token = r.keychain(envGitHubTokens[0])
	}
	if token == "" && r.io.Output != nil {
		// The command line of the host knows the token it was signed in with. It is asked with
		// fixed arguments and no shell, for the host the API is on.
		arguments := []string{"auth", "token"}
		if parsed, err := url.Parse(address); err == nil && parsed.Host != "" && address != defaultGitHubURL {
			arguments = append(arguments, "--hostname", parsed.Host)
		}
		if printed, err := r.io.Output("gh", arguments...); err == nil && isCredential(strings.TrimSpace(printed)) {
			token = strings.TrimSpace(printed)
		}
	}
	if token == "" {
		return nil, "it needs a token: set " + strings.Join(envGitHubTokens[:2], ", ") + " or " + envGitHubTokens[2] + ", keep one in the keychain as " + envGitHubTokens[0] + ", or sign in with the command line of the host (gh auth login)"
	}
	client, problem := r.client(address, envGitHubURL, http.Header{
		"Accept":               {"application/vnd.github+json"},
		"X-GitHub-Api-Version": {"2022-11-28"},
		"User-Agent":           {"context-atlas"},
	}, "Bearer "+token, nil)
	if problem != "" {
		return nil, problem
	}
	adapter, err := sourcegithub.New(sourcegithub.Options{
		SourceID: r.config.id, Repository: r.config.repository, Client: client,
		// What the last run listed of this source, so that an update need not ask for what
		// cannot have changed.
		Remembered: func() []sourcegithub.Remembered {
			var kept []sourcegithub.Remembered
			if r.remembered != nil {
				for _, item := range r.remembered() {
					if item.Locator.SourceID == r.config.id {
						kept = append(kept, sourcegithub.Remembered{Path: item.Locator.Path, SizeBytes: item.SizeBytes, ContentHash: item.ContentHash})
					}
				}
			}
			return kept
		},
	})
	if err != nil {
		return nil, "its repository is not given as owner/name"
	}
	return adapter, ""
}

func (r *remoteSource) jira() (core.SourceAdapter, string) {
	if names := r.settingsMissing(); len(names) > 0 {
		return nil, "it needs " + joined(r.missing()) + " in the environment"
	}
	email := r.io.getenv(envJiraEmail)
	if !isCredential(email) || strings.Contains(email, ":") {
		return nil, envJiraEmail + " is set and does not hold the name of an account"
	}
	token, problem := r.secret(envJiraToken)
	if problem != "" {
		return nil, problem
	}
	if token == "" {
		return nil, "it needs " + envJiraToken + " in the environment or in the keychain"
	}
	client, problem := r.client(r.io.getenv(envJiraURL), envJiraURL, http.Header{"Accept": {"application/json"}, "User-Agent": {"context-atlas"}},
		"Basic "+base64.StdEncoding.EncodeToString([]byte(email+":"+token)), nil)
	if problem != "" {
		return nil, problem
	}
	adapter, err := sourcejira.New(sourcejira.Options{SourceID: r.config.id, Project: r.config.project, Client: client})
	if err != nil {
		return nil, "its project is not given by its key"
	}
	return adapter, ""
}

// basic reads the account and the token of an Atlassian site, or says what is wrong with them.
func (r *remoteSource) basic(emailVariable, tokenVariable string) (string, string) {
	email := r.io.getenv(emailVariable)
	if !isCredential(email) || strings.Contains(email, ":") {
		return "", emailVariable + " is set and does not hold the name of an account"
	}
	token, problem := r.secret(tokenVariable)
	if problem != "" {
		return "", problem
	}
	if token == "" {
		return "", "it needs " + tokenVariable + " in the environment or in the keychain"
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token)), ""
}

func (r *remoteSource) confluence() (core.SourceAdapter, string) {
	if names := r.settingsMissing(); len(names) > 0 {
		return nil, "it needs " + joined(r.missing()) + " in the environment"
	}
	authorization, problem := r.basic(envConfluenceEmail, envConfluenceToken)
	if problem != "" {
		return nil, problem
	}
	address := r.io.getenv(envConfluenceURL)
	client, problem := r.client(address, envConfluenceURL, http.Header{"Accept": {"application/json"}, "User-Agent": {"context-atlas"}}, authorization, nil)
	if problem != "" {
		return nil, problem
	}
	// A link to an address on the site that has the shape of a page's is read as a link to it.
	host := ""
	if parsed, err := url.Parse(address); err == nil {
		host = parsed.Host
	}
	adapter, err := sourceconfluence.New(sourceconfluence.Options{SourceID: r.config.id, Space: r.config.space, Client: client, Host: host})
	if err != nil {
		return nil, "its space is not given by its key"
	}
	return adapter, ""
}

func (r *remoteSource) drive() (core.SourceAdapter, string) {
	address := r.io.getenv(envDriveURL)
	if address == "" {
		address = defaultDriveURL
	}
	token := ""
	for _, name := range envDriveTokens {
		if value := r.io.getenv(name); value != "" {
			if !isCredential(value) {
				return nil, name + " is set and does not hold a token"
			}
			token = value
			break
		}
	}
	if token == "" {
		token = r.keychain(envDriveTokens[0])
	}
	if token == "" && r.io.Output != nil {
		// The command line of the cloud gives a token of the application default credentials.
		// It is asked with fixed arguments and no shell.
		if printed, err := r.io.Output("gcloud", "auth", "application-default", "print-access-token"); err == nil && isCredential(strings.TrimSpace(printed)) {
			token = strings.TrimSpace(printed)
		}
	}
	if token == "" {
		return nil, "it needs an OAuth access token with the scope drive.readonly: set " + joined(envDriveTokens) +
			", keep one in the keychain as " + envDriveTokens[0] + ", or sign in with application default credentials (gcloud auth application-default login --scopes=https://www.googleapis.com/auth/drive.readonly)"
	}
	client, problem := r.client(address, envDriveURL, http.Header{"Accept": {"application/json"}, "User-Agent": {"context-atlas"}}, "Bearer "+token, sourcegdrive.Throttled)
	if problem != "" {
		return nil, problem
	}
	adapter, err := sourcegdrive.New(sourcegdrive.Options{
		SourceID: r.config.id, Folder: r.config.folder, Client: client, Dated: r.config.kind == kindMinutes,
		// What the last run listed of this source, so that an update need not ask for a file
		// that is tagged as it was.
		Remembered: func() []sourcegdrive.Remembered {
			var kept []sourcegdrive.Remembered
			if r.remembered != nil {
				for _, item := range r.remembered() {
					if item.Locator.SourceID == r.config.id {
						kept = append(kept, sourcegdrive.Remembered{Path: item.Locator.Path, SizeBytes: item.SizeBytes, ContentTag: item.ContentTag, ContentHash: item.ContentHash})
					}
				}
			}
			return kept
		},
	})
	if err != nil {
		return nil, "its folder is not given by its ID"
	}
	return adapter, ""
}

// credentialRefused says of one source that it refused the credential: what that means and what
// to do about it, in the names of variables and never in what they hold. What the source said
// is not repeated.
func credentialRefused(id, adapter string) string {
	switch adapter {
	case adapterGitHub:
		return id + " refused the credential: the token is not valid (any more), or it may not read this repository " +
			"(the host answers the same for a repository that is not there: check `repository` of the source). " +
			"Give a token that may, in " + strings.Join(envGitHubTokens[:2], ", ") + " or " + envGitHubTokens[2] + ", or sign in again with the command line of the host (gh auth login)."
	case adapterJira:
		return id + " refused the credential: the token is not valid (any more), or the account may not read this project. " +
			"Check " + envJiraEmail + " and " + envJiraToken + ", and that " + envJiraURL + " is the site the project is on."
	case adapterConfluence:
		return id + " refused the credential: the token is not valid (any more), or the account may not read this space " +
			"(the site answers the same for a space that is not there: check `space` of the source). " +
			"Check " + envConfluenceEmail + " and " + envConfluenceToken + ", and that " + envConfluenceURL + " is the site the space is on."
	case adapterGDrive:
		return id + " refused the credential: the token is not valid (any more), it lacks the scope drive.readonly, or the account may not read this folder " +
			"(the drive answers the same for a folder that is not there: check `folder` of the source). " +
			"Give a token that may, in " + joined(envDriveTokens) + ", or sign in again with application default credentials."
	}
	return id + " refused the credential it is read with."
}

// couldNotBeRead says of one source that it could not be read to the end, by the reason code its
// adapter gave: what that means for this kind of source, and what to do. Nothing a service or
// the system said is repeated, and no path of the machine.
func couldNotBeRead(id, adapter, reason string) string {
	said := id + " could not be read to the end (" + reason + "): "
	remote := isRemote(adapter)
	switch {
	case reason == core.ReasonRateLimited:
		return said + "the service said to wait longer than one run waits. Run the command again later."
	case reason == core.ReasonTimeout:
		return said + "it did not answer in time. Run the command again; if it stays so, check the connection."
	case reason == core.ReasonNotFound && adapter == adapterJira:
		return said + "nothing answers there as the service does. Check that " + envJiraURL + " is the address of the site."
	case reason == core.ReasonNotFound && adapter == adapterConfluence:
		return said + "nothing answers there as the service does. Check that " + envConfluenceURL + " is the address of the site."
	case reason == core.ReasonNotFound && adapter == adapterGDrive:
		return said + "what `folder` of the source names is not a folder, or it is in the bin. Check `folder` in " + configFile + "."
	case reason == core.ReasonNotFound:
		return said + "its root is not there. Check `root` of the source in " + configFile + "."
	case reason == core.ReasonPermissionDenied && !remote:
		return said + "its root may not be read by the user who runs the command."
	case remote:
		return said + "the service failed, or answered with something that could not be read. Run the command again later."
	case adapter == adapterGit:
		return said + "git could not list it. Is its root a Git working tree? `atlas doctor` says more."
	}
	return said + "it could not be listed. `atlas doctor` says more."
}

// Only so many documents are named in a message.
const maxNamedDocuments = 5

// couldNotBeKept says of one source which documents could be neither read nor kept as they were.
func couldNotBeKept(id string, lost []pipeline.LostDocument) string {
	named := make([]string, 0, maxNamedDocuments)
	for _, document := range lost[:min(len(lost), maxNamedDocuments)] {
		// A path can hold a secret, and is shown here as it would be in a report.
		path, _ := pipeline.RedactIdentifier(document.Path)
		named = append(named, path+" could not be read ("+document.Reason+")")
	}
	said := id + ": " + strings.Join(named, ", ")
	if more := len(lost) - len(named); more > 0 {
		said += ", and " + number(more) + " more"
	}
	return said + ". The index holds records of what is named, and nothing was remembered that they could be kept from, " +
		"so an index built now would lose them. Make it readable and run the command again; " +
		"to build an index without it, remove " + indexFile + " first."
}

// notAskedNotKept says why sources that were not asked end the run: what the index holds of them
// could not be kept.
func notAskedNotKept(ids []string) string {
	subject, verb, them := ids[0], " was", " it"
	if len(ids) > 1 {
		subject, verb, them = strings.Join(ids, ", "), " were", " them"
	}
	return subject + verb + " not asked (no --allow-network). The index holds records of" + them + ", and nothing was remembered " +
		"that they could be kept from, so an index built now would lose them. Run atlas index --allow-network; " +
		"to build an index without" + them + ", remove " + indexFile + " first."
}

// sourcesFailed is the failure of a command that could not read its sources: which source, why,
// and what to do, and what that means for what the command was to do.
func (p *project) sourcesFailed(code string, report *pipeline.Report, consequence string) *core.Failure {
	adapters := map[string]string{}
	for _, source := range p.config.sources {
		adapters[source.id] = source.adapter
	}
	var said, notAsked []string
	for _, source := range report.Sources {
		switch {
		case source.Failed == core.ReasonCredentialRefused:
			said = append(said, credentialRefused(source.SourceID, adapters[source.SourceID]))
		case source.Failed != "":
			said = append(said, couldNotBeRead(source.SourceID, adapters[source.SourceID], source.Failed))
		case len(source.Lost) > 0 && source.Lost[0].Reason == core.ReasonNetworkNotAuthorized:
			notAsked = append(notAsked, source.SourceID)
		case len(source.Lost) > 0:
			said = append(said, couldNotBeKept(source.SourceID, source.Lost))
		}
	}
	if len(notAsked) > 0 {
		said = append(said, notAskedNotKept(notAsked))
	}
	if len(said) == 0 {
		said = append(said, "A source could not be read to the end.")
	}
	return fail(code, strings.Join(said, " ")+" "+consequence)
}

// readyForNetwork says, before anything is read, which remote source cannot be read and what
// it needs. A command that was allowed the network calls it; no other command does.
func (p *project) readyForNetwork() *core.Failure {
	var problems []string
	for _, remote := range p.remotes {
		if _, problem := remote.prepared(); problem != "" {
			if strings.HasPrefix(problem, "it needs ") {
				problems = append(problems, remote.config.id+" needs "+strings.TrimPrefix(problem, "it needs ")+".")
			} else {
				problems = append(problems, remote.config.id+": "+problem+".")
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fail(sourceNotConfigured, strings.Join(problems, " ")+" Nothing was read.")
}
