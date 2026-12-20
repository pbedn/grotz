package zmachine

import (
	"errors"
	"fmt"
)

var errDivisionByZero = errors.New("division by zero")

func (m *Machine) executeArithmetic(inst instruction, a, b uint16) error {
	var result uint16
	// Unsigned arithmetic keeps the low 16 bits of addition, subtraction and multiplication.
	switch inst.op {
	case opAdd:
		result = a + b
	case opSub:
		result = a - b
	case opMul:
		result = a * b
	case opDiv:
		if b == 0 {
			return errDivisionByZero
		}
		result = uint16(int32(int16(a)) / int32(int16(b)))
	case opMod:
		if b == 0 {
			return errDivisionByZero
		}
		result = uint16(int32(int16(a)) % int32(int16(b)))
	case opAnd:
		result = a & b
	case opOr:
		result = a | b
	case opNot:
		result = ^a
	default:
		return fmt.Errorf("unsupported arithmetic opcode %#02x", byte(inst.op))
	}
	return m.writeVariable(inst.store, result, direct)
}
