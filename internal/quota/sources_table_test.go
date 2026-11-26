package quota

import (
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// TestTableMatchesBuiltinCode holds the embedded table to the Go maps it will
// replace: the source rows to DefaultSources and loginFirst, the lanes to
// machineProviders.
func TestTableMatchesBuiltinCode(t *testing.T) {
	home := t.TempDir()
	rows, err := provtable.Sources(home)
	if err != nil {
		t.Fatal(err)
	}
	got := Builtins{}
	tryFirst := map[string]map[string]string{}
	for provider, harnesses := range rows {
		got[provider] = map[string]CredentialSource{}
		for harness, r := range harnesses {
			got[provider][harness] = CredentialSource{File: r.File, Token: r.Token, Expires: r.Expires, KeyFile: r.KeyFile, Env: r.Env, ConfigDirs: r.ConfigDirs, PiKey: r.PiKey, TypeAt: r.TypeAt, AccountIDAt: r.AccountIDAt}
			if r.TryFirst != "" {
				tryFirst[provider] = map[string]string{harness: r.TryFirst}
			}
		}
	}
	if want := DefaultSources(home); !reflect.DeepEqual(got, want) {
		t.Errorf("source rows = %+v\nDefaultSources = %+v", got, want)
	}
	if !reflect.DeepEqual(tryFirst, loginFirst) {
		t.Errorf("try_first = %v, loginFirst = %v", tryFirst, loginFirst)
	}
	providers, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	lanes := map[string]string{}
	for name, p := range providers {
		lanes[p.Lane] = name
	}
	if !reflect.DeepEqual(lanes, machineProviders) {
		t.Errorf("table lanes = %v, machineProviders = %v", lanes, machineProviders)
	}
}
