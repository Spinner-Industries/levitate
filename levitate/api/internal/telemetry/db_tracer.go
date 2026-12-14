package telemetry

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBTracer logs every failed query and connection acquire made on behalf of a
// request, through Logf, so its request_id ties the cause to the access log
// line. Most handlers answer a store error with a bare "database error" 500 and
// drop err; this is what keeps those 500s from having no cause in the logs. Queries
// outside a request (workers, startup) are left to their callers to log.
type DBTracer struct{}

var (
	_ pgx.QueryTracer       = DBTracer{}
	_ pgxpool.AcquireTracer = DBTracer{}
)

type dbQueryKey struct{}

func (DBTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if RequestIDFrom(ctx) == "" {
		return ctx
	}
	return context.WithValue(ctx, dbQueryKey{}, data.SQL)
}

func (DBTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if data.Err == nil || RequestIDFrom(ctx) == "" {
		return
	}
	sql, _ := ctx.Value(dbQueryKey{}).(string)
	Logf(ctx, "db query failed: err=%q sql=%q", data.Err.Error(), compactSQL(sql))
}

func (DBTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	return ctx
}

func (DBTracer) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, data pgxpool.TraceAcquireEndData) {
	if data.Err == nil || RequestIDFrom(ctx) == "" {
		return
	}
	Logf(ctx, "db acquire failed: err=%q", data.Err.Error())
}

// compactSQL folds a query's whitespace onto one line and caps its length, so
// a multi-line statement stays one log line that still says which query it was.
func compactSQL(sql string) string {
	sql = strings.Join(strings.Fields(sql), " ")
	const max = 200
	if len(sql) > max {
		return sql[:max] + "…"
	}
	return sql
}
