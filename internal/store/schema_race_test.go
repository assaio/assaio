package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// raceOpeners is more than two so several openers reach the same pending migration together.
const raceOpeners = 8

// TestConcurrentOpensMigrateOnce: a statusline and a backfill routinely open the same store in
// the same second, and after an upgrade both find it un-migrated. Each Open has its own
// connection, so separate handles in one process race exactly as separate processes do.
func TestConcurrentOpensMigrateOnce(t *testing.T) {
	names, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		from string
	}{
		{"a store one release behind", names[len(names)-2]},
		{"a store many releases behind", "0001_init.sql"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for round := range 5 {
				path := filepath.Join(t.TempDir(), fmt.Sprintf("r%d.db", round))
				db, err := sql.Open("sqlite", storeDSN(path))
				if err != nil {
					t.Fatal(err)
				}
				migrateThrough(t, db, tt.from)
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
				for i, err := range openTogether(path) {
					if err != nil {
						t.Fatalf("round %d, opener %d: %v", round, i, err)
					}
				}
				assertAllApplied(t, path, len(names))
			}
		})
	}
}

// A store from before the first release is healed column by column outside any migration, so
// two openers can both find the same column missing.
func TestConcurrentOpensHealAPreReleaseStoreOnce(t *testing.T) {
	names, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	for round := range 5 {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("old%d.db", round))
		seedOldSchemaDB(t, path)
		inStoreJournalMode(t, path)
		for i, err := range openTogether(path) {
			if err != nil {
				t.Fatalf("round %d, opener %d: %v", round, i, err)
			}
		}
		assertAllApplied(t, path, len(names))
	}
}

func openTogether(path string) []error {
	errs := make([]error, raceOpeners)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range raceOpeners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			st, err := Open(path)
			if err != nil {
				errs[i] = err
				return
			}
			errs[i] = st.Close()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func assertAllApplied(t *testing.T, path string, want int) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var got int
	if err := st.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM schema_migration`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("applied migrations = %d, want %d", got, want)
	}
}

// inStoreJournalMode leaves the file as every assaio build has written it, so the openers race
// over the schema and not over the journal's first conversion.
func inStoreJournalMode(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", storeDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}
