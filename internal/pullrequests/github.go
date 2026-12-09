package pullrequests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What every call to GitHub's API sends and is bounded by.
const (
	apiVersion     = "2022-11-28"
	apiTimeout     = 30 * time.Second
	maxAnswerBytes = 1 << 20
)

// GitHubAPI is where github.com's REST API is.
const GitHubAPI = "https://api.github.com"

// API calls GitHub's REST API at one address: GitHubAPI, or another in a test. A redirect is
// never followed, so a token is sent only where it was meant for.
type API struct {
	base      string
	userAgent string
	client    *http.Client
}

// APIError is an answer GitHub gave other than success: its status and its message.
type APIError struct {
	Status  int
	Message string
}

func (failure *APIError) Error() string {
	return fmt.Sprintf("GitHub answered %d: %s", failure.Status, failure.Message)
}

// NewAPI returns the API at base, calling as userAgent (gitd and its version).
func NewAPI(base, userAgent string) *API {
	return &API{base: base, userAgent: userAgent, client: &http.Client{
		Timeout: apiTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// failureMessage is what GitHub said of a failure: its message, and the message or field
// and code of each error it lists, as a validation failure says what was invalid only there.
func failureMessage(status int, data []byte) string {
	var said struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
			Field   string `json:"field"`
			Code    string `json:"code"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(data, &said)
	message := said.Message
	if message == "" {
		message = http.StatusText(status)
	}
	var details []string
	for _, listed := range said.Errors {
		switch {
		case listed.Message != "":
			details = append(details, listed.Message)
		case listed.Field != "":
			details = append(details, listed.Field+" "+listed.Code)
		}
	}
	if len(details) > 0 {
		message += ": " + strings.Join(details, "; ")
	}
	return message
}

// call sends a request with an Authorization header (empty for none) and, when given, a
// JSON body, and reads the JSON answer into answer.
func (api *API) call(ctx context.Context, method, path, authorization string, body, answer any) error {
	var sent io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, api.base+path, sent)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", apiVersion)
	request.Header.Set("User-Agent", api.userAgent)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := api.client.Do(request)
	if err != nil {
		return fmt.Errorf("calling GitHub: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	if err != nil {
		return fmt.Errorf("reading GitHub's answer: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return &APIError{Status: response.StatusCode, Message: failureMessage(response.StatusCode, data)}
	}
	if answer == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, answer); err != nil {
		return fmt.Errorf("reading GitHub's answer: %w", err)
	}
	return nil
}

// PullRequest is a pull request to open: from Head into Base.
type PullRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Head  string `json:"head"`
	Base  string `json:"base"`
	Draft bool   `json:"draft"`
}

// Edit is what editing a pull request writes over: its title and body.
type Edit struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Opened is a pull request GitHub opened.
type Opened struct {
	URL    string `json:"html_url"`
	Number int64  `json:"number"`
}

// Repository is a repository on GitHub by its owner and name, and the token that reaches it.
type Repository struct {
	Owner string
	Name  string
	Token string
}

func (repository Repository) path() string {
	return "/repos/" + url.PathEscape(repository.Owner) + "/" + url.PathEscape(repository.Name)
}

func (repository Repository) authorization() string {
	return "Bearer " + repository.Token
}

// DefaultBranch is the branch a repository's pull requests merge into unless they say.
func (api *API) DefaultBranch(ctx context.Context, repository Repository) (string, error) {
	var answer struct {
		DefaultBranch string `json:"default_branch"`
	}
	err := api.call(ctx, http.MethodGet, repository.path(), repository.authorization(), nil, &answer)
	return answer.DefaultBranch, err
}

// Open opens a pull request.
func (api *API) Open(ctx context.Context, repository Repository, request PullRequest) (Opened, error) {
	var opened Opened
	err := api.call(ctx, http.MethodPost, repository.path()+"/pulls", repository.authorization(), request, &opened)
	return opened, err
}

// AskToReview asks people to review a pull request.
func (api *API) AskToReview(ctx context.Context, repository Repository, number int64, reviewers []string) error {
	path := fmt.Sprintf("%s/pulls/%d/requested_reviewers", repository.path(), number)
	return api.call(ctx, http.MethodPost, path, repository.authorization(), map[string][]string{"reviewers": reviewers}, nil)
}

// Label adds labels to a pull request.
func (api *API) Label(ctx context.Context, repository Repository, number int64, labels []string) error {
	path := fmt.Sprintf("%s/issues/%d/labels", repository.path(), number)
	return api.call(ctx, http.MethodPost, path, repository.authorization(), map[string][]string{"labels": labels}, nil)
}

// OpenFrom is the pull request open from a branch of the repository itself, and false when
// none is.
func (api *API) OpenFrom(ctx context.Context, repository Repository, branch string) (Opened, bool, error) {
	var listed []Opened
	query := url.Values{"head": {repository.Owner + ":" + branch}, "state": {"open"}}
	err := api.call(ctx, http.MethodGet, repository.path()+"/pulls?"+query.Encode(), repository.authorization(), nil, &listed)
	if err != nil || len(listed) == 0 {
		return Opened{}, false, err
	}
	return listed[0], true, nil
}

// Edit writes a pull request's title and body over what they were.
func (api *API) Edit(ctx context.Context, repository Repository, number int64, edit Edit) error {
	path := fmt.Sprintf("%s/pulls/%d", repository.path(), number)
	return api.call(ctx, http.MethodPatch, path, repository.authorization(), edit, nil)
}
