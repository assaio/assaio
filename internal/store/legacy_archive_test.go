package store

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// archivedStore is seedClearable plus an archive holding a copy of its usage rows.
func archivedStore(t *testing.T) *Store {
	t.Helper()
	s := seedClearable(t, time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC))
	if _, err := s.db.ExecContext(context.Background(),
		`INSERT INTO `+legacyArchiveTable+` SELECT * FROM usage_record`); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOnlyAnUnscopedClearEmptiesTheArchive(t *testing.T) {
	cutoff := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		before time.Time
		tool   string
		want   int64
	}{
		{"everything", time.Time{}, "", 0},
		{"one tool", time.Time{}, "claude-code", 3},
		{"older than", cutoff, "", 3},
		{"one tool, older than", cutoff, "claude-code", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s := archivedStore(t)
			if _, err := s.Clear(ctx, tc.before, tc.tool); err != nil {
				t.Fatal(err)
			}
			if rows, err := s.LegacyArchiveRows(ctx); err != nil || rows != tc.want {
				t.Fatalf("archive holds %d row(s) (err %v), want %d", rows, err, tc.want)
			}
		})
	}
}

func TestClearAllToleratesADroppedArchive(t *testing.T) {
	ctx := context.Background()
	s := archivedStore(t)
	if err := dropLegacyArchive(ctx, s); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Clear(ctx, time.Time{}, ""); err != nil || n != 3 {
		t.Fatalf("Clear = (%d, %v), want (3, nil)", n, err)
	}
}

func TestLegacyArchiveRowsReportsAReadFailure(t *testing.T) {
	s := archivedStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if rows, err := s.LegacyArchiveRows(ctx); err == nil {
		t.Fatalf("LegacyArchiveRows = (%d, nil) on a failed read, want an error rather than an empty archive", rows)
	}
}

func TestMigrateSyncIdentityRestoresADroppedArchiveEmpty(t *testing.T) {
	ctx := context.Background()
	s := legacySyncStore(t)
	want := columnNames(t, s, legacyArchiveTable)
	if err := dropLegacyArchive(ctx, s); err != nil {
		t.Fatal(err)
	}
	change, err := s.MigrateSyncIdentity(ctx, map[string]string{"alice": migratedDigest})
	if err != nil {
		t.Fatal(err)
	}
	if change.Records != 1 || change.Archived != 0 {
		t.Fatalf("change = %+v, want one record and no archived row", change)
	}
	if version, err := s.SyncProtocolVersion(ctx); err != nil || version != 2 {
		t.Fatalf("version = %d (err %v), want 2", version, err)
	}
	if got := columnNames(t, s, legacyArchiveTable); !reflect.DeepEqual(got, want) {
		t.Fatalf("archive columns = %v, want %v", got, want)
	}
	if rows, err := s.LegacyArchiveRows(ctx); err != nil || rows != 0 {
		t.Fatalf("archive holds %d row(s) (err %v), want 0", rows, err)
	}
}

func columnNames(t *testing.T, s *Store, table string) []string {
	t.Helper()
	rows, err := s.db.QueryContext(context.Background(), `SELECT name FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

// dropLegacyArchive puts a store in the state an older build could leave it in: no archive
// table at all.
func dropLegacyArchive(ctx context.Context, s *Store) error {
	_, err := s.db.ExecContext(ctx, `DROP TABLE IF EXISTS `+legacyArchiveTable)
	return err
}
