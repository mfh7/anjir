package app

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"

// BriefLaunch is what a brief's one `anjir2 run` line says.
type BriefLaunch = briefcheck.Launch

// BriefFlagError marks the error of a run flag that did not parse: run's parser
// reads no task then, so the launch check leaves the first whole-word cat form
// to that finding (D-755). Its text stays the flag package's own.
type BriefFlagError = briefcheck.FlagError

// BriefReport is the result of one brief check: the file's sha256 and one line
// per check.
type BriefReport = briefcheck.Report

// BriefMaxBytes is the most a brief may hold: it becomes one command-line
// argument of `anjir2 run`, and Linux limits one argument to 128 KiB.
const BriefMaxBytes = briefcheck.MaxBytes

// BriefCheck runs the mechanical checks of a brief before its launch: the
// Brief questions and the one anjir2 run line. repo is the checkout the checks
// that read files use. parse is run's own parser, so the launch line is read
// exactly as `anjir2 run` reads it. The error return is the project config
// load; every brief problem is a finding.
func BriefCheck(repo string, text []byte, parse func(args []string) (BriefLaunch, []error)) (BriefReport, error) {
	return briefcheck.Check(repo, text, parse)
}

// BriefOverSize is the report of a brief over BriefMaxBytes: the file is not
// read whole, so it has no sha256 and the check stops with one finding.
func BriefOverSize(path string) BriefReport {
	return briefcheck.OverSize(path)
}
