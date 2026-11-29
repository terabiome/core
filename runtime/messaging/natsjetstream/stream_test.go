package natsjetstream

import (
	"testing"

	"github.com/nats-io/nats.go/jetstream"
)

func TestParseStorage(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		value   string
		want    jetstream.StorageType
		wantErr bool
	}{
		"default": {value: "", want: jetstream.FileStorage},
		"file":    {value: "file", want: jetstream.FileStorage},
		"memory":  {value: "memory", want: jetstream.MemoryStorage},
		"mixed":   {value: "Memory", want: jetstream.MemoryStorage},
		"unknown": {value: "disk", wantErr: true},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := parseStorage(test.value)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseStorage(%q) error = %v, wantErr %v", test.value, err, test.wantErr)
			}
			if !test.wantErr && got != test.want {
				t.Fatalf("parseStorage(%q) = %v, want %v", test.value, got, test.want)
			}
		})
	}
}
