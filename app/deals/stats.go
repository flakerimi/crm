package deals

import (
	"context"
	"time"

	"github.com/flakerimi/weft/warp"

	"crm/app/workspaces"
)

// PipelineStats is the answer of GET /api/deals/stats: the pipeline the
// dashboard draws, added up over every deal of the request's workspace.
type PipelineStats struct {
	Deals        int          `json:"deals"`
	OpenValue    float64      `json:"open_value"`
	WonValue     float64      `json:"won_value"`
	WonThisMonth int          `json:"won_this_month"`
	ByStage      []StageTotal `json:"by_stage"`
}

// StageTotal is the deals in one stage and what they are worth.
type StageTotal struct {
	Stage string  `json:"stage"`
	Deals int     `json:"deals"`
	Value float64 `json:"value"`
}

// storedTime is the layout the store keeps a time in.
const storedTime = "2006-01-02T15:04:05.000000000Z"

// stages are a deal's stages in pipeline order; the model's enum lists the
// same. open says which of them are still being worked.
var (
	stages = []string{"lead", "qualified", "proposal", "won", "lost"}
	open   = map[string]bool{"lead": true, "qualified": true, "proposal": true}
)

// stats adds the deals of the request's workspace up in the database, by
// stage. A
// deal is won this month when won_at, the moment its stage became won, is in
// this month (UTC) by the store's clock.
func (m *module) stats(ctx context.Context, _ warp.None) (PipelineStats, error) {
	a, err := workspaces.Need(ctx, m.db, "viewer", "deals:read")
	if err != nil {
		return PipelineStats{ByStage: []StageTotal{}}, err
	}
	s := PipelineStats{ByStage: make([]StageTotal, len(stages))}
	at := map[string]int{}
	for i, name := range stages {
		s.ByStage[i].Stage, at[name] = name, i
	}
	rows, err := m.db.Query(ctx, `SELECT stage, COUNT(*), COALESCE(SUM(amount), 0) FROM deals WHERE workspace_id = ? GROUP BY stage`, a.Workspace)
	if err != nil {
		return PipelineStats{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var stage string
		var n int
		var value float64
		if err := rows.Scan(&stage, &n, &value); err != nil {
			return PipelineStats{}, err
		}
		s.Deals += n
		if i, ok := at[stage]; ok {
			s.ByStage[i].Deals, s.ByStage[i].Value = n, value
		}
		switch {
		case open[stage]:
			s.OpenValue += value
		case stage == "won":
			s.WonValue += value
		}
	}
	if err := rows.Err(); err != nil {
		return PipelineStats{}, err
	}
	now := m.db.Now()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	// Times are kept as fixed-width RFC 3339 text in UTC, so the month's
	// first moment in the same layout compares as text.
	if err := m.db.QueryRow(ctx, `SELECT COUNT(*) FROM deals WHERE workspace_id = ? AND stage = 'won' AND won_at >= ?`, a.Workspace, month.Format(storedTime)).Scan(&s.WonThisMonth); err != nil {
		return PipelineStats{}, err
	}
	return s, nil
}
