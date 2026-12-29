//go:build darwin

package power

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/pwr_mgt/IOPMLib.h>

static int duckdbReportAcquirePowerAssertion(const char *reason, unsigned int *assertionID) {
	CFStringRef text = CFStringCreateWithCString(
		kCFAllocatorDefault,
		reason,
		kCFStringEncodingUTF8
	);
	if (text == NULL) {
		return kIOReturnError;
	}
	IOPMAssertionID created = 0;
	IOReturn result = IOPMAssertionCreateWithName(
		kIOPMAssertionTypePreventUserIdleSystemSleep,
		kIOPMAssertionLevelOn,
		text,
		&created
	);
	CFRelease(text);
	if (result == kIOReturnSuccess) {
		*assertionID = (unsigned int)created;
	}
	return (int)result;
}

static int duckdbReportReleasePowerAssertion(unsigned int assertionID) {
	return (int)IOPMAssertionRelease((IOPMAssertionID)assertionID);
}
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"
)

type darwinAssertion struct {
	mu     sync.Mutex
	id     C.uint
	active bool
}

func New() Assertion {
	return &darwinAssertion{}
}

func (a *darwinAssertion) Acquire(reason string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active {
		return nil
	}
	text := C.CString(reason)
	defer C.free(unsafe.Pointer(text))
	var id C.uint
	if result := C.duckdbReportAcquirePowerAssertion(text, &id); result != 0 {
		return fmt.Errorf("create macOS sleep assertion: IOReturn %d", int(result))
	}
	a.id = id
	a.active = true
	return nil
}

func (a *darwinAssertion) Release() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.active {
		return nil
	}
	if result := C.duckdbReportReleasePowerAssertion(a.id); result != 0 {
		return fmt.Errorf("release macOS sleep assertion: IOReturn %d", int(result))
	}
	a.id = 0
	a.active = false
	return nil
}
