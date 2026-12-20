package terminal

import (
	"fmt"
	"io"
	"os"
	"strings"

	"grotz/internal/savefile"
)

func (c *Classic) savePath(action string) (string, error) {
	return c.selectSavePath(action, false, c.readFilePath)
}

func (c *Classic) selectSavePath(action string, shortPrompt bool, read func(string) (string, error)) (string, error) {
	if c.Files.Save != "" {
		return c.Files.Save, nil
	}
	path, err := savefile.StoryPath(c.SaveStory)
	if err != nil {
		return "", err
	}
	label := path
	if shortPrompt {
		label = "story default"
	}
	line, err := read(action + " file [" + label + "]: ")
	if err != nil {
		return "", err
	}
	if chosen := strings.TrimSpace(line); chosen != "" {
		return chosen, nil
	}
	if action == "Save" {
		if err := savefile.PrepareDirectory(path); err != nil {
			return "", err
		}
	}
	return path, nil
}

func (c *Classic) readFilePath(label string) (string, error) {
	if err := c.WriteText(label); err != nil {
		return "", err
	}
	line, err := c.input.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return line, nil
}

func (c *Classic) SaveGame(data []byte) error {
	path, err := c.savePath("Save")
	if err != nil {
		return err
	}
	return savefile.Write(path, data)
}

func (c *Classic) LoadGame() ([]byte, error) {
	path, err := c.savePath("Restore")
	if err != nil {
		return nil, err
	}
	return savefile.Read(path)
}

func (c *Classic) ReportGameError(err error) {
	if c.Diagnostics != nil {
		fmt.Fprintln(c.Diagnostics, err)
	}
}

func (c *Classic) auxiliaryPath(name string, prompt bool) (string, error) {
	if !prompt {
		return name, nil
	}
	line, err := c.readFilePath("Data file [" + name + "]: ")
	if err != nil {
		return "", err
	}
	if path := strings.TrimSpace(line); path != "" {
		return path, nil
	}
	return name, nil
}

func (c *Classic) SaveAuxiliary(name string, prompt bool, data []byte) error {
	path, err := c.auxiliaryPath(name, prompt)
	if err != nil {
		return err
	}
	return savefile.Write(path, data)
}

func readAuxiliary(path string, limit int) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, int64(limit)))
}

func (c *Classic) LoadAuxiliary(name string, prompt bool, limit int) ([]byte, error) {
	path, err := c.auxiliaryPath(name, prompt)
	if err != nil {
		return nil, err
	}
	return readAuxiliary(path, limit)
}
