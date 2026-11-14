package architect

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fakePaneSender is a test double that records Notify calls and can be told to fail.
type fakePaneSender struct {
	notifyFunc func(ctx context.Context, pane, text string) error
	calls      []call
}
type call struct {
	pane string
	text string
}

func (f *fakePaneSender) Notify(ctx context.Context, pane, text string) error {
	f.calls = append(f.calls, call{pane: pane, text: text})
	if f.notifyFunc != nil {
		return f.notifyFunc(ctx, pane, text)
	}
	return nil
}

func (f *fakePaneSender) reset() {
	f.calls = nil
}

// TestSplitMessageShortTextUnchanged: a text of at most max runes is returned as one part.
func TestSplitMessageShortTextUnchanged(t *testing.T) {
	text := "Hello, World!"
	parts := SplitMessage(text, 600)
	if len(parts) != 1 {
		t.Fatalf("SplitMessage = %v, want one part", parts)
	}
	if parts[0] != text {
		t.Errorf("part = %q, want %q", parts[0], text)
	}
}

// TestSplitMessageExactlyMaxRunes: a text of exactly max runes stays one part.
func TestSplitMessageExactlyMaxRunes(t *testing.T) {
	text := strings.Repeat("a", 600)
	parts := SplitMessage(text, 600)
	if len(parts) != 1 {
		t.Fatalf("SplitMessage = %v, want one part", parts)
	}
	if len([]rune(parts[0])) != 600 {
		t.Errorf("part has %d runes, want 600", len([]rune(parts[0])))
	}
}

// TestSplitMessageOneRuneOver: a text of max+1 runes becomes two parts.
func TestSplitMessageOneRuneOver(t *testing.T) {
	text := strings.Repeat("a", 601)
	parts := SplitMessage(text, 600)
	if len(parts) != 2 {
		t.Fatalf("SplitMessage = %d parts, want 2", len(parts))
	}
	// First part: "(1/2) " + 594 runes = 600
	// Second part: "(2/2) " + 7 runes = 13
	for i, part := range parts {
		runes := len([]rune(part))
		if runes > 600 {
			t.Errorf("part %d has %d runes, want <= 600", i, runes)
		}
	}
}

// TestSplitMessageMultiByteCharacters: a text with multi-byte characters is never cut inside a character.
func TestSplitMessageMultiByteCharacters(t *testing.T) {
	// Each "你好" is 6 bytes but 2 runes
	text := strings.Repeat("你好", 400) // 800 runes, 2400 bytes
	parts := SplitMessage(text, 600)

	for i, part := range parts {
		// Check that every rune is valid UTF-8
		runes := []rune(part)
		if len(runes) > 600 {
			t.Errorf("part %d has %d runes, want <= 600", i, len(runes))
		}
		// Check that the part is valid UTF-8
		if !utf8.ValidString(part) {
			t.Errorf("part %d is not valid UTF-8: %q", i, part)
		}
	}

	// Reconstruct and compare
	var original strings.Builder
	for _, part := range parts {
		_, after, ok := strings.Cut(part, ") ")
		if ok {
			original.WriteString(after)
		} else {
			original.WriteString(part)
		}
	}
	if original.String() != text {
		t.Error("reconstructed text does not match original")
	}
}

// TestSplitMessageNoSpace: a text with no space is broken at the rune boundary.
func TestSplitMessageNoSpace(t *testing.T) {
	text := strings.Repeat("a", 1500)
	parts := SplitMessage(text, 600)

	for i, part := range parts {
		runes := len([]rune(part))
		if runes > 600 {
			t.Errorf("part %d has %d runes, want <= 600", i, runes)
		}
		// Check prefix format
		if !strings.HasPrefix(part, "(") {
			t.Errorf("part %d does not start with prefix", i)
		}
	}
}

