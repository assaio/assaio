package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// TestUpgradedSchemaMatchesAFreshOne: every report runs against whatever schema the store arrived
// at, so a store upgraded from any release has to end at the one a fresh install gets.
func TestUpgradedSchemaMatchesAFreshOne(t *testing.T) {
	names, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	fresh := schemaOf(t, filepath.Join(t.TempDir(), "fresh.db"))
	if len(fresh) == 0 {
		t.Fatal("a fresh store has no schema to compare with")
	}
	for i, last := range names {
		t.Run("from "+last, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.db")
			db, err := sql.Open("sqlite", storeDSN(path))
			if err != nil {
				t.Fatal(err)
			}
			migrateThrough(t, db, last)
			// One at a time, so each migration meets the exact schema its predecessor leaves.
			for _, next := range names[i+1:] {
				conn, err := db.Conn(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				if err := applyMigration(context.Background(), conn, next); err != nil {
					t.Fatal(err)
				}
				if err := conn.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			compareSchemas(t, schemaOf(t, path), fresh)
		})
		t.Run("opened at "+last, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.db")
			db, err := sql.Open("sqlite", storeDSN(path))
			if err != nil {
				t.Fatal(err)
			}
			migrateThrough(t, db, last)
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			compareSchemas(t, schemaOf(t, path), fresh)
		})
	}
}

// schemaOf opens the store at path and describes it: one entry per sqlite_master object, and one
// per table column as PRAGMA table_info reports it.
func schemaOf(t *testing.T, path string) map[string]string {
	t.Helper()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	schema := map[string]string{}
	collectSchema(t, st.db, schema, `SELECT type || ' ' || name, tbl_name || ': ' || COALESCE(sql, '') FROM sqlite_master`)
	collectSchema(t, st.db, schema, `
        SELECT 'column ' || m.name || '.' || c.name,
               printf('%d %s notnull=%d default=%s pk=%d', c.cid, c.type, c."notnull",
                      COALESCE(c.dflt_value, '-'), c.pk)
        FROM sqlite_master AS m JOIN pragma_table_info(m.name) AS c WHERE m.type = 'table'`)
	return schema
}

func collectSchema(t *testing.T, db *sql.DB, into map[string]string, query string) {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name, body string
		if err := rows.Scan(&name, &body); err != nil {
			t.Fatal(err)
		}
		into[name] = body
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func compareSchemas(t *testing.T, got, want map[string]string) {
	t.Helper()
	for name, body := range want {
		if got[name] != body {
			t.Errorf("%s\n upgraded: %q\n    fresh: %q", name, got[name], body)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s exists only in the upgraded store", name)
		}
	}
}
