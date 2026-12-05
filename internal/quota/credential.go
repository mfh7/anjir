package quota

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// maxCredentialFile is the largest credential file Lookup reads.
const maxCredentialFile = 1 << 20

// Sentinel errors of a credential lookup: a missing source, an expired login,
// an API key with no plan quota, and a provider with no reader yet.
var (
	ErrNoKey        = errors.New("no credential")
	ErrLoginExpired = errors.New("login expired")
	ErrAPIKey       = errors.New("api key, no plan quota")
	ErrNoReader     = errors.New("no quota reader")
)

// Credential is one resolved credential source of a provider and harness.
// Account is the harness, or the harness and a name ("<harness>:<name>") when
// one harness carries several logins. Token is empty when the login lives in
// ConfigDir and is read later. AccountID is the account the usage request
// names, empty when the source has none.
type Credential struct {
	Provider  string
	Harness   string
	Account   string
	AccountID string
	Token     string
	ConfigDir string
	Expires   time.Time
}

// Builtins holds the built-in credential sources per provider and harness.
type Builtins map[string]map[string]CredentialSource

// errText is an error with an exact message that errors.Is still matches to a
// sentinel and to the cause it was built from. It keeps the message free of a
// repeated sentinel text such as "no credential".
type errText struct {
	msg      string
	sentinel error
	cause    error
}

func (e errText) Error() string { return e.msg }

func (e errText) Unwrap() []error {
	if e.cause == nil {
		return []error{e.sentinel}
	}
	return []error{e.sentinel, e.cause}
}

// errf builds an errText. cause may be nil.
func errf(sentinel, cause error, format string, args ...any) error {
	return errText{msg: fmt.Sprintf(format, args...), sentinel: sentinel, cause: cause}
}

// Lookup resolves the credential of exactly one (provider, harness) pair. The
// quota.toml table for that pair wins whole, else the built-in source for it is
// used; another harness's login is never taken, so no error text holds a token.
func (s Settings) Lookup(provider, harness string, builtin Builtins, getenv func(string) string, now time.Time) ([]Credential, error) {
	src, ok := s.Credentials[provider][harness]
	if !ok {
		src, ok = builtin[provider][harness]
	}
	if !ok {
		return nil, errf(ErrNoKey, nil, "%s via %s: no credential: add [credential.%s.%s] to ~/.anjir2/quota.toml", provider, harness, provider, harness)
	}
	return src.resolve(provider, harness, getenv, now)
}

// resolve turns one source into its credentials, or the error that says why it
// has no usable value.
func (src CredentialSource) resolve(provider, harness string, getenv func(string) string, now time.Time) ([]Credential, error) {
	unusable := errf(ErrNoKey, nil, "%s via %s: [credential.%s.%s] has no usable value: it takes file and token, key_file, env or config_dirs", provider, harness, provider, harness)

	fileSet := src.File != ""
	tokenSet := src.Token != ""
	keySet := src.KeyFile != ""
	envSet := src.Env != ""
	dirsSet := len(src.ConfigDirs) > 0
	// type and account_id shape a file read; any other kind refuses them.
	if (src.TypeAt != "" || src.AccountIDAt != "") && !(fileSet && tokenSet && !keySet && !envSet && !dirsSet) {
		return nil, errf(ErrNoKey, nil, "%s via %s: [credential.%s.%s] takes type and account_id only with file and token", provider, harness, provider, harness)
	}
	switch {
	case fileSet && tokenSet && !keySet && !envSet && !dirsSet:
		return src.fromFile(provider, harness, getenv, now)
	case keySet && !fileSet && !tokenSet && !envSet && !dirsSet:
		return src.fromKeyFile(provider, harness)
	case envSet && !fileSet && !tokenSet && !keySet && !dirsSet:
		return src.fromEnv(provider, harness, getenv)
	case dirsSet && !fileSet && !tokenSet && !keySet && !envSet:
		if provider != "anthropic" {
			return nil, unusable
		}
		return src.fromConfigDirs(provider, harness), nil
	}
	return nil, unusable
}

