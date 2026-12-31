package response

import (
	"bufio"
	"errors"
	"log/slog"
	"net"
	"net/http"
)

// Writer is a custom wrapper around http.ResponseWriter used in the server package.
// It also captures the HTTP status code and implements the http.Flusher and http.Hijacker interfaces.
type Writer struct {
	http.ResponseWriter
	Status        int
	Request       *http.Request
	OnError       func(w http.ResponseWriter, r *http.Request, status int, err error)
	ErrorMessages map[int]string
	Logger        *slog.Logger
}

// Unwrap returns the underlying http.ResponseWriter.
func (w *Writer) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// WriteHeader sets the status code and calls the WriteHeader() method of http.ResponseWriter.
func (w *Writer) WriteHeader(statusCode int) {
	w.Status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

// Flush method is the http.Flusher implementation of this wrapper.
// The Flush() method will be called if the wrapped http.ResponseWriter supports flushing.
func (w *Writer) Flush() {
	f, ok := w.ResponseWriter.(http.Flusher)
	if !ok {
		return
	}

	f.Flush()
}

// Hijack is the implementation of the http.Hijacker trying to parse
// the wrapped http.ResponseWriter into a http.Hijacker interface.
//
// It returns an error if hijacking is not supported.
func (w *Writer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("Hijack not supported")
	}

	return h.Hijack()
}
