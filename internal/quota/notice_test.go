package quota

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

func TestSubscriptionAccounts(t *testing.T) {
	ctx := context.Background()
	t.Run("seats through a pi lane, a Claude home, a roster lane and an unreadable login", func(t *testing.T) {
		home := t.TempDir()
		def, prof := filepath.Join(home, ".claude"), filepath.Join(home, "profiles", "w")
		b := unusedBuiltin(home, Settings{Credentials: map[string]map[string]CredentialSource{
			"zai":       {"pi": tokenSource(t, home, "zai-pi", "zai-token"), "omp": tokenSource(t, home, "zai-omp", "omp-token")},
			"anthropic": {"claude": {ConfigDirs: []string{def, prof}}},
		}})
		pi := UnusedLane{Harness: "pi", Model: "zai/glm-5.3"}
		seats := []SubscriptionSeat{
			{Name: "code-writer", Lanes: []UnusedLane{pi, {Harness: "claude", Model: "sonnet"}}, Homes: []string{prof}},
			{Name: "the roster", Lanes: []UnusedLane{pi}},
			{Name: "broken", Lanes: []UnusedLane{{Harness: "opencode", Model: "zai/glm-5.3"}}},
		}
		lanes := []UnusedLane{pi, {Harness: "claude", Model: "sonnet"}, {Harness: "opencode", Model: "zai/glm-5.3"}}
		got := map[string]SubscriptionAccount{}
		for _, r := range b.SubscriptionAccounts(ctx, seats, lanes, []string{prof}) {
			got[r.Name] = r
		}
		for name, want := range map[string][]string{"claude claude:a": nil, "claude claude:b": {"code-writer"}, "zai pi": {"code-writer", "the roster"}} {
			if r := got[name]; r.State != SubscriptionActive || !slices.Equal(r.Seats, want) {
				t.Errorf("%s = %+v, want active seats %q", name, r, want)
			}
		}
		if omp := got["zai omp"]; !omp.Unused || !omp.Doubt || omp.Advice != `add { harness = "omp", model = "zai/<model>" } to .anjir2/project.toml` {
			t.Errorf("zai omp = %+v, want unused in doubt", omp)
		}
		if _, ok := got["zai broken"]; ok {
			t.Error("unreadable login produced a row")
		}
		want := []string{`unused: zai omp: add { harness = "omp", model = "zai/<model>" } to .anjir2/project.toml; may be in use: the login of opencode/zai/glm-5.3 cannot be read`}
		if u := b.Unused(ctx, lanes, []string{prof}); !slices.Equal(u, want) {
			t.Errorf("Unused = %q, want %q", u, want)
		}
	})
	t.Run("pi-only seats and the roster use no Claude login", func(t *testing.T) {
		home := t.TempDir()
		def, other := filepath.Join(home, ".claude"), filepath.Join(home, "profiles", "other")
		b := unusedBuiltin(home, Settings{Credentials: map[string]map[string]CredentialSource{
			"zai":       {"pi": tokenSource(t, home, "zai-pi", "zai-token")},
			"anthropic": {"claude": {ConfigDirs: []string{def, other}}},
		}})
		pi := UnusedLane{Harness: "pi", Model: "zai/glm-5.3"}
		for _, tc := range []struct {
			name  string
			env   string
			seats []SubscriptionSeat
		}{
			{"pi-only seat with a home", "", []SubscriptionSeat{
				{Name: "code-writer", Lanes: []UnusedLane{pi}, Homes: []string{other}},
			}},
			{"pi-only seat and the roster with CLAUDE_CONFIG_DIR set", other, []SubscriptionSeat{
				{Name: "code-writer", Lanes: []UnusedLane{pi}},
				{Name: "the roster", Lanes: []UnusedLane{pi}},
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Setenv("CLAUDE_CONFIG_DIR", tc.env)
				for _, r := range b.SubscriptionAccounts(ctx, tc.seats, []UnusedLane{pi}, nil) {
					if strings.HasPrefix(r.Name, "claude ") && len(r.Seats) != 0 {
						t.Errorf("%s seats = %q, want no Claude login names a pi-only seat", r.Name, r.Seats)
					}
					if r.Name == "zai pi" && len(r.Seats) != len(tc.seats) {
						t.Errorf("zai pi seats = %q, want %d seats", r.Seats, len(tc.seats))
					}
				}
			})
		}
	})
	t.Run("own home, two Claude logins, both directions, and no home", func(t *testing.T) {
		home := t.TempDir()
		def, other := filepath.Join(home, ".claude"), filepath.Join(home, "profiles", "other")
		b := unusedBuiltin(home, Settings{Credentials: map[string]map[string]CredentialSource{"anthropic": {"claude": {ConfigDirs: []string{def, other}}}}})
		one := []UnusedLane{{Harness: "claude", Model: "sonnet"}}
		for _, tc := range []struct {
			env, want string
			homes     []string
		}{
			{"", "claude claude:b", []string{other}},
			{"", "claude claude:a", []string{def}},
			{"", "claude claude:a", nil},
			{other, "claude claude:b", nil},
		} {
			t.Setenv("CLAUDE_CONFIG_DIR", tc.env)
			seats := []SubscriptionSeat{{Name: "code-writer", Lanes: one, Homes: tc.homes}}
			for _, r := range b.SubscriptionAccounts(ctx, seats, nil, nil) {
				if got := slices.Equal(r.Seats, []string{"code-writer"}); got != (r.Name == tc.want) {
					t.Errorf("%s seats = %q, want named %v", r.Name, r.Seats, r.Name == tc.want)
				}
			}
		}
	})
	t.Run("merged row names", func(t *testing.T) {
		out, index := []SubscriptionAccount{}, map[string]int{}
		out = mergeSubscriptionAccount(out, index, SubscriptionAccount{Name: "zai pi", State: SubscriptionActive, Seats: []string{"the roster", "code-writer"}, Unused: true, Advice: "a", active: true})
		out = mergeSubscriptionAccount(out, index, SubscriptionAccount{Name: "zai pi", State: SubscriptionUnknown, Seats: []string{"doc-writer"}})
		out = mergeSubscriptionAccount(out, index, SubscriptionAccount{Name: "zai pi", State: SubscriptionEnded, Seats: []string{"code-reviewer"}, Unused: true, Advice: "b", active: true})
		if want := []string{"code-reviewer", "code-writer", "doc-writer", "the roster"}; len(out) != 1 || out[0].State != SubscriptionEnded || out[0].Advice != "a" || !out[0].Unused || !slices.Equal(out[0].Seats, want) {
			t.Fatalf("merged = %+v", out)
		}
		out = mergeSubscriptionAccount(out, index, SubscriptionAccount{Name: "zai pi", State: SubscriptionActive, active: true})
		if out[0].Unused || out[0].Doubt || out[0].Advice != "" {
			t.Errorf("used row merge = %+v, want not unused", out[0])
		}
	})
	t.Run("detached read and original read run together", func(t *testing.T) {
		home := t.TempDir()
		b := unusedBuiltin(home, Settings{Credentials: map[string]map[string]CredentialSource{"zai": {"pi": tokenSource(t, home, "zai-pi", "zai-token")}}})
		seats := []SubscriptionSeat{{Name: "code-writer", Lanes: []UnusedLane{{Harness: "pi", Model: "zai/glm-5.3"}}}}
		lanes := []UnusedLane{{Harness: "pi", Model: "zai/glm-5.3"}}
		lane := config.Lane{Harness: "pi", Model: "zai/glm-5.3"}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 20 {
				b.Read(ctx, lane)
			}
		}()
		go func() {
			defer wg.Done()
			for range 20 {
				b.Detached().SubscriptionAccounts(ctx, seats, lanes, nil)
			}
		}()
		wg.Wait()
	})
}
