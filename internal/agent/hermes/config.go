package hermes

// Runtime integration is isolated from business-state code so Hermes can fail
// without taking down collection, queue processing, or the public website.
type Config struct {
	Enabled bool
	Home    string
}
