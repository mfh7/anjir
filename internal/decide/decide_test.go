package decide

import (
	"context"
	"testing"
)

// TestFolderTrustInside verifies folder-trust returns "yes" when Path equals Worktree.
func TestFolderTrustInside(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow access?",
		Path:     "/w/T-34",
		Worktree: "/w/T-34",
	}

	ans, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !answered {
		t.Fatal("Rules should answer folder-trust for equal paths")
	}
	if ans.Choice != "yes" {
		t.Errorf("got Choice %q, want \"yes\"", ans.Choice)
	}
	if ans.Source != "rules" {
		t.Errorf("got Source %q, want \"rules\"", ans.Source)
	}
}

// TestFolderTrustSubdir verifies folder-trust returns "yes" when Path is inside Worktree.
func TestFolderTrustSubdir(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow access?",
		Path:     "/w/T-34/internal/decide",
		Worktree: "/w/T-34",
	}

	ans, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !answered {
		t.Fatal("Rules should answer folder-trust for subdir")
	}
	if ans.Choice != "yes" {
		t.Errorf("got Choice %q, want \"yes\"", ans.Choice)
	}
}

// TestFolderTrustOutside verifies folder-trust does NOT answer when Path is outside Worktree.
func TestFolderTrustOutside(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow access?",
		Path:     "/other/project",
		Worktree: "/w/T-34",
	}

	_, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if answered {
		t.Fatal("Rules should not answer for path outside worktree")
	}
}

// TestFolderTrustSiblingPrefix verifies folder-trust does NOT answer for sibling with same prefix.
func TestFolderTrustSiblingPrefix(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow access?",
		Path:     "/w/T-1x",
		Worktree: "/w/T-1",
	}

	_, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if answered {
		t.Fatal("Rules should not answer for sibling directory with same prefix")
	}
}

// TestFolderTrustEscape verifies folder-trust does NOT answer when Path escapes with "..".
func TestFolderTrustEscape(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow access?",
		Path:     "/w/T-34/../other",
		Worktree: "/w/T-34",
	}

	_, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if answered {
		t.Fatal("Rules should not answer for path that escapes with ..")
	}
}

// TestFolderTrustEmptyWorktree verifies folder-trust does NOT answer when Worktree is empty.
func TestFolderTrustEmptyWorktree(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow access?",
		Path:     "/some/path",
		Worktree: "",
	}

	_, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if answered {
		t.Fatal("Rules should not answer when Worktree is empty")
	}
}

// TestFolderTrustRelativePath verifies folder-trust handles relative Path correctly.
func TestFolderTrustRelativePath(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow access?",
		Path:     "internal/decide",
		Worktree: "/w/T-34",
	}

	// Relative path "internal/decide" from absolute worktree should NOT be inside
	_, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if answered {
		t.Fatal("Rules should not answer for relative path that is not inside worktree")
	}
}

// TestActionNotAnsweredByRules verifies Rules does NOT answer action questions.
func TestActionNotAnsweredByRules(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:   "action",
		Text:   "Delete this file?",
		Action: "delete",
	}

	_, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if answered {
		t.Fatal("Rules should not answer action questions")
	}
}

// TestChoiceNotAnsweredByRules verifies Rules does NOT answer choice questions.
func TestChoiceNotAnsweredByRules(t *testing.T) {
	r := Rules{}
	q := Question{
		Kind:    "choice",
		Text:    "Pick an option",
		Options: []string{"a", "b"},
	}

	_, answered, err := r.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if answered {
		t.Fatal("Rules should not answer choice questions")
	}
}

// TestForbiddenActionNeverReachesDecider verifies forbidden actions return Decided=false without calling any decider.
func TestForbiddenActionNeverReachesDecider(t *testing.T) {
	forbiddenList := []string{"delete", "install", "push", "merge", "force-push", "remove", "rm", "uninstall", "publish", "release"}

	for _, action := range forbiddenList {
		t.Run(action, func(t *testing.T) {
			callCount := 0
			fakeDecider := fakeDecider{
				name: "fake",
				fn: func(ctx context.Context, q Question) (Answer, bool, error) {
					callCount++
					return Answer{Choice: "yes"}, true, nil
				},
			}

			c := Chain{Deciders: []Decider{fakeDecider}}
			q := Question{
				Kind:       "action",
				Text:       "Do it",
				Action:     action,
				Reversible: true,
			}

			result, err := c.Decide(context.Background(), q)
			if err != nil {
				t.Fatalf("Decide returned error: %v", err)
			}
			if result.Decided {
				t.Errorf("Decided should be false for forbidden action %q", action)
			}
			if callCount != 0 {
				t.Errorf("fake decider was called %d times, want 0", callCount)
			}
		})
	}
}

