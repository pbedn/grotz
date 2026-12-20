package zmachine

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// SaveHost handles player-selected save files. A nil loaded file declines restore.
type SaveHost interface {
	SaveGame([]byte) error
	LoadGame() ([]byte, error)
}

// GameErrorHost can show errors from game-requested operations that have a
// normal failure result, such as a missing or invalid saved game.
type GameErrorHost interface {
	ReportGameError(error)
}

func (m *Machine) saveGame(inst instruction) (int, error) {
	host, ok := m.host.(SaveHost)
	if !ok {
		return m.saveResult(inst, false)
	}
	pc := inst.branchPC
	if m.mem.image.Header().Version >= 4 {
		pc = inst.storePC
	}
	data, err := m.marshalSave(pc)
	if err == nil {
		err = host.SaveGame(data)
	}
	m.reportGameError(err)
	return m.saveResult(inst, err == nil)
}

func (m *Machine) restoreGame(inst instruction) (int, error) {
	host, ok := m.host.(SaveHost)
	if !ok {
		return m.saveResult(inst, false)
	}
	data, err := host.LoadGame()
	if err == nil && data != nil {
		var pc int
		pc, err = m.restoreSave(data)
		if err == nil {
			return pc, nil
		}
	}
	m.reportGameError(err)
	return m.saveResult(inst, false)
}

func (m *Machine) saveResult(inst instruction, succeeded bool) (int, error) {
	if m.mem.image.Header().Version <= 3 {
		return m.takeBranch(inst, succeeded)
	}
	var result uint16
	if succeeded {
		result = 1
	}
	return inst.nextPC, m.writeVariable(inst.store, result, direct)
}

func (m *Machine) reportGameError(err error) {
	if reporter, ok := m.host.(GameErrorHost); ok && err != nil {
		reporter.ReportGameError(err)
	}
}

func (m *Machine) originalDynamic() []byte {
	result := make([]byte, len(m.mem.dynamic))
	_, _ = m.mem.image.ReadAt(result, 0)
	return result
}

func (m *Machine) saveIdentity() []byte {
	h := m.mem.image.Header()
	checksum := h.Checksum
	if h.LengthWord == 0 {
		checksum = 0
		var buf [1024]byte
		for addr := storyHeaderSize; addr < m.mem.image.Len(); {
			n, _ := m.mem.image.ReadAt(buf[:], int64(addr))
			for _, b := range buf[:n] {
				checksum += uint16(b)
			}
			addr += n
		}
	}
	id := binary.BigEndian.AppendUint16(nil, h.Release)
	id = append(id, h.Serial[:]...)
	return binary.BigEndian.AppendUint16(id, checksum)
}

func appendPC(out []byte, pc int) []byte {
	return append(out, byte(pc>>16), byte(pc>>8), byte(pc))
}

func savedPC(data []byte) int {
	return int(data[0])<<16 | int(data[1])<<8 | int(data[2])
}

func appendChunk(out []byte, id string, value []byte) []byte {
	out = append(out, id...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(value)))
	out = append(out, value...)
	if len(value)%2 != 0 {
		out = append(out, 0)
	}
	return out
}

func (m *Machine) marshalSave(pc int) ([]byte, error) {
	stack := []byte{}
	for i, frame := range m.frames {
		end := len(m.stack)
		if i+1 < len(m.frames) {
			end = m.frames[i+1].stackBase
		}
		count := end - frame.stackBase
		if count > 0xffff {
			return nil, fmt.Errorf("routine stack too large for Quetzal")
		}
		stack = appendPC(stack, frame.returnPC)
		flags := frame.localCount
		if frame.discard {
			flags |= 0x10
		}
		stack = append(stack, flags, frame.result, frame.argMask)
		stack = binary.BigEndian.AppendUint16(stack, uint16(count))
		for _, word := range frame.locals[:frame.localCount] {
			stack = binary.BigEndian.AppendUint16(stack, word)
		}
		for _, word := range m.stack[frame.stackBase:end] {
			stack = binary.BigEndian.AppendUint16(stack, word)
		}
	}
	mem := compressMemory(m.originalDynamic(), m.mem.dynamic)
	file := []byte{'F', 'O', 'R', 'M', 0, 0, 0, 0, 'I', 'F', 'Z', 'S'}
	file = appendChunk(file, "IFhd", appendPC(m.saveIdentity(), pc))
	file = appendChunk(file, "CMem", mem)
	file = appendChunk(file, "Stks", stack)
	binary.BigEndian.PutUint32(file[4:8], uint32(len(file)-8))
	return file, nil
}

func compressMemory(original, dynamic []byte) []byte {
	var result []byte
	run := 0
	for i, b := range dynamic {
		diff := original[i] ^ b
		if diff == 0 {
			run++
			continue
		}
		for run > 0 {
			n := min(run, 256)
			result = append(result, 0, byte(n-1))
			run -= n
		}
		result = append(result, diff)
	}
	return result
}

func expandMemory(dynamic, data []byte) error {
	pos := 0
	for i := 0; i < len(data); i++ {
		b := data[i]
		if pos >= len(dynamic) {
			return fmt.Errorf("compressed memory exceeds dynamic memory")
		}
		if b != 0 {
			dynamic[pos] ^= b
			pos++
			continue
		}
		i++
		if i == len(data) {
			return fmt.Errorf("truncated compressed memory run")
		}
		pos += int(data[i]) + 1
		if pos > len(dynamic) {
			return fmt.Errorf("compressed memory run exceeds dynamic memory")
		}
	}
	return nil
}

