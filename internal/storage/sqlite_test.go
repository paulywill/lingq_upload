package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "private", "analytics.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func checkSQL(t *testing.T, db *Store, sql, want string) {
	t.Helper()
	got, err := db.run(context.Background(), sql)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s: got %q, want %q", sql, got, want)
	}
}

func sample() Batch {
	views := int64(123)
	return Batch{
		AccountID: 1, RunID: "initial", Status: "complete",
		ObservedAt:   time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC),
		Courses:      []Course{{ID: 10, Language: "en", Title: "Luke's Podcast\n.quit", Visibility: "shared"}},
		Lessons:      []Lesson{{ID: 20, CourseID: 10, Title: "中文", Visibility: "private", Views: &views}},
		Transactions: []Transaction{{ID: 30, OccurredAt: "2025-12-31T01:00:00", Kind: "MA", AmountHundredths: -12345}},
	}
}

func TestImportHistory(t *testing.T) {
	ctx := context.Background()
	db := openTestStore(t)
	info, err := os.Stat(db.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatal("database is not private")
	}
	b := sample()
	for i := 0; i < 2; i++ {
		if err := db.Import(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	checkSQL(t, db, "SELECT title FROM course_observations;", b.Courses[0].Title)
	checkSQL(t, db, "SELECT observation_day FROM sync_runs;", "2026-01-02")
	b.Lessons[0].Visibility = "shared"
	b.Lessons[0].Views = nil
	if err := db.Import(ctx, b); err == nil {
		t.Fatal("accepted conflicting run ID")
	}
	b.RunID = "next"
	b.ObservedAt = b.ObservedAt.Add(24 * time.Hour)
	if err := db.Import(ctx, b); err != nil {
		t.Fatal(err)
	}
	checkSQL(t, db, "SELECT count(*) FROM courses; SELECT count(*) FROM lessons;", "1\n1")
	checkSQL(t, db, "SELECT visibility,views FROM lesson_observations ORDER BY run_id;", "private|123\nshared|")
	checkSQL(t, db, "SELECT count(*),sum(amount_hundredths) FROM point_transactions;", "1|-12345")
	checkSQL(t, db, "SELECT first_seen_at FROM lessons;", "2026-01-01T16:00:00.000000000Z")
	b.AccountID = 2
	if err := db.Import(ctx, b); err != nil {
		t.Fatal(err)
	}
	checkSQL(t, db, "SELECT count(*) FROM lessons; SELECT count(*) FROM point_transactions;", "2\n2")
}

func TestRollback(t *testing.T) {
	for name, change := range map[string]func(*Batch){
		"foreign key":         func(b *Batch) { b.Lessons[0].CourseID = 999 },
		"negative views":      func(b *Batch) { *b.Lessons[0].Views = -1 },
		"duplicate lesson":    func(b *Batch) { b.Lessons = append(b.Lessons, b.Lessons[0]) },
		"invalid transaction": func(b *Batch) { b.Transactions[0].ID = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			db := openTestStore(t)
			b := sample()
			change(&b)
			err := db.Import(context.Background(), b)
			if err == nil || strings.Contains(err.Error(), "Luke") {
				t.Fatalf("expected redacted error, got %v", err)
			}
			checkSQL(t, db, "SELECT count(*) FROM sync_runs; SELECT count(*) FROM courses; SELECT count(*) FROM lesson_observations;", "0\n0\n0")
		})
	}
}

func TestIncompleteAndTransactionOnly(t *testing.T) {
	db := openTestStore(t)
	b := sample()
	for _, status := range []string{"failed", "partial", "complete"} {
		b.RunID = status
		b.Status = status
		if status == "complete" {
			b.Courses = nil
			b.Lessons = nil
		}
		if err := db.Import(context.Background(), b); err != nil {
			t.Fatal(err)
		}
	}
	checkSQL(t, db, "SELECT count(*) FROM sync_runs; SELECT count(*) FROM lessons; SELECT run_id FROM point_transactions;", "3\n0\ncomplete")
}

func TestUpgrade(t *testing.T) {
	ctx := context.Background()
	db := &Store{path: filepath.Join(t.TempDir(), "old.sqlite")}
	v1, err := scripts.ReadFile("migrations/001_catalog.sql")
	if err != nil {
		t.Fatal(err)
	}
	checkSQL(t, db, string(v1)+"\nPRAGMA user_version=1; INSERT INTO courses VALUES(1,10,'en','2025-01-01');", "")
	for i := 0; i < 2; i++ {
		if _, err := Open(ctx, db.path); err != nil {
			t.Fatal(err)
		}
	}
	checkSQL(t, db, "SELECT language FROM courses; SELECT count(*) FROM point_transactions; PRAGMA integrity_check;", "en\n0\nok")
	checkSQL(t, db, "PRAGMA user_version=999;", "")
	if _, err := Open(ctx, db.path); err == nil {
		t.Fatal("accepted a future schema")
	}
	checkSQL(t, db, "PRAGMA user_version;", "999")
}

func TestConflictingTransaction(t *testing.T) {
	db := openTestStore(t)
	ctx := context.Background()
	b := sample()
	if err := db.Import(ctx, b); err != nil {
		t.Fatal(err)
	}
	b.RunID = "changed"
	b.Transactions[0].AmountHundredths++
	if err := db.Import(ctx, b); err == nil {
		t.Fatal("accepted a changed transaction")
	}
	checkSQL(t, db, "SELECT count(*) FROM sync_runs; SELECT amount_hundredths FROM point_transactions;", "1\n-12345")
}

func TestLargeBatch(t *testing.T) {
	db := openTestStore(t)
	b := sample()
	for i := 1; i <= 6000; i++ {
		b.Lessons = append(b.Lessons, Lesson{ID: int64(i + 20), CourseID: 10, Title: "A reader's story", Visibility: "shared"})
	}
	if err := db.Import(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	checkSQL(t, db, "SELECT count(*) FROM lesson_observations; PRAGMA foreign_key_check;", "6001")
}
