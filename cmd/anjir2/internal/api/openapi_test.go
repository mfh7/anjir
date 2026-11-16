package api

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// These tests keep api/openapi.yaml and the code in step without a YAML
// library: the file is read as text and the pieces that must agree are
// matched. The route list comes from Routes, which Handler registers from, so
// the router and the contract share one source.

// pathLine and opLine pick the path keys and operation keys of the contract.
var (
	pathLine = regexp.MustCompile(`^  (/[^:]+):$`)
	opLine   = regexp.MustCompile(`^    (get|post|put|patch|delete):$`)
)

// openAPIFile returns api/openapi.yaml as text, found from this test file's
// own path so the test works from any working directory.
func openAPIFile(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller: no test file path")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "api", "openapi.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the contract: %v", err)
	}
	return string(b)
}

// TestOpenAPIRoutesMatchTheHandler: every route Handler registers is a path in
// the contract with the same method, and the contract documents no other path.
func TestOpenAPIRoutesMatchTheHandler(t *testing.T) {
	spec := openAPIFile(t)
	got := make(map[string]string)
	cur := ""
	for _, line := range strings.Split(spec, "\n") {
		if m := pathLine.FindStringSubmatch(line); m != nil {
			cur = m[1]
			continue
		}
		if m := opLine.FindStringSubmatch(line); m != nil && cur != "" {
			got[cur] = m[1]
		}
	}
	for _, rt := range Routes {
		method, ok := got[rt.Path]
		if !ok {
			t.Errorf("route %s %s is registered by Handler but is not a path in api/openapi.yaml", rt.Method, rt.Path)
			continue
		}
		if method != strings.ToLower(rt.Method) {
			t.Errorf("route %s %s is documented as %q", rt.Method, rt.Path, method)
		}
	}
	if len(got) != len(Routes) {
		t.Errorf("the contract documents %d paths, Handler registers %d", len(got), len(Routes))
	}
}

// TestOpenAPIHasEveryResponseKey: every JSON key the response structs carry
// appears in the contract as a property name.
func TestOpenAPIHasEveryResponseKey(t *testing.T) {
	spec := openAPIFile(t)
	bodies := []any{healthJSON{}, taskJSON{}, taskDetailJSON{}, runJSON{}, eventJSON{}, errorJSON{}}
	for _, body := range bodies {
		typ := reflect.TypeOf(body)
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if key == "" || key == "-" {
				continue
			}
			prop := regexp.MustCompile(`(?m)^ +` + regexp.QuoteMeta(key) + `:[ \t]*$`)
			if !prop.MatchString(spec) {
				t.Errorf("%s field %s: key %q is missing from api/openapi.yaml", typ.Name(), f.Name, key)
			}
		}
	}
}

// TestOpenAPIErrorCodesAndNoWrites: the contract names every error the handlers
// return, and it documents no write operation and no security scheme.
func TestOpenAPIErrorCodesAndNoWrites(t *testing.T) {
	spec := openAPIFile(t)
	for _, code := range []string{"400", "403", "404", "405", "500", "503"} {
		if !strings.Contains(spec, "'"+code+"':") {
			t.Errorf("error response %s is missing from api/openapi.yaml", code)
		}
	}
	if strings.Contains(spec, "securitySchemes") {
		t.Error("api/openapi.yaml has a securitySchemes section; the API has no authentication")
	}
	for _, op := range []string{"post", "put", "patch", "delete"} {
		if regexp.MustCompile(`(?m)^ +` + op + `:`).MatchString(spec) {
			t.Errorf("api/openapi.yaml documents a %s operation; the API is read-only", strings.ToUpper(op))
		}
	}
}

// TestOpenAPIVersionAndShape: the contract's info version is APIVersion, the
// file ends with a newline and has no tab characters.
func TestOpenAPIVersionAndShape(t *testing.T) {
	spec := openAPIFile(t)
	if !strings.Contains(spec, "\n  version: \""+APIVersion+"\"\n") {
		t.Errorf("api/openapi.yaml info.version is not the code's APIVersion %q", APIVersion)
	}
	if !strings.HasSuffix(spec, "\n") {
		t.Error("api/openapi.yaml does not end with a newline")
	}
	if strings.Contains(spec, "\t") {
		t.Error("api/openapi.yaml has a tab character")
	}
}

// TestHealthDefaultsToAPIVersion: a Server with no Version reports APIVersion,
// the same constant the contract's info.version carries.
func TestHealthDefaultsToAPIVersion(t *testing.T) {
	s := &Server{Repo: t.TempDir()}
	rec := request(s.Handler(), "GET", "/v1/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	got := decode(t, rec)
	if got["version"] != APIVersion {
		t.Fatalf("version = %v, want APIVersion %q", got["version"], APIVersion)
	}
}

// TestOpenAPIPlainScalarsAreValidYAML: a plain (unquoted) mapping value must
// not contain ": ", because the colon-space starts a mapping inside the value
// and makes the whole file invalid YAML: a parser rejects it even though every
// text-only check above passes. Block scalars (| and >) and quoted values are
// left alone; their content is a scalar, not a mapping.
func TestOpenAPIPlainScalarsAreValidYAML(t *testing.T) {
	spec := openAPIFile(t)
	blockIndent := -1
	for i, line := range strings.Split(spec, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if blockIndent >= 0 {
			if indent > blockIndent {
				continue
			}
			blockIndent = -1
		}
		_, value, ok := strings.Cut(strings.TrimSpace(line), ": ")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		switch value[0] {
		case '|', '>':
			blockIndent = indent
			continue
		case '\'', '"', '[', '{', '#':
			continue
		}
		if strings.Contains(value, ": ") {
			t.Errorf("api/openapi.yaml:%d: plain scalar %q contains a colon-space, which is invalid YAML", i+1, value)
		}
	}
}