func parseSaveChunks(file []byte) (map[string][]byte, error) {
	if len(file) < 12 || string(file[:4]) != "FORM" || string(file[8:12]) != "IFZS" ||
		uint64(binary.BigEndian.Uint32(file[4:8])) != uint64(len(file)-8) {
		return nil, fmt.Errorf("invalid Quetzal FORM")
	}
	chunks := make(map[string][]byte, 3)
	for data := file[12:]; len(data) != 0; {
		if len(data) < 8 {
			return nil, fmt.Errorf("truncated Quetzal chunk header")
		}
		size := uint64(binary.BigEndian.Uint32(data[4:8]))
		padded := size + size%2
		if padded > uint64(len(data)-8) {
			return nil, fmt.Errorf("truncated Quetzal chunk %q", data[:4])
		}
		id := string(data[:4])
		switch id {
		case "IFhd", "UMem", "CMem", "Stks":
			if _, found := chunks[id]; !found {
				chunks[id] = data[8 : 8+int(size)]
			}
		}
		data = data[8+int(padded):]
	}
	return chunks, nil
}

func restoreFrames(encoded []byte, storySize int, version byte) ([]routineFrame, []uint16, error) {
	var frames []routineFrame
	var stack []uint16
	for len(encoded) != 0 {
		if len(encoded) < 8 || encoded[3]&0xe0 != 0 {
			return nil, nil, fmt.Errorf("invalid Quetzal stack frame header")
		}
		frame := routineFrame{
			returnPC:   savedPC(encoded),
			localCount: encoded[3] & 15,
			discard:    encoded[3]&0x10 != 0,
			result:     encoded[4],
			argMask:    encoded[5],
			stackBase:  len(stack),
		}
		n := int(binary.BigEndian.Uint16(encoded[6:8]))
		encoded = encoded[8:]
		if int(frame.localCount)+n > len(encoded)/2 {
			return nil, nil, fmt.Errorf("truncated Quetzal stack frame")
		}
		if len(frames) == 0 && version != 6 {
			if frame != (routineFrame{}) {
				return nil, nil, fmt.Errorf("invalid Quetzal initial frame")
			}
		} else if len(frames) != 0 {
			if frame.returnPC >= storySize {
				return nil, nil, fmt.Errorf("saved routine return PC outside story")
			}
			if !frame.discard && frame.result > 0 && frame.result < 16 && frame.result > frames[len(frames)-1].localCount {
				return nil, nil, fmt.Errorf("saved result targets a missing local")
			}
		}
		for i := range frame.locals[:frame.localCount] {
			frame.locals[i] = binary.BigEndian.Uint16(encoded)
			encoded = encoded[2:]
		}
		for i := 0; i < n; i++ {
			stack = append(stack, binary.BigEndian.Uint16(encoded))
			encoded = encoded[2:]
		}
		frames = append(frames, frame)
	}
	if len(frames) == 0 {
		return nil, nil, fmt.Errorf("Quetzal save is missing its initial frame")
	}
	return frames, stack, nil
}

func (m *Machine) restoreSave(file []byte) (int, error) {
	chunks, err := parseSaveChunks(file)
	if err != nil {
		return 0, err
	}
	id := chunks["IFhd"]
	if len(id) < 13 || !bytes.Equal(id[:10], m.saveIdentity()) {
		return 0, fmt.Errorf("save does not match the loaded story")
	}
	dynamic := m.originalDynamic()
	if compressed, ok := chunks["CMem"]; ok {
		if err := expandMemory(dynamic, compressed); err != nil {
			return 0, err
		}
	} else if uncompressed := chunks["UMem"]; len(uncompressed) == len(dynamic) {
		copy(dynamic, uncompressed)
	} else {
		return 0, fmt.Errorf("missing or invalid Quetzal memory chunk")
	}
	frames, stack, err := restoreFrames(chunks["Stks"], m.mem.image.Len(), m.mem.image.Header().Version)
	if err != nil {
		return 0, err
	}
	// Check the saved continuation against the restored memory before committing.
	candidate := *m
	candidate.mem = &memory{image: m.mem.image, dynamic: dynamic}
	candidate.frames, candidate.stack = frames, stack
	dynamic[flags2LowByte] = dynamic[flags2LowByte]&^writableFlags2 | m.mem.dynamic[flags2LowByte]&writableFlags2
	candidate.applyScreenCapabilities()
	pc := savedPC(id[10:])
	if m.mem.image.Header().Version <= 3 {
		branch, nextPC, err := decodeBranch(candidate.mem, pc)
		if err != nil {
			return 0, err
		}
		pc, err = candidate.takeBranch(instruction{branch: branch, nextPC: nextPC}, true)
		if err != nil {
			return 0, err
		}
	} else {
		store, err := candidate.mem.byteAt(pc)
		if err != nil {
			return 0, err
		}
		if err := candidate.writeVariable(store, 2, direct); err != nil {
			return 0, err
		}
		pc++
	}
	if err := m.executeWindow(opSplitWindow, 0); err != nil {
		return 0, err
	}
	m.mem, m.frames, m.stack = candidate.mem, candidate.frames, candidate.stack
	m.undo = nil
	m.nativeUndo = nil
	return pc, nil
}
