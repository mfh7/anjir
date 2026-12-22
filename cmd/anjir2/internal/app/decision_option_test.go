package app

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

func openQuota(t *testing.T, repo string, a *App) (int64, string, *ledger.Ledger) {
	t.Helper()
	l := mustLedger(t, repo)
	id, err := a.openQuotaDecision(repo, l, `quota: run "Ask":`, []quota.Under{{Lane: config.Lane{Harness: "claude", Model: "m1"}, Reading: quota.Reading{Percent: 5}, Line: 10}})
	if err != nil {
		t.Fatalf("openQuotaDecision: %v", err)
	}
	return id, `quota: run "Ask":`, l
}

func answeredOption(t *testing.T, question, answer, by, choice string) *ledger.Ledger {
	t.Helper()
	l := mustLedger(t, t.TempDir())
	id, err := l.AddOpenDecisionOption(question, "", "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecisionOption(id, answer, by, choice); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestOpenQuotaDecisionStoresYesOption(t *testing.T) {
	useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
	repo := t.TempDir()
	id, _, l := openQuota(t, repo, New(Opts{}))
	ds, err := l.Decisions()
	if err != nil || len(ds) != 1 || ds[0].ID != id {
		t.Fatalf("decisions = %+v, %v", ds, err)
	}
	if !strings.HasSuffix(ds[0].Question, ": launch it anyway? (a) yes, (b) no") || len([]rune(ds[0].Question)) > maxQuotaQuestion {
		t.Errorf("question = %q", ds[0].Question)
	}
	if v, ok, err := l.Setting("decision.yes-option.D-1"); err != nil || !ok || v != "a" {
		t.Errorf("decision.yes-option.D-1 = %q, %v, %v", v, ok, err)
	}
	if !strings.Contains(ds[0].Why, "answer (a) or (b)") {
		t.Errorf("why = %q", ds[0].Why)
	}
}

func TestQuotaOKChoiceLetters(t *testing.T) {
	for _, tc := range []struct {
		name, answer, option string
		pass                 bool
	}{
		{"a passes", "a", "", true},
		{"land with option a passes", "land", "a", true},
		{"b stops", "b", "", false},
		{"ya with option b is refused", "ya", "b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
			repo := t.TempDir()
			id, prefix, l := openQuota(t, repo, New(Opts{}))
			if err := New(Opts{}).AnswerDecisionWithOption(repo, id, tc.answer, "user", tc.option); err != nil {
				t.Fatalf("AnswerDecisionWithOption: %v", err)
			}
			got, err := New(Opts{QuotaOK: "D-1"}).checkQuotaOK(l, prefix)
			if tc.pass {
				if err != nil || got != id {
					t.Fatalf("checkQuotaOK = %d, %v; want %d", got, err, id)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "is not a yes") {
				t.Fatalf("checkQuotaOK = %v; want a refusal", err)
			}
			msg := err.Error()
			if strings.Contains(msg, "--quota-yes") || strings.Contains(msg, "start the answer with yes") {
				t.Errorf("refusal = %q", msg)
			}
			if tc.answer == "b" && (!strings.Contains(msg, "chose option b") || !strings.Contains(msg, "option a is the yes option")) {
				t.Errorf("refusal = %q", msg)
			}
		})
	}
	t.Run("free words refused at answer time", func(t *testing.T) {
		useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
		repo := t.TempDir()
		id, _, l := openQuota(t, repo, New(Opts{}))
		err := New(Opts{}).AnswerDecision(repo, id, "ja", "user")
		if err == nil || !strings.Contains(err.Error(), "options: a, b") || !strings.Contains(err.Error(), "--option x") || strings.Contains(err.Error(), "--option a") {
			t.Fatalf("AnswerDecision = %v", err)
		}
		if ds, _ := l.Decisions(); len(ds) != 1 || !ds[0].Open || ds[0].Answer != "" {
			t.Fatalf("decisions = %+v; want the question open", ds)
		}
	})
	t.Run("answer past AnswerDecision refused at the gate", func(t *testing.T) {
		useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
		repo := t.TempDir()
		id, prefix, l := openQuota(t, repo, New(Opts{}))
		if err := l.AnswerDecision(id, "ya", "user"); err != nil {
			t.Fatal(err)
		}
		_, err := New(Opts{QuotaOK: "D-1"}).checkQuotaOK(l, prefix)
		ds, _ := l.Decisions()
		want := `D-1 was answered without an option letter; ask again with anjir2 decision add "` + ds[0].Question + `" --open --yes-option a`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("checkQuotaOK = %v; want %q", err, want)
		}
		if ds, _ := l.Decisions(); len(ds) != 1 || ds[0].Answer != "ya" {
			t.Errorf("stored answer changed: %+v", ds)
		}
	})
}

