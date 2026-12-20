// Package compatibility applies release-specific settings at the application's
// VM entry point.
package compatibility

import (
	"grotz/internal/story"
	"grotz/internal/zmachine"
)

// NewMachine starts a VM with the compatibility settings for the story.
func NewMachine(image *story.Image) *zmachine.Machine {
	return zmachine.NewWithOptions(image, machineOptions(image.Header()))
}

func machineOptions(header story.Header) zmachine.Options {
	// The IBM Zork Zero release advances its cursor before the newline
	// interrupt. See Z-machine Standard 1.1, §8.8.3.2 and its remarks.
	if header.Version == 6 && header.Release == 393 &&
		string(header.Serial[:]) == "890714" && header.Checksum == 0x791c {
		return zmachine.Options{AdvanceBeforeNewlineInterrupt: true}
	}
	return zmachine.Options{}
}
