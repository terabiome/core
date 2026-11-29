package services

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/terabiome/core/internal/models"
	eventcontracts "github.com/terabiome/core/pkg/contracts/events"
	"github.com/terabiome/core/pkg/logging"
	"github.com/terabiome/core/pkg/messaging"
)

func TestMain(m *testing.M) {
	logging.InitGlobalSlogger(logging.Config{Level: "error", Format: "text"})
	os.Exit(m.Run())
}

type fakeEventMessage struct {
	data   []byte
	acked  bool
	naked  bool
	termed bool
}

func (m *fakeEventMessage) Data() []byte { return m.data }
func (m *fakeEventMessage) Ack() error   { m.acked = true; return nil }
func (m *fakeEventMessage) Nak() error   { m.naked = true; return nil }
func (m *fakeEventMessage) NakWithDelay(time.Duration) error {
	m.naked = true
	return nil
}
func (m *fakeEventMessage) InProgress() error            { return nil }
func (m *fakeEventMessage) Term() error                  { m.termed = true; return nil }
func (m *fakeEventMessage) Headers() map[string][]string { return nil }
func (m *fakeEventMessage) Subject() string              { return "" }
func (m *fakeEventMessage) Metadata() (messaging.Metadata, error) {
	return messaging.Metadata{}, nil
}

type fakeEventFetcher struct {
	messages []messaging.Message
	err      error
	block    bool
}

func (f *fakeEventFetcher) Fetch(ctx context.Context, batch int, wait time.Duration) ([]messaging.Message, error) {
	if f.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.messages, f.err
}

type fakeEventLogRepository struct {
	inserted int
	skipped  []uuid.UUID
	err      error
	got      []models.DispatchEventLog
	calls    int
}

func (r *fakeEventLogRepository) BulkInsert(
	ctx context.Context,
	logs []models.DispatchEventLog,
) (int, []uuid.UUID, error) {
	r.calls++
	r.got = append([]models.DispatchEventLog(nil), logs...)
	if r.err != nil {
		return 0, nil, r.err
	}
	return r.inserted, r.skipped, nil
}

type fakeEventTxManager struct {
	err   error
	calls int
}

func (m *fakeEventTxManager) Wrap(ctx context.Context, fn func(context.Context) error) error {
	m.calls++
	if m.err != nil {
		return m.err
	}
	return fn(ctx)
}

var (
	testEventDispatch = uuid.MustParse("018f0000-0000-7000-8000-000000000001")
	testEventUOW      = uuid.MustParse("018f0000-0000-7000-8000-000000000002")
)

