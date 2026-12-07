package entries

import (
	"fmt"
	"io"
	"strings"

	"uuid"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type entryInput struct {
	MatchID  string  `json:"match_id"`
	WinnerID string  `json:"winner_id"`
	Score    *string `json:"score"`
}

type roundForm struct {
	Entries []entryInput `json:"entries"`
}

func toMatchEntries(inputs []entryInput) ([]actions.MatchEntry, error) {
	entries := make([]actions.MatchEntry, 0, len(inputs))
	for _, in := range inputs {
		if strings.TrimSpace(in.WinnerID) == "" {
			if in.Score != nil && strings.TrimSpace(*in.Score) != "" {
				return nil, fmt.Errorf("score needs a winner in the same row")
			}
			continue
		}
		matchID, err := uuid.Parse(in.MatchID)
		if err != nil {
			return nil, fmt.Errorf("invalid match in form")
		}
		winnerID, err := uuid.Parse(in.WinnerID)
		if err != nil {
			return nil, fmt.Errorf("invalid winner in form")
		}
		entries = append(entries, actions.MatchEntry{
			MatchID:         matchID,
			WinnerEntrantID: winnerID,
			Score:           in.Score,
		})
	}

	return entries, nil
}

func Preview(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	roundID, err := uuid.Parse(r.PathValue("round"))
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[roundForm]()
	if err != nil {
		return web.Fail(err)
	}
	entries, err := toMatchEntries(form.Entries)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}
	if len(entries) == 0 {
		return manageWithError(r, tournament, "Pick at least one winner.")
	}

	preview, err := actions.PreviewEntries(r, tournament, entries)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	return web.View("entries.confirm", ConfirmPage{
		TournamentID: tournament,
		RoundID:      roundID,
		Entries:      entries,
		Preview:      preview,
	})
}

type ConfirmPage struct {
	TournamentID uuid.UUID
	RoundID      uuid.UUID
	Entries      []actions.MatchEntry
	Preview      *actions.EntryPreview
}

type confirmForm struct {
	Entries []entryInput `json:"entries"`
	Certify bool         `json:"certify"`
}

func Confirm(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[confirmForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !form.Certify {
		return manageWithError(r, tournament, "Confirm that the results are correct before submitting.")
	}
	entries, err := toMatchEntries(form.Entries)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	user := models.CurrentUser(r)
	var enteredBy *uuid.UUID
	if user != nil {
		enteredBy = &user.ID
	}
	if _, err := actions.ApplyEntries(r, tournament, entries, enteredBy); err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	return web.Redirect("/admin/t/"+tournament.String()).With("status", "Results saved.")
}

type bulkForm struct {
	Payload     string      `json:"payload"`
	PayloadFile *web.Upload `json:"payload_file"`
	Certify     bool        `json:"certify"`
}

func readBulk(form bulkForm) ([]byte, error) {
	if form.PayloadFile != nil {
		f, err := form.PayloadFile.Open()
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			return nil, err
		}
		if len(data) > 0 {
			return data, nil
		}
	}

	return []byte(form.Payload), nil
}

func BulkPreview(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[bulkForm]()
	if err != nil {
		return web.Fail(err)
	}
	data, err := readBulk(form)
	if err != nil {
		return manageWithError(r, tournament, "Could not read the upload.")
	}
	entries, err := actions.ParseBulkPayload(data)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	preview, err := actions.PreviewEntries(r, tournament, entries)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	return web.View("entries.bulk_confirm", BulkConfirmPage{
		TournamentID: tournament,
		Payload:      string(data),
		Preview:      preview,
	})
}

type BulkConfirmPage struct {
	TournamentID uuid.UUID
	Payload      string
	Preview      *actions.EntryPreview
}

func BulkConfirm(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[bulkForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !form.Certify {
		return manageWithError(r, tournament, "Confirm that the results are correct before submitting.")
	}
	data, err := readBulk(form)
	if err != nil {
		return manageWithError(r, tournament, "Could not read the upload.")
	}
	entries, err := actions.ParseBulkPayload(data)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	user := models.CurrentUser(r)
	var enteredBy *uuid.UUID
	if user != nil {
		enteredBy = &user.ID
	}
	if _, err := actions.ApplyEntries(r, tournament, entries, enteredBy); err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	return web.Redirect("/admin/t/"+tournament.String()).With("status", "Bulk results saved.")
}

func manageWithError(r *web.Request, tournament uuid.UUID, message string) *web.Response {
	bracket, err := actions.LoadBracket(r, tournament)
	if err != nil {
		return web.Fail(err)
	}
	history, err := actions.TournamentHistory(r, tournament)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("admin.manage", struct {
		Bracket   *actions.Bracket
		History   []actions.HistoryEntry
		FormError string
	}{bracket, history, message}).WithStatus(422)
}
