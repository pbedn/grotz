package zmachine

import (
	"fmt"
	"strings"
)

// AuxiliaryFileHost handles player-approved data files used by extended
// save and restore with operands. These files are distinct from saved games.
type AuxiliaryFileHost interface {
	SaveAuxiliary(name string, prompt bool, data []byte) error
	LoadAuxiliary(name string, prompt bool, limit int) ([]byte, error)
}

func (m *Machine) auxiliaryFile(inst instruction, values []uint16) error {
	var result uint16
	if host, ok := m.host.(AuxiliaryFileHost); ok && len(values) >= 2 {
		var args [4]uint16
		args[3] = 1 // Prompt by default.
		copy(args[:], values)
		name, err := m.auxiliaryName(int(args[2]))
		addr, size := int(args[0]), int(args[1])
		prompt := args[3] != 0
		if err == nil {
			if inst.op == opSaveExt {
				var data []byte
				data, err = m.directBytes(addr, size)
				if err == nil {
					err = host.SaveAuxiliary(name, prompt, data)
				}
				if err == nil {
					result = 1
				}
			} else {
				var data []byte
				data, err = host.LoadAuxiliary(name, prompt, size)
				if err == nil {
					data = data[:min(len(data), size)]
					err = m.storyWrite(addr, data)
					if err == nil {
						result = uint16(len(data))
					}
				}
			}
		}
		m.reportGameError(err)
	}
	return m.writeVariable(inst.store, result, direct)
}

func (m *Machine) auxiliaryName(addr int) (string, error) {
	if addr == 0 {
		return "GROTZ.AUX", nil
	}
	n, err := m.mem.byteAt(addr)
	if err != nil {
		return "", err
	}
	data, err := m.directBytes(addr+1, int(n))
	if err != nil {
		return "", err
	}
	name := strings.ToUpper(string(data))
	base, extension, hasExtension := strings.Cut(name, ".")
	if base == "" || len(base) > 8 || len(extension) > 3 {
		return "", fmt.Errorf("invalid auxiliary filename")
	}
	for _, r := range base + extension {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return "", fmt.Errorf("invalid auxiliary filename")
		}
	}
	if !hasExtension {
		name += ".AUX"
	}
	return name, nil
}
