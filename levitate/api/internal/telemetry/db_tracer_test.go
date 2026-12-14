package telemetry

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func requestContext(id string) context.Context {
	return context.WithValue(context.Background(), requestIDKey{}, id)
}

func TestDBTracerLogsFailedQueryWithRequestID(t *testing.T) {
	logs := captureLogs(t)
	tracer := DBTracer{}

	ctx := tracer.TraceQueryStart(requestContext("req-1"), nil, pgx.TraceQueryStartData{
		SQL: "SELECT id\n\t\t FROM equipment\n\t\t ORDER BY sort_order",
	})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: context.Canceled})

	got := logs.String()
	for _, want := range []string{
		`db query failed: err="context canceled"`,
		`sql="SELECT id FROM equipment ORDER BY sort_order"`,
		"request_id=req-1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log = %q, want it to contain %q", got, want)
		}
	}
	if strings.Count(got, "\n") != 1 {
		t.Errorf("log = %q, want exactly one line", got)
	}
}

func TestDBTracerSkipsSuccessfulQuery(t *testing.T) {
	logs := captureLogs(t)
	tracer := DBTracer{}

	ctx := tracer.TraceQueryStart(requestContext("req-1"), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})

	if logs.Len() != 0 {
		t.Errorf("log = %q, want nothing for a successful query", logs.String())
	}
}

func TestDBTracerSkipsQueriesOutsideARequest(t *testing.T) {
	logs := captureLogs(t)
	tracer := DBTracer{}

	ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: errors.New("boom")})
	tracer.TraceAcquireEnd(context.Background(), nil, pgxpool.TraceAcquireEndData{Err: errors.New("boom")})

	if logs.Len() != 0 {
		t.Errorf("log = %q, want nothing outside a request", logs.String())
	}
}

func TestDBTracerLogsFailedAcquireWithRequestID(t *testing.T) {
	logs := captureLogs(t)
	tracer := DBTracer{}

	ctx := tracer.TraceAcquireStart(requestContext("req-2"), nil, pgxpool.TraceAcquireStartData{})
	tracer.TraceAcquireEnd(ctx, nil, pgxpool.TraceAcquireEndData{Err: context.Canceled})

	got := logs.String()
	if !strings.Contains(got, `db acquire failed: err="context canceled" request_id=req-2`) {
		t.Errorf("log = %q, want the acquire failure with its request_id", got)
	}
}

func TestCompactSQLCapsLength(t *testing.T) {
	got := compactSQL(strings.Repeat("x ", 300))
	if len(got) > 200+len("…") {
		t.Errorf("compactSQL length = %d, want at most 200 plus the ellipsis", len(got))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("compactSQL = %q, want a trailing ellipsis", got)
	}
}