// TestSplitMessageBreaksAtLastSpace: a long text with spaces is broken at the last space.
func TestSplitMessageBreaksAtLastSpace(t *testing.T) {
	text := "This is a long text with many spaces that should be broken at the last space before the limit to avoid cutting words in half"
	parts := SplitMessage(text, 60)

	for i, part := range parts {
		runes := len([]rune(part))
		if runes > 60 {
			t.Errorf("part %d has %d runes, want <= 60", i, runes)
		}
		// No part should start with a space (after the prefix)
		_, after, ok := strings.Cut(part, ") ")
		if ok && strings.HasPrefix(after, " ") {
			t.Errorf("part %d starts with a space after prefix: %q", i, part)
		}
	}
}

// TestSplitMessageNoEmptyParts: no part is empty.
func TestSplitMessageNoEmptyParts(t *testing.T) {
	text := strings.Repeat("word ", 200)
	parts := SplitMessage(text, 600)

	for i, part := range parts {
		if part == "" {
			t.Errorf("part %d is empty", i)
		}
	}
}

// TestSplitMessageNumberedPrefixes: parts are numbered (i/n) with n known before prefixes are written.
func TestSplitMessageNumberedPrefixes(t *testing.T) {
	text := strings.Repeat("a", 1500)
	parts := SplitMessage(text, 600)

	// Check that all prefixes have the same n
	var expectedN int
	for i, part := range parts {
		// Prefix format is "(i/n) ", so cut on ") " to get "(i/n"
		prefix, _, ok := strings.Cut(part, ") ")
		if !ok {
			t.Errorf("part %d has no prefix", i)
			continue
		}
		// Parse (i/n) - prefix should be "(i/n"
		if len(prefix) < 4 || prefix[0] != '(' {
			t.Errorf("part %d has invalid prefix format: %q", i, prefix)
			continue
		}
		// Extract n from prefix "(i/n"
		slashPos := strings.Index(prefix, "/")
		if slashPos < 0 {
			t.Errorf("part %d prefix has no slash: %q", i, prefix)
			continue
		}
		// n is everything after the slash: "n"
		nStr := prefix[slashPos+1:]
		n, err := strconv.Atoi(nStr)
		if err != nil {
			t.Errorf("part %d n is not a number: %q", i, nStr)
			continue
		}
		if i == 0 {
			expectedN = n
		} else if n != expectedN {
			t.Errorf("part %d has n=%d, want %d", i, n, expectedN)
		}
	}
}

// openTestLedger opens a fresh ledger in a temporary directory for app tests.
func openTestLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	l, err := ledger.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// TestFeedArchitectNoPaneSetting: no pane setting pushes nothing and leaves the cursor unset.
func TestFeedArchitectNoPaneSetting(t *testing.T) {
	l := openTestLedger(t)

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
	if len(fake.calls) != 0 {
		t.Errorf("calls = %v, want none", fake.calls)
	}

	// Cursor should be unset
	if _, ok, err := l.Setting(CursorKey); err != nil || ok {
		t.Errorf("cursor = %v, %v, want unset", ok, err)
	}
}

// TestFeedArchitectFirstUse: first use sets the cursor to the current max id and pushes nothing.
func TestFeedArchitectFirstUse(t *testing.T) {
	l := openTestLedger(t)

	// Add some events
	id, _ := l.NewTask("task", "one-shot", "")
	_ = l.AddEvent(id, "report", "first report")
	_ = l.AddEvent(id, "merge", "merged")
	_ = l.AddEvent(id, "test", "pass")

	// Set the pane
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0 on first use", count)
	}
	if len(fake.calls) != 0 {
		t.Errorf("calls = %v, want none on first use", fake.calls)
	}

	// Cursor should be set to max event id (3)
	cursorStr, ok, err := l.Setting(CursorKey)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("cursor not set")
	}
	cursor, err := strconv.ParseInt(cursorStr, 10, 64)
	if err != nil {
		t.Fatalf("cursor is not a number: %v", err)
	}
	if cursor != 3 {
		t.Errorf("cursor = %d, want 3", cursor)
	}
}

