package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	maxEventBodyBytes = 16 << 10
	maxHostLength     = 253
	maxMessageLength  = 1024
)

var jobIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

type EventRecorder interface {
	RecordEvent(ctx context.Context, in store.EventInput) (store.EventReceipt, error)
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeProblem(w, http.StatusUnsupportedMediaType, newProblem("Unsupported media type", http.StatusUnsupportedMediaType, apigen.ErrorCodeUnsupportedMediaType, "Content-Type must be application/json"))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxEventBodyBytes+1))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, newProblem("Invalid request body", http.StatusBadRequest, apigen.ErrorCodeInvalidJson, "request body could not be read"))
		return
	}
	if len(body) > maxEventBodyBytes {
		writeProblem(w, http.StatusRequestEntityTooLarge, newProblem("Payload too large", http.StatusRequestEntityTooLarge, apigen.ErrorCodePayloadTooLarge, "request body exceeds 16384 bytes"))
		return
	}

	if !utf8.Valid(body) {
		writeProblem(w, http.StatusBadRequest, newProblem("Invalid JSON", http.StatusBadRequest, apigen.ErrorCodeInvalidJson, "request body is not valid UTF-8"))
		return
	}
	if hasNULByteEscape(body) {
		writeProblem(w, http.StatusBadRequest, newProblem("Validation failed", http.StatusBadRequest, apigen.ErrorCodeValidationFailed, "strings must not contain NUL characters"))
		return
	}

	var event apigen.Event
	if err := json.Unmarshal(body, &event); err != nil {
		writeProblem(w, http.StatusBadRequest, newProblem("Invalid JSON", http.StatusBadRequest, apigen.ErrorCodeInvalidJson, "request body is not a valid event"))
		return
	}

	input, err := eventInput(event, body)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, newProblem("Validation failed", http.StatusBadRequest, apigen.ErrorCodeValidationFailed, err.Error()))
		return
	}

	ctx := r.Context()

	receipt, err := s.events.RecordEvent(ctx, input)
	if err != nil {
		if errors.Is(err, store.ErrJobNotFound) {
			writeProblem(w, http.StatusUnprocessableEntity, newProblem("Unknown job", http.StatusUnprocessableEntity, apigen.ErrorCodeUnknownJob, "job "+input.JobID+" is not configured"))
			return
		}
		if errors.Is(err, store.ErrRunJobMismatch) {
			writeProblem(w, http.StatusConflict, newProblem("Run belongs to another job", http.StatusConflict, apigen.ErrorCodeRunJobMismatch, "run "+input.RunID.String()+" already belongs to another job"))
			return
		}
		log.Printf("event: record %s for run %s: %v", input.Type, input.RunID, err)
		writeProblem(w, http.StatusInternalServerError, newProblem("Internal server error", http.StatusInternalServerError, apigen.ErrorCodeInternal, ""))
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

// PostgreSQL jsonb rejects NUL even in unknown fields and object keys.
// Skip each escape as a pair so a literal backslash cannot start another one.
func hasNULByteEscape(body []byte) bool {
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			continue
		}
		i++
		if bytes.HasPrefix(body[i:], []byte("u0000")) {
			return true
		}
	}
	return false
}

func eventInput(event apigen.Event, payload []byte) (store.EventInput, error) {
	kind, err := event.Discriminator()
	if err != nil {
		return store.EventInput{}, errors.New("type is required")
	}

	switch kind {
	case "start":
		start, err := event.AsStartEvent()
		if err != nil {
			return store.EventInput{}, errors.New("start event is malformed")
		}
		if err := validateEventBase(start.RunId, start.JobId, start.OccurredAt, start.Host, start.Message); err != nil {
			return store.EventInput{}, err
		}

		return store.EventInput{
			RunID:      uuid.UUID(start.RunId),
			JobID:      start.JobId,
			Type:       "start",
			OccurredAt: start.OccurredAt.UTC(),
			Host:       nonBlankHost(start.Host),
			Message:    start.Message,
			Payload:    payload,
		}, nil

	case "finish":
		finish, err := event.AsFinishEvent()
		if err != nil {
			return store.EventInput{}, errors.New("finish event is malformed")
		}
		if err := validateEventBase(finish.RunId, finish.JobId, finish.OccurredAt, finish.Host, finish.Message); err != nil {
			return store.EventInput{}, err
		}
		var present struct {
			ExitCode   *int            `json:"exit_code"`
			DurationMs *int64          `json:"duration_ms"`
			Resources  json.RawMessage `json:"resources"`
		}
		if err := json.Unmarshal(payload, &present); err != nil {
			return store.EventInput{}, errors.New("exit_code and duration_ms must be numbers")
		}
		if present.ExitCode == nil {
			return store.EventInput{}, errors.New("exit_code is required for finish events")
		}
		if present.DurationMs == nil {
			return store.EventInput{}, errors.New("duration_ms is required for finish events")
		}
		if *present.ExitCode < 0 || *present.ExitCode > 255 {
			return store.EventInput{}, errors.New("exit_code must be between 0 and 255")
		}
		if *present.DurationMs < 0 {
			return store.EventInput{}, errors.New("duration_ms must not be negative")
		}

		exitCode := int16(*present.ExitCode)
		durationMs := *present.DurationMs

		var resources *store.ResourceUsage
		if present.Resources != nil {
			if finish.Resources == nil {
				return store.EventInput{}, errors.New("resources must be an object")
			}
			if err := validateResourceFields(present.Resources); err != nil {
				return store.EventInput{}, err
			}
			resources, err = resourceUsage(*finish.Resources)
			if err != nil {
				return store.EventInput{}, err
			}
		}

		return store.EventInput{
			RunID:      uuid.UUID(finish.RunId),
			JobID:      finish.JobId,
			Type:       "finish",
			OccurredAt: finish.OccurredAt.UTC(),
			Host:       nonBlankHost(finish.Host),
			Message:    finish.Message,
			ExitCode:   &exitCode,
			DurationMs: &durationMs,
			Resources:  resources,
			Payload:    payload,
		}, nil

	default:
		return store.EventInput{}, errors.New("type must be start or finish")
	}
}

func validateEventBase(runID uuid.UUID, jobID string, occurredAt time.Time, host *string, message *string) error {
	if runID == uuid.Nil {
		return errors.New("run_id is required")
	}
	if !jobIDPattern.MatchString(jobID) {
		return errors.New("job_id does not match the job id pattern")
	}
	if occurredAt.IsZero() {
		return errors.New("occurred_at is required")
	}
	if host != nil && utf8.RuneCountInString(*host) > maxHostLength {
		return errors.New("host is too long")
	}
	if message != nil && utf8.RuneCountInString(*message) > maxMessageLength {
		return errors.New("message is too long")
	}

	return nil
}

func newProblem(title string, status int, code apigen.ErrorCode, detail string) apigen.Problem {
	p := apigen.Problem{
		Title:  title,
		Status: status,
		Code:   code,
	}
	if detail != "" {
		p.Detail = &detail
	}

	return p
}

func nonBlankHost(host *string) *string {
	if host == nil || strings.TrimSpace(*host) == "" {
		return nil
	}
	return host
}
