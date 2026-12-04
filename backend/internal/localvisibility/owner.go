package localvisibility

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type ownerSummary struct {
	Reach      *ownerReach      `json:"reach,omitempty"`
	Reputation *ownerReputation `json:"reputation,omitempty"`
	Actions    []ownerAction    `json:"actions"`
}

type ownerReach struct {
	At         time.Time  `json:"at"`
	Rank       *int       `json:"rank,omitempty"`
	Depth      int        `json:"depth"`
	Top3       int        `json:"top3"`
	Measured   int        `json:"measured"`
	Total      int        `json:"total"`
	SpacingKm  float64    `json:"spacingKm"`
	Previous   *int       `json:"previous,omitempty"`
	PreviousAt *time.Time `json:"previousAt,omitempty"`
}

type ownerReputation struct {
	At         time.Time  `json:"at"`
	Rating     *float64   `json:"rating,omitempty"`
	Reviews    int        `json:"reviews"`
	PeerMedian *float64   `json:"peerMedian,omitempty"`
	Peers      int        `json:"peers"`
	Previous   *int       `json:"previous,omitempty"`
	PreviousAt *time.Time `json:"previousAt,omitempty"`
}

type ownerAction struct {
	Title    string `json:"title"`
	Evidence string `json:"evidence"`
	Tab      string `json:"tab"`
}

// Read the previous result of the same scan configuration. This keeps changes
// in keyword, language, branch, grid size or spacing out of the comparison.
func (s Store) ownerRuns(ctx context.Context, projectID string, b Business) (map[string][]*Run, error) {
	match := runInput{CID: b.CID, Latitude: b.Latitude, Longitude: b.Longitude, Language: b.LanguageCode}
	raw, err := json.Marshal(match)
	if err != nil {
		return nil, fmt.Errorf("encode owner snapshot filters: %w", err)
	}
	rows, err := s.DB.Query(ctx, `WITH newest AS (
		SELECT DISTINCT ON (kind) id, kind, input_hash, created_at
		FROM go_local_runs WHERE project_id=$1 AND status='done'
		AND kind IN ('check','grid','reviews') AND input @> $2::jsonb
		AND COALESCE(input->'lat', '0'::jsonb)=COALESCE($2::jsonb->'lat', '0'::jsonb)
		AND COALESCE(input->'lng', '0'::jsonb)=COALESCE($2::jsonb->'lng', '0'::jsonb)
		AND (kind='reviews' OR input->>'term'=$3)
		ORDER BY kind, created_at DESC, id DESC
	)
	SELECT `+runColumns+` FROM go_local_runs WHERE id IN (
		SELECT previous.id FROM newest CROSS JOIN LATERAL (
			SELECT id FROM go_local_runs WHERE project_id=$1 AND kind=newest.kind
			AND status='done' AND input_hash=newest.input_hash
			ORDER BY created_at DESC, id DESC LIMIT 2
		) previous
	) ORDER BY kind, created_at DESC, id DESC`, projectID, raw, b.SearchTerm)
	if err != nil {
		return nil, fmt.Errorf("load local visibility snapshots: %w", err)
	}
	defer rows.Close()
	runs := map[string][]*Run{}
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs[run.Kind] = append(runs[run.Kind], run)
	}
	return runs, rows.Err()
}

func ownerResult[T any](runs []*Run, i int) (T, time.Time, bool) {
	var result T
	if i >= len(runs) || json.Unmarshal(runs[i].Result, &result) != nil {
		return result, time.Time{}, false
	}
	at := runs[i].CreatedAt
	if runs[i].FinishedAt != nil {
		at = *runs[i].FinishedAt
	}
	return result, at, true
}