// TestFeedArchitectClaimHeldByAnother: a claim held by another owner makes the call return 0, nil without reading events.
func TestFeedArchitectClaimHeldByAnother(t *testing.T) {
	l := openTestLedger(t)

	id, _ := l.NewTask("task", "one-shot", "")
	_ = l.AddEvent(id, "report", "report")
	if err := l.SetSetting(CursorKey, "0"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	// Another owner holds the claim with a long TTL
	if won, err := l.Claim(claimKey, "other-owner", 10*time.Second); err != nil || !won {
		t.Fatalf("claim: %v, %v", won, err)
	}

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
	if len(fake.calls) != 0 {
		t.Errorf("calls = %v, want none", fake.calls)
	}
}

// TestFeedArchitectCursorInvalid: a cursor that is not a number is an error.
func TestFeedArchitectCursorInvalid(t *testing.T) {
	l := openTestLedger(t)

	if err := l.SetSetting(CursorKey, "not-a-number"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	_, err := Feed(context.Background(), fake, l, "test-owner")
	if err == nil {
		t.Fatal("Feed: expected error for invalid cursor, got nil")
	}
}

// TestFeedArchitectEmptyPane: an empty pane setting returns 0, nil.
func TestFeedArchitectEmptyPane(t *testing.T) {
	l := openTestLedger(t)

	if err := l.SetSetting(PaneKey, ""); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
}

// TestSplitMessagePartLengthsCountedInRunes: every part is <= 600 runes counted in runes.
func TestSplitMessagePartLengthsCountedInRunes(t *testing.T) {
	// Create a text with multi-byte characters
	text := strings.Repeat("你好", 500) // 1000 runes
	parts := SplitMessage(text, 600)

	for i, part := range parts {
		runes := len([]rune(part))
		if runes > 600 {
			t.Errorf("part %d has %d runes, want <= 600", i, runes)
		}
	}
}

// TestSplitMessageNoPartStartsWithSpace: no part starts with a space after the prefix.
func TestSplitMessageNoPartStartsWithSpace(t *testing.T) {
	text := "word1 word2 word3 word4 word5 word6 word7 word8 word9 word10 " + strings.Repeat("x", 500)
	parts := SplitMessage(text, 600)

	for i, part := range parts {
		_, after, ok := strings.Cut(part, ") ")
		if ok && after != "" && after[0] == ' ' {
			t.Errorf("part %d starts with space after prefix: %q", i, part)
		}
	}
}

// TestFeedArchitectReleasesClaimOnSuccess: the claim is released after successful feed.
func TestFeedArchitectReleasesClaimOnSuccess(t *testing.T) {
	l := openTestLedger(t)

	id, _ := l.NewTask("task", "one-shot", "")
	_ = l.AddEvent(id, "report", "report")
	if err := l.SetSetting(CursorKey, "0"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	_, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}

	// Claim should be released, so another owner can take it
	if won, err := l.Claim(claimKey, "new-owner", 10); err != nil || !won {
		t.Errorf("claim after success = %v, %v, want true", won, err)
	}
}

// TestSplitMessageIntegration: split and reconstruct a long message.
func TestSplitMessageIntegration(t *testing.T) {
	// Create a realistic message
	text := "T-1 report: This is a very long report message that exceeds the maximum allowed length of 600 runes. " +
		"It contains multiple sentences and should be split properly at word boundaries. " +
		"The split should preserve the meaning and not cut words in half. " +
		"This is important for readability and proper display in the architect pane. " +
		"We need to ensure that each part is within the limit while maintaining coherence. " +
		"Let's add more text to make sure we exceed the limit significantly. " +
		strings.Repeat("More text. ", 10)

	parts := SplitMessage(text, 600)

	if len(parts) == 0 {
		t.Fatal("no parts returned")
	}

	// Check all parts are within limit
	for i, part := range parts {
		runes := len([]rune(part))
		if runes > 600 {
			t.Errorf("part %d has %d runes, want <= 600", i, runes)
		}
		if runes == 0 {
			t.Errorf("part %d is empty", i)
		}
	}

	// Reconstruct and verify
	var reconstructed strings.Builder
	for _, part := range parts {
		_, after, ok := strings.Cut(part, ") ")
		if ok {
			reconstructed.WriteString(after)
		} else {
			reconstructed.WriteString(part)
		}
	}

	if reconstructed.String() != text {
		t.Error("reconstructed text does not match original")
	}
}

// TestSplitMessagePropertyTest: property test over text lengths 1..12000 runes.
func TestSplitMessagePropertyTest(t *testing.T) {
	// Test lengths: include values near 9 to 10 parts and 99 to 100 parts
	// With 600 max and ~6 rune prefix, each part holds ~594 runes of content
	// 9 parts ~= 5346 runes, 10 parts ~= 5940 runes
	// 99 parts ~= 58806 runes (too long), so we test up to 12000 which gives ~20 parts
	testLengths := []int{
		1, 2, 10, 100, 500, 594, 595, 600, 601, 1000,
		5000, 5300, 5340, 5346, 5350, 5400, 5900, 5940, 5950, 6000,
		7000, 8000, 9000, 10000, 11000, 12000,
	}

	for _, length := range testLengths {
		t.Run(fmt.Sprintf("length_%d", length), func(t *testing.T) {
			// Build text with words of mixed length 1..12 runes separated by single spaces
			text := buildMixedLengthText(length)
			parts := SplitMessage(text, 600)
			validateSplitResult(t, text, parts, 600)
		})
	}

	// Test variant: text with no spaces
	t.Run("no_spaces", func(t *testing.T) {
		text := strings.Repeat("a", 1500)
		parts := SplitMessage(text, 600)
		validateSplitResult(t, text, parts, 600)
	})

	// Test variant: multi-byte runes
	t.Run("multi_byte", func(t *testing.T) {
		text := strings.Repeat("你好世界", 500) // 4 runes per repetition
		parts := SplitMessage(text, 600)
		validateSplitResult(t, text, parts, 600)
	})
}

// buildMixedLengthText builds a text of approximately n runes using words of length 1..12.
func buildMixedLengthText(n int) string {
	var sb strings.Builder
	pos := 0
	wordLen := 1
	for pos < n {
		if pos > 0 {
			sb.WriteRune(' ')
			pos++
		}
		// Use word length cycling through 1..12
		actualLen := wordLen
		if pos+actualLen > n {
			actualLen = n - pos
		}
		for i := 0; i < actualLen && pos+i < n; i++ {
			sb.WriteRune('a' + rune(i%26))
		}
		pos += actualLen
		wordLen++
		if wordLen > 12 {
			wordLen = 1
		}
	}
	return sb.String()
}

// validateSplitResult validates the split result against the requirements.
func validateSplitResult(t *testing.T, original string, parts []string, max int) {
	t.Helper()
	n := len(parts)
	if n == 0 {
		t.Fatal("no parts returned")
	}

	// Extract bodies and validate prefixes
	var bodies []string
	for i, part := range parts {
		// Check prefix format: "(i/n) " - but only if text was split (n > 1) or if the part has a prefix
		// A text of at most max runes is returned unchanged as one part (no prefix)
		var body string
		if n == 1 && len([]rune(original)) <= max {
			// Short text: returned unchanged, no prefix
			body = part
			if part != original {
				t.Errorf("part 0 = %q, want unchanged original %q", part, original)
			}
		} else {
			// Split text: has prefix
			expectedPrefix := fmt.Sprintf("(%d/%d) ", i+1, n)
			if !strings.HasPrefix(part, expectedPrefix) {
				t.Errorf("part %d: prefix = %q, want %q", i, part[:min(len(part), 10)], expectedPrefix)
			}
			body = strings.TrimPrefix(part, expectedPrefix)
		}
		bodies = append(bodies, body)

		// Check part length (including prefix)
		if len([]rune(part)) > max {
			t.Errorf("part %d has %d runes, want <= %d", i, len([]rune(part)), max)
		}

		// Check no empty body
		if body == "" {
			t.Errorf("part %d has empty body", i)
		}
	}

	// Check reconstruction: removing all whitespace from original equals removing all whitespace from joined bodies
	origNoSpace := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, original)

	var joinedBodies strings.Builder
	for _, body := range bodies {
		joinedBodies.WriteString(body)
	}
	joinedNoSpace := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, joinedBodies.String())

	if origNoSpace != joinedNoSpace {
		t.Error("reconstructed text (no spaces) does not match original (no spaces)")
	}
}

