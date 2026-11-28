package install

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/config"
)

// skillText returns the skill, failing the test when it cannot be built.
func skillText(t *testing.T) string {
	t.Helper()
	s, err := Skill()
	if err != nil {
		t.Fatalf("Skill: %v", err)
	}
	return s
}

// TestSkillCarriesManagerSeat: the Position, Duties and Profile of the
// manager seat appear exactly as the seat defines them.
func TestSkillCarriesManagerSeat(t *testing.T) {
	seat, ok := config.Project{}.Seat("manager")
	if !ok {
		t.Fatal("manager seat is not built in")
	}
	skill := skillText(t)
	for _, want := range []string{
		"- Position: " + seat.Position,
		"- Duties: " + seat.Duties,
		"- Profile: " + seat.Profile,
		"You coordinate. You write no work artifacts",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("skill lacks %q", want)
		}
	}
}

// TestSkillFrontmatterAndMarker: the Claude Code frontmatter names the skill,
// its description says when to use it, and the marker line follows it.
func TestSkillFrontmatterAndMarker(t *testing.T) {
	skill := skillText(t)
	if !strings.HasPrefix(skill, "---\nname: anjir2-manager\ndescription: \"Use for any code change, fix or feature request in a repository that has .anjir2/project.toml, even when the user does not name anjir2; also when the user asks what anjir2 is doing or has done.\"") {
		t.Fatalf("skill does not start with the frontmatter name and description:\n%.200s", skill)
	}
	head, _, ok := strings.Cut(skill[len("---\n"):], "\n---\n")
	if !ok {
		t.Fatal("frontmatter is not closed by ---")
	}
	after := skill[len("---\n")+len(head)+len("\n---\n"):]
	if !strings.HasPrefix(after, Marker+"\n") {
		t.Errorf("marker line is not right after the frontmatter; text there: %.120q", after)
	}
}

// TestSkillRules: each rule of the skill is present. A test fails when the
// production text loses the rule.
func TestSkillRules(t *testing.T) {
	skill := skillText(t)
	for _, tc := range []struct {
		rule string
		want []string
	}{
		{"background run", []string{"Start it DETACHED, on every harness", "anjir2 run --detach", "anjir2 continue --detach T-n", "Never run it in the foreground"}},
		{"settings asked once", []string{"ask the user ONCE", "anjir2 get seat.code-writer.harness", "seat.code-reviewer."}},
		{"init when project.toml is missing", []string{".anjir2/project.toml", "anjir2 init"}},
		{"no pkill or killall", []string{"no pkill", "no killall"}},
		{"results arrive by one line, no polling", []string{"sends one line to this pane", "Do not poll", "anjir2 show T-n"}},
		{"a stopped task nobody waits for is closed with a reason", []string{
			"A stopped task that nobody waits for any more is closed with a reason",
			"anjir2 close T-n \"<reason>\"",
		}},
		{"a wrong or unwanted run is stopped", []string{
			"A run the user no longer wants, or one you launched wrong",
			"`anjir2 stop T-n \"<reason>\"`",
		}},
		{"tier and one reason stated before every run", []string{
			"BEFORE every anjir2 run", "exactly ONE reason", "in ONE line", "Tier: reviewed, because it changes a public interface.", "veto",
		}},
		{"tier names with their conditions", []string{
			"| one-shot |", "| reviewed |", "| spec |",
			"several modules", "a public interface", "data or a migration", "security", "the user asks for a review", "a multi-session build",
		}},
		{"requirement and goal asked, never the spec", []string{
			"ask the user about the REQUIREMENT or the GOAL", "Never ask the user about the spec, the plan or how to implement",
		}},
		{"flags only when needed", []string{
			"pass NO `--tier` and NO `--facts`", "Never add `--tier one-shot` yourself", "only when the user named a tier or the task needs a tier above one-shot",
		}},
		{"no commit and nothing pushed or installed", []string{"Commit nothing yourself", "A force push", "an install"}},
		{"command list", []string{"anjir2 run", "anjir2 show T-n", "anjir2 ls", "anjir2 set", "anjir2 get", "anjir2 clean", "anjir2 board", "anjir2 report", "anjir2 close T-n", "anjir2 say --to architect --from manager", "anjir2 get architect.pane"}},
		{"asks the architect first", []string{
			"## Ask the architect first",
			"anjir2 get architect.pane",
			"anjir2 say --to architect --from manager",
			"blocking: <reason>",
			"binds you until the user says otherwise",
			"always goes to the user",
			"Never resend a message",
			"has not answered for 10 minutes or more",
			"the architect did not answer",
		}},
		{"handoff on request", []string{
			"## When your context fills up",
			"anjir2 handoff write --seat manager",
			"anjir2 clears this session 2 minutes after the handoff is stored",
		}},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			for _, want := range tc.want {
				if !strings.Contains(skill, want) {
					t.Errorf("skill lacks %q", want)
				}
			}
		})
	}
}

