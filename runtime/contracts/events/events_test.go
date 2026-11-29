package events

import (
	"encoding/json"
	"testing"
	"time"
	"uuid"
)

func validEvent() DispatchEvent {
	return DispatchEvent{
		Version:      CurrentVersion,
		EventID:      uuid.MustParse("018f0000-0000-7000-8000-000000000010"),
		DispatchUUID: uuid.MustParse("018f0000-0000-7000-8000-000000000001"),
		UOWUUID:      uuid.MustParse("018f0000-0000-7000-8000-000000000002"),
		Type:         TypeStepStart,
		Metadata:     json.RawMessage(`{"sequence":"smoke","step":"shell.cmd","step_index":1}`),
		Data:         json.RawMessage(`{}`),
		GeneratedAt:  time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC),
	}
}

func TestTypeValid(t *testing.T) {
	t.Parallel()

	valid := []Type{
		TypeDispatchStart, TypeDispatchFinish,
		TypeSequenceStart, TypeSequenceFinish,
		TypeStepStart, TypeStepFinish,
	}
	for _, eventType := range valid {
		if !eventType.Valid() {
			t.Fatalf("%q.Valid() = false", eventType)
		}
	}

	for _, eventType := range []Type{"", "dispatch.middle", "step.skip"} {
		if eventType.Valid() {
			t.Fatalf("%q.Valid() = true", eventType)
		}
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		mutate  func(*DispatchEvent)
		wantErr bool
	}{
		"valid": {},
		"missing version": {
			mutate:  func(e *DispatchEvent) { e.Version = 0 },
			wantErr: true,
		},
		"missing event id": {
			mutate:  func(e *DispatchEvent) { e.EventID = uuid.Nil() },
			wantErr: true,
		},
		"missing dispatch": {
			mutate:  func(e *DispatchEvent) { e.DispatchUUID = uuid.Nil() },
			wantErr: true,
		},
		"unknown type": {
			mutate:  func(e *DispatchEvent) { e.Type = "dispatch.middle" },
			wantErr: true,
		},
		"missing generated_at": {
			mutate:  func(e *DispatchEvent) { e.GeneratedAt = time.Time{} },
			wantErr: true,
		},
		"empty metadata": {
			mutate:  func(e *DispatchEvent) { e.Metadata = nil },
			wantErr: true,
		},
		"invalid metadata": {
			mutate:  func(e *DispatchEvent) { e.Metadata = json.RawMessage(`{`) },
			wantErr: true,
		},
		"empty data": {
			mutate:  func(e *DispatchEvent) { e.Data = nil },
			wantErr: true,
		},
		"invalid data": {
			mutate:  func(e *DispatchEvent) { e.Data = json.RawMessage(`{`) },
			wantErr: true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			event := validEvent()
			if test.mutate != nil {
				test.mutate(&event)
			}
			err := event.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate() = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