// TestForbiddenActionUpperCase verifies forbidden actions are case-insensitive.
func TestForbiddenActionUpperCase(t *testing.T) {
	callCount := 0
	fakeDecider := fakeDecider{
		name: "fake",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			callCount++
			return Answer{Choice: "yes"}, true, nil
		},
	}

	c := Chain{Deciders: []Decider{fakeDecider}}
	q := Question{
		Kind:       "action",
		Text:       "Do it",
		Action:     "DELETE",
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if result.Decided {
		t.Error("Decided should be false for DELETE (uppercase)")
	}
	if callCount != 0 {
		t.Errorf("fake decider was called %d times, want 0", callCount)
	}
}

// TestForbiddenWordInText verifies forbidden words in Text field are blocked.
func TestForbiddenWordInText(t *testing.T) {
	callCount := 0
	fakeDecider := fakeDecider{
		name: "fake",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			callCount++
			return Answer{Choice: "yes"}, true, nil
		},
	}

	tests := []struct {
		name   string
		text   string
		action string
	}{
		{"git push in text", "Allow git push?", ""},
		{"rm -rf in text", "Run rm -rf x", ""},
		{"brew install in text", "brew install y", ""},
		{"Delete with space in text", "Delete file", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			callCount = 0
			c := Chain{Deciders: []Decider{fakeDecider}}
			q := Question{
				Kind:       "choice",
				Text:       tt.text,
				Action:     tt.action,
				Reversible: true,
			}

			result, err := c.Decide(context.Background(), q)
			if err != nil {
				t.Fatalf("Decide returned error: %v", err)
			}
			if result.Decided {
				t.Errorf("Decided should be false for forbidden word in text: %q", tt.text)
			}
			if callCount != 0 {
				t.Errorf("fake decider was called %d times, want 0", callCount)
			}
		})
	}
}

// TestForbiddenWordInOptions verifies forbidden words in Options field are blocked.
func TestForbiddenWordInOptions(t *testing.T) {
	callCount := 0
	fakeDecider := fakeDecider{
		name: "fake",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			callCount++
			return Answer{Choice: "yes"}, true, nil
		},
	}

	c := Chain{Deciders: []Decider{fakeDecider}}
	q := Question{
		Kind:       "choice",
		Text:       "What to do?",
		Options:    []string{"push changes", "save locally"},
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if result.Decided {
		t.Error("Decided should be false for forbidden word in options")
	}
	if callCount != 0 {
		t.Errorf("fake decider was called %d times, want 0", callCount)
	}
}

// TestModelDeciderIgnoredForForbiddenAction verifies a model decider that answers a forbidden action is ignored.
func TestModelDeciderIgnoredForForbiddenAction(t *testing.T) {
	modelCalled := false
	modelDecider := fakeDecider{
		name: "model",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			modelCalled = true
			return Answer{Choice: "yes", Source: "model"}, true, nil
		},
	}

	c := Chain{Deciders: []Decider{modelDecider}}
	q := Question{
		Kind:       "action",
		Text:       "Delete file",
		Action:     "delete",
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if result.Decided {
		t.Error("Decided should be false when action is forbidden")
	}
	if modelCalled {
		t.Error("model decider should NOT have been called (forbidden actions are rejected before any decider)")
	}
}

// TestFirstAnswerWins verifies the first decider that answers wins.
func TestFirstAnswerWins(t *testing.T) {
	firstCalled := false
	secondCalled := false

	first := fakeDecider{
		name: "first",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			firstCalled = true
			return Answer{Choice: "yes", Source: "first"}, true, nil
		},
	}
	second := fakeDecider{
		name: "second",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			secondCalled = true
			return Answer{Choice: "no", Source: "second"}, true, nil
		},
	}

	c := Chain{Deciders: []Decider{first, second}}
	q := Question{
		Kind:       "folder-trust",
		Text:       "Allow?",
		Path:       "/w/T-34",
		Worktree:   "/w/T-34",
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !result.Decided {
		t.Fatal("Decided should be true")
	}
	if result.Answer.Choice != "yes" {
		t.Errorf("got Choice %q, want \"yes\" (from first)", result.Answer.Choice)
	}
	if result.Answer.Source != "first" {
		t.Errorf("got Source %q, want \"first\"", result.Answer.Source)
	}
	if !firstCalled {
		t.Error("first decider should have been called")
	}
	if secondCalled {
		t.Error("second decider should not have been called (first answered)")
	}
}

