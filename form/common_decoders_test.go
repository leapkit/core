package form_test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.leapkit.dev/core/form"
	"go.leapkit.dev/core/form/validate"
)

type fakeUUID string

func parseFakeUUID(s string) (fakeUUID, error) {
	if len(s) != 36 {
		return "", errors.New("invalid uuid")
	}
	return fakeUUID(s), nil
}

func TestCommonDecoders(t *testing.T) {
	t.Run("RegisterUUID", func(t *testing.T) {
		form.RegisterUUID(parseFakeUUID)

		var dst struct {
			ID       fakeUUID
			Optional fakeUUID
		}

		vals := url.Values{
			"ID":       {"01991000-0000-7000-8000-000000000001"},
			"Optional": {"   "},
		}
		req, _ := http.NewRequest(http.MethodPost, "/", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		if err := form.Decode(req, &dst); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dst.ID != "01991000-0000-7000-8000-000000000001" {
			t.Errorf("unexpected ID: %q", dst.ID)
		}
		if dst.Optional != "" {
			t.Errorf("expected zero UUID for whitespace, got %q", dst.Optional)
		}

		// Invalid UUID returns error
		badVals := url.Values{"ID": {"not-a-uuid"}}
		badReq, _ := http.NewRequest(http.MethodPost, "/", strings.NewReader(badVals.Encode()))
		badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if err := form.Decode(badReq, &dst); err == nil {
			t.Error("expected error for invalid UUID")
		}
	})

	t.Run("RegisterDateLayouts", func(t *testing.T) {
		form.RegisterDateLayouts("02/01/2006", "Jan 02, 2006")

		var dst struct {
			Start time.Time
			End   time.Time
			Empty time.Time
		}

		vals := url.Values{
			"Start": {"15/12/2026"},
			"End":   {"Dec 15, 2026"},
			"Empty": {""},
		}
		req, _ := http.NewRequest(http.MethodPost, "/", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		if err := form.Decode(req, &dst); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dst.Start.Year() != 2026 || dst.Start.Month() != time.December || dst.Start.Day() != 15 {
			t.Errorf("unexpected Start: %v", dst.Start)
		}
		if dst.End.Year() != 2026 || dst.End.Month() != time.December || dst.End.Day() != 15 {
			t.Errorf("unexpected End: %v", dst.End)
		}
		if !dst.Empty.IsZero() {
			t.Errorf("expected zero time for empty value, got %v", dst.Empty)
		}
	})

	t.Run("RegisterCommaInt", func(t *testing.T) {
		form.RegisterCommaInt()

		var dst struct {
			Budget int
			Empty  int
		}

		vals := url.Values{
			"Budget": {"1,250,000"},
			"Empty":  {""},
		}
		req, _ := http.NewRequest(http.MethodPost, "/", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		if err := form.Decode(req, &dst); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dst.Budget != 1250000 {
			t.Errorf("expected 1250000, got %d", dst.Budget)
		}
		if dst.Empty != 0 {
			t.Errorf("expected 0, got %d", dst.Empty)
		}
	})

	t.Run("form.Validate auto-parses request form", func(t *testing.T) {
		vals := url.Values{"name": {"Leapkit"}}
		req, _ := http.NewRequest(http.MethodPost, "/", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rules := validate.Fields(
			validate.Field("name", validate.Required()),
		)
		if errs := form.Validate(req, rules); errs.HasAny() {
			t.Errorf("expected form.Validate to auto-parse req.Form, got %v", errs)
		}
	})
}
