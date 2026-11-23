package support

type TicketStatus string

const (
	Open        TicketStatus = "open"
	Assigned    TicketStatus = "assigned"
	InProgress  TicketStatus = "in_progress"
	WaitingUser TicketStatus = "waiting_user"
	Resolved    TicketStatus = "resolved"
	Closed      TicketStatus = "closed"
)

type Ticket struct {
	ID       string
	Subject  string
	Status   TicketStatus
	Priority string
}
