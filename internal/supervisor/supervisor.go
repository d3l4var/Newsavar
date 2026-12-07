// Package supervisor keeps the long-running components of the service alive.
//
// The publisher worker, the lease-recovery scheduler and the automation driver
// are started as fire-and-forget goroutines: if one returned early (a panic
// recovered upstream, a closed pool, a bug), the process kept running in a
// degraded state with nothing but a log line — and /health still said "ok".
// Supervisor restarts them with a delay and reports which ones are currently
// down so /health can say so.
package supervisor

import (
	"context"
	"log"
	"sync"
	"time"
)

// DefaultRestartDelay is how long to wait before restarting a component that
// returned unexpectedly. It keeps a crash-looping component from spinning.
const DefaultRestartDelay = 5 * time.Second

// Supervisor runs components and restarts them when they exit on their own.
type Supervisor struct {
	RestartDelay time.Duration

	mu    sync.Mutex
	down  map[string]bool
	exits map[string]int
}

// New returns a supervisor with the default restart delay.
func New() *Supervisor {
	return &Supervisor{RestartDelay: DefaultRestartDelay, down: map[string]bool{}, exits: map[string]int{}}
}

// Go starts a component. run is called repeatedly until the context is done; a
// return while the context is still alive is treated as a crash and retried
// after RestartDelay.
func (s *Supervisor) Go(ctx context.Context, name string, run func(context.Context) error) {
	s.mu.Lock()
	if s.down == nil {
		s.down = map[string]bool{}
	}
	if s.exits == nil {
		s.exits = map[string]int{}
	}
	s.down[name] = false
	s.mu.Unlock()

	go func() {
		// Whatever ends the loop, the component is no longer down once the
		// supervisor itself has stopped.
		defer s.setDown(name, false)
		for {
			if ctx.Err() != nil {
				return
			}
			err := run(ctx)
			if ctx.Err() != nil {
				return
			}
			s.setDown(name, true)
			s.mu.Lock()
			s.exits[name]++
			attempt := s.exits[name]
			s.mu.Unlock()
			if err != nil {
				log.Printf("supervisor: %s stopped (%v); restarting in %s (attempt %d)", name, err, s.RestartDelay, attempt)
			} else {
				log.Printf("supervisor: %s returned; restarting in %s (attempt %d)", name, s.RestartDelay, attempt)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.RestartDelay):
			}
		}
	}()
}

// Down lists the components that are not currently running.
func (s *Supervisor) Down() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.down))
	for name, down := range s.down {
		if down {
			out = append(out, name)
		}
	}
	return out
}

// Restarts reports how many times each component exited unexpectedly.
func (s *Supervisor) Restarts() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.exits))
	for k, v := range s.exits {
		out[k] = v
	}
	return out
}

func (s *Supervisor) setDown(name string, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down == nil {
		s.down = map[string]bool{}
	}
	s.down[name] = down
}
