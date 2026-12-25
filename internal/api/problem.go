package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kewldan/Wozniak/internal/apigen"
)

// fieldError must stay identical to the element type of apigen.Problem.Errors.
type fieldError = struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type validationError []fieldError

func (e validationError) Error() string {
	parts := make([]string, 0, len(e))
	for _, f := range e {
		parts = append(parts, f.Field+": "+f.Message)
	}
	return strings.Join(parts, "; ")
}

func invalidField(field, message string) error {
	return validationError{{Field: field, Message: message}}
}

func newProblem(title string, status int, code apigen.ErrorCode, detail string) apigen.Problem {
	p := apigen.Problem{Title: title, Status: status, Code: code}
	if detail != "" {
		p.Detail = &detail
	}
	return p
}

func validationProblem(err error) apigen.Problem {
	p := newProblem("Validation failed", http.StatusBadRequest, apigen.ErrorCodeValidationFailed, err.Error())
	var fields validationError
	if errors.As(err, &fields) {
		list := []fieldError(fields)
		p.Errors = &list
	}
	return p
}

func notFound(w http.ResponseWriter, detail string) {
	writeProblem(w, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, detail))
}

func badQuery(w http.ResponseWriter, err error) {
	writeProblem(w, validationProblem(err))
}

func invalidCursor(w http.ResponseWriter, detail string) {
	writeProblem(w, newProblem("Invalid cursor", http.StatusBadRequest, apigen.ErrorCodeInvalidCursor, detail))
}

func internalProblem() apigen.Problem {
	return newProblem("Internal server error", http.StatusInternalServerError, apigen.ErrorCodeInternal, "")
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	writeBody(w, status, "application/json", body)
}

func writeProblem(w http.ResponseWriter, problem apigen.Problem) {
	writeBody(w, problem.Status, "application/problem+json", problem)
}

// The body is encoded first: a value that cannot be encoded must not become
// a success status with an empty body.
func writeBody(w http.ResponseWriter, status int, contentType string, body any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		log.Printf("encode response: %v", err)
		buf.Reset()
		status, contentType = http.StatusInternalServerError, "application/problem+json"
		if err := json.NewEncoder(&buf).Encode(internalProblem()); err != nil {
			log.Printf("encode problem response: %v", err)
		}
	}

	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	if _, err := w.Write(buf.Bytes()); err != nil {
		log.Printf("write response: %v", err)
	}
}

// storeError answers a failed store call: 503 when the database did not
// answer in time or at all, 500 otherwise.
func storeError(w http.ResponseWriter, r *http.Request, what string, err error) {
	// The request deadline gives DeadlineExceeded; Canceled means the client left.
	if !errors.Is(r.Context().Err(), context.Canceled) {
		log.Printf("%s: %v", what, err)
	}
	if databaseUnavailable(err) {
		writeProblem(w, newProblem("Service unavailable", http.StatusServiceUnavailable, apigen.ErrorCodeUnavailable, "database is unreachable"))
		return
	}
	writeProblem(w, internalProblem())
}

func databaseUnavailable(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
		return true
	}

	var connectErr *pgconn.ConnectError
	var netErr net.Error
	if errors.As(err, &connectErr) || errors.As(err, &netErr) {
		return true
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	switch pgErr.Code {
	case "57014", // query_canceled, includes statement_timeout
		"57P01", "57P02", "57P03", // the server is shutting down or starting
		"53300", // too_many_connections
		"55P03", // lock_not_available, includes lock_timeout
		"25P03": // idle_in_transaction_session_timeout
		return true
	}
	return strings.HasPrefix(pgErr.Code, "08") // connection_exception
}
