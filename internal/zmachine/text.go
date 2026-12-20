package zmachine

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const (
	alphabetLower  = "abcdefghijklmnopqrstuvwxyz"
	alphabetUpper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	alphabetOther  = " \r0123456789.,!?_#'\"/\\-:()"
	extraZSCII     = "äöüÄÖÜß»«ëïÿËÏáéíóúýÁÉÍÓÚÝàèìòùÀÈÌÒÙâêîôûÂÊÎÔÛåÅøØãñõÃÑÕæÆçÇþðÞÐ£œŒ¡¿"
	maxDecodedText = 1 << 20
)

// Host supplies command input and renders decoded game text.
type Host interface {
	ReadLine() (string, error)
	WriteText(string) error
}

// SetHost attaches a host to the machine. A nil host discards display output.
func (m *Machine) SetHost(host Host) {
	m.host = host
	m.applyScreenCapabilities()
	if m.mem.image.Header().Version == 6 {
		m.initV6Windows()
	}
}

func (m *Machine) executeText(inst instruction, value uint16) (int, error) {
	pc := inst.nextPC
	var codes []byte
	var err error
	switch inst.op {
	case opPrint, opPrintRet:
		codes, pc, err = m.decodeText(pc, m.mem.image.Len(), false)
	case opPrintAddr:
		codes, _, err = m.decodeText(int(value), min(directAddressLimit, m.mem.image.Len()), false)
	case opPrintPAddr:
		codes, _, err = m.decodeText(m.mem.image.Header().PackedString(value), m.mem.image.Len(), false)
	case opPrintChar:
		if !m.validOutputCode(value) {
			return 0, fmt.Errorf("invalid output ZSCII code %d", value)
		}
		codes = []byte{byte(value)}
	case opPrintNum:
		codes = []byte(strconv.Itoa(int(int16(value))))
	case opNewLine:
		codes = []byte{13}
	}
	if err != nil {
		return 0, err
	}
	if inst.op == opPrintRet {
		if len(m.frames) == 1 {
			return m.returnFromRoutine(1)
		}
		codes = append(codes, 13)
	}
	if err := m.emit(codes); err != nil {
		return 0, err
	}
	if inst.op == opPrintRet {
		return m.returnFromRoutine(1)
	}
	return pc, nil
}

func (m *Machine) renderZSCII(codes []byte) string {
	var out strings.Builder
	extra := []rune(m.extraCharacters())
	for _, code := range codes {
		switch {
		case code == 0:
		case code == 13:
			out.WriteByte('\n')
		case code >= 32 && code <= 126:
			if m.font == 3 {
				out.WriteRune(graphicsCharacter(code))
			} else {
				out.WriteByte(code)
			}
		case code >= 155 && int(code)-155 < len(extra):
			out.WriteRune(extra[int(code)-155])
		default:
			out.WriteByte('?')
		}
	}
	return out.String()
}

func (m *Machine) validOutputCode(code uint16) bool {
	return code == 0 || code == 13 || code >= 32 && code <= 126 ||
		code >= 155 && int(code)-155 < len([]rune(m.extraCharacters()))
}