// TestManagerSkillNoBackgroundWording: a run start is detached on every
// harness, so the skill no longer tells the manager to start one in the
// background. The wait fallback and the hand landing keep their own
// background words.
func TestManagerSkillNoBackgroundWording(t *testing.T) {
	if skill := skillText(t); strings.Contains(skill, "IN THE BACKGROUND") {
		t.Error("the skill still tells the manager to start a run IN THE BACKGROUND")
	}
}

// TestSkillAskArchitectBetweenRequirementAndDoing: the "Ask the architect
// first" section comes after the requirement and goal section and before
// "Doing work".
func TestSkillAskArchitectBetweenRequirementAndDoing(t *testing.T) {
	skill := skillText(t)
	reqIdx := strings.Index(skill, "## Requirement and goal (U16)")
	askIdx := strings.Index(skill, "## Ask the architect first")
	doingIdx := strings.Index(skill, "## Doing work")
	if reqIdx == -1 || askIdx == -1 || doingIdx == -1 {
		t.Fatalf("missing section: requirement=%d ask=%d doing=%d", reqIdx, askIdx, doingIdx)
	}
	if !(reqIdx < askIdx && askIdx < doingIdx) {
		t.Errorf("sections out of order: requirement=%d, ask the architect=%d, doing work=%d; want requirement < ask < doing", reqIdx, askIdx, doingIdx)
	}
}

// TestSkillWaitBoundSitsAfterBindingParagraph: the wait bound is the paragraph
// right after the one that ends with "binds you until the user says otherwise",
// before the paragraph that starts "The architect decides only", and its text
// is exactly the paragraph the manager reads.
func TestSkillWaitBoundSitsAfterBindingParagraph(t *testing.T) {
	skill := skillText(t)
	const bindEnd = "binds you until the user says otherwise."
	const wait = "If you wake up again (a ticket notification, a message, a nudge or the user) and the architect has not answered for 10 minutes or more (look at the time you sent the question), ask the user and say in one line that the architect did not answer."
	const next = "The architect decides only"
	bindIdx := strings.Index(skill, bindEnd)
	waitIdx := strings.Index(skill, wait)
	nextIdx := strings.Index(skill, next)
	if bindIdx == -1 || waitIdx == -1 || nextIdx == -1 {
		t.Fatalf("missing text: binding=%d wait=%d next=%d", bindIdx, waitIdx, nextIdx)
	}
	if !(bindIdx < waitIdx && waitIdx < nextIdx) {
		t.Errorf("wait bound out of order: binding=%d, wait=%d, next paragraph=%d; want binding < wait < next", bindIdx, waitIdx, nextIdx)
	}
	between := skill[bindIdx+len(bindEnd) : nextIdx]
	if between != "\n\n"+wait+"\n\n" {
		t.Errorf("text between the binding paragraph and %q is not exactly the wait bound paragraph with a blank line before and after it:\n%q", next, between)
	}
}

// TestSkillHasNoRigConcept: rig is a reference only; its ticket model, roles
// and process words do not enter the skill.
func TestSkillHasNoRigConcept(t *testing.T) {
	skill := skillText(t)
	for _, bad := range []string{"rig-manager", "rig-worker", "rig-reviewer", "rig board", "rig.ts", "rig new", "rig dispatch"} {
		if strings.Contains(skill, bad) {
			t.Errorf("skill contains rig concept %q", bad)
		}
	}
}

// TestSkillCodeSpansAreBackticks: the placeholder for code spans is gone and
// the spans are real Markdown backticks.
func TestSkillCodeSpansAreBackticks(t *testing.T) {
	skill := skillText(t)
	if strings.Contains(skill, "‵") {
		t.Error("placeholder code-span character left in the skill")
	}
	if !strings.Contains(skill, "`anjir2 get seat.code-writer.harness`") {
		t.Error("code span `anjir2 get seat.code-writer.harness` missing")
	}
}

