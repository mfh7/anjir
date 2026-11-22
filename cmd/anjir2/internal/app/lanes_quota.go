package app

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// quotaReader is the reader every lane read goes through: Opts.Quota when it is
// set, else the project's quota_cmd, else nil when no check is configured.
func (a *App) quotaReader(p config.Project) quota.Reader {
	if a.opts.Quota != nil {
		return a.opts.Quota
	}
	if strings.TrimSpace(p.QuotaCmd) == "" {
		return nil
	}
	return quota.Checker{Cmd: p.QuotaCmd}
}
