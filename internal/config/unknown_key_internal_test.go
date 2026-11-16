package config

import (
	"errors"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestBuiltinDataStaysStrict(t *testing.T) {
	if err := BuiltinLoadError(); err != nil {
		t.Fatal(err)
	}
	var p Project
	md, err := toml.Decode("[roles]\nfuture_role = \"x\"\n", &p)
	if err != nil {
		t.Fatal(err)
	}
	err = checkRoles(p, md, "", nil)
	var uke *UnknownKeyError
	if !errors.As(err, &uke) || !strings.Contains(err.Error(), "the built-in data") {
		t.Fatalf("checkRoles with no collector = %v, want an UnknownKeyError for the built-in data", err)
	}
}
