//go:build !darwin && !windows && !linux

package power

import (
	"fmt"
	"runtime"
)

type unsupportedAssertion struct{}

func New() Assertion {
	return &unsupportedAssertion{}
}

func (*unsupportedAssertion) Acquire(string) error {
	return fmt.Errorf("sleep assertions are unsupported on %s", runtime.GOOS)
}

func (*unsupportedAssertion) Release() error {
	return nil
}
