package zmachine

import "math/rand/v2"

func unseededRNG() rand.PCG {
	return *rand.NewPCG(rand.Uint64(), rand.Uint64())
}

func (m *Machine) random(destination byte, limit int16) error {
	rng := m.rng
	var result uint16
	switch {
	case limit > 0:
		result = uint16(rand.New(&rng).IntN(int(limit)) + 1)
	case limit < 0:
		seed := uint64(-int32(limit))
		rng.Seed(seed, 0)
	default:
		rng = unseededRNG()
	}
	if err := m.writeVariable(destination, result, direct); err != nil {
		return err
	}
	m.rng = rng
	return nil
}

func (m *Machine) restart() (int, error) {
	if err := m.resetScreenAndStreams(); err != nil {
		return 0, err
	}
	flags := m.mem.dynamic[flags2LowByte] & writableFlags2
	m.mem.resetDynamic()
	m.mem.dynamic[flags2LowByte] = m.mem.dynamic[flags2LowByte]&^writableFlags2 | flags
	m.stack = m.stack[:0]
	m.frames = []routineFrame{{}}
	m.undo = nil
	m.nativeUndo = nil
	m.rng = unseededRNG()
	m.applyScreenCapabilities()
	header := m.mem.image.Header()
	if header.Version == 6 {
		m.initV6Windows()
		m.frames = nil
		return m.enterRoutine(0, 0, header.InitialPC, nil, true)
	}
	return header.InitialPC, nil
}