// fromFile reads a JSON file and takes the token and the optional expiry from
// the dotted paths of the source. With src.TypeAt a credential of another kind
// is refused before the token is read, and with src.AccountIDAt its account id
// travels with the credential. With src.PiKey the token is resolved the way pi
// resolves a models.json apiKey. It never refreshes and never writes.
func (src CredentialSource) fromFile(provider, harness string, getenv func(string) string, now time.Time) ([]Credential, error) {
	prefix := fmt.Sprintf("%s via %s", provider, harness)
	data, err := readCredentialFile(src.File, prefix)
	if err != nil {
		return nil, err
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, errf(ErrNoKey, err, "%s: parse %s: %v", prefix, src.File, err)
	}
	if err := src.checkType(doc, prefix); err != nil {
		return nil, err
	}
	v, ok := jsonPath(doc, src.Token)
	token, _ := v.(string)
	if !ok || token == "" {
		return nil, errf(ErrNoKey, nil, "%s: no token at %s in %s", prefix, src.Token, src.File)
	}
	if src.PiKey {
		if token, err = src.piKey(token, provider, harness, getenv); err != nil {
			return nil, err
		}
	}
	cred := Credential{Provider: provider, Harness: harness, Account: harness, Token: token}
	if src.AccountIDAt != "" {
		if id, ok := jsonPath(doc, src.AccountIDAt); ok {
			if text, isText := id.(string); isText {
				cred.AccountID = strings.TrimSpace(text)
			}
		}
	}
	if src.Expires == "" {
		return []Credential{cred}, nil
	}
	v, ok = jsonPath(doc, src.Expires)
	if !ok {
		return []Credential{cred}, nil
	}
	expires, ok := jsonTime(v)
	if !ok {
		return nil, errf(ErrNoKey, nil, "%s: expires at %s in %s is not a time", prefix, src.Expires, src.File)
	}
	if !expires.After(now) {
		return nil, errf(ErrLoginExpired, nil, "%s: login expired; run %s once", prefix, harness)
	}
	cred.Expires = expires
	return []Credential{cred}, nil
}

// checkType reads the credential type at src.TypeAt. A source without that
// path takes every kind. Only "oauth" carries a plan quota: an API key has
// none, and any other kind, a non-string value included, is not a login
// anjir2 reads. The error text names the path, never the value.
func (src CredentialSource) checkType(doc any, prefix string) error {
	if src.TypeAt == "" {
		return nil
	}
	v, ok := jsonPath(doc, src.TypeAt)
	if !ok {
		return nil
	}
	kind, _ := v.(string)
	switch kind {
	case "oauth":
		return nil
	case "api_key":
		return errf(ErrAPIKey, nil, "%s: api key, no plan quota", prefix)
	}
	return errf(ErrNoKey, nil, "%s: %s in %s is not oauth", prefix, src.TypeAt, src.File)
}

// piKey resolves one apiKey value of pi's models.json the way pi does: $NAME or
// ${NAME} is an environment variable, a leading ! is a command, $$ and $! are a
// literal $ and !, and anything else is the key itself. anjir2 never runs
// another tool's credential command, so it names the command error instead. The
// error text never holds the key or the variable's value.
func (src CredentialSource) piKey(token, provider, harness string, getenv func(string) string) (string, error) {
	prefix := fmt.Sprintf("%s via %s", provider, harness)
	switch {
	case strings.HasPrefix(token, "!"):
		return "", errf(ErrNoKey, nil, "%s: %s in %s is a command; anjir2 does not run it: add [credential.%s.%s] to ~/.anjir2/quota.toml", prefix, src.Token, src.File, provider, harness)
	case strings.HasPrefix(token, "$$"), strings.HasPrefix(token, "$!"):
		return token[1:], nil
	}
	name, ok := piEnvName(token)
	if !ok {
		return token, nil
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	value := strings.TrimSpace(getenv(name))
	if value == "" {
		return "", errf(ErrNoKey, nil, "%s: env %s named by %s in %s is empty", prefix, name, src.Token, src.File)
	}
	return value, nil
}

// piEnvName reads a whole value of the "$NAME" or "${NAME}" form. Any other
// text, a $ in the middle of it included, is a literal.
func piEnvName(token string) (string, bool) {
	name := token
	switch {
	case strings.HasPrefix(name, "${") && strings.HasSuffix(name, "}"):
		name = name[2 : len(name)-1]
	case strings.HasPrefix(name, "$"):
		name = name[1:]
	default:
		return "", false
	}
	if name == "" || !isEnvName(name) {
		return "", false
	}
	return name, true
}

// isEnvName reports whether name is [A-Za-z_][A-Za-z0-9_]*.
func isEnvName(name string) bool {
	for i, r := range name {
		switch {
		case r == '_' || 'A' <= r && r <= 'Z' || 'a' <= r && r <= 'z':
		case i > 0 && '0' <= r && r <= '9':
		default:
			return false
		}
	}
	return true
}

// readCredentialFile reads one credential file of at most 1 MiB. The error text
// never holds the file's content.
func readCredentialFile(path, prefix string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errf(ErrNoKey, err, "%s: read %s: %v", prefix, path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCredentialFile+1))
	if err != nil {
		return nil, errf(ErrNoKey, err, "%s: read %s: %v", prefix, path, err)
	}
	if len(data) > maxCredentialFile {
		return nil, errf(ErrNoKey, nil, "%s: %s is over 1 MiB", prefix, path)
	}
	return data, nil
}

