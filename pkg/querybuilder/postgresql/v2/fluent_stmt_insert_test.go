package querybuilder

import "testing"

func TestInsertOnConflict(t *testing.T) {
	t.Parallel()

	q, args, err := Insert(TableExpr("dispatches")).
		Columns("uuid", "status").
		OnConflict(Raw("ON CONFLICT (uuid) DO UPDATE SET status = EXCLUDED.status")).
		Build()

	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	want := "INSERT INTO dispatches (uuid, status) VALUES ($1, $2) ON CONFLICT (uuid) DO UPDATE SET status = EXCLUDED.status"
	if q != want {
		t.Fatalf("query = %q, want %q", q, want)
	}
	if len(args) != 2 {
		t.Fatalf("args = %v", args)
	}
}

func TestInsertCasts(t *testing.T) {
	t.Parallel()

	q, args, err := Insert(TableExpr("dispatch_event_logs")).
		Columns("consumer_event_id", "dispatch_uuid", "generated_at").
		Casts("uuid", "uuid", "timestamptz").
		Build()

	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	want := "INSERT INTO dispatch_event_logs (consumer_event_id, dispatch_uuid, generated_at) VALUES ($1::uuid, $2::uuid, $3::timestamptz)"
	if q != want {
		t.Fatalf("query = %q, want %q", q, want)
	}
	if len(args) != 3 {
		t.Fatalf("args = %v", args)
	}
}

func TestInsertCastsMustMatchColumns(t *testing.T) {
	t.Parallel()

	if _, _, err := Insert(TableExpr("dispatches")).
		Columns("uuid", "status").
		Casts("uuid").
		Build(); err == nil {
		t.Fatal("Build() = nil, want cast mismatch error")
	}
}

func TestInsertFromSelect(t *testing.T) {
	t.Parallel()

	source := Select(UUIDValueExpr("id")).
		Where(ExistsExpr(
			Select(Raw("1")).
				From("dispatches").
				Where(EqualCheckExpr(ColumnExpr("uuid"), UUIDValueExpr("id"))),
		))

	q, args, err := Insert(TableExpr("dispatch_event_logs")).
		Columns("consumer_event_id").
		FromSelect(source).
		Build()

	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	want := "INSERT INTO dispatch_event_logs (consumer_event_id) SELECT $1::uuid WHERE EXISTS (SELECT 1 FROM dispatches WHERE uuid = $2::uuid)"
	if q != want {
		t.Fatalf("query = %q, want %q", q, want)
	}
	if len(args) != 2 {
		t.Fatalf("args = %v", args)
	}
}

func TestInsertFromSelectRejectsCasts(t *testing.T) {
	t.Parallel()

	if _, _, err := Insert(TableExpr("dispatch_event_logs")).
		Columns("consumer_event_id").
		Casts("uuid").
		FromSelect(Select(UUIDValueExpr("id"))).
		Build(); err == nil {
		t.Fatal("Build() = nil, want casts-with-select error")
	}
}
