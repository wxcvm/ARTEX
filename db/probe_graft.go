package db

import (
	"context"
	"database/sql"
	"time"
)

// Probe is the lightweight read-only preflight used by `artex doctor`: connect,
// ping, then count LLM profiles. Unlike Open it runs no migration, seed or write.
// It returns (llmProfiles, err); a negative profile count means the connection
// worked but the count could not be read (for example an uninitialised database).
func Probe(dsn string) (int, error) {
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return -1, err
	}
	defer sqlDB.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return -1, err
	}
	var n int
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM llm_profiles`).Scan(&n); err != nil {
		return -1, nil
	}
	return n, nil
}