// TestSplitMessageAbout1180Runes: a text of about 1180 runes with many spaces.
func TestSplitMessageAbout1180Runes(t *testing.T) {
	// Build text with many spaces: words of 5 runes separated by 2 spaces
	var sb strings.Builder
	for i := 0; i < 170; i++ {
		if i > 0 {
			sb.WriteString("  ")
		}
		sb.WriteString("word")
		sb.WriteRune(rune('a' + rune(i%26)))
	}
	text := sb.String()
	// Trim to about 1180 runes
	runes := []rune(text)
	if len(runes) > 1180 {
		text = string(runes[:1180])
	}

	parts := SplitMessage(text, 600)
	validateSplitResult(t, text, parts, 600)
}

// TestSplitMessageAbout6000Runes: a text of about 6000 runes (n >= 10).
func TestSplitMessageAbout6000Runes(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 1000; i++ {
		if i > 0 {
			sb.WriteRune(' ')
		}
		sb.WriteString("word")
		sb.WriteRune(rune('a' + rune(i%26)))
	}
	text := sb.String()
	runes := []rune(text)
	if len(runes) > 6000 {
		text = string(runes[:6000])
	}

	parts := SplitMessage(text, 600)
	validateSplitResult(t, text, parts, 600)

	// Verify n >= 10
	if len(parts) < 10 {
		t.Errorf("got %d parts, want >= 10", len(parts))
	}
}

