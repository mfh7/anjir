package quota

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

func TestMachineLineCode(t *testing.T) {
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"string", `{"code":"quota_exceeded","message":"provider secret"}`, "quota_exceeded"},
		{"number", `{"code":429}`, "429"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ps["zai"]
			srv := newQuotaServer(t, tc.body)
			p.URL = srv.srv.URL
			_, err := TableFetcher(nil, p)(context.Background(), Credential{Account: "acct", Token: "tok"})
			if err == nil {
				t.Fatal("TableFetcher succeeded, want a parse error")
			}
			l := failedLine("zai", "acct", err)
			if l.Reason != "parse" || l.Code != tc.want {
				t.Errorf("failedLine = reason %q code %q, want parse and %q", l.Reason, l.Code, tc.want)
			}
			if want := FailedLine("zai", "acct", "parse").String(); l.String() != want {
				t.Errorf("String() = %q, want %q", l.String(), want)
			}
			if strings.Contains(l.String(), tc.want) || strings.Contains(l.String(), "secret") {
				t.Errorf("machine line shows the code or provider text: %q", l.String())
			}
		})
	}
}
