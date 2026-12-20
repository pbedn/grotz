package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grotz/internal/appinfo"
)

func TestVersionDoesNotStartFrontend(t *testing.T) {
	var output, diagnostics bytes.Buffer
	if err := run([]string{"-gui", "--version"}, strings.NewReader(""), &output, &diagnostics); err != nil {
		t.Fatal(err)
	}
	if output.String() != "Grotz "+appinfo.Version+"\n" || diagnostics.Len() != 0 {
		t.Fatalf("output %q, diagnostics %q", output.String(), diagnostics.String())
	}
}

func TestRunClassicStory(t *testing.T) {
	data := make([]byte, 0x600)
	data[0] = 3
	for offset, value := range map[int]uint16{
		4: 0x400, 6: 0x400, 8: 0x380, 0xa: 0x100, 0xc: 0x180,
		0xe: 0x400, 0x18: 0x40, 0x1a: 0x300,
	} {
		binary.BigEndian.PutUint16(data[offset:], value)
	}
	copy(data[0x400:], []byte{0xe6, 0x7f, 42, 0xbb, 0xba})
	path := filepath.Join(t.TempDir(), "sample.z3")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		args []string
	}{
		{name: "Classic", args: []string{"-classic", path}},
		{name: "ClassicOverridesGUI", args: []string{"-gui", "-classic", path}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output, diagnostics bytes.Buffer
			if err := run(test.args, strings.NewReader(""), &output, &diagnostics); err != nil {
				t.Fatal(err)
			}
			if output.String() != "42\n" || diagnostics.Len() != 0 {
				t.Fatalf("output %q, diagnostics %q", output.String(), diagnostics.String())
			}
		})
	}
}
