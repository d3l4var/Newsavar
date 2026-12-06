// Package support owns the public contact-form tickets: creation, the status
// vocabulary the admin surface reports, and the SQL behind both. The HTTP layer
// stays a thin adapter over this package.
package support

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Status is the lifecycle of a ticket.
type Status string

const (
	Open        Status = "open"
	Assigned    Status = "assigned"
	InProgress  Status = "in_progress"
	WaitingUser Status = "waiting_user"
	Resolved    Status = "resolved"
	Closed      Status = "closed"
)

// ErrInvalid reports a ticket without a subject or body.
var ErrInvalid = errors.New("support ticket requires a subject and a body")

// ErrNoDatabase reports a store constructed without a pool.
var ErrNoDatabase = errors.New("support store requires a database pool")

// Ticket is the created record returned to the caller.
type Ticket struct {
	ID     int64  `json:"id"`
	Status Status `json:"status"`
}

// Store persists tickets in PostgreSQL.
type Store struct{ DB *pgxpool.Pool }

// Create inserts a ticket and its first message in one transaction, so a ticket
// never exists without the text the user wrote.
func (s Store) Create(ctx context.Context, subject, body string) (Ticket, error) {
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)
	if subject == "" || body == "" {
		return Ticket{}, ErrInvalid
	}
	if s.DB == nil {
		return Ticket{}, ErrNoDatabase
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return Ticket{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	// status defaults to 'open' in the schema; name it explicitly anyway so the
	// returned value can never disagree with the row.
	if err := tx.QueryRow(ctx, `INSERT INTO support_tickets(subject, status) VALUES($1,$2) RETURNING id`, subject, string(Open)).Scan(&id); err != nil {
		return Ticket{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO support_ticket_messages(ticket_id,body) VALUES($1,$2)`, id, body); err != nil {
		return Ticket{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Ticket{}, err
	}
	return Ticket{ID: id, Status: Open}, nil
}
