package terminal

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

type terminalSize struct {
	rows, columns, x, y uint16
}

func readable(file *os.File, deadline time.Time) (bool, error) {
	fd := int(file.Fd())
	for {
		var set syscall.FdSet
		bits := int(unsafe.Sizeof(set.Bits[0])) * 8
		if fd < 0 || fd >= len(set.Bits)*bits {
			return false, syscall.EINVAL
		}
		set.Bits[fd/bits] |= 1 << (fd % bits)
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false, nil
		}
		wait := syscall.NsecToTimeval(remaining.Nanoseconds())
		n, err := syscall.Select(fd+1, &set, nil, nil, &wait)
		if err != syscall.EINTR {
			return n > 0, err
		}
	}
}

func terminalControl(file *os.File, request uintptr, argument unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), request, uintptr(argument))
	if errno != 0 {
		return errno
	}
	return nil
}

func makeRaw(input *os.File) (func(), error) {
	var original syscall.Termios
	if err := terminalControl(input, syscall.TCGETS, unsafe.Pointer(&original)); err != nil {
		return nil, err
	}
	raw := original
	raw.Iflag &^= syscall.ICRNL | syscall.IXON
	raw.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ISIG | syscall.IEXTEN
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	if err := terminalControl(input, syscall.TCSETS, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	return func() { _ = terminalControl(input, syscall.TCSETS, unsafe.Pointer(&original)) }, nil
}

func sizeOf(file *os.File) (rows, cols int) {
	var size terminalSize
	if terminalControl(file, syscall.TIOCGWINSZ, unsafe.Pointer(&size)) == nil && size.rows > 0 && size.columns > 0 {
		return int(size.rows), int(size.columns)
	}
	return 24, 80
}