// TestSplitMessageExactly10Parts: a text that yields exactly 10 parts.
func TestSplitMessageExactly10Parts(t *testing.T) {
	// Find a length that gives exactly 10 parts by trying different lengths
	// With 600 max and ~6 rune prefix, each part holds ~594 runes
	// 10 parts would be around 5940 runes of content
	for length := 5500; length <= 6500; length++ {
		text := strings.Repeat("x ", length/2)
		runes := []rune(text)
		if len(runes) > length {
			text = string(runes[:length])
		}
		parts := SplitMessage(text, 600)
		if len(parts) == 10 {
			validateSplitResult(t, text, parts, 600)
			return
		}
	}
	t.Fatal("could not find a text that yields exactly 10 parts")
}

// TestSplitMessageExactly100Parts: a text that yields exactly 100 parts.
func TestSplitMessageExactly100Parts(t *testing.T) {
	// 100 parts would be around 59400 runes of content
	// This is a large text, so we build it carefully
	for length := 55000; length <= 65000; length += 100 {
		text := strings.Repeat("x ", length/2)
		runes := []rune(text)
		if len(runes) > length {
			text = string(runes[:length])
		}
		parts := SplitMessage(text, 600)
		if len(parts) == 100 {
			validateSplitResult(t, text, parts, 600)
			return
		}
	}
	t.Fatal("could not find a text that yields exactly 100 parts")
}

