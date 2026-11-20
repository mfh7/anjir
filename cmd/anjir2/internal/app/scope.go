package app

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/scopecheck"

// CheckScope checks a task's --scope against the repository before a flow
// starts: a missing entry needs --new, a project rule may need another path.
func CheckScope(repo, task string, scope, newPaths []string) ([]string, error) {
	return scopecheck.CheckScope(repo, task, scope, newPaths)
}
