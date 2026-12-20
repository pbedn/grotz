// Package zmachine contains the state and execution logic of the Z-machine.
package zmachine

import (
	"encoding/binary"
	"errors"
	"fmt"

	"grotz/internal/story"
)

const (
	storyHeaderSize = 0x40
	flags2LowByte   = 0x11
	writableFlags2  = 0x03 // Transcription and fixed pitch in Version 3.
)

var (
	errMemoryBounds = errors.New("address outside story memory")
	errReadOnly     = errors.New("write to read-only story memory")
)

type memory struct {
	image   *story.Image
	dynamic []byte
}

func newMemory(image *story.Image) *memory {
	m := &memory{image: image, dynamic: make([]byte, image.Header().StaticMemory)}
	m.resetDynamic()
	return m
}

// resetDynamic copies the original dynamic bytes, including the header.
// VM restart will apply live header flags separately.
func (m *memory) resetDynamic() {
	// Load has already checked that dynamic memory fits in the image.
	_, _ = m.image.ReadAt(m.dynamic, 0)
}

func (m *memory) byteAt(addr int) (byte, error) {
	var data [1]byte
	err := m.read(addr, data[:])
	return data[0], err
}

func (m *memory) wordAt(addr int) (uint16, error) {
	var data [2]byte
	err := m.read(addr, data[:])
	return binary.BigEndian.Uint16(data[:]), err
}

// read accepts resolved offsets throughout the image. Opcode handlers will
// enforce the narrower rules for game byte addresses.
func (m *memory) read(addr int, p []byte) error {
	if addr < 0 || addr > m.image.Len()-len(p) {
		return fmt.Errorf("%w: read %d byte(s) at %#x", errMemoryBounds, len(p), addr)
	}

	if addr < len(m.dynamic) {
		n := copy(p, m.dynamic[addr:])
		p = p[n:]
		addr += n
	}
	if len(p) == 0 {
		return nil
	}
	_, err := m.image.ReadAt(p, int64(addr))
	return err
}

func (m *memory) setByte(addr int, value byte) error {
	if err := m.checkWrite(addr, 1); err != nil {
		return err
	}
	m.dynamic[addr] = value
	return nil
}

func (m *memory) setWord(addr int, value uint16) error {
	if err := m.checkWrite(addr, 2); err != nil {
		return err
	}
	binary.BigEndian.PutUint16(m.dynamic[addr:], value)
	return nil
}

// writeStoryBytes validates the entire write before changing memory.
// Machine.storyWrite applies stream changes requested through Flags 2.
func (m *memory) writeStoryBytes(addr int, data []byte) error {
	if err := m.checkWrite(addr, len(data)); err != nil {
		return err
	}
	for i, value := range data {
		offset := addr + i
		if offset >= storyHeaderSize {
			break
		}
		changed := m.dynamic[offset] ^ value
		if offset == flags2LowByte {
			writable := byte(writableFlags2)
			if m.image.Header().Version >= 5 {
				writable |= 0xb8
			}
			if m.image.Header().Version == 6 {
				writable |= 4
			}
			changed &^= writable
		} else if offset == flags2LowByte-1 && m.image.Header().Version == 6 {
			changed &^= 1
		}
		if changed != 0 {
			return fmt.Errorf("%w: protected header bits at %#x", errReadOnly, offset)
		}
	}
	copy(m.dynamic[addr:], data)
	return nil
}

func (m *memory) checkWrite(addr, width int) error {
	if addr < 0 || addr > m.image.Len()-width {
		return fmt.Errorf("%w: write %d byte(s) at %#x", errMemoryBounds, width, addr)
	}
	if addr > len(m.dynamic)-width {
		return fmt.Errorf("%w: write %d byte(s) at %#x", errReadOnly, width, addr)
	}
	return nil
}