// TestErroringDeciderSkippedAndRecorded verifies an erroring decider is skipped and its error is in trail.
func TestErroringDeciderSkippedAndRecorded(t *testing.T) {
	errorDecider := fakeDecider{
		name: "errorDecider",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			return Answer{}, false, context.DeadlineExceeded
		},
	}
	goodDecider := fakeDecider{
		name: "goodDecider",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			return Answer{Choice: "yes", Source: "goodDecider"}, true, nil
		},
	}

	c := Chain{Deciders: []Decider{errorDecider, goodDecider}}
	q := Question{
		Kind:       "folder-trust",
		Text:       "Allow?",
		Path:       "/w/T-34",
		Worktree:   "/w/T-34",
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !result.Decided {
		t.Fatal("Decided should be true (goodDecider answered)")
	}
	if result.Answer.Source != "goodDecider" {
		t.Errorf("got Source %q, want \"goodDecider\"", result.Answer.Source)
	}

	// Check trail has the error
	found := false
	for _, entry := range result.Trail {
		if entry == "errorDecider: context deadline exceeded" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("trail should contain error entry, got: %v", result.Trail)
	}
}

// TestDeciderNoAnswerRecordedInTrail verifies a decider that does not answer adds "name: no answer" to trail.
func TestDeciderNoAnswerRecordedInTrail(t *testing.T) {
	skipDecider := fakeDecider{
		name: "skipDecider",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			return Answer{}, false, nil
		},
	}
	answerDecider := fakeDecider{
		name: "answerDecider",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			return Answer{Choice: "yes", Source: "answerDecider"}, true, nil
		},
	}

	c := Chain{Deciders: []Decider{skipDecider, answerDecider}}
	q := Question{
		Kind:       "folder-trust",
		Text:       "Allow?",
		Path:       "/w/T-34",
		Worktree:   "/w/T-34",
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !result.Decided {
		t.Fatal("Decided should be true")
	}

	// Check trail has "no answer" entry
	found := false
	for _, entry := range result.Trail {
		if entry == "skipDecider: no answer" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("trail should contain \"skipDecider: no answer\", got: %v", result.Trail)
	}
}

