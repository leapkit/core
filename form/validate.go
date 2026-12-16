package form

import (
	"net/http"
	"net/url"

	"go.leapkit.dev/core/form/validate"
)

// validator is an interface that wraps the Validate method
// for validating form values.
type validator interface {
	Validate(req url.Values) validate.Errors
}

func Validate(req *http.Request, rules validator) validate.Errors {
	// Parse form values automatically if not already parsed.
	if req.Form == nil {
		_ = req.ParseForm()
	}

	return rules.Validate(req.Form)
}
