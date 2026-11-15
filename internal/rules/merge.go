package rules

import "fmt"

// Merge combines the user rules and the project rules of a repository. A
// locked user rule wins over a project rule of the same id; an unlocked one is
// overridden. Every project rule is marked Project. Notes are sorted by id.
func Merge(user, project map[string]Rule) (map[string]Rule, []string) {
	merged := make(map[string]Rule, len(user)+len(project))
	for id, r := range user {
		merged[id] = r
	}
	var notes []string
	for _, id := range sortedKeys(project) {
		p := project[id]
		p.Project = true
		if u, ok := user[id]; ok {
			if u.Locked {
				notes = append(notes, fmt.Sprintf("project rule %s ignored: the user rule is locked", id))
				continue
			}
			notes = append(notes, fmt.Sprintf("project overrides user rule %s", id))
		}
		merged[id] = p
	}
	return merged, notes
}