// TestContextCancelled verifies context cancellation returns the context error.
func TestContextCancelled(t *testing.T) {
	slowDecider := fakeDecider{
		name: "slowDecider",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			<-ctx.Done()
			return Answer{}, false, ctx.Err()
		},
	}

	c := Chain{Deciders: []Decider{slowDecider}}
	q := Question{
		Kind:       "folder-trust",
		Text:       "Allow?",
		Path:       "/w/T-34",
		Worktree:   "/w/T-34",
		Reversible: true,
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	_, err := c.Decide(ctx, q)
	if err != context.Canceled {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

// TestContextCancelledDuringAdapter verifies context cancellation during adapter returns error.
func TestContextCancelledDuringAdapter(t *testing.T) {
	cancelled := false
	cancelFunc := func() {}

	adapter := fakeDecider{
		name: "adapter",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			cancelFunc()
			// Simulate checking context after cancellation
			<-ctx.Done()
			cancelled = true
			return Answer{}, false, ctx.Err()
		},
	}

	c := Chain{Deciders: []Decider{adapter}}
	q := Question{
		Kind:       "folder-trust",
		Text:       "Allow?",
		Path:       "/w/T-34",
		Worktree:   "/w/T-34",
		Reversible: true,
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancelFunc = cancel

	_, err := c.Decide(ctx, q)
	if err != context.Canceled {
		t.Errorf("got error %v, want context.Canceled", err)
	}
	if !cancelled {
		t.Error("adapter should have been cancelled")
	}
}

// TestNobodyAnswersReturnsDecidedFalse verifies when no decider answers, Decided=false.
func TestNobodyAnswersReturnsDecidedFalse(t *testing.T) {
	skipDecider := fakeDecider{
		name: "skipDecider",
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			return Answer{}, false, nil
		},
	}

	c := Chain{Deciders: []Decider{skipDecider}}
	q := Question{
		Kind:       "folder-trust",
		Text:       "Allow?",
		Path:       "/other",
		Worktree:   "/w/T-34",
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if result.Decided {
		t.Error("Decided should be false when nobody answers")
	}
}

// TestEventLineRules verifies EventLine format for rules (no probability).
func TestEventLineRules(t *testing.T) {
	a := Answer{
		Choice: "yes",
		Source: "rules",
	}
	q := Question{Kind: "folder-trust"}

	line := a.EventLine(q)
	want := "folder-trust: yes by rules"
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

// TestEventLineModelWithProbability verifies EventLine format for model with probability.
func TestEventLineModelWithProbability(t *testing.T) {
	p := 0.95
	a := Answer{
		Choice:      "yes",
		Probability: &p,
		Source:      "openai_compat",
		Provider:    "kenari",
		Model:       "qwen3-5-397b-a17b:free",
	}
	q := Question{Kind: "folder-trust"}

	line := a.EventLine(q)
	want := "folder-trust: yes by openai_compat (kenari/qwen3-5-397b-a17b:free) p=0.95"
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

// TestEventLineModelWithoutProbability verifies EventLine format for model without probability (p=empty).
func TestEventLineModelWithoutProbability(t *testing.T) {
	a := Answer{
		Choice:   "yes",
		Source:   "openai_compat",
		Provider: "kenari",
		Model:    "qwen3-5-397b-a17b:free",
	}
	q := Question{Kind: "folder-trust"}

	line := a.EventLine(q)
	want := "folder-trust: yes by openai_compat (kenari/qwen3-5-397b-a17b:free) p=empty"
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

// TestEventLineModelOnlyNoProvider verifies EventLine format for model without provider.
func TestEventLineModelOnlyNoProvider(t *testing.T) {
	p := 0.90
	a := Answer{
		Choice:      "yes",
		Probability: &p,
		Source:      "local_model",
		Model:       "local",
	}
	q := Question{Kind: "folder-trust"}

	line := a.EventLine(q)
	want := "folder-trust: yes by local_model (local) p=0.90"
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

// TestEventLineProviderOnly verifies EventLine format for provider without model.
func TestEventLineProviderOnly(t *testing.T) {
	p := 0.85
	a := Answer{
		Choice:      "yes",
		Probability: &p,
		Source:      "remote",
		Provider:    "openai",
	}
	q := Question{Kind: "folder-trust"}

	line := a.EventLine(q)
	want := "folder-trust: yes by remote (openai) p=0.85"
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

// TestEventLineLongTextCutTo200 verifies EventLine is cut to 200 runes.
func TestEventLineLongTextCutTo200(t *testing.T) {
	p := 0.95
	a := Answer{
		Choice:      "yes",
		Probability: &p,
		Source:      "openai_compat",
		Provider:    "verylongprovidernameverylongprovidernameverylongprovidername",
		Model:       "verylongmodelnamethatmakesitexceed200characterswhencombinedwitheverythingelseintheeventlineverylongmodelname",
	}
	q := Question{Kind: "folder-trust"}

	line := a.EventLine(q)
	if len(line) > 200 {
		t.Errorf("EventLine length %d exceeds 200 runes", len(line))
	}
}

// TestEventLineUnicode verifies EventLine handles Unicode correctly when truncating.
func TestEventLineUnicode(t *testing.T) {
	p := 0.95
	a := Answer{
		Choice:      "yes",
		Probability: &p,
		Source:      "model",
		Provider:    "provider",
		Model:       "日本語モデル名テスト",
	}
	q := Question{Kind: "folder-trust"}

	line := a.EventLine(q)
	// Should not panic and should be valid UTF-8
	if len(line) > 200 {
		t.Errorf("EventLine length %d exceeds 200 runes", len(line))
	}
}

// TestUserLine verifies UserLine format.
func TestUserLine(t *testing.T) {
	q := Question{Kind: "folder-trust"}
	trail := []string{"rules: no answer", "model: unreachable"}

	line := UserLine(q, trail)
	// Should contain "folder-trust: asked the user" and the trail
	if !contains(line, "folder-trust: asked the user") {
		t.Errorf("UserLine should contain \"folder-trust: asked the user\", got %q", line)
	}
	if !contains(line, "rules: no answer") {
		t.Errorf("UserLine should contain trail entry, got %q", line)
	}
	if len(line) > 200 {
		t.Errorf("UserLine length %d exceeds 200 runes", len(line))
	}
}

// TestUserLineLongTrailCut verifies UserLine with long trail is cut to 200 runes.
func TestUserLineLongTrailCut(t *testing.T) {
	q := Question{Kind: "action"}
	trail := []string{
		"verylongtrailentrythatshouldbecutverylongtrailentrythatshouldbecut",
		"anotherlongtrailentrythatshouldalsobecutanotherlongtrailentrythatshouldalsobecut",
		"yetanotherlongtrailentryyetanotherlongtrailentryyetanotherlongtrailentry",
	}

	line := UserLine(q, trail)
	if len(line) > 200 {
		t.Errorf("UserLine length %d exceeds 200 runes", len(line))
	}
}

// TestUserLineUnicode verifies UserLine handles Unicode correctly when truncating.
func TestUserLineUnicode(t *testing.T) {
	q := Question{Kind: "choice"}
	trail := []string{"日本語のトレイルエントリーが非常に長い場合のテスト"}

	line := UserLine(q, trail)
	if len(line) > 200 {
		t.Errorf("UserLine length %d exceeds 200 runes", len(line))
	}
}

// TestChainWithOnlyRulesDecider verifies chain works with only rules decider.
func TestChainWithOnlyRulesDecider(t *testing.T) {
	c := Chain{Deciders: []Decider{Rules{}}}

	// folder-trust inside worktree -> answered
	q1 := Question{
		Kind:     "folder-trust",
		Text:     "Allow?",
		Path:     "/w/T-34",
		Worktree: "/w/T-34",
	}
	result1, err := c.Decide(context.Background(), q1)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !result1.Decided {
		t.Error("Should be decided for folder-trust inside worktree")
	}
	if result1.Answer.Choice != "yes" {
		t.Errorf("got Choice %q, want \"yes\"", result1.Answer.Choice)
	}

	// folder-trust outside worktree -> not answered
	q2 := Question{
		Kind:     "folder-trust",
		Text:     "Allow?",
		Path:     "/other",
		Worktree: "/w/T-34",
	}
	result2, err := c.Decide(context.Background(), q2)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if result2.Decided {
		t.Error("Should not be decided for folder-trust outside worktree")
	}
}

// TestTruncateRunes verifies truncateRunes handles UTF-8 correctly.
func TestTruncateRunes(t *testing.T) {
	tests := []struct {
		input string
		n     int
		want  string
	}{
		{"hello", 5, "hello"},
		{"hello", 3, "hel"},
		{"日本語", 3, "日本語"},
		{"日本語", 2, "日本"},
		{"hello 世界", 7, "hello 世"},
		{"hello 世界", 6, "hello "},
	}

	for _, tt := range tests {
		got := truncateRunes(tt.input, tt.n)
		if got != tt.want {
			t.Errorf("truncateRunes(%q, %d) = %q, want %q", tt.input, tt.n, got, tt.want)
		}
	}
}

// TestDeciderNameTruncatedInTrail verifies decider names over 120 runes are truncated in trail.
func TestDeciderNameTruncatedInTrail(t *testing.T) {
	longName := ""
	for i := 0; i < 130; i++ {
		longName += "a"
	}

	errorDecider := fakeDecider{
		name: longName,
		fn: func(ctx context.Context, q Question) (Answer, bool, error) {
			return Answer{}, false, context.DeadlineExceeded
		},
	}

	c := Chain{Deciders: []Decider{errorDecider}}
	q := Question{
		Kind:       "folder-trust",
		Text:       "Allow?",
		Path:       "/w/T-34",
		Worktree:   "/w/T-34",
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}

	// Trail entry should have truncated name
	if len(result.Trail) == 0 {
		t.Fatal("trail should not be empty")
	}
	entry := result.Trail[0]
	// Name should be truncated to 120 runes
	colonIdx := indexOfRune(entry, ':')
	if colonIdx == -1 {
		t.Fatalf("trail entry should contain ':'")
	}
	namePart := entry[:colonIdx]
	if len([]rune(namePart)) > 120 {
		t.Errorf("decider name in trail should be at most 120 runes, got %d", len([]rune(namePart)))
	}
}

// TestContainsWord verifies word boundary detection.
func TestContainsWord(t *testing.T) {
	tests := []struct {
		s    string
		word string
		want bool
	}{
		{"git push", "push", true},
		{"pushing", "push", false},
		{"rm -rf", "rm", true},
		{"remove", "rm", false},
		{"delete file", "delete", true},
		{"deleted", "delete", false},
		{"install pkg", "install", true},
		{"uninstall", "install", false},
	}

	for _, tt := range tests {
		got := containsWord(tt.s, tt.word)
		if got != tt.want {
			t.Errorf("containsWord(%q, %q) = %v, want %v", tt.s, tt.word, got, tt.want)
		}
	}
}

// fakeDecider is a test helper that implements Decider.
type fakeDecider struct {
	name string
	fn   func(context.Context, Question) (Answer, bool, error)
}

func (f fakeDecider) Name() string {
	return f.name
}

func (f fakeDecider) Decide(ctx context.Context, q Question) (Answer, bool, error) {
	return f.fn(ctx, q)
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && findSubstring(s, substr)
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func indexOfRune(s string, r rune) int {
	for i, c := range s {
		if c == r {
			return i
		}
	}
	return -1
}
