package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	maxEventBodyBytes = 16 << 10
	maxHostLength     = 253
	maxMessageLength  = 1024
	// The longest max_duration a job can have, about 68 years. Larger values
	// would overflow the sample times computed from them.
	maxRunMs = math.MaxInt32 * 1000
)

type EventRecorder interface {
	RecordEvent(ctx context.Context, in store.EventInput) (store.EventReceipt, error)
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		s.rejectEvent(w, r, "", newProblem("Unsupported media type", http.StatusUnsupportedMediaType, apigen.ErrorCodeUnsupportedMediaType, "Content-Type must be application/json"))
		return
	}

	invalidJSON := func(title, detail string) {
		s.rejectEvent(w, r, "", newProblem(title, http.StatusBadRequest, apigen.ErrorCodeInvalidJson, detail))
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxEventBodyBytes+1))
	if err != nil {
		invalidJSON("Invalid request body", "request body could not be read")
		return
	}
	if len(body) > maxEventBodyBytes {
		s.rejectEvent(w, r, "", newProblem("Payload too large", http.StatusRequestEntityTooLarge, apigen.ErrorCodePayloadTooLarge, "request body exceeds 16384 bytes"))
		return
	}
	if !utf8.Valid(body) {
		invalidJSON("Invalid JSON", "request body is not valid UTF-8")
		return
	}

	var fields eventFields
	if err := json.Unmarshal(body, &fields); err != nil {
		invalidJSON("Invalid JSON", "request body is not a valid event")
		return
	}
	if err := checkStorable(body); err != nil {
		s.rejectEvent(w, r, "", validationProblem(err))
		return
	}

	input, err := fields.input(body)
	if err != nil {
		s.rejectEvent(w, r, input.JobID, validationProblem(err))
		return
	}

	receipt, err := s.events.RecordEvent(r.Context(), input)
	if err != nil {
		s.eventStoreError(w, r, input, err)
		return
	}

	status := http.StatusCreated
	if receipt.Duplicate {
		status = http.StatusOK
	}

	writeJSON(w, status, apigen.EventReceipt{
		RunId:      apigen.RunId(receipt.RunID),
		Type:       apigen.EventReceiptType(receipt.Type),
		ReceivedAt: receipt.ReceivedAt,
		Duplicate:  receipt.Duplicate,
	})
}

func (s *Server) eventStoreError(w http.ResponseWriter, r *http.Request, input store.EventInput, err error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, store.ErrJobNotFound):
		s.rejectEvent(w, r, input.JobID, newProblem("Unknown job", http.StatusUnprocessableEntity, apigen.ErrorCodeUnknownJob, "job "+input.JobID+" is not configured"))
	case errors.Is(err, store.ErrRunJobMismatch):
		s.rejectEvent(w, r, input.JobID, newProblem("Run belongs to another job", http.StatusConflict, apigen.ErrorCodeRunJobMismatch, "run "+input.RunID.String()+" already belongs to another job"))
	case errors.As(err, &pgErr) && strings.HasPrefix(pgErr.Code, "22"):
		// Data exception: the same body fails every time, so a retry is useless.
		log.Printf("event: database refused %s for run %s: %v", input.Type, input.RunID, err)
		s.rejectEvent(w, r, input.JobID, validationProblem(errors.New("event contains a value the database cannot store")))
	default:
		storeError(w, r, fmt.Sprintf("event: record %s for run %s", input.Type, input.RunID), err)
	}
}

// eventFields keeps every field raw, so one answer can name all bad fields
// and tell a missing value from zero.
type eventFields struct {
	Type       json.RawMessage `json:"type"`
	JobID      json.RawMessage `json:"job_id"`
	RunID      json.RawMessage `json:"run_id"`
	OccurredAt json.RawMessage `json:"occurred_at"`
	Host       json.RawMessage `json:"host"`
	Message    json.RawMessage `json:"message"`
	ExitCode   json.RawMessage `json:"exit_code"`
	DurationMs json.RawMessage `json:"duration_ms"`
	Resources  json.RawMessage `json:"resources"`
}