// TestSkillForFourSeatsAndRefusals: each skill name builds, and every other
// name is refused, including the two seats that have no skill and a path.
func TestSkillForFourSeatsAndRefusals(t *testing.T) {
	for _, name := range SkillNames() {
		if _, err := SkillFor(name); err != nil {
			t.Errorf("SkillFor(%q): %v", name, err)
		}
	}
	for _, name := range []string{"spec-writer", "plan-writer", "", "../x", "anjir2-nope", "project" + "-manager", "anjir2-project" + "-manager"} {
		if _, err := SkillFor(name); err == nil {
			t.Errorf("SkillFor(%q) succeeded, want a refusal", name)
		}
	}
}

// TestSkillFrontmatterNamesEachSkill: the name line of each file is the skill
// name install writes it as.
func TestSkillFrontmatterNamesEachSkill(t *testing.T) {
	for _, name := range SkillNames() {
		skill, err := SkillFor(name)
		if err != nil {
			t.Fatalf("SkillFor(%q): %v", name, err)
		}
		if !strings.HasPrefix(skill, "---\nname: "+name+"\ndescription: ") {
			t.Errorf("%s does not start with its frontmatter name and description:\n%.120s", name, skill)
		}
	}
}

// TestBuiltinSkillDescriptionsQuoted: line 3 of every built-in skill is a
// quoted scalar, so a YAML parser reads the frontmatter as a name and one
// description string, in Pi and in Claude Code alike.
func TestBuiltinSkillDescriptionsQuoted(t *testing.T) {
	for _, name := range SkillNames() {
		skill, err := SkillFor(name)
		if err != nil {
			t.Fatalf("SkillFor(%q): %v", name, err)
		}
		lines := strings.Split(skill, "\n")
		if len(lines) < 3 {
			t.Fatalf("%s has %d line(s), want at least 3", name, len(lines))
		}
		const prefix = "description: "
		if !strings.HasPrefix(lines[2], prefix+"\"") {
			t.Errorf("%s: line 3 is not a quoted description: %.120q", name, lines[2])
			continue
		}
		text, err := strconv.Unquote(strings.TrimPrefix(lines[2], prefix))
		if err != nil {
			t.Errorf("%s: description does not unquote: %v", name, err)
			continue
		}
		if text == "" || strings.Contains(text, "\n") {
			t.Errorf("%s: description is %q, want one non-empty line", name, text)
		}
	}
}

// TestSkillPlaceholdersReplaced: no placeholder is left in any skill, and the
// seat Position, Duties and Profile appear exactly.
func TestSkillPlaceholdersReplaced(t *testing.T) {
	for _, s := range skillSeats {
		seat, ok := config.Project{}.Seat(s.seat)
		if !ok {
			t.Fatalf("%s seat is not built in", s.seat)
		}
		skill, err := SkillFor(s.skill)
		if err != nil {
			t.Fatalf("SkillFor(%q): %v", s.skill, err)
		}
		if strings.Contains(skill, "{{") || strings.Contains(skill, "}}") {
			t.Errorf("%s still holds a placeholder", s.skill)
		}
		for _, want := range []string{
			"- Position: " + seat.Position,
			"- Duties: " + seat.Duties,
			"- Profile: " + seat.Profile,
		} {
			if !strings.Contains(skill, want) {
				t.Errorf("%s lacks %q", s.skill, want)
			}
		}
	}
}

// TestSkillKeepsPromptRules: the rules the flow puts in its prompts are the
// same rules in the skill, as phrases. The list is fixed here on purpose: it is
// the sentences of internal/flow/prompts.go (worktreeRule, workerPrompt,
// scopeRule, readOnlyRule, reviewSite, reviewerReport and the report command)
// that a hand-started session must be told too.
func TestSkillKeepsPromptRules(t *testing.T) {
	for _, tc := range []struct {
		skill string
		want  []string
	}{
		{CodeWriterSkill, []string{
			"Work ONLY there",
			"never cd to another directory of this repository",
			"never write outside it",
			"change only the files under those paths",
			"do not create or edit any other file; a change outside them is undone and counts against you",
			"anjir2 report T-n - <<'ANJIR_REPORT'\n<short summary>\nANJIR_REPORT",
			"keep both ANJIR_REPORT lines exactly as they are",
			"do not push; do not merge",
		}},
		{CodeReviewerSkill, []string{
			"you are the read-only reviewer for this task. do NOT edit files, do NOT commit, and do NOT run git write commands",
			"Read that worktree freely, but copy it to a temporary directory to run the project, and never write in that worktree or in any other checkout of this repository",
			"any changed file outside that scope is a blocking finding",
			"VERDICT: <OK, or blocking: reason>",
			"VERDICT: OK",
			"VERDICT: blocking: <reason>",
			"anjir2 report T-n --role reviewer - <<'ANJIR_REPORT'",
			"do not push; do not merge",
		}},
	} {
		t.Run(tc.skill, func(t *testing.T) {
			skill, err := SkillFor(tc.skill)
			if err != nil {
				t.Fatalf("SkillFor(%q): %v", tc.skill, err)
			}
			for _, want := range tc.want {
				if !strings.Contains(skill, want) {
					t.Errorf("%s lacks the prompt rule %q", tc.skill, want)
				}
			}
		})
	}
}

