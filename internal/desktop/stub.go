//go:build !gnome || !linux || !cgo

package desktop

import "errors"

func Run(path, resources, save string, undo int) error {
	return errors.New("GNOME desktop unavailable in this build. Build with -tags gnome and CGo, or use the terminal with -classic")
}
