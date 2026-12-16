package validate_test

import (
	"errors"
	"mime/multipart"
	"net/url"
	"testing"

	"go.leapkit.dev/core/form/validate"
)

func TestErrorsAdd(t *testing.T) {
	errs := validate.NewErrors()
	errs.Add("email", nil)
	if errs.HasAny() {
		t.Fatal("expected nil error to be ignored")
	}

	errs.Add("email", errors.New("already taken"))
	errs.Add("email", errors.New("must be corporate"))

	if !errs.Has("email") {
		t.Fatal("expected email error to be present")
	}
	if got := errs.ErrorStringFor("email"); got != "already taken. must be corporate" {
		t.Errorf("unexpected error string: %q", got)
	}
}

func TestOneOf(t *testing.T) {
	rules := validate.Fields(
		validate.Field("role", validate.OneOf("admin", "member", "guest")),
	)

	if errs := rules.Validate(url.Values{"role": {"member"}}); errs.HasAny() {
		t.Errorf("expected valid role, got %v", errs)
	}

	if errs := rules.Validate(url.Values{"role": {"superuser"}}); !errs.Has("role") {
		t.Errorf("expected error for invalid role")
	}
}

func TestFileValidators(t *testing.T) {
	t.Run("FileRequired", func(t *testing.T) {
		if err := validate.FileRequired(nil); err == nil {
			t.Error("expected error for nil file header")
		}
		if err := validate.FileRequired(&multipart.FileHeader{Filename: "empty.png", Size: 0}); err == nil {
			t.Error("expected error for 0-byte file")
		}
		if err := validate.FileRequired(nil, "Please upload a logo"); err == nil || err.Error() != "Please upload a logo" {
			t.Errorf("expected custom message, got %v", err)
		}
		if err := validate.FileRequired(&multipart.FileHeader{Filename: "logo.png", Size: 128}); err != nil {
			t.Errorf("expected nil error for valid file, got %v", err)
		}
	})

	t.Run("FileMaxSize", func(t *testing.T) {
		if err := validate.FileMaxSize(nil, 1024); err != nil {
			t.Errorf("expected nil for nil file header, got %v", err)
		}
		if err := validate.FileMaxSize(&multipart.FileHeader{Filename: "ok.png", Size: 1024}, 1024); err != nil {
			t.Errorf("expected nil at exact limit, got %v", err)
		}
		if err := validate.FileMaxSize(&multipart.FileHeader{Filename: "big.png", Size: 1025}, 1024); err == nil {
			t.Error("expected error when exceeding max size")
		}
		if err := validate.FileMaxSize(&multipart.FileHeader{Filename: "big.png", Size: 2048}, 1024, "Too large"); err == nil || err.Error() != "Too large" {
			t.Errorf("expected custom message, got %v", err)
		}
	})
}
