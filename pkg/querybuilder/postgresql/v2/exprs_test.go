package querybuilder

import "testing"

func TestValueCast(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		expr Node
		want string
		args int
	}{
		{"uuid", UUIDValueExpr("id"), "$1::uuid", 1},
		{"uuid array", UUIDArrayValueExpr([]string{"id"}), "$1::uuid[]", 1},
		{"timestamptz", TimestampTZValueExpr("now"), "$1::timestamptz", 1},
		{"jsonb", JSONBValueExpr(`{}`), "$1::jsonb", 1},
		{"text", TextValueExpr("finish"), "$1::text", 1},
		{"custom", Val{V: 1}.Cast("numeric(10,2)"), "$1::numeric(10,2)", 1},
		{"column", CastExpr(ColumnExpr("uuid"), "text"), "uuid::text", 0},
		{"any", AnyExpr(UUIDArrayValueExpr([]string{"id"})), "ANY($1::uuid[])", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := &Builder{}
			tt.expr.WriteTo(b)

			if got := b.sql.String(); got != tt.want {
				t.Fatalf("sql = %q, want %q", got, tt.want)
			}
			if len(b.args) != tt.args {
				t.Fatalf("args = %v", b.args)
			}
		})
	}
}

func TestCastInSelectAndUpdate(t *testing.T) {
	t.Parallel()

	q, args := Select(ColumnExpr("uuid")).
		From("dispatches").
		Where(EqualCheckExpr(ColumnExpr("uuid"), UUIDValueExpr("id"))).
		Build()

	want := "SELECT uuid FROM dispatches WHERE uuid = $1::uuid"
	if q != want {
		t.Fatalf("select = %q, want %q", q, want)
	}
	if len(args) != 1 {
		t.Fatalf("select args = %v", args)
	}

	q, args, err := Update(TableExpr("dispatches")).
		Set("updated_at", TimestampTZValueExpr("now")).
		Where(EqualCheckExpr(ColumnExpr("uuid"), UUIDValueExpr("id"))).
		Build()

	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	want = "UPDATE dispatches SET updated_at = $1::timestamptz WHERE uuid = $2::uuid"
	if q != want {
		t.Fatalf("update = %q, want %q", q, want)
	}
	if len(args) != 2 {
		t.Fatalf("update args = %v", args)
	}
}
