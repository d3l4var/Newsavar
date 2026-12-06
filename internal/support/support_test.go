package support

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/d3l4var/Newsavar/internal/database"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCreateRejectsEmptyFields(t *testing.T) {
	s := Store{}
	for _, c := range []struct{ subject, body string }{
		{"", "body"},
		{"subject", "  "},
		{"   ", "   "},
	} {
		if _, err := s.Create(context.Background(), c.subject, c.body); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Create(%q,%q) = %v, want ErrInvalid", c.subject, c.body, err)
		}
	}
}

func TestCreateRequiresDatabase(t *testing.T) {
	if _, err := (Store{}).Create(context.Background(), "s", "b"); !errors.Is(err, ErrNoDatabase) {
		t.Fatalf("Create without a pool = %v, want ErrNoDatabase", err)
	}
}

func supportTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("NEWS_PLATFORM_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set NEWS_PLATFORM_TEST_DATABASE_URL to run the support database test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := database.ApplyMigrations(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestCreatePersistsTicketAndMessage: a ticket must never exist without the text
// the user wrote, so both rows land in one transaction.
func TestCreatePersistsTicketAndMessage(t *testing.T) {
	pool := supportTestPool(t)
	store := Store{DB: pool}

	ticket, err := store.Create(context.Background(), "موضوع آزمایشی", "متن پیام آزمایشی")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if ticket.ID <= 0 || ticket.Status != Open {
		t.Fatalf("ticket = %+v, want a positive id with status open", ticket)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM support_ticket_messages WHERE ticket_id=$1`, ticket.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM support_tickets WHERE id=$1`, ticket.ID)
	})

	var status, subject, body string
	if err := pool.QueryRow(context.Background(), `
		SELECT t.status, t.subject, m.body
		FROM support_tickets t JOIN support_ticket_messages m ON m.ticket_id=t.id
		WHERE t.id=$1`, ticket.ID).Scan(&status, &subject, &body); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if status != string(Open) || subject != "موضوع آزمایشی" || body != "متن پیام آزمایشی" {
		t.Fatalf("stored = %q/%q/%q", status, subject, body)
	}
}
