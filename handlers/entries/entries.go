package entries

import (
	"bytes"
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

	return renderConfirm(r, tournament, roundID, entries, "")
}

func renderBulkConfirm(r *web.Request, tournament uuid.UUID, payload string, entries []actions.MatchEntry, formError string) *web.Response {
	preview, err := actions.PreviewEntries(r, tournament, entries)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	res := web.View("entries.bulk_confirm", BulkConfirmPage{
		TournamentID: tournament,
		Payload:      payload,
		Preview:      preview,
		FormError:    formError,
	})
	if formError != "" {
		return res.WithStatus(422)
	}

	return res
}

type ConfirmPage struct {
	TournamentID uuid.UUID
	RoundID      uuid.UUID
	Entries      []actions.MatchEntry
	Preview      *actions.EntryPreview
	FormError    string
}

func renderConfirm(r *web.Request, tournament, roundID uuid.UUID, entries []actions.MatchEntry, formError string) *web.Response {
	preview, err := actions.PreviewEntries(r, tournament, entries)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}

	res := web.View("entries.confirm", ConfirmPage{
		TournamentID: tournament,
		RoundID:      roundID,
		Entries:      entries,
		Preview:      preview,
		FormError:    formError,
	})
	if formError != "" {
		return res.WithStatus(422)
	}

	return res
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
	entries, err := toMatchEntries(form.Entries)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}
	roundID, err := uuid.Parse(r.PathValue("round"))
	if err != nil {
		return manageWithError(r, tournament, "Unknown round.")
	}
	if !form.Certify {
		return renderConfirm(r, tournament, roundID, entries, "Check the box to certify the results are correct, then submit again.")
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

	return renderBulkConfirm(r, tournament, string(data), entries, "")
}

type BulkConfirmPage struct {
	TournamentID uuid.UUID
	Payload      string
	Preview      *actions.EntryPreview
	FormError    string
}

func BulkTemplate(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	data, name, err := actions.BulkTemplate(r, tournament)
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment(name, bytes.NewReader(data))
}

type BulkGuidePage struct {
	TournamentID   uuid.UUID
	TournamentName string
}

func BulkGuide(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	bracket, err := actions.LoadBracket(r, tournament)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("entries.bulk_guide", BulkGuidePage{
		TournamentID:   tournament,
		TournamentName: bracket.Tournament.Name,
	})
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
	data, err := readBulk(form)
	if err != nil {
		return manageWithError(r, tournament, "Could not read the upload.")
	}
	entries, err := actions.ParseBulkPayload(data)
	if err != nil {
		return manageWithError(r, tournament, err.Error())
	}
	if !form.Certify {
		return renderBulkConfirm(r, tournament, string(data), entries, "Check the box to certify the results are correct, then submit again.")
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
