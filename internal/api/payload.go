package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
)

const (
	maxPayloadDepth = 100
	// Limits of the PostgreSQL numeric type that jsonb uses for numbers.
	maxNumberIntegerDigits  = 131072
	maxNumberFractionDigits = 16383
)

// checkStorable rejects valid JSON that a PostgreSQL jsonb column refuses,
// even in fields the server otherwise ignores.
func checkStorable(body []byte) error {
	if err := checkEscapes(body); err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	depth := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return errors.New("event is malformed")
		}
		switch value := token.(type) {
		case json.Delim:
			if value == '{' || value == '[' {
				depth++
			} else {
				depth--
			}
			if depth > maxPayloadDepth {
				return errors.New("event is nested too deeply")
			}
		case json.Number:
			if !storableNumber(value.String()) {
				return errors.New("numbers must fit the range of the database")
			}
		}
	}
}

// checkEscapes expects valid JSON, where a backslash occurs only in strings.
func checkEscapes(body []byte) error {
	errSurrogate := errors.New("strings must not contain unpaired surrogates")
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			continue
		}
		// Skip each escape as a pair so a literal backslash cannot start another one.
		i++
		if body[i] != 'u' {
			continue
		}
		unit := escapedUnit(body[i:])
		i += 4
		switch {
		case unit == 0:
			return errors.New("strings must not contain NUL characters")
		case unit >= 0xDC00 && unit <= 0xDFFF:
			return errSurrogate
		case unit >= 0xD800 && unit <= 0xDBFF:
			if i+2 >= len(body) || body[i+1] != '\\' || body[i+2] != 'u' {
				return errSurrogate
			}
			if low := escapedUnit(body[i+2:]); low < 0xDC00 || low > 0xDFFF {
				return errSurrogate
			}
			i += 6
		}
	}
	return nil
}

// escapedUnit reads the four digits of an escape that starts at its "u".
func escapedUnit(escape []byte) uint64 {
	unit, _ := strconv.ParseUint(string(escape[1:5]), 16, 16)
	return unit
}

func storableNumber(raw string) bool {
	mantissa, exponentText := strings.TrimPrefix(raw, "-"), ""
	if i := strings.IndexAny(mantissa, "eE"); i >= 0 {
		mantissa, exponentText = mantissa[:i], mantissa[i+1:]
	}
	exponent := 0
	if exponentText != "" {
		var err error
		exponent, err = strconv.Atoi(exponentText)
		// The bound also keeps the sums below from overflowing.
		if err != nil || exponent > maxNumberIntegerDigits || exponent < -maxNumberFractionDigits {
			return false
		}
	}
	integer, fraction, _ := strings.Cut(mantissa, ".")
	return len(integer)+exponent <= maxNumberIntegerDigits && len(fraction)-exponent <= maxNumberFractionDigits
}