// fromKeyFile takes the trimmed key file content as the token. An API key has
// no plan quota, so anthropic and openai refuse one.
func (src CredentialSource) fromKeyFile(provider, harness string) ([]Credential, error) {
	prefix := fmt.Sprintf("%s via %s", provider, harness)
	if provider == "anthropic" || provider == "openai" {
		return nil, errf(ErrAPIKey, nil, "%s: api key, no plan quota", prefix)
	}
	data, err := readCredentialFile(src.KeyFile, prefix)
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return nil, errf(ErrNoKey, nil, "%s: key file %s is empty", prefix, src.KeyFile)
	}
	return []Credential{{Provider: provider, Harness: harness, Account: harness, Token: token}}, nil
}

// fromEnv takes the trimmed environment value as the token. An API key has no
// plan quota, so anthropic and openai refuse one.
func (src CredentialSource) fromEnv(provider, harness string, getenv func(string) string) ([]Credential, error) {
	prefix := fmt.Sprintf("%s via %s", provider, harness)
	if provider == "anthropic" || provider == "openai" {
		return nil, errf(ErrAPIKey, nil, "%s: api key, no plan quota", prefix)
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	token := strings.TrimSpace(getenv(src.Env))
	if token == "" {
		return nil, errf(ErrNoKey, nil, "%s: env %s is empty", prefix, src.Env)
	}
	return []Credential{{Provider: provider, Harness: harness, Account: harness, Token: token}}, nil
}

// isKey reports whether src yields an API key rather than a login: a pi
// models.json apiKey, a key file or an environment variable.
func (src CredentialSource) isKey() bool {
	return src.PiKey || src.KeyFile != "" || src.Env != ""
}

// fromConfigDirs makes one credential per config dir, named after its position:
// "<harness>:a", "<harness>:b", and so on.
func (src CredentialSource) fromConfigDirs(provider, harness string) []Credential {
	out := make([]Credential, 0, len(src.ConfigDirs))
	for i, dir := range src.ConfigDirs {
		out = append(out, Credential{
			Provider:  provider,
			Harness:   harness,
			Account:   fmt.Sprintf("%s:%c", harness, 'a'+i),
			ConfigDir: dir,
		})
	}
	return out
}

// jsonPath walks a dotted path through the objects of a decoded JSON document.
func jsonPath(doc any, path string) (any, bool) {
	cur := doc
	for _, part := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = obj[part]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// jsonTime reads an expiry value: a number is epoch milliseconds when it is at
// least 1e12 and epoch seconds otherwise, a string is RFC3339. Any other value,
// a bool or an object or a null or a string that is not RFC3339, is not a time.
func jsonTime(v any) (time.Time, bool) {
	switch t := v.(type) {
	case float64:
		if t >= 1e12 {
			return time.UnixMilli(int64(t)), true
		}
		return time.Unix(int64(t), 0), true
	case string:
		parsed, err := time.Parse(time.RFC3339, t)
		if err != nil {
			return time.Time{}, false
		}
		return parsed, true
	}
	return time.Time{}, false
}
