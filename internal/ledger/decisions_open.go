package ledger

import "fmt"

// OpenDecisionIDs returns the ids of the open decisions, oldest first. A
// read-only ledger before the open column existed has none.
func (l *Ledger) OpenDecisionIDs() ([]int64, error) {
	var ids []int64
	if l.noDecisions || l.noOpenDecisions {
		return ids, nil
	}
	rows, err := l.db.Query(`SELECT id FROM decisions WHERE open = 1 ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("query open decisions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan open decision: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
