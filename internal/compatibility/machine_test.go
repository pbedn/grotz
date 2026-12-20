package compatibility

import (
	"testing"

	"grotz/internal/story"
)

func TestNewlineCompatibilityUsesExactStoryIdentity(t *testing.T) {
	header := story.Header{Version: 6, Release: 393, Serial: [6]byte{'8', '9', '0', '7', '1', '4'}, Checksum: 0x791c}
	if !machineOptions(header).AdvanceBeforeNewlineInterrupt {
		t.Fatal("expected the compatibility option for the exact story")
	}
	header.Checksum++
	if machineOptions(header).AdvanceBeforeNewlineInterrupt {
		t.Fatal("a different story checksum must use the standard newline order")
	}
}