func newFakeEventMessage(t *testing.T, id uuid.UUID) *fakeEventMessage {
	t.Helper()

	payload, err := json.Marshal(eventcontracts.DispatchEvent{
		Version:      eventcontracts.CurrentVersion,
		EventID:      id,
		DispatchUUID: testEventDispatch,
		UOWUUID:      testEventUOW,
		Type:         eventcontracts.TypeDispatchStart,
		Metadata:     json.RawMessage(`{}`),
		Data:         json.RawMessage(`{}`),
		GeneratedAt:  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("json.Marshal(event) = %v", err)
	}
	return &fakeEventMessage{data: payload}
}

func TestEventIngestInsertsAndAcks(t *testing.T) {
	t.Parallel()

	first := newFakeEventMessage(t, uuid.NewV7())
	second := newFakeEventMessage(t, uuid.NewV7())
	fetcher := &fakeEventFetcher{messages: []messaging.Message{first, second}}
	repository := &fakeEventLogRepository{inserted: 2}
	txManager := &fakeEventTxManager{}
	service := NewEventIngest(txManager, repository, fetcher)

	counts, err := service.ingestOnce(context.Background(), 10, time.Second)

	if err != nil {
		t.Fatalf("ingestOnce() = %v", err)
	}
	if counts != (eventIngestCounts{fetched: 2, inserted: 2}) {
		t.Fatalf("counts = %+v", counts)
	}
	if txManager.calls != 1 || repository.calls != 1 {
		t.Fatalf("tx calls = %d, repo calls = %d", txManager.calls, repository.calls)
	}
	if len(repository.got) != 2 {
		t.Fatalf("inserted logs = %d, want 2", len(repository.got))
	}
	for _, log := range repository.got {
		if log.EventVersion != eventcontracts.CurrentVersion {
			t.Fatalf("event version = %d, want %d", log.EventVersion, eventcontracts.CurrentVersion)
		}
	}
	if !first.acked || !second.acked {
		t.Fatalf("acked = %v/%v", first.acked, second.acked)
	}
	if first.naked || second.naked || first.termed || second.termed {
		t.Fatal("valid events must not be Nak'd or Term'd")
	}
}

func TestEventIngestTerminatesInvalid(t *testing.T) {
	t.Parallel()

	valid := newFakeEventMessage(t, uuid.NewV7())
	invalid := &fakeEventMessage{data: []byte("not json")}
	fetcher := &fakeEventFetcher{messages: []messaging.Message{invalid, valid}}
	repository := &fakeEventLogRepository{inserted: 1}
	service := NewEventIngest(&fakeEventTxManager{}, repository, fetcher)

	counts, err := service.ingestOnce(context.Background(), 10, time.Second)

	if err != nil {
		t.Fatalf("ingestOnce() = %v", err)
	}
	if counts != (eventIngestCounts{fetched: 2, inserted: 1, terminal: 1}) {
		t.Fatalf("counts = %+v", counts)
	}
	if !invalid.termed || invalid.acked || invalid.naked {
		t.Fatalf("invalid acked=%v naked=%v termed=%v", invalid.acked, invalid.naked, invalid.termed)
	}
	if !valid.acked {
		t.Fatal("valid event was not acked")
	}
	if len(repository.got) != 1 {
		t.Fatalf("inserted logs = %d, want 1", len(repository.got))
	}
}

func TestEventIngestNaksOnInsertFailure(t *testing.T) {
	t.Parallel()

	first := newFakeEventMessage(t, uuid.NewV7())
	second := newFakeEventMessage(t, uuid.NewV7())
	fetcher := &fakeEventFetcher{messages: []messaging.Message{first, second}}
	repository := &fakeEventLogRepository{err: errors.New("db down")}
	service := NewEventIngest(&fakeEventTxManager{}, repository, fetcher)

	counts, err := service.ingestOnce(context.Background(), 10, time.Second)

	if err == nil {
		t.Fatal("ingestOnce() = nil, want insert error")
	}
	if counts != (eventIngestCounts{fetched: 2, failed: 2}) {
		t.Fatalf("counts = %+v", counts)
	}
	if !first.naked || !second.naked {
		t.Fatalf("naked = %v/%v", first.naked, second.naked)
	}
	if first.acked || second.acked {
		t.Fatal("failed events must not be acked")
	}
}

func TestEventIngestNaksFetchedMessagesOnFetchError(t *testing.T) {
	t.Parallel()

	first := newFakeEventMessage(t, uuid.NewV7())
	fetcher := &fakeEventFetcher{
		messages: []messaging.Message{first},
		err:      errors.New("heartbeat"),
	}
	repository := &fakeEventLogRepository{}
	service := NewEventIngest(&fakeEventTxManager{}, repository, fetcher)

	_, err := service.ingestOnce(context.Background(), 10, time.Second)

	if err == nil {
		t.Fatal("ingestOnce() = nil, want fetch error")
	}
	if !first.naked || first.acked {
		t.Fatalf("naked = %v, acked = %v", first.naked, first.acked)
	}
	if repository.calls != 0 {
		t.Fatalf("repo calls = %d, want 0", repository.calls)
	}
}

func TestEventIngestSkipsUnknownDispatch(t *testing.T) {
	t.Parallel()

	missing := uuid.MustParse("018f0000-0000-7000-8000-000000000099")
	first := newFakeEventMessage(t, uuid.NewV7())
	second := newFakeEventMessage(t, uuid.NewV7())
	fetcher := &fakeEventFetcher{messages: []messaging.Message{first, second}}
	repository := &fakeEventLogRepository{inserted: 1, skipped: []uuid.UUID{missing}}
	service := NewEventIngest(&fakeEventTxManager{}, repository, fetcher)

	counts, err := service.ingestOnce(context.Background(), 10, time.Second)

	if err != nil {
		t.Fatalf("ingestOnce() = %v", err)
	}
	if counts != (eventIngestCounts{fetched: 2, inserted: 1, skipped: 1}) {
		t.Fatalf("counts = %+v", counts)
	}
	if !first.acked || !second.acked {
		t.Fatal("skipped rows are still acked; the dispatch was never emitted")
	}
}

func TestEventIngestEmptyFetchIsQuiet(t *testing.T) {
	t.Parallel()

	repository := &fakeEventLogRepository{}
	service := NewEventIngest(&fakeEventTxManager{}, repository, &fakeEventFetcher{})

	counts, err := service.ingestOnce(context.Background(), 10, time.Second)

	if err != nil {
		t.Fatalf("ingestOnce() = %v", err)
	}
	if !counts.empty() {
		t.Fatalf("counts = %+v, want empty", counts)
	}
	if repository.calls != 0 {
		t.Fatalf("repo calls = %d, want 0", repository.calls)
	}
}

func TestRunIngestStopsOnCancel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	service := NewEventIngest(&fakeEventTxManager{}, &fakeEventLogRepository{}, &fakeEventFetcher{block: true})

	done := make(chan struct{})
	go func() {
		defer close(done)
		service.RunIngest(ctx, 10, time.Second)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunIngest did not stop")
	}
}

func TestDecodeDispatchEventLogRejectsNilEventID(t *testing.T) {
	t.Parallel()

	payload, err := json.Marshal(eventcontracts.DispatchEvent{
		Version:      eventcontracts.CurrentVersion,
		DispatchUUID: testEventDispatch,
		Type:         eventcontracts.TypeDispatchStart,
		Metadata:     json.RawMessage(`{}`),
		Data:         json.RawMessage(`{}`),
		GeneratedAt:  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("json.Marshal(event) = %v", err)
	}

	if _, err := decodeDispatchEventLog(payload); err == nil {
		t.Fatal("decodeDispatchEventLog() = nil, want error")
	}
}
