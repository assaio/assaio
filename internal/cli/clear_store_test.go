package cli

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

const archiveRows = `INSERT INTO usage_record_pre_response_grain SELECT * FROM usage_record`

// seedClearStore builds the default store clear acts on: one claude-code and one codex
// session, each labeled, the claude-code one older.
func seedClearStore(t *testing.T) (dbPath string) {
	t.Helper()
	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dbPath = filepath.Join(dataDir, "assaio", "assaio.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()
	if _, err := st.Insert(ctx, []usage.Record{
		{Tool: "claude-code", SessionID: "s1", DedupeKey: "k1", Model: "m", Timestamp: time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)},
		{Tool: "codex", SessionID: "s2", DedupeKey: "k2", Model: "m", Timestamp: time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)},
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"s1", "s2"} {
		if err := st.Mark(ctx, store.SessionRef{SessionID: id}, store.SessionLabel{Task: "feature", MarkedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	return dbPath
}

func execSQL(t *testing.T, dbPath, statement string) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), statement); err != nil {
		t.Fatal(err)
	}
}

type clearCounts struct{ records, labels, archived int64 }

func countStore(t *testing.T, dbPath string) clearCounts {
	t.Helper()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()
	var c clearCounts
	if c.records, err = st.Count(ctx); err != nil {
		t.Fatal(err)
	}
	if c.labels, err = st.LabelCount(ctx); err != nil {
		t.Fatal(err)
	}
	if c.archived, err = st.LegacyArchiveRows(ctx); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClearSaysWhatHappensToTheArchive(t *testing.T) {
	const removed, kept = "deleted 2 archived pre-0.12 record(s)", "only --all deletes the 2 archived pre-0.12 record(s)"
	for _, tc := range []struct {
		name string
		args []string
		want string
		left clearCounts
	}{
		{"all", []string{"--all"}, removed, clearCounts{0, 2, 0}},
		{"all with labels", []string{"--all", "--labels"}, removed, clearCounts{0, 0, 0}},
		{"one tool", []string{"--tool", "claude-code"}, kept, clearCounts{1, 2, 2}},
		{"older than", []string{"--older-than", "0d"}, kept, clearCounts{0, 2, 2}},
		{"labels alone", []string{"--labels"}, kept, clearCounts{2, 0, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dbPath := seedClearStore(t)
			execSQL(t, dbPath, archiveRows)
			out, err := runCommand(t, append([]string{"clear", "--yes"}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("output does not say %q:\n%s", tc.want, out)
			}
			if got := countStore(t, dbPath); got != tc.left {
				t.Errorf("left in the store = %+v, want %+v", got, tc.left)
			}
		})
	}
}

func TestClearIsSilentAboutAnEmptyArchive(t *testing.T) {
	seedClearStore(t)
	out, err := runCommand(t, "clear", "--all", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "archived") {
		t.Fatalf("output names an archive this store never had:\n%s", out)
	}
}

func TestClearKeepsLabelsWhenTheUsageDeleteFails(t *testing.T) {
	for _, scope := range [][]string{{"--all"}, {"--tool", "codex"}, {"--older-than", "0d"}} {
		t.Run(strings.Join(scope, " "), func(t *testing.T) {
			dbPath := seedClearStore(t)
			execSQL(t, dbPath, `CREATE TRIGGER refuse BEFORE DELETE ON usage_record
				BEGIN SELECT RAISE(ABORT, 'store is busy'); END`)
			out, err := runCommand(t, append([]string{"clear", "--labels", "--yes"}, scope...)...)
			if err == nil {
				t.Fatal("clear succeeded although the usage delete failed")
			}
			if got, want := countStore(t, dbPath), (clearCounts{records: 2, labels: 2}); got != want {
				t.Errorf("left in the store = %+v, want %+v", got, want)
			}
			if strings.Contains(out, "deleted ") {
				t.Errorf("output reports a deletion that was rolled back:\n%s", out)
			}
		})
	}
}
