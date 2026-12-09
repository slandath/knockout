package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"uuid"

	"app/models"
)

type bulkResult struct {
	MatchID         string  `json:"match_id"`
	WinnerEntrantID string  `json:"winner_entrant_id"`
	Score           *string `json:"score"`
}

type bulkPayload struct {
	Results []bulkResult `json:"results"`
}

const bulkTemplateHelp = "One entry per match. Copy match_id and winner_entrant_id values from the Match reference section on the tournament's manage page; the winner must be one of the match's two current entrants. score is optional, plain text, max 7 characters. Omit matches you are not deciding yet. Replace every WINNER_ENTRANT_ID placeholder before uploading, then preview and certify in the app."

func BulkTemplateFilename(tournament models.Tournament) string {
	var slug strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(tournament.Name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			slug.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			slug.WriteRune('-')
			lastDash = true
		}
	}

	return strings.Trim(slug.String(), "-") + "-bulk-template.json"
}

func BulkTemplate(ctx context.Context, tournamentID uuid.UUID) ([]byte, string, error) {
	bracket, err := LoadBracket(ctx, tournamentID)
	if err != nil {
		return nil, "", err
	}

	type templateResult struct {
		MatchID         string  `json:"match_id"`
		WinnerEntrantID string  `json:"winner_entrant_id"`
		Score           *string `json:"score,omitempty"`
	}
	payload := struct {
		Help    string           `json:"_help"`
		Results []templateResult `json:"results"`
	}{Help: bulkTemplateHelp}

	for _, round := range bracket.Rounds {
		for _, m := range round.Matches {
			entry := templateResult{MatchID: m.Match.ID.String(), WinnerEntrantID: "WINNER_ENTRANT_ID"}
			if m.Entered && m.Result != nil {
				entry.WinnerEntrantID = m.Result.WinnerEntrantID.String()
				entry.Score = m.Result.Score
			}
			payload.Results = append(payload.Results, entry)
		}
	}

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, "", err
	}

	return append(data, '\n'), BulkTemplateFilename(bracket.Tournament), nil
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
