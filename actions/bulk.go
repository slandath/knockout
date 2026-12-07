package actions

import (
	"encoding/json"
	"fmt"

	"uuid"
)

type bulkResult struct {
	MatchID         string  `json:"match_id"`
	WinnerEntrantID string  `json:"winner_entrant_id"`
	Score           *string `json:"score"`
}

type bulkPayload struct {
	Results []bulkResult `json:"results"`
}

func ParseBulkPayload(data []byte) ([]MatchEntry, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("upload is empty")
	}
	if len(data) > 1<<20 {
		return nil, fmt.Errorf("upload is too large")
	}

	var payload bulkPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if len(payload.Results) == 0 {
		return nil, fmt.Errorf("no results in upload")
	}
	if len(payload.Results) > 256 {
		return nil, fmt.Errorf("too many results in upload")
	}

	entries := make([]MatchEntry, 0, len(payload.Results))
	seen := map[string]bool{}
	for i, r := range payload.Results {
		matchID, err := uuid.Parse(r.MatchID)
		if err != nil {
			return nil, fmt.Errorf("result %d has an invalid match_id", i+1)
		}
		winnerID, err := uuid.Parse(r.WinnerEntrantID)
		if err != nil {
			return nil, fmt.Errorf("result %d has an invalid winner_entrant_id", i+1)
		}
		if seen[r.MatchID] {
			return nil, fmt.Errorf("result %d repeats a match", i+1)
		}
		seen[r.MatchID] = true
		entries = append(entries, MatchEntry{MatchID: matchID, WinnerEntrantID: winnerID, Score: r.Score})
	}

	return entries, nil
}
