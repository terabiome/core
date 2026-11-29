package events

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"
)

type Type string

const (
	TypeDispatchStart  Type = "dispatch.start"
	TypeDispatchFinish Type = "dispatch.finish"
)

const (
	TypeSequenceStart  Type = "sequence.start"
	TypeSequenceFinish Type = "sequence.finish"
)

const (
	TypeStepStart  Type = "step.start"
	TypeStepFinish Type = "step.finish"
)

const CurrentVersion = 1

func (t Type) Valid() bool {
	switch t {
	case TypeDispatchStart, TypeDispatchFinish,
		TypeSequenceStart, TypeSequenceFinish,
		TypeStepStart, TypeStepFinish:
		return true
	}
	return false
}

type DispatchEvent struct {
	Version      int             `json:"version"`
	EventID      uuid.UUID       `json:"event_id"`
	DispatchUUID uuid.UUID       `json:"dispatch_uuid"`
	UOWUUID      uuid.UUID       `json:"uow_uuid"`
	Type         Type            `json:"event_type"`
	Metadata     json.RawMessage `json:"metadata"`
	Data         json.RawMessage `json:"data"`
	GeneratedAt  time.Time       `json:"generated_at"`
}

func (e DispatchEvent) Validate() error {
	if e.Version < 1 {
		return fmt.Errorf("events: invalid version %d", e.Version)
	}
	if e.EventID == uuid.Nil() {
		return errors.New("events: missing event_id")
	}
	if e.DispatchUUID == uuid.Nil() {
		return errors.New("events: missing dispatch_uuid")
	}
	if !e.Type.Valid() {
		return fmt.Errorf("events: unknown event_type %q", e.Type)
	}
	if e.GeneratedAt.IsZero() {
		return errors.New("events: missing generated_at")
	}
	if len(e.Metadata) == 0 || !json.Valid(e.Metadata) {
		return errors.New("events: metadata is not valid JSON")
	}
	if len(e.Data) == 0 || !json.Valid(e.Data) {
		return errors.New("events: data is not valid JSON")
	}
	return nil
}
