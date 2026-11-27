package harness_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/harness"
)

// TestParseModels reads each format from a sample of the real output
// (2026-11-27) and refuses an output without a model and an unknown format.
func TestParseModels(t *testing.T) {
	const piOut = "provider     model                 context  max-out  thinking  images\n" +
		"kenari       hy4-flash:free        1.0M     65.5K    yes       yes   \n" +
		"openai       gpt-6.2-sol           272K     128K     yes       yes   \n"
	const codexOut = `{"models":[{"slug":"gpt-6.2-sol","context_window":500000,"visibility":"list"},` +
		`{"slug":"gpt-6.1-sol","context_window":1048576,"visibility":"list"},` +
		`{"slug":"codex-auto-review","context_window":272000,"visibility":"hide"}]}`
	for _, tc := range []struct {
		name, format, out string
		want              []harness.Model
	}{
		{"pi table", harness.FormatPiTable, piOut, []harness.Model{
			{Name: "kenari/hy4-flash:free", Context: "1.0M"}, {Name: "openai/gpt-6.2-sol", Context: "272K"}}},
		{"lines", harness.FormatLines, "agentrouter/claude-opus-5\n\n  zai/glm-5.3  \n", []harness.Model{
			{Name: "agentrouter/claude-opus-5"}, {Name: "zai/glm-5.3"}}},
		{"codex json", harness.FormatCodexJSON, codexOut, []harness.Model{
			{Name: "gpt-6.2-sol", Context: "500K"}, {Name: "gpt-6.1-sol", Context: "1.0M"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := harness.ParseModels(tc.format, tc.out)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseModels = %#v, %v; want %#v", got, err, tc.want)
			}
		})
	}
	for _, tc := range []struct{ name, format, out, wantErr string }{
		{"pi header only", harness.FormatPiTable, "provider model context max-out thinking images\n", "pi-table: no model in the output"},
		{"pi no models", harness.FormatPiTable, "No models available\n", "pi-table: no model in the output"},
		{"lines empty", harness.FormatLines, "\n \n", "lines: no model in the output"},
		{"codex malformed", harness.FormatCodexJSON, "{", "codex-json: unexpected end of JSON input"},
		{"codex wrong type", harness.FormatCodexJSON, `{"models":{}}`, "codex-json: json: cannot unmarshal"},
		{"codex null", harness.FormatCodexJSON, "null", "codex-json: no model in the output"},
		{"codex all hidden", harness.FormatCodexJSON, `{"models":[{"slug":"x","visibility":"hide"}]}`, "codex-json: no model in the output"},
		{"unknown format", "yaml", "a\n", `unknown model list format "yaml"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := harness.ParseModels(tc.format, tc.out)
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantErr) {
				t.Errorf("ParseModels = %#v, %v; want an error starting %q", got, err, tc.wantErr)
			}
		})
	}
}

// TestListModelsKeys: pi, opencode and codex list their models; claude never
// does (`claude models` would start a session), nor omp; an override must set
// the two keys together, with a known format and no empty argument.
func TestListModelsKeys(t *testing.T) {
	table := defaults(t)
	for name, want := range map[string]struct {
		args   []string
		format string
	}{
		"pi":       {[]string{"--list-models"}, harness.FormatPiTable},
		"opencode": {[]string{"models"}, harness.FormatLines},
		"codex":    {[]string{"debug", "models"}, harness.FormatCodexJSON},
		"claude":   {nil, ""},
		"omp":      {nil, ""},
	} {
		h := table[name]
		if !slices.Equal(h.ListModelsArgs, want.args) || h.ListModelsFormat != want.format {
			t.Errorf("%s: list = %q %q, want %q %q", name, h.ListModelsArgs, h.ListModelsFormat, want.args, want.format)
		}
	}
	for _, tc := range []struct{ name, content, wantErr string }{
		{"args without format", "[claude]\nlist_models_args = [\"x\"]\n", `harness "claude": list_models_args and list_models_format go together`},
		{"format without args", "[claude]\nlist_models_format = \"lines\"\n", `harness "claude": list_models_args and list_models_format go together`},
		{"format only on a listing harness", "[pi]\nlist_models_format = \"lines\"\n", `harness "pi": list_models_args and list_models_format go together`},
		{"unknown format", "[pi]\nlist_models_args = [\"x\"]\nlist_models_format = \"yaml\"\n", `harness "pi": list_models_format "yaml" is not one of codex-json, lines, pi-table`},
		{"empty argument", "[pi]\nlist_models_args = [\"\"]\nlist_models_format = \"lines\"\n", `harness "pi": list_models_args: empty argument`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := harness.Load(writeOverride(t, tc.content))
			if err == nil || err.Error() != tc.wantErr {
				t.Errorf("Load error = %v, want %q", err, tc.wantErr)
			}
		})
	}
	off, err := harness.Load(writeOverride(t, "[pi]\nlist_models_args = []\nlist_models_format = \"\"\n"))
	if err != nil || len(off["pi"].ListModelsArgs) != 0 {
		t.Errorf("an override that clears both keys = %v, %v; want pi without a list", off["pi"].ListModelsArgs, err)
	}
}
