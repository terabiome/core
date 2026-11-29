package main

import (
	"testing"
	"time"
)

func TestValidateEventsubInput(t *testing.T) {
	t.Parallel()

	const ingestDurable = "api-event-ingest"

	cases := map[string]struct {
		input eventsubCLIInput
		valid bool
	}{
		"drain ephemeral": {
			input: eventsubCLIInput{Drain: true, DrainIdle: 2 * time.Second},
			valid: true,
		},
		"drain durable resumes": {
			input: eventsubCLIInput{Drain: true, Durable: "my-service", DrainIdle: 2 * time.Second},
			valid: true,
		},
		"drain ingest durable refused": {
			input: eventsubCLIInput{Drain: true, Durable: ingestDurable, DrainIdle: 2 * time.Second},
		},
		"drain ingest durable forced": {
			input: eventsubCLIInput{Drain: true, Durable: ingestDurable, DrainIdle: 2 * time.Second, Force: true},
			valid: true,
		},
		"durable without drain": {
			input: eventsubCLIInput{Durable: "my-service"},
			valid: true,
		},
		"empty durable without drain": {
			input: eventsubCLIInput{},
		},
		"ingest durable without drain refused": {
			input: eventsubCLIInput{Durable: ingestDurable},
		},
		"ingest durable without drain forced": {
			input: eventsubCLIInput{Durable: ingestDurable, Force: true},
			valid: true,
		},
		"drain zero idle": {
			input: eventsubCLIInput{Drain: true},
		},
		"drain negative idle": {
			input: eventsubCLIInput{Drain: true, DrainIdle: -time.Second},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := validateEventsubInput(tc.input, ingestDurable)
			if tc.valid && err != nil {
				t.Fatalf("validateEventsubInput() = %v, want nil", err)
			}
			if !tc.valid && err == nil {
				t.Fatal("validateEventsubInput() = nil, want error")
			}
		})
	}
}
