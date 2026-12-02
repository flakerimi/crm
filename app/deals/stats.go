package deals

import (
	"context"
	"time"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"
)

// PipelineStats is the answer of GET /api/deals/stats: the pipeline the
// dashboard draws. Deals counts every deal; the sums are over the newest
// statsMax of them.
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

// statsMax is how many deals, newest first, the sums are over.
const statsMax = 5000

// stages are a deal's stages in pipeline order; the model's enum lists the
// same. open says which of them are still being worked.
var (
	stages = []string{"lead", "qualified", "proposal", "won", "lost"}
	open   = map[string]bool{"lead": true, "qualified": true, "proposal": true}
)

// stats adds the deals up by stage. A deal counts as won this month when it
// is won and was last changed this month (UTC): a deal keeps no time of its
// own for when it was won.
func (m *module) stats(ctx context.Context, _ warp.None) (PipelineStats, error) {
	s := PipelineStats{ByStage: make([]StageTotal, len(stages))}
	at := map[string]int{}
	for i, name := range stages {
		s.ByStage[i].Stage, at[name] = name, i
	}
	now := time.Now().UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	const perPage = 100
	for page := 1; page <= statsMax/perPage; page++ {
		l, err := m.store.List(ctx, data.Query{Page: page, PerPage: perPage, Sort: "-id"})
		if err != nil {
			return PipelineStats{}, err
		}
		s.Deals = l.Total
		for _, d := range l.Items {
			if i, ok := at[d.Stage]; ok {
				s.ByStage[i].Deals++
				s.ByStage[i].Value += d.Amount
			}
			switch {
			case open[d.Stage]:
				s.OpenValue += d.Amount
			case d.Stage == "won":
				s.WonValue += d.Amount
				if !d.UpdatedAt.Before(month) {
					s.WonThisMonth++
				}
			}
		}
		if page*perPage >= l.Total {
			break
		}
	}
	return s, nil
}
