// Package credentials turns the credentials of one request into how git reads a repository.
//
// A credential never reaches the command line or a file: a token travels as an HTTP header
// in `GIT_CONFIG_*`, scoped to the one repository being read, and a key is the path of one
// already on this server, handed to ssh through `GIT_SSH_COMMAND`.
//
// The transport follows from the credential: a token reads over HTTPS and a key over SSH,
// whichever way the address was written. So a private repository somebody is only a
// collaborator on, which takes no deploy key of theirs, is read with the account's token
// even when its `.gitmodules` line says `git@`.
package credentials

import (
	"net/url"
	"strings"

	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
	"github.com/dooservice/gitd/internal/repo"
)

// Credential opens the repositories whose canonical address starts with Prefix, with a
// token or with the path of a key, whichever it carries. User goes with the token, and
// empty is the one its host expects (see tokenUser).
type Credential struct {
	Prefix string
	Token  string
	User   string
	Key    string
}

// FromProto reads the credentials of a request, each prefix in canonical form.
func FromProto(given []*gitdv1.Credential) []Credential {
	read := make([]Credential, 0, len(given))
	for _, credential := range given {
		read = append(read, Credential{
			Prefix: CanonicalPrefix(credential.GetUrlPrefix()),
			Token:  credential.GetHttpsToken(),
			User:   credential.GetHttpsUser(),
			Key:    credential.GetSshKeyPath(),
		})
	}
	return read
}

// CanonicalPrefix writes a prefix the way a canonical address starts, without a port, so
// that `git@host:acme/`, `ssh://git@host:2222/acme/` and `https://host:3000/acme/` open the
// same repositories.
func CanonicalPrefix(prefix string) string {
	text := strings.ToLower(strings.TrimSpace(prefix))
	if !strings.Contains(text, "://") {
		if _, after, ok := strings.Cut(text, "@"); ok {
			host, path, _ := strings.Cut(after, ":")
			text = "https://" + host + "/" + path
		}
	}
	if parsed, err := url.Parse(text); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "ssh") {
		text = "https://" + parsed.Hostname() + parsed.Path
	}
	return strings.TrimSuffix(strings.TrimSuffix(text, "/"), ".git")
}

func (credential Credential) opens(repository repo.Repo) bool {
	address := repository.HTTPS()
	return credential.Prefix == "" || address == credential.Prefix || strings.HasPrefix(address, credential.Prefix+"/")
}

// tokenUser is the user name a token is sent with to a host that was given none: what
// gitlab.com and bitbucket.org expect for theirs, and GitHub's `x-access-token` anywhere
// else, which Gitea and Forgejo accept as they take any name.
func tokenUser(host string) string {
	switch strings.ToLower(host) {
	case "gitlab.com":
		return "oauth2"
	case "bitbucket.org":
		return "x-token-auth"
	}
	return "x-access-token"
}

// carries says whether the credential has something to read with. A token whose prefix
// names no host carries nothing: it would go to any host a repository's submodules name.
// A key needs no such prefix, as ssh checks every host against the keys it knows.
func (credential Credential) carries() bool {
	return credential.Token != "" && credential.NamesHost() || credential.Key != ""
}

// NamesHost says whether the prefix names a host, as https://host[/path] does: a token
// whose prefix does not would go to any host a repository's submodules name.
func (credential Credential) NamesHost() bool {
	host, _, _ := strings.Cut(strings.TrimPrefix(credential.Prefix, "https://"), "/")
	return strings.HasPrefix(credential.Prefix, "https://") && host != ""
}
