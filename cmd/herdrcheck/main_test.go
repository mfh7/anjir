package main

import (
	"os"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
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

func TestLauncherState(t *testing.T) {
	tests := []struct {
		name string
		all  []proc.Proc
		want string
	}{
		{
			name: "empty list",
			all:  nil,
			want: "no launcher process",
		},
		{
			name: "only other processes",
			all: []proc.Proc{
				{PID: 10, Elapsed: 5 * time.Second, Command: `powershell.exe -NoProfile -Command Write-Host hi`},
				{PID: 11, Elapsed: 9 * time.Second, Command: `/tmp/anjir2-prompts/run-1.sh`},
			},
			want: "no launcher process",
		},
		{
			name: "one launcher",
			all: []proc.Proc{
				{PID: 21, Elapsed: 3 * time.Second, Command: `powershell.exe -NoProfile -File C:\tmp\anjir2-prompts\run-1.ps1`},
			},
			want: "pid 21 elapsed 3s",
		},
		{
			name: "upper case PowerShell.EXE",
			all: []proc.Proc{
				{PID: 31, Elapsed: 4 * time.Second, Command: `PowerShell.EXE -File C:\tmp\anjir2-prompts\run-2.ps1`},
			},
			want: "pid 31 elapsed 4s",
		},
		{
			name: "two launchers",
			all: []proc.Proc{
				{PID: 41, Elapsed: 2 * time.Second, Command: `powershell.exe -File C:\tmp\anjir2-prompts\run-3.ps1`},
				{PID: 42, Elapsed: 6 * time.Second, Command: `powershell -File C:\tmp\anjir2-prompts\run-4.ps1`},
			},
			want: "pid 41 elapsed 2s; pid 42 elapsed 6s",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := launcherState(tc.all); got != tc.want {
				t.Fatalf("launcherState() = %q, want %q", got, tc.want)
			}
		})
	}
}
