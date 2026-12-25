package store

import (
	"encoding/json"
	"strings"
)

// eventPayload drops resources.samples from the raw event: run_samples already
// holds them. The body was validated before, so anything unexpected is kept.
func eventPayload(body []byte) []byte {
	var event map[string]json.RawMessage
	if json.Unmarshal(body, &event) != nil {
		return body
	}
	changed := false
	// encoding/json matches keys in any case, so the event may use any too.
	for key, raw := range event {
		if !strings.EqualFold(key, "resources") {
			continue
		}
		var resources map[string]json.RawMessage
		if json.Unmarshal(raw, &resources) != nil {
			continue
		}
		before := len(resources)
		for name := range resources {
			if strings.EqualFold(name, "samples") {
				delete(resources, name)
			}
		}
		if len(resources) == before {
			continue
		}
		trimmed, err := json.Marshal(resources)
		if err != nil {
			return body
		}
		event[key], changed = trimmed, true
	}
	if !changed {
		return body
	}
	out, err := json.Marshal(event)
	if err != nil {
		return body
	}
	return out
}