func buildOwnerSummary(runs map[string][]*Run) ownerSummary {
	out := ownerSummary{Actions: []ownerAction{}}
	check, at, ok := ownerResult[CheckResult](runs[KindCheck], 0)
	profile := check.You.Profile
	if ok && check.MapsAvailable() {
		out.Reach = &ownerReach{At: at, Rank: &check.YourRank, Depth: mapsDepth}
	}
	if grid, gridAt, ok := ownerResult[GridResult](runs[KindGrid], 0); ok {
		top, measured := gridCoverage(grid)
		if measured > 0 {
			out.Reach = &ownerReach{At: gridAt, Depth: mapsDepth, Top3: top, Measured: measured, Total: len(grid.Points), SpacingKm: grid.SpacingKm}
			if prev, prevAt, ok := ownerResult[GridResult](runs[KindGrid], 1); ok {
				previousTop, previousMeasured := gridCoverage(prev)
				if measured == len(grid.Points) && previousMeasured == measured && len(prev.Points) == measured {
					out.Reach.Previous, out.Reach.PreviousAt = &previousTop, &prevAt
				}
			}
		}
	}
	if profile != nil {
		out.Reputation = profileReputation(profile, at, check.Rivals, runs[KindCheck])
		if !profile.Claimed {
			out.Actions = append(out.Actions, ownerAction{"Verify access to your profile", "The saved check did not confirm owner verification. Check who manages the profile in Google Business Profile.", "check"})
		}
		phones := count(check.Rivals, func(c Contender) bool { return c.Profile != nil && c.Profile.Phone })
		if !profile.Phone && phones >= 2 {
			out.Actions = append(out.Actions, ownerAction{"Check your public phone number", fmt.Sprintf("The saved check did not confirm your number. %d nearby competitors showed one.", phones), "check"})
		}
	}
	reviews, reviewsAt, haveReviews := ownerResult[ReviewsResult](runs[KindReviews], 0)
	if out.Reputation == nil && haveReviews && reviews.Total > 0 {
		out.Reputation = &ownerReputation{At: reviewsAt, Rating: reviews.Rating, Reviews: reviews.Total}
		if previous, at, ok := ownerResult[ReviewsResult](runs[KindReviews], 1); ok && previous.Total > 0 {
			out.Reputation.Previous, out.Reputation.PreviousAt = &previous.Total, &at
		}
	}
	if haveReviews && len(reviews.Unanswered) > 0 {
		out.Actions = append(out.Actions, ownerAction{"Reply to customer reviews", fmt.Sprintf("Your saved review sample includes %d unanswered reviews you can open here.", len(reviews.Unanswered)), "reviews"})
	} else if rep := out.Reputation; rep != nil && rep.PeerMedian != nil && float64(rep.Reviews) < *rep.PeerMedian {
		out.Actions = append(out.Actions, ownerAction{"Ask recent customers for reviews", fmt.Sprintf("Your profile has %d reviews. The median across %d nearby competitors was %g.", rep.Reviews, rep.Peers, *rep.PeerMedian), "check"})
	}
	return out
}

func gridCoverage(grid GridResult) (top, measured int) {
	for _, p := range grid.Points {
		if !p.Missing {
			measured++
			if p.Rank >= 1 && p.Rank <= 3 {
				top++
			}
		}
	}
	return
}

func profileReputation(profile *Profile, at time.Time, rivals []Contender, runs []*Run) *ownerReputation {
	// A rating without a positive vote count can come from an incomplete
	// legacy snapshot. Wait for a known count before calculating gaps.
	if profile.Reviews <= 0 {
		return nil
	}
	out := &ownerReputation{At: at, Rating: profile.Rating, Reviews: profile.Reviews}
	var counts []float64
	for _, rival := range rivals {
		if p := rival.Profile; p != nil && p.Reviews > 0 {
			counts = append(counts, float64(p.Reviews))
		}
	}
	if len(counts) >= 2 {
		value := median(counts)
		out.PeerMedian, out.Peers = &value, len(counts)
	}
	if prev, prevAt, ok := ownerResult[CheckResult](runs, 1); ok && prev.You.Profile != nil && prev.You.Profile.Reviews > 0 {
		out.Previous, out.PreviousAt = &prev.You.Profile.Reviews, &prevAt
	}
	return out
}
