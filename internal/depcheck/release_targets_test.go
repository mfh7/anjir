package depcheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type osArch struct {
	os   string
	arch string
}

func readRepoText(t *testing.T, rel string) string {
	t.Helper()
	path := filepath.Join("..", "..", filepath.FromSlash(rel))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

var shellPairRE = regexp.MustCompile(`"([a-z0-9]+) ([a-z0-9]+)"`)

func shellTargetPairs(t *testing.T, name, text string) map[osArch]bool {
	t.Helper()
	loopRE := regexp.MustCompile(`for target in ([^;]+); do`)
	match := loopRE.FindStringSubmatch(text)
	if match == nil {
		t.Fatalf("%s: target loop not found", name)
	}
	pairs := map[osArch]bool{}
	for _, m := range shellPairRE.FindAllStringSubmatch(match[1], -1) {
		pairs[osArch{os: m[1], arch: m[2]}] = true
	}
	if len(pairs) == 0 {
		t.Fatalf("%s: no target pairs found", name)
	}
	return pairs
}

func splitYAMLList(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = strings.TrimSpace(value[1 : len(value)-1])
	}
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		out = append(out, strings.Trim(strings.TrimSpace(part), `"'`))
	}
	return out
}

func yamlListValues(lines []string, key string) []string {
	var values []string
	active := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, key+":") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
			if strings.HasPrefix(rest, "[") {
				values = append(values, splitYAMLList(rest)...)
			}
			active = true
			continue
		}
		if active {
			if strings.HasPrefix(trimmed, "- ") {
				values = append(values, strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
				continue
			}
			active = false
		}
	}
	return values
}

func goreleaserTargetPairs(t *testing.T, text string) map[osArch]bool {
	t.Helper()
	lines := strings.Split(text, "\n")
	gooses := yamlListValues(lines, "goos")
	goarches := yamlListValues(lines, "goarch")
	if len(gooses) == 0 || len(goarches) == 0 {
		t.Fatalf(".goreleaser.yaml: goos or goarch list missing")
	}
	pairs := map[osArch]bool{}
	for _, goos := range gooses {
		for _, goarch := range goarches {
			pairs[osArch{os: goos, arch: goarch}] = true
		}
	}
	return pairs
}

func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

func goreleaserArchiveFormats(t *testing.T, text string) ([]string, map[string][]string) {
	t.Helper()
	lines := strings.Split(text, "\n")
	inArchives := false
	inOverrides := false
	overrideIndent := -1
	overrideOS := ""
	var defaultFormats []string
	overrides := map[string][]string{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := indentOf(line)
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			if trimmed == "archives:" {
				inArchives = true
				inOverrides = false
				overrideIndent = -1
				continue
			}
			if inArchives {
				inArchives = false
				inOverrides = false
			}
			continue
		}
		if !inArchives {
			continue
		}
		if trimmed == "format_overrides:" {
			inOverrides = true
			overrideIndent = indent
			overrideOS = ""
			continue
		}
		if inOverrides && indent <= overrideIndent {
			inOverrides = false
			overrideOS = ""
		}
		if strings.HasPrefix(trimmed, "- goos:") {
			if inOverrides {
				overrideOS = strings.TrimSpace(strings.TrimPrefix(trimmed, "- goos:"))
			}
			continue
		}
		if strings.HasPrefix(trimmed, "- formats:") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
		}
		if strings.HasPrefix(trimmed, "formats:") {
			value := strings.TrimSpace(strings.TrimPrefix(trimmed, "formats:"))
			formats := splitYAMLList(value)
			if inOverrides {
				if overrideOS == "" {
					t.Fatalf(".goreleaser.yaml: format_overrides entry without goos")
				}
				overrides[overrideOS] = formats
			} else {
				defaultFormats = formats
			}
		}
	}
	if len(defaultFormats) == 0 {
		t.Fatalf(".goreleaser.yaml: default archive formats not found")
	}
	return defaultFormats, overrides
}

func sortedPairs(pairs map[osArch]bool) []osArch {
	out := make([]osArch, 0, len(pairs))
	for p := range pairs {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].os != out[j].os {
			return out[i].os < out[j].os
		}
		return out[i].arch < out[j].arch
	})
	return out
}

func pairStrings(pairs map[osArch]bool) string {
	keys := sortedPairs(pairs)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k.os + "/" + k.arch
	}
	return strings.Join(parts, ", ")
}

func TestReleaseTargetsAgree(t *testing.T) {
	want := map[osArch]bool{
		{os: "darwin", arch: "amd64"}:  true,
		{os: "darwin", arch: "arm64"}:  true,
		{os: "linux", arch: "amd64"}:   true,
		{os: "linux", arch: "arm64"}:   true,
		{os: "windows", arch: "amd64"}: true,
		{os: "windows", arch: "arm64"}: true,
	}

	goreleaser := readRepoText(t, ".goreleaser.yaml")
	targetLists := []struct {
		name  string
		pairs map[osArch]bool
	}{
		{name: ".goreleaser.yaml", pairs: goreleaserTargetPairs(t, goreleaser)},
		{name: "scripts/cross-build.sh", pairs: shellTargetPairs(t, "scripts/cross-build.sh", readRepoText(t, "scripts/cross-build.sh"))},
		{name: "scripts/notices.sh", pairs: shellTargetPairs(t, "scripts/notices.sh", readRepoText(t, "scripts/notices.sh"))},
	}
	for _, list := range targetLists {
		got := list.pairs
		if len(got) != len(want) {
			t.Errorf("%s targets = %s; want %s", list.name, pairStrings(got), pairStrings(want))
			continue
		}
		for p := range want {
			if !got[p] {
				t.Errorf("%s is missing %s/%s", list.name, p.os, p.arch)
			}
		}
		for p := range got {
			if !want[p] {
				t.Errorf("%s has unexpected %s/%s", list.name, p.os, p.arch)
			}
		}
	}

	defaultFormats, overrides := goreleaserArchiveFormats(t, goreleaser)
	if len(defaultFormats) != 1 || defaultFormats[0] != "tar.gz" {
		t.Errorf(".goreleaser.yaml default archive formats = %v; want [tar.gz]", defaultFormats)
	}
	winFormats, ok := overrides["windows"]
	if !ok {
		t.Fatalf(".goreleaser.yaml has no format_overrides entry for windows")
	}
	if len(winFormats) != 1 || winFormats[0] != "zip" {
		t.Errorf(".goreleaser.yaml windows archive formats = %v; want [zip]", winFormats)
	}
	for targetOS, formats := range overrides {
		if targetOS == "windows" {
			continue
		}
		for _, f := range formats {
			if f == "zip" {
				t.Errorf(".goreleaser.yaml format_overrides for %s uses zip; only windows may", targetOS)
			}
		}
	}
}
