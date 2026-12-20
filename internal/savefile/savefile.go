package savefile

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const maxSaveSize = 16 << 20

// Write atomically replaces a save file.
func Write(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".grotz-save-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// Read loads a save file within the interpreter’s size limit.
func Read(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSaveSize+1))
	if len(data) > maxSaveSize {
		return nil, fmt.Errorf("save file exceeds %d bytes", maxSaveSize)
	}
	return data, err
}
