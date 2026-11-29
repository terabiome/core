package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type DispatchEventLog struct {
	ConsumerEventID uuid.UUID
	DispatchUUID    uuid.UUID
	EventType       string
	EventVersion    int
	Metadata        json.RawMessage
	Data            json.RawMessage
	GeneratedAt     time.Time
}
