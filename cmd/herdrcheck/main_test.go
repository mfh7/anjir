package main

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}

func TestHerdrcheckArgs(t *testing.T) {
	tests := []struct {
		name    string
		program string
		args    []string
		want    invocation
		wantErr bool
	}{
		{name: "no argument", program: "herdrcheck.exe", args: nil, wantErr: true},
		{name: "one argument", program: "herdrcheck.exe", args: []string{"herdr.exe"}, wantErr: true},
		{name: "three arguments", program: "herdrcheck.exe", args: []string{"a", "b", "c"}, wantErr: true},
		{
			name:    "two arguments",
			program: "herdrcheck.exe",
			args:    []string{`C:\herdr\herdr.exe`, `C:\anjir2\anjir2.exe`},
			want:    invocation{HerdrPath: `C:\herdr\herdr.exe`, AnjirPath: `C:\anjir2\anjir2.exe`},
		},
		{name: "claude.exe selects the stand-in", program: `C:\tmp\claude.exe`, args: []string{"prompt"}, want: invocation{Standin: true}},
		{name: "claude selects the stand-in", program: "/tmp/claude", args: nil, want: invocation{Standin: true}},
		{name: "another name is not the stand-in", program: "anjir2.exe", args: nil, wantErr: true},
		{name: "another name with two paths", program: "tool.exe", args: []string{"h", "a"}, want: invocation{HerdrPath: "h", AnjirPath: "a"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseArgs(tc.program, tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseArgs(%q, %q) = %+v, want the usage line", tc.program, tc.args, got)
				}
				if err.Error() != usageLine {
					t.Fatalf("error = %q, want %q", err.Error(), usageLine)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs(%q, %q): %v", tc.program, tc.args, err)
			}
			if got != tc.want {
				t.Fatalf("parseArgs(%q, %q) = %+v, want %+v", tc.program, tc.args, got, tc.want)
			}
		})
	}
}