func (e *validationError) add(field, message string) {
	*e = append(*e, fieldError{Field: field, Message: message})
}

// optionalField returns nil for an absent, null or malformed value.
func optionalField[T any](problems *validationError, name string, raw json.RawMessage, malformed string) *T {
	if raw == nil || string(raw) == "null" {
		return nil
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		problems.add(name, malformed)
		return nil
	}
	return &value
}

func requiredField[T any](problems *validationError, name string, raw json.RawMessage, malformed, missing string) *T {
	if raw == nil || string(raw) == "null" {
		problems.add(name, missing)
		return nil
	}
	return optionalField[T](problems, name, raw, malformed)
}

// input validates the event. On error it still returns the job ID for the log.
func (f eventFields) input(payload []byte) (store.EventInput, error) {
	const required = "required"
	var problems validationError
	in := store.EventInput{Payload: payload}

	if kind := requiredField[string](&problems, "type", f.Type, "must be start or finish", required); kind != nil {
		in.Type = *kind
		if in.Type != "start" && in.Type != "finish" {
			problems.add("type", "must be start or finish")
		}
	}
	if id := requiredField[string](&problems, "job_id", f.JobID, "must be a string", required); id != nil {
		in.JobID = *id
		if !config.ValidJobID(in.JobID) {
			problems.add("job_id", "must be a job ID like nightly-backup")
		}
	}
	if id := requiredField[uuid.UUID](&problems, "run_id", f.RunID, "must be a UUID", required); id != nil {
		in.RunID = *id
		if in.RunID == uuid.Nil {
			problems.add("run_id", "must not be the nil UUID")
		}
	}
	if at := requiredField[time.Time](&problems, "occurred_at", f.OccurredAt, "must be an RFC 3339 time", required); at != nil {
		in.OccurredAt = at.UTC()
		if in.OccurredAt.IsZero() || !encodableYear(in.OccurredAt) {
			problems.add("occurred_at", "is out of range")
		}
	}
	in.Host = nonBlankHost(optionalField[string](&problems, "host", f.Host, "must be a string"))
	if in.Host != nil && utf8.RuneCountInString(*in.Host) > maxHostLength {
		problems.add("host", fmt.Sprintf("must be at most %d characters", maxHostLength))
	}
	in.Message = optionalField[string](&problems, "message", f.Message, "must be a string")
	if in.Message != nil && utf8.RuneCountInString(*in.Message) > maxMessageLength {
		problems.add("message", fmt.Sprintf("must be at most %d characters", maxMessageLength))
	}
	if in.Type == "finish" {
		f.finish(&in, &problems)
	}

	if len(problems) > 0 {
		return store.EventInput{JobID: in.JobID}, problems
	}
	return in, nil
}

func (f eventFields) finish(in *store.EventInput, problems *validationError) {
	const required = "required for finish events"

	if code := requiredField[int](problems, "exit_code", f.ExitCode, "must be an integer", required); code != nil {
		if *code < 0 || *code > 255 {
			problems.add("exit_code", "must be between 0 and 255")
		} else {
			exitCode := int16(*code)
			in.ExitCode = &exitCode
		}
	}
	if duration := requiredField[int64](problems, "duration_ms", f.DurationMs, "must be an integer", required); duration != nil {
		if *duration < 0 || *duration > maxRunMs {
			problems.add("duration_ms", fmt.Sprintf("must be between 0 and %d", int64(maxRunMs)))
		} else {
			in.DurationMs = duration
		}
	}
	if f.Resources != nil {
		in.Resources = resourceUsage(problems, f.Resources, in.DurationMs)
	}
}

// encodableYear reports whether JSON can carry the time as RFC 3339.
func encodableYear(t time.Time) bool {
	return t.Year() >= 1 && t.Year() <= 9999
}

func nonBlankHost(host *string) *string {
	if host == nil || strings.TrimSpace(*host) == "" {
		return nil
	}
	return host
}