func TestLegacyWordListAndMarkUnchanged(t *testing.T) {
	cases := []struct {
		name, q, want string
		run           func(*ledger.Ledger, *App) error
	}{
		{"quota", `quota: run "Ask": claude/m1 5 percent left (ask line 10): launch it anyway?`, `run: --quota-ok D-1 is not a yes: "no"; the run starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`, func(l *ledger.Ledger, a *App) error { _, err := a.checkQuotaOK(l, `quota: run "Ask":`); return err }},
		{"fix", "fix: continue T-1: one more fix round?", `continue: --fix-ok D-1 is not a yes: "no"; a fix round after a blocking verification needs a yes; if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`, func(l *ledger.Ledger, a *App) error { _, err := a.checkFixOK(l, "T-1"); return err }},
		{"size", `size: run "Over": 700 changed lines over the cap 600?`, `run: --size-ok D-1 is not a yes: "no"; going over the ticket cap needs a yes; if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`, func(l *ledger.Ledger, a *App) error {
			_, err := a.checkSizeOK(l, `size: run "Over":`, "run", false)
			return err
		}},
	}
	for _, tc := range cases {
		for _, c := range []struct {
			name, answer, mark string
			pass               bool
		}{{"ya passes", "ya", "", true}, {"marked land passes", "land", "user", true}, {"no refused", "no", "", false}} {
			t.Run(tc.name+" "+c.name, func(t *testing.T) {
				l := mustLedger(t, t.TempDir())
				if _, err := l.AddDecision(tc.q, c.answer, "user", ""); err != nil {
					t.Fatal(err)
				}
				if c.mark != "" {
					if err := l.SetSetting(quotaYesKey(1), c.mark); err != nil {
						t.Fatal(err)
					}
				}
				err := tc.run(l, New(Opts{QuotaOK: "D-1", FixOK: "D-1", SizeOK: "D-1"}))
				if c.pass {
					if err != nil {
						t.Fatalf("gate = %v", err)
					}
				} else if err == nil || err.Error() != tc.want {
					t.Fatalf("gate = %v; want %q", err, tc.want)
				}
			})
		}
	}
}

func TestGateLimitsUnchangedWithChoice(t *testing.T) {
	want := func(t *testing.T, err error, text string) {
		t.Helper()
		if err == nil || err.Error() != text {
			t.Fatalf("gate = %v; want %q", err, text)
		}
	}
	t.Run("quota refuses the architect", func(t *testing.T) {
		l := answeredOption(t, `quota: run "Ask": (a) yes, (b) no`, "a", "architect", "a")
		_, err := New(Opts{QuotaOK: "D-1"}).checkQuotaOK(l, `quota: run "Ask":`)
		want(t, err, "run: --quota-ok D-1 was answered by architect; a run under its quota ask line needs the user's own answer (D-391)")
	})
	t.Run("fix passes a delegate with the yes option", func(t *testing.T) {
		l := answeredOption(t, "fix: continue T-1: one more fix round? (a) yes, (b) no", "yes", "delegate", "a")
		if got, err := New(Opts{FixOK: "D-1"}).checkFixOK(l, "T-1"); err != nil || got != "D-1" {
			t.Fatalf("checkFixOK = %q, %v", got, err)
		}
	})
	t.Run("size refuses the architect when architect_ok is off", func(t *testing.T) {
		l := answeredOption(t, `size: run "Over": (a) yes, (b) no`, "a", "architect", "a")
		_, err := New(Opts{SizeOK: "D-1"}).checkSizeOK(l, `size: run "Over":`, "run", false)
		want(t, err, "run: --size-ok D-1 was answered by architect; going over the ticket cap needs the user's or a delegate's answer")
	})
	t.Run("retire refuses the architect", func(t *testing.T) {
		l := answeredOption(t, "retire? (a) yes, (b) no", "a", "architect", "a")
		want(t, checkRetireDecision(l, "D-1"), "queue retire: decision D-1 was answered by architect; retiring queue rows needs the user's or a delegate's answer")
	})
}

func TestFixSizeRetireGateChoices(t *testing.T) {
	type gate struct {
		name, prefix, q string
		run             func(*ledger.Ledger) error
	}
	gates := []gate{
		{"fix", "continue:", "fix: continue T-1: one more fix round? (a) yes, (b) no", func(l *ledger.Ledger) error { _, err := New(Opts{FixOK: "D-1"}).checkFixOK(l, "T-1"); return err }},
		{"size run", "run:", `size: run "Over": (a) yes, (b) no`, func(l *ledger.Ledger) error {
			_, err := New(Opts{SizeOK: "D-1"}).checkSizeOK(l, `size: run "Over":`, "run", false)
			return err
		}},
		{"size continue", "continue:", "size: continue T-1: (a) yes, (b) no", func(l *ledger.Ledger) error {
			_, err := New(Opts{SizeOK: "D-1"}).checkSizeOK(l, "size: continue T-1:", "continue", false)
			return err
		}},
		{"retire", "queue retire:", "retire the rows? (a) yes, (b) no", func(l *ledger.Ledger) error { return checkRetireDecision(l, "D-1") }},
	}
	for _, g := range gates {
		if err := g.run(answeredOption(t, g.q, "land", "user", "a")); err != nil {
			t.Errorf("%s matching choice: %v", g.name, err)
		}
		for _, c := range []struct{ answer, choice string }{{"a", "b"}, {"ya", "b"}} {
			err := g.run(answeredOption(t, g.q, c.answer, "user", c.choice))
			if err == nil || !strings.HasPrefix(err.Error(), g.prefix) || !strings.Contains(err.Error(), "is not a yes") {
				t.Errorf("%s %s/%s = %v; want %q refusal with is not a yes", g.name, c.answer, c.choice, err, g.prefix)
			}
		}
	}
}
