package board

import "github.com/mfh7/anjir/v2/internal/config"

// The roles the seat strip names. The seat that fills each one is data.
const (
	RoleManager   = config.RoleManager
	RoleArchitect = config.RoleArchitect
	RoleWriter    = config.RoleWriter
	RoleReviewer  = config.RoleReviewer
)

// Roles names the seat of each role the seat strip shows. The caller reads it
// from the project.
type Roles struct {
	Writer, Reviewer, Manager, Architect string
}

// rolesOf reads the four seats from the project.
func rolesOf(p config.Project) Roles {
	return Roles{
		Writer:    p.Role(config.RoleWriter),
		Reviewer:  p.Role(config.RoleReviewer),
		Manager:   p.Role(config.RoleManager),
		Architect: p.Role(config.RoleArchitect),
	}
}

// roleOf is the role the seat fills, empty for any other seat.
func (r Roles) roleOf(seat string) string {
	switch seat {
	case "":
		return ""
	case r.Manager:
		return RoleManager
	case r.Architect:
		return RoleArchitect
	case r.Writer:
		return RoleWriter
	case r.Reviewer:
		return RoleReviewer
	}
	return ""
}
