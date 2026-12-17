package store

import (
	"context"
	"errors"
	"os"
	"testing"
)

// testContract runs the same behavior checks against every Store implementation.
func testContract(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()

	if err := s.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}

	code, err := s.Create(ctx, "https://example.com/a")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(code) != codeLength {
		t.Errorf("code %q: got length %d, want %d", code, len(code), codeLength)
	}

	got, err := s.Resolve(ctx, code)
	if err != nil || got != "https://example.com/a" {
		t.Fatalf("resolve %q: got %q, %v", code, got, err)
	}

	other, err := s.Create(ctx, "https://example.com/a")
	if err != nil {
		t.Fatalf("second create: %v", err)
	}
	if other == code {
		t.Errorf("same URL twice returned the same code %q; codes must be unique per create", code)
	}

	if _, err := s.Resolve(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown code: got %v, want ErrNotFound", err)
	}
}

func TestMemory(t *testing.T) {
	testContract(t, NewMemory())
}

// TestPostgres runs when LINKLY_TEST_DATABASE_URL points at a disposable
// database (CI provides one); it is skipped otherwise.
func TestPostgres(t *testing.T) {
	dsn := os.Getenv("LINKLY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("LINKLY_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()

	p, err := NewPostgres(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)

	// Re-running the migration, as every new replica does, must be harmless.
	second, err := NewPostgres(ctx, dsn)
	if err != nil {
		t.Fatalf("second migration: %v", err)
	}
	second.Close()

	testContract(t, p)

	// A second pool stands in for another replica: it sees the first one's links.
	code, err := p.Create(ctx, "https://example.com/shared")
	if err != nil {
		t.Fatal(err)
	}
	replica, err := NewPostgres(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if got, err := replica.Resolve(ctx, code); err != nil || got != "https://example.com/shared" {
		t.Fatalf("cross-replica resolve: got %q, %v", got, err)
	}
}