// TestSkillHasHerdrCheck: the skill has Step 0 with the HERDR_PANE_ID check,
// the "anjir2 needs herdr" message, the "never edit code in this repository directly"
// rule, and Step 0 comes before "First time in a repository".
func TestSkillHasHerdrCheck(t *testing.T) {
	skill := skillText(t)

	// Check for HERDR_PANE_ID check
	if !strings.Contains(skill, "HERDR_PANE_ID") {
		t.Error("skill lacks HERDR_PANE_ID check")
	}

	// Check for the herdr message
	if !strings.Contains(skill, "anjir2 needs herdr; open Claude in a herdr pane.") {
		t.Error("skill lacks \"anjir2 needs herdr; open Claude in a herdr pane.\" message")
	}

	// Check for never edit code directly rule
	if !strings.Contains(skill, "never edit code in this repository directly") {
		t.Error("skill lacks \"never edit code in this repository directly\" rule")
	}

	// Check that Step 0 comes before "First time in a repository"
	step0Idx := strings.Index(skill, "## Step 0: are you inside herdr?")
	firstTimeIdx := strings.Index(skill, "## First time in a repository")
	if step0Idx == -1 {
		t.Error("skill lacks \"## Step 0: are you inside herdr?\" section")
	}
	if firstTimeIdx == -1 {
		t.Error("skill lacks \"## First time in a repository\" section")
	}
	if step0Idx != -1 && firstTimeIdx != -1 && step0Idx > firstTimeIdx {
		t.Error("Step 0 must come before \"First time in a repository\"")
	}
}

// TestSkillHasNoLeakedInstructions: the skill text does NOT contain leaked
// worker instructions that would be read as orders in a user's repository.
func TestSkillHasNoLeakedInstructions(t *testing.T) {
	skill := skillText(t)
	if strings.Contains(skill, "must not contradict") {
		t.Error("skill contains leaked instruction \"must not contradict\"")
	}
	if strings.Contains(skill, "change it to agree") {
		t.Error("skill contains leaked instruction \"change it to agree\"")
	}
}

// TestSkillNoForcesOneShot: the skill does NOT contain "forces one-shot";
// the text now says to pass NO --tier for a one-shot run.
func TestSkillNoForcesOneShot(t *testing.T) {
	skill := skillText(t)
	if strings.Contains(skill, "forces one-shot") {
		t.Error("skill contains \"forces one-shot\"; it should say to pass NO --tier for a one-shot run")
	}
}

// TestAllSkillsHaveMarkerAfterFrontmatter: every skill file in assets/skills
// must have the line {{.Marker}} directly after its frontmatter, so install
// can fill it and this cannot drift again.
func TestAllSkillsHaveMarkerAfterFrontmatter(t *testing.T) {
	for _, name := range SkillNames() {
		// Map skill name to seat using the same mapping install uses
		seatName, ok := seatOf(name)
		if !ok {
			t.Fatalf("SkillFor(%q): no seat mapping", name)
		}
		// Read the RAW file text through assets.Files without rendering
		data, err := assets.Files.ReadFile("skills/" + seatName + ".md")
		if err != nil {
			t.Fatalf("reading skills/%s.md: %v", seatName, err)
		}
		text := string(data)

		// Check that the text starts with "---\n"
		if !strings.HasPrefix(text, "---\n") {
			t.Errorf("%s does not start with frontmatter; first 120 runes: %.120q", name, text)
			continue
		}

		// Find the end of frontmatter (closed by "\n---\n")
		rest := text[len("---\n"):]
		idx := strings.Index(rest, "\n---\n")
		if idx == -1 {
			t.Errorf("%s frontmatter is not closed by \"\\n---\\n\"; text: %.120q", name, text)
			continue
		}

		// Get the line directly after the frontmatter
		afterFrontmatter := rest[idx+len("\n---\n"):]

		// Check that the line is exactly "{{.Marker}}\n" (13 characters + newline)
		expectedMarker := "{{.Marker}}\n"
		if !strings.HasPrefix(afterFrontmatter, expectedMarker) {
			t.Errorf("%s does not have {{.Marker}} directly after frontmatter; text there: %.120q", name, afterFrontmatter)
		}
	}
}

