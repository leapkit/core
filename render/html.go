// Package render provides lightweight, template-engine-agnostic HTTP rendering
// primitives and filesystem helpers. It is designed to work with any rendering
// library such as Gomponents, Plush, templ, or html/template.
//
// With Gomponents, any gomponents.Node implements Node directly:
//
//	if err := render.OK(w, Layout(r, HomePage(data))); err != nil {
//		server.Errorf(w, http.StatusInternalServerError, "rendering page: %v", err)
//	}
//
// With file-based engines like Plush or html/template, combine TemplateFS,
// server.Valuer(r.Context()).Values(), and NodeFunc:
//
//	err := render.OK(w, render.NodeFunc(func(out io.Writer) error {
//		return tmpl.Execute(out, server.Valuer(r.Context()).Values())
//	}))
package render

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

// Node represents any renderable HTML unit that can write itself to an io.Writer.
// Types such as gomponents.Node satisfy this interface directly.
type Node interface {
	Render(w io.Writer) error
}

// NodeFunc adapts a plain function to the Node interface.
type NodeFunc func(w io.Writer) error

// Render calls f(w).
func (f NodeFunc) Render(w io.Writer) error {
	return f(w)
}

// HTML renders n into an internal buffer before writing headers and status to w.
// Buffering ensures that a render error does not leave a partial response written
// to the client. If Content-Type is not already set on w, it defaults to
// "text/html; charset=utf-8".
func HTML(w http.ResponseWriter, status int, n Node) error {
	if n == nil {
		return fmt.Errorf("rendering HTML: node is nil")
	}

	var buf bytes.Buffer
	if err := n.Render(&buf); err != nil {
		return fmt.Errorf("rendering HTML: %w", err)
	}

	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}

	w.WriteHeader(status)

	if _, err := buf.WriteTo(w); err != nil {
		return fmt.Errorf("writing HTML response: %w", err)
	}

	return nil
}

// OK renders n with HTTP status 200 OK.
func OK(w http.ResponseWriter, n Node) error {
	return HTML(w, http.StatusOK, n)
}