// TestSplitMessageNoSpaceTexts: comprehensive test for no-space texts.
// Tests every length from 1 to 15000 in steps of 37, plus 14300 and 14301.
func TestSplitMessageNoSpaceTexts(t *testing.T) {
	// Test lengths: 1 to 15000 in steps of 37, plus 14300 and 14301
	testLengths := make([]int, 0)
	for length := 1; length <= 15000; length += 37 {
		testLengths = append(testLengths, length)
	}
	testLengths = append(testLengths, 14300, 14301)

	for _, length := range testLengths {
		t.Run(fmt.Sprintf("length_%d", length), func(t *testing.T) {
			text := strings.Repeat("a", length)
			parts := SplitMessage(text, 600)

			n := len(parts)
			if n == 0 {
				t.Fatal("no parts returned")
			}

			// Validate each part
			var bodies []string
			for i, part := range parts {
				// A text of at most max runes is returned unchanged as one part (no prefix)
				var body string
				if n == 1 && len([]rune(text)) <= 600 {
					// Short text: returned unchanged, no prefix
					body = part
					if part != text {
						t.Errorf("part 0 = %q, want unchanged original %q", part, text)
					}
				} else {
					// Split text: has prefix
					expectedPrefix := fmt.Sprintf("(%d/%d) ", i+1, n)
					if !strings.HasPrefix(part, expectedPrefix) {
						t.Errorf("part %d: prefix = %q, want %q", i, part[:min(len(part), 10)], expectedPrefix)
					}
					body = strings.TrimPrefix(part, expectedPrefix)
				}
				bodies = append(bodies, body)

				// Check part length (including prefix) - must be <= 600 runes
				partRunes := len([]rune(part))
				if partRunes > 600 {
					t.Errorf("part %d has %d runes, want <= 600", i, partRunes)
				}

				// Check no empty body
				if body == "" {
					t.Errorf("part %d has empty body", i)
				}
			}

			// Check reconstruction: bodies joined give original text
			var reconstructed strings.Builder
			for _, body := range bodies {
				reconstructed.WriteString(body)
			}
			if reconstructed.String() != text {
				t.Error("reconstructed text does not match original")
			}

			// Special check for length 14300: parts 10 to 24 must have at most 600 runes
			if length == 14300 {
				for i := 9; i <= 23; i++ {
					if i < len(parts) {
						partRunes := len([]rune(parts[i]))
						if partRunes > 600 {
							t.Errorf("part %d (14300 case) has %d runes, want <= 600", i+1, partRunes)
						}
					}
				}
			}
		})
	}
}

// TestSplitMessageWordsTexts: comprehensive test for texts with words separated by single spaces.
// Tests every length from 1 to 15000 in steps of 37, plus 14300 and 14301.
func TestSplitMessageWordsTexts(t *testing.T) {
	// Test lengths: 1 to 15000 in steps of 37, plus 14300 and 14301
	testLengths := make([]int, 0)
	for length := 1; length <= 15000; length += 37 {
		testLengths = append(testLengths, length)
	}
	testLengths = append(testLengths, 14300, 14301)

	for _, length := range testLengths {
		t.Run(fmt.Sprintf("length_%d", length), func(t *testing.T) {
			// Build text with words of length 1..12 separated by single spaces
			text := buildMixedLengthText(length)
			parts := SplitMessage(text, 600)

			n := len(parts)
			if n == 0 {
				t.Fatal("no parts returned")
			}

			// Validate each part
			var bodies []string
			for i, part := range parts {
				// A text of at most max runes is returned unchanged as one part (no prefix)
				var body string
				if n == 1 && len([]rune(text)) <= 600 {
					// Short text: returned unchanged, no prefix
					body = part
					if part != text {
						t.Errorf("part 0 = %q, want unchanged original %q", part, text)
					}
				} else {
					// Split text: has prefix
					expectedPrefix := fmt.Sprintf("(%d/%d) ", i+1, n)
					if !strings.HasPrefix(part, expectedPrefix) {
						t.Errorf("part %d: prefix = %q, want %q", i, part[:min(len(part), 10)], expectedPrefix)
					}
					body = strings.TrimPrefix(part, expectedPrefix)
				}
				bodies = append(bodies, body)

				// Check part length (including prefix) - must be <= 600 runes
				partRunes := len([]rune(part))
				if partRunes > 600 {
					t.Errorf("part %d has %d runes, want <= 600", i, partRunes)
				}

				// Check no empty body
				if body == "" {
					t.Errorf("part %d has empty body", i)
				}
			}

			// Check reconstruction: text without whitespace should match
			origNoSpace := strings.Map(func(r rune) rune {
				if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
					return -1
				}
				return r
			}, text)

			var joinedBodies strings.Builder
			for _, body := range bodies {
				joinedBodies.WriteString(body)
			}
			joinedNoSpace := strings.Map(func(r rune) rune {
				if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
					return -1
				}
				return r
			}, joinedBodies.String())

			if origNoSpace != joinedNoSpace {
				t.Error("reconstructed text (no spaces) does not match original (no spaces)")
			}
		})
	}
}
