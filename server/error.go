package server

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"

	"go.leapkit.dev/core/server/internal/response"
)

var (
	//go:embed error.tmpl
	htmlTemplate string

	// errorMessageMap holds custom error messages based on HTTP status codes.
	errorMessageMap = map[int]string{
		http.StatusNotFound: errorTemplate(
			http.StatusNotFound,
			"Something went wrong",
			"The page you are looking for was moved, removed, renamed or might never existed!",
		),
		http.StatusInternalServerError: errorTemplate(
			http.StatusInternalServerError,
			"We're fixing it",
			"This page is having some technical hiccups. We know about the problem and we're working to get this back to normal quickly",
		),
	}
)

// errorTemplate generates a HTML error page using the error.tmpl template.
// It takes a status code, title, and description, and returns the rendered HTML as a string.
// If there is an error parsing the template or executing it, the error message is returned instead.
//
// Parameters:
//   - status: HTTP status code to display in the error page
//   - title: Short title describing the error
//   - description: Longer explanation of the error
//
// Returns:
//
//	A string containing either the rendered HTML error page or an error message
func errorTemplate(status int, title, description string) string {
	t, err := template.New("error.html").Parse(htmlTemplate)
	if err != nil {
		return err.Error()
	}

	data := map[string]any{
		"status":      status,
		"title":       title,
		"description": description,
	}

	var builder strings.Builder
	if err := t.Execute(&builder, data); err != nil {
		return err.Error()
	}

	return builder.String()
}

// ErrorHandler handles errors passed to Error and Errorf.
type ErrorHandler func(w http.ResponseWriter, r *http.Request, status int, err error)

// Error writes an HTTP error response, logging the error message.
// If a custom ErrorHandler was configured via WithErrorHandler on the server,
// it is invoked with the request, status, and error.
// Otherwise, this function determines the Content-Type dynamically depending on
// whether a message is found in errorMessageMap for the given HTTPStatus.
func Error(w http.ResponseWriter, err error, HTTPStatus int) {
	if err == nil {
		err = errors.New(http.StatusText(HTTPStatus))
	}

	if handler, req := findErrorHandler(w); handler != nil {
		handler(w, req, HTTPStatus, err)
		return
	}

	slog.Error(err.Error(), "status", HTTPStatus)

	messages := errorMessageMap
	if custom := findErrorMessages(w); custom != nil {
		messages = custom
	}

	content := []byte(cmp.Or(messages[HTTPStatus], err.Error()))

	h := w.Header()
	h.Del("Content-Length")
	h.Set("Content-Type", http.DetectContentType(content))
	h.Set("X-Content-Type-Options", "nosniff")

	w.WriteHeader(HTTPStatus)
	w.Write(content)
}

func findErrorHandler(w http.ResponseWriter) (ErrorHandler, *http.Request) {
	for cur := w; cur != nil; {
		if rw, ok := cur.(*response.Writer); ok && rw.OnError != nil {
			return rw.OnError, rw.Request
		}

		u, ok := cur.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		cur = u.Unwrap()
	}

	return nil, nil
}

func findErrorMessages(w http.ResponseWriter) map[int]string {
	for cur := w; cur != nil; {
		if rw, ok := cur.(*response.Writer); ok && rw.ErrorMessages != nil {
			return rw.ErrorMessages
		}

		u, ok := cur.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		cur = u.Unwrap()
	}

	return nil
}

// Errorf is a convenient function to write an HTTP error response with a formatted message
// it under the hood uses fmt.Errorf and then calls Error to write the response and log the
// error.
func Errorf(w http.ResponseWriter, HTTPStatus int, message string, args ...any) {
	Error(w, fmt.Errorf(message, args...), HTTPStatus)
}
