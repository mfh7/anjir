package quota

import (
	"reflect"
	"testing"
)

func TestParseSections(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		set     bool
		want    []string
		wantErr string
	}{
		{name: "unset", value: "", set: false, want: nil},
		{name: "one", value: "claude", set: true, want: []string{"claude"}},
		{name: "order and spaces", value: " zai , claude ,", set: true, want: []string{"zai", "claude"}},
		{name: "v1 openai names", value: "codex,chatgpt", set: true, want: []string{"openai", "openai"}},
		{name: "kenari", value: "kenari", set: true, want: []string{"kenari"}},
		{name: "python strip set", value: " claude\x1f,zai ", set: true, want: []string{"claude", "zai"}},
		{name: "repeat kept", value: "zai,zai", set: true, want: []string{"zai", "zai"}},
		{name: "set empty", value: "", set: true, wantErr: "capacity: CAPACITY_SECTIONS selects no section"},
		{name: "only commas", value: " , ,", set: true, wantErr: "capacity: CAPACITY_SECTIONS selects no section"},
		{name: "file separator alone", value: "\x1c", set: true, wantErr: "capacity: CAPACITY_SECTIONS selects no section"},
		{name: "unknown", value: "claude,foo", set: true, wantErr: "capacity: unknown section: foo"},
		{name: "lane name is not a v1 section", value: "openai", set: true, wantErr: "capacity: unknown section: openai"},
		{name: "case kept", value: "Claude", set: true, wantErr: "capacity: unknown section: Claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSections(tt.value, tt.set)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || got != nil {
					t.Fatalf("ParseSections(%q, %v) = %q, %v; want error %q", tt.value, tt.set, got, err, tt.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseSections(%q, %v) = %q, %v; want %q", tt.value, tt.set, got, err, tt.want)
			}
		})
	}
}
