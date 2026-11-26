package quota

import (
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// TestTableMatchesBuiltinCode holds the embedded table's lanes to
// machineProviders, the Go map they will replace.
func TestTableMatchesBuiltinCode(t *testing.T) {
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