// TestArchitectSkillRules: each rule of the architect skill is present.
// A test fails when the production text loses the rule.
func TestArchitectSkillRules(t *testing.T) {
	skill, err := SkillFor(ArchitectSkill)
	if err != nil {
		t.Fatalf("SkillFor(ArchitectSkill): %v", err)
	}
	for _, tc := range []struct {
		rule string
		want []string
	}{
		{"ACTIVE guard", []string{"ACTIVE guard", "not an answerer who waits to be asked"}},
		{"OK or blocking verdict", []string{"OK", "blocking: <reason>"}},
		{"never write code, docs or tickets", []string{"never write code, docs or tickets"}},
		{"never merge, commit, push, rebuild or install", []string{"never merge, commit, push, rebuild or install", "never run `anjir2 run`"}},
		{"irreversible choices to user", []string{"Irreversible choices", "install, push, public, remote, cost"}},
		{"does not change any file in this repository", []string{"You do not change any file in this repository. The only things you may write are decisions", "anjir2 decision add", "anjir2 say --to manager --from architect", "your handoff, with", "anjir2 handoff write --seat architect", "Record a decision when you settle a question"}},
		{"handoff on request", []string{
			"## When your context fills up",
			"anjir2 handoff write --seat architect",
			"anjir2 clears this session 2 minutes after the handoff is stored",
		}},
		{"read before answer", []string{"Read before you answer", "anjir2 ls", "anjir2 show T-n", "anjir2 get", "anjir2 board --once"}},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			for _, want := range tc.want {
				if !strings.Contains(skill, want) {
					t.Errorf("architect skill lacks %q", want)
				}
			}
		})
	}
}

// TestSkillForTextAndCommentsSeats: the code-writer and code-reviewer skills, as
// SkillFor builds them, keep the marker line and the Text and comments section,
// and no template placeholder is left in them.
func TestSkillForTextAndCommentsSeats(t *testing.T) {
	for _, name := range []string{CodeWriterSkill, CodeReviewerSkill} {
		skill, err := SkillFor(name)
		if err != nil {
			t.Fatalf("SkillFor(%q): %v", name, err)
		}
		if !strings.Contains(skill, Marker+"\n") {
			t.Errorf("%s lacks the marker line", name)
		}
		if strings.Contains(skill, "{{") || strings.Contains(skill, "}}") {
			t.Errorf("%s still holds a placeholder", name)
		}
		if !strings.Contains(skill, "\n## Text and comments\n") {
			t.Errorf("%s lacks the Text and comments section", name)
		}
	}
}

// TestSkillHasUserRulesSection: every seat skill has the ## User rules section.
func TestSkillHasUserRulesSection(t *testing.T) {
	for _, name := range SkillNames() {
		skill, err := SkillFor(name)
		if err != nil {
			t.Fatalf("SkillFor(%q): %v", name, err)
		}
		if !strings.Contains(skill, "## User rules") {
			t.Errorf("%s lacks the ## User rules section", name)
		}
	}
}

// TestSkillCarriesPlaceholdersAndGuards: the embedded text keeps the four seat
// placeholders and names the commands and flags the guards rely on.
func TestSkillCarriesPlaceholdersAndGuards(t *testing.T) {
	b, err := assets.Files.ReadFile("skills/manager.md")
	if err != nil {
		t.Fatalf("read embedded skill: %v", err)
	}
	s := string(b)
	for _, want := range []string{"{{.Marker}}", "{{.Position}}", "{{.Duties}}", "{{.Profile}}", "anjir2 watchdog stop", "--decision", "anjir2 push ls"} {
		if !strings.Contains(s, want) {
			t.Errorf("embedded skill lacks %q", want)
		}
	}
}
