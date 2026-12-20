package zmachine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
)

// encodeDictionary packs the word into a two- or three-word dictionary key.
func encodeDictionary(word []byte, alphabets [3]string, words int) uint64 {
	z := [9]byte{5, 5, 5, 5, 5, 5, 5, 5, 5}
	codes := z[:3*words]
	i := 0
	for _, b := range word {
		if i >= len(codes) {
			break
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		if b == ' ' {
			codes[i] = 0
			i++
		} else if p := strings.IndexByte(alphabets[0], b); p >= 0 {
			codes[i] = byte(p + 6)
			i++
		} else if p := strings.IndexByte(alphabets[1], b); p >= 0 {
			i += copy(codes[i:], []byte{4, byte(p + 6)})
		} else if p := strings.IndexByte(alphabets[2][1:], b); p >= 0 {
			i += copy(codes[i:], []byte{5, byte(p + 7)})
		} else {
			i += copy(codes[i:], []byte{5, 6, b >> 5, b & 31})
		}
	}
	var encoded uint64
	for offset := 0; offset < len(codes); offset += 3 {
		encoded <<= 16
		encoded |= uint64(codes[offset])<<10 | uint64(codes[offset+1])<<5 | uint64(codes[offset+2])
	}
	return encoded | 0x8000
}

func (m *Machine) readLine(textAddr, parseAddr int, time, routine uint16) (uint16, error) {
	if m.host == nil {
		return 0, fmt.Errorf("no line input host")
	}
	capacity, err := m.mem.byteAt(textAddr)
	if err != nil {
		return 0, err
	}
	later := m.mem.image.Header().Version >= 5
	textOffset, maxText := 1, int(capacity)-1
	if later {
		textOffset, maxText = 2, int(capacity)
	}
	withParse := !later || parseAddr != 0
	if capacity < 2 || textAddr < storyHeaderSize {
		return 0, fmt.Errorf("invalid text buffer")
	}
	if err := m.mem.checkWrite(textAddr, int(capacity)+textOffset); err != nil {
		return 0, err
	}
	var tokenLimit int
	if withParse {
		tokenLimit, err = m.parseBufferLimit(parseAddr)
		if err != nil {
			return 0, err
		}
	}
	if err := m.showStatus(); err != nil {
		return 0, err
	}
	m.refreshScreenSize()
	request := LineRequest{Limit: maxText}
	if later {
		length := min(int(m.mem.dynamic[textAddr+1]), maxText)
		request.Initial = m.renderZSCII(m.mem.dynamic[textAddr+2 : textAddr+2+length])
		if addr := m.mem.image.Header().Terminators; addr != 0 {
			for addr < min(m.mem.image.Len(), directAddressLimit) {
				code, err := m.mem.byteAt(addr)
				if err != nil || code == 0 {
					break
				}
				request.Terminators = append(request.Terminators, code)
				addr++
			}
		}
	}
	line, terminator, err := m.readLineInput(time, routine, request)
	if err != nil {
		return 0, err
	}
	text := m.encodeInput(line, maxText)
	var parse []byte
	if withParse {
		parse, err = m.tokenize(text, tokenLimit, textOffset, m.mem.image.Header().Dictionary, nil)
		if err != nil {
			return 0, err
		}
		if err := m.mem.checkWrite(parseAddr+1, len(parse)); err != nil {
			return 0, err
		}
	}
	if terminator != 0 {
		if err := m.recordCommand(line); err != nil {
			return 0, err
		}
		if !m.streams.screenDisabled {
			if host := m.layoutPositionedText(); host != nil {
				echoed, err := host.EchoPositionedCommand(line)
				if err != nil {
					return 0, err
				}
				if echoed {
					m.updateTextCursor(host, line+"\n")
				}
			}
		}
	}
	if later {
		m.mem.dynamic[textAddr+1] = byte(len(text))
		copy(m.mem.dynamic[textAddr+2:], text)
	} else {
		copy(m.mem.dynamic[textAddr+1:], append(text, 0))
	}
	if withParse {
		copy(m.mem.dynamic[parseAddr+1:], parse)
	}
	return terminator, nil
}

func (m *Machine) parseBufferLimit(addr int) (int, error) {
	if addr < storyHeaderSize {
		return 0, fmt.Errorf("invalid parse buffer")
	}
	if err := m.mem.checkWrite(addr, 2); err != nil {
		return 0, err
	}
	return int(m.mem.dynamic[addr]), nil
}

func (m *Machine) tokenize(text []byte, maxTokens, textOffset, dict int, preserve []byte) ([]byte, error) {
	n, err := m.mem.byteAt(dict)
	if err != nil {
		return nil, err
	}
	headerLen := 4 + int(n)
	directEnd := min(m.mem.image.Len(), directAddressLimit)
	if dict+headerLen > directEnd {
		return nil, fmt.Errorf("dictionary header outside direct memory")
	}
	header := make([]byte, headerLen)
	if err := m.mem.read(dict, header); err != nil {
		return nil, err
	}
	separators := header[1 : 1+int(n)]
	entryLen := int(header[1+int(n)])
	count := int(binary.BigEndian.Uint16(header[2+int(n):]))
	sorted := true
	words := 2
	if m.mem.image.Header().Version >= 4 {
		words = 3
		if count > 32767 {
			count, sorted = 65536-count, false
		}
	}
	base := dict + headerLen
	if entryLen < 2*words || base+entryLen*count > directEnd {
		return nil, fmt.Errorf("invalid dictionary entry size or count")
	}
	alpha := m.alphabets()

	lookup := func(entry int) uint64 {
		var data [8]byte
		// The entry range and width were checked before the search.
		_ = m.mem.read(base+entryLen*entry, data[8-2*words:])
		return binary.BigEndian.Uint64(data[:])
	}

	encoded := []byte{0}
	for i := 0; i < len(text) && int(encoded[0]) < maxTokens; {
		if text[i] == ' ' {
			i++
			continue
		}
		start := i
		i++
		if bytes.IndexByte(separators, text[start]) < 0 {
			for i < len(text) && text[i] != ' ' && bytes.IndexByte(separators, text[i]) < 0 {
				i++
			}
		}

		key := encodeDictionary(text[start:i], alpha, words)
		entry := 0
		if sorted {
			entry = sort.Search(count, func(i int) bool { return lookup(i) >= key })
		} else {
			for entry < count && lookup(entry) != key {
				entry++
			}
		}
		if entry < count && lookup(entry) == key {
			addr := base + entryLen*entry
			encoded = append(encoded, byte(addr>>8), byte(addr), byte(i-start), byte(start+textOffset))
		} else if offset := 4 * int(encoded[0]); offset+4 <= len(preserve) {
			encoded = append(encoded, preserve[offset:offset+4]...)
		} else {
			encoded = append(encoded, 0, 0, byte(i-start), byte(start+textOffset))
		}
		encoded[0]++
	}
	return encoded, nil
}