// decodeText returns the decoded ZSCII and the byte following the final word.
func (m *Machine) decodeText(addr, limit int, abbreviation bool) ([]byte, int, error) {
	start := addr
	var out []byte
	alphabets := m.alphabets()
	alphabet, abbrevBank, escapeDigits := 0, 0, 0
	var escape uint16
	for addr < limit-1 {
		word, err := m.mem.wordAt(addr)
		if err != nil {
			return nil, 0, err
		}
		addr += 2
		for _, z := range [...]byte{byte(word>>10) & 31, byte(word>>5) & 31, byte(word) & 31} {
			switch {
			case escapeDigits != 0:
				escape = escape<<5 | uint16(z)
				escapeDigits--
				if escapeDigits == 0 {
					if !m.validOutputCode(escape) {
						return nil, 0, fmt.Errorf("invalid ZSCII escape %d at string %#x", escape, start)
					}
					out = append(out, byte(escape))
				}
			case abbrevBank != 0:
				table := m.mem.image.Header().Abbreviations
				packed, err := m.mem.wordAt(table + 2*(32*(abbrevBank-1)+int(z)))
				if err != nil {
					return nil, 0, err
				}
				expanded, _, err := m.decodeText(int(packed)*2, m.mem.image.Len(), true)
				if err != nil {
					return nil, 0, err
				}
				if len(expanded) > maxDecodedText-len(out) {
					return nil, 0, fmt.Errorf("Z-string at %#x exceeds maximum decoded length", start)
				}
				out = append(out, expanded...)
				abbrevBank, alphabet = 0, 0
			case z == 0:
				out = append(out, ' ')
				alphabet = 0
			case z < 4:
				if abbreviation {
					return nil, 0, fmt.Errorf("nested abbreviation at %#x", start)
				}
				abbrevBank = int(z)
			case z < 6:
				alphabet = int(z) - 3
			case alphabet == 2 && z == 6:
				escape, escapeDigits, alphabet = 0, 2, 0
			case alphabet == 2 && z == 7:
				out = append(out, 13)
				alphabet = 0
			default:
				out = append(out, alphabets[alphabet][z-6])
				alphabet = 0
			}
		}
		if word&0x8000 != 0 {
			if abbreviation && (abbrevBank != 0 || escapeDigits != 0) {
				return nil, 0, fmt.Errorf("incomplete abbreviation at %#x", start)
			}
			return out, addr, nil
		}
	}
	return nil, 0, fmt.Errorf("unterminated Z-string at %#x", start)
}

func (m *Machine) encodeInput(line string, limit int) []byte {
	return m.encodeCharacters(line, limit, true)
}

func (m *Machine) encodeCharacters(line string, limit int, lowercase bool) []byte {
	var result []byte
	for _, r := range line {
		if len(result) == limit || r == '\r' || r == '\n' {
			break
		}
		if lowercase {
			r = unicode.ToLower(r)
		}
		switch {
		case r >= 32 && r <= 126:
			result = append(result, byte(r))
		default:
			code := byte('?')
			for i, extra := range []rune(m.extraCharacters()) {
				if r == extra {
					code = byte(i + 155)
					break
				}
			}
			result = append(result, code)
		}
	}
	return result
}

func (m *Machine) alphabets() [3]string {
	h := m.mem.image.Header()
	if h.Alphabet != 0 && h.Alphabet+78 <= min(m.mem.image.Len(), directAddressLimit) {
		var table [78]byte
		if err := m.mem.read(h.Alphabet, table[:]); err == nil {
			return [3]string{string(table[:26]), string(table[26:52]), string(table[52:])}
		}
	}
	return [3]string{alphabetLower, alphabetUpper, alphabetOther}
}

func (m *Machine) extraCharacters() string {
	h := m.mem.image.Header()
	if h.Extension == 0 || h.Extension+8 > min(m.mem.image.Len(), directAddressLimit) {
		return extraZSCII
	}
	n, err := m.mem.wordAt(h.Extension)
	if err != nil || n < 3 {
		return extraZSCII
	}
	table, err := m.mem.wordAt(h.Extension + 6)
	if err != nil || table == 0 {
		return extraZSCII
	}
	count, err := m.mem.byteAt(int(table))
	if err != nil || count > 97 || int(table)+1+2*int(count) > min(m.mem.image.Len(), directAddressLimit) {
		return extraZSCII
	}
	var out strings.Builder
	for i := 0; i < int(count); i++ {
		r, _ := m.mem.wordAt(int(table) + 1 + 2*i)
		out.WriteRune(rune(r))
	}
	return out.String()
}

// A terminal-cell approximation of the line and block shapes in font 3.
func graphicsCharacter(code byte) rune {
	const shapes = " ←→╱╲ ──││┴┬├┤┌┐┐┘│┐┌└█▀▄▌▐┳┳╋╋┻┳┳┳"
	if offset := int(code) - 32; offset >= 0 && offset < len([]rune(shapes)) {
		return []rune(shapes)[offset]
	}
	return rune(code)
}
