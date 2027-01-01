package quota

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// UnusedLane is one lane a seat can run: its launch login counts as used.
type UnusedLane struct{ Harness, Model string }

type unreadableLane struct{ provider, label string }

// Unused returns one line per readable Builtin.Machine row that no counted
// lane or Claude home reaches, in Machine's row order.
func (b *Builtin) Unused(ctx context.Context, lanes []UnusedLane, homes []string) []string {
	used, cmdUsed, bad := b.unusedLogins(lanes, homes)
	var out []string
	for _, r := range b.machineRows(ctx, b.machineLanes()) {
		if !slices.ContainsFunc(r.lines, func(l Line) bool { return l.Reason == "" && !l.Ended }) {
			continue
		}
		name := accountRowName(r)
		if !b.rowUnused(r, used, cmdUsed) {
			continue
		}
		line := "unused: " + name + ": " + unusedAdvice(b, r)
		if labels := doubtLabels(r.provider, bad); len(labels) > 0 {
			line += "; may be in use: the login of " + strings.Join(labels, ", ") + " cannot be read"
		}
		out = append(out, line)
	}
	return out
}

func accountRowName(r machineRow) string {
	name := r.lane
	if r.account != "" {
		name += " " + r.account
	}
	return name
}

func (b *Builtin) rowUnused(r machineRow, used []Credential, cmdUsed map[string]bool) bool {
	switch {
	case b.isCmd(r.provider):
		return r.provider == "" || !cmdUsed[r.provider]
	case r.cred == nil || slices.ContainsFunc(used, func(u Credential) bool { return sameLogin(*r.cred, u) }):
		return false
	}
	return true
}

func (b *Builtin) unusedLogins(lanes []UnusedLane, homes []string) (used []Credential, cmdUsed map[string]bool, bad []unreadableLane) {
	cmdUsed = map[string]bool{}
	for _, ul := range lanes {
		provider := Provider(config.Lane{Harness: ul.Harness, Model: ul.Model})
		if provider != "" && b.isCmd(provider) {
			cmdUsed[provider] = true
			continue
		}
		if provider != "" && ul.Harness != "" {
			if lc, err := b.laneLookup(provider, ul.Harness); err == nil && len(lc.creds) > 0 {
				used = append(used, lc.creds[0])
				continue
			}
		}
		label := ul.Model
		if ul.Harness != "" {
			label = ul.Harness + "/" + ul.Model
		}
		bad = append(bad, unreadableLane{provider, label})
	}
	lc, err := b.laneLookup("anthropic", "claude")
	for _, home := range homes {
		if home == "" {
			continue
		}
		c := Credential{ConfigDir: filepath.Clean(home)}
		if err == nil && len(lc.creds) > 0 {
			c, _ = lc.homeCredential(home)
		}
		used = append(used, c)
	}
	return used, cmdUsed, bad
}

func doubtLabels(provider string, bad []unreadableLane) []string {
	var labels []string
	for _, u := range bad {
		if (u.provider == "" || u.provider == provider) && !slices.Contains(labels, u.label) {
			labels = append(labels, u.label)
		}
	}
	slices.Sort(labels)
	return labels
}

func firstCredential(b *Builtin, r machineRow) bool {
	harness := r.harness
	if harness == "" {
		harness = "claude"
	}
	lc, err := b.laneLookup("anthropic", harness)
	return err == nil && len(lc.creds) > 0 && sameLogin(*r.cred, lc.creds[0])
}

func unusedAdvice(b *Builtin, r machineRow) string {
	if r.cred != nil && r.cred.ConfigDir != "" && !b.isCmd(r.provider) && !firstCredential(b, r) {
		return fmt.Sprintf("set seat.<seat>.claude-home to %s for a seat that runs claude", r.cred.ConfigDir)
	}
	harness := r.harness
	if harness == "" && r.cred != nil && r.cred.ConfigDir != "" && r.provider == "anthropic" {
		harness = "claude"
	}
	if harness == "" {
		harness = "<harness>"
	}
	model := "<model>"
	if !((harness == "claude" && r.provider == "anthropic") || (harness == "codex" && r.provider == "openai")) {
		model = r.provider + "/<model>"
	}
	return fmt.Sprintf("add { harness = %q, model = %q } to .anjir2/project.toml", harness, model)
}
