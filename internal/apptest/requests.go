package apptest

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// requests is every request a test's app served, in the order each arrived, which a
// failed test prints: static files and the test-only routes too.
type requests struct {
	mu     sync.Mutex
	served []*servedRequest
}

// servedRequest is one request, its status 0 until its handler writes a header.
type servedRequest struct {
	method, target, kind string
	status               int
}

// record is `next`, recording each request it serves.
func (rs *requests) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := &servedRequest{method: r.Method, target: r.URL.RequestURI(), kind: r.Header.Get("HX-Request-Type")}
		rs.mu.Lock()
		rs.served = append(rs.served, s)
		rs.mu.Unlock()
		sw := &statusWriter{ResponseWriter: w, rs: rs, s: s}
		next.ServeHTTP(sw, r)
		// A handler that wrote nothing answered 200.
		sw.note(http.StatusOK)
	})
}

// String is one line per request: its number, method, path and query, HX-Request-Type (-
// for none) and status, or open for a request not yet answered.
func (rs *requests) String() string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	lines := make([]string, len(rs.served))
	for i, s := range rs.served {
		kind, status := s.kind, "open"
		if kind == "" {
			kind = "-"
		}
		if s.status != 0 {
			status = fmt.Sprint(s.status)
		}
		lines[i] = fmt.Sprintf("%d  %s %s  %s  %s", i+1, s.method, s.target, kind, status)
	}
	return strings.Join(lines, "\n")
}

// statusWriter notes the status its handler answers with on its request.
type statusWriter struct {
	http.ResponseWriter
	rs *requests
	s  *servedRequest
}

func (w *statusWriter) WriteHeader(code int) {
	w.note(code)
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	w.note(http.StatusOK)
	return w.ResponseWriter.Write(p)
}

// note keeps the first status written: a 1xx is not the answer.
func (w *statusWriter) note(code int) {
	w.rs.mu.Lock()
	defer w.rs.mu.Unlock()
	if w.s.status == 0 && code >= 200 {
		w.s.status = code
	}
}

// Unwrap lets http.ResponseController flush the stream beneath.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
