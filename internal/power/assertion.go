// Package power manages operating-system sleep assertions used while
// long-running local services must remain reachable.
package power

// Assertion prevents automatic idle system sleep until it is released.
type Assertion interface {
	Acquire(reason string) error
	Release() error
}
