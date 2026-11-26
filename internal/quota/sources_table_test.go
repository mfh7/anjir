package quota

import (
	"maps"
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// TestMachineLanesOrder: v1's four lanes keep their positions, the lanes of
// added providers follow sorted by name, and a v1 lane no provider holds keeps
// its place with no provider.
func TestMachineLanesOrder(t *testing.T) {
	v1 := []laneProvider{{"claude", "anthropic"}, {"chatgpt", "openai"}, {"kenari", "kenari"}, {"zai", "zai"}}
	if got := (&Builtin{}).machineLanes(); !reflect.DeepEqual(got, v1) {
		t.Errorf("embedded table: lanes %v, want %v", got, v1)
	}
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	ps = maps.Clone(ps)
	delete(ps, "zai")
	ps["acme"] = provtable.Provider{Name: "acme", Lane: "acme"}
	ps["beta"] = provtable.Provider{Name: "beta", Lane: "aaa"}
	want := []laneProvider{{"claude", "anthropic"}, {"chatgpt", "openai"}, {"kenari", "kenari"}, {"zai", ""}, {"aaa", "beta"}, {"acme", "acme"}}
	if got := (&Builtin{Providers: ps}).machineLanes(); !reflect.DeepEqual(got, want) {
		t.Errorf("added providers: lanes %v, want %v", got, want)
	}
}
