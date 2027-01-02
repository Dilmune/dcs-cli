package commands

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/dilmune/dcs-cli/internal/ui"
)

const eventTimeLayout = "2006-01-02 15:04Z"

type serverEvent struct {
	Type      string `json:"eventType"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
}

func (e *serverEvent) UnmarshalJSON(data []byte) error {
	type current serverEvent
	wire := struct {
		current
		OldType      string `json:"type"`
		OldCreatedAt string `json:"created_at"`
	}{}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode server event: %w", err)
	}
	*e = serverEvent(wire.current)
	e.Type = firstUIText(e.Type, wire.OldType)
	e.CreatedAt = firstUIText(e.CreatedAt, wire.OldCreatedAt)
	return nil
}

func (e serverEvent) display() ui.Event {
	return ui.Event{Type: e.Type, Time: shortEventTime(e.CreatedAt), Message: e.Message}
}

func shortEventTime(createdAt string) string {
	at, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		return createdAt
	}
	return at.UTC().Format(eventTimeLayout)
}
