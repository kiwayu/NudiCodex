// Package dbtest gives tests a database of their own on a real Postgres
// server.
package dbtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kiwayu/nudicodex/internal/db"
	"github.com/kiwayu/nudicodex/internal/seed"
)

// Fresh creates an empty, migrated database on the server named by
// NUDICODEX_TEST_DATABASE_URL, returns its URL and drops it when the test
// ends. Without the variable the test is skipped, except in CI, where a
// skipped database test would be a silent gap.
func Fresh(t *testing.T) string {
	t.Helper()
	base := os.Getenv("NUDICODEX_TEST_DATABASE_URL")
	if base == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("NUDICODEX_TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("set NUDICODEX_TEST_DATABASE_URL to run database tests")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("nudicodex_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "drop database "+name+" with (force)")
		admin.Close(ctx)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	if err := db.Migrate(ctx, u.String()); err != nil {
		t.Fatal(err)
	}
	return u.String()
}

// Seeded is Fresh plus the committed species data. root is the path from the
// test's package to the repository root.
func Seeded(t *testing.T, root string) string {
	t.Helper()
	dbURL := Fresh(t)
	ctx := context.Background()
	regions, plan, _, err := seed.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if err := seed.Apply(ctx, conn, regions, plan); err != nil {
		t.Fatal(err)
	}
	return dbURL
}
