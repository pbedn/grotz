package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"grotz/internal/appinfo"
	"grotz/internal/compatibility"
	"grotz/internal/desktop"
	"grotz/internal/guide"
	"grotz/internal/storyfile"
	"grotz/internal/terminal"
	"grotz/internal/zmachine"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, input io.Reader, output, diagnostics io.Writer) (err error) {
	opts := flag.NewFlagSet("grotz", flag.ContinueOnError)
	opts.SetOutput(diagnostics)
	var files terminal.Files
	opts.StringVar(&files.Transcript, "transcript", "", "append the story transcript to this file when requested")
	opts.StringVar(&files.CommandLog, "record", "", "append a command log to this file when requested")
	opts.StringVar(&files.Replay, "replay", "", "use this file when the story requests command replay")
	opts.StringVar(&files.Save, "save", "", "use a fixed save-game path")
	undo := opts.Int("undo", 8, "number of turns to retain for :undo")
	classicOnly := opts.Bool("classic", false, "use the plain terminal interface")
	gui := opts.Bool("gui", false, "open the GNOME desktop interface")
	status := opts.Bool("status", false, "show the game status on standard error")
	version := opts.Bool("version", false, "print the Grotz version")
	resources := opts.String("resources", "", "companion Blorb file, or desktop MG1 title art or FON font")
	if err := opts.Parse(args); err != nil {
		return err
	}
	if *version {
		_, err := fmt.Fprintf(output, "Grotz %s\n", appinfo.Version)
		return err
	}
	if *gui && !*classicOnly {
		if opts.NArg() > 1 {
			return fmt.Errorf("usage: grotz -gui [options] [story-file]")
		}
		if *resources != "" && opts.NArg() == 0 {
			return fmt.Errorf("-resources requires a story file")
		}
		if *status || files.Transcript != "" || files.CommandLog != "" || files.Replay != "" {
			return fmt.Errorf("the desktop supports -save, -undo and -resources. Use terminal mode for the other story options")
		}
		return desktop.Run(opts.Arg(0), *resources, files.Save, *undo)
	}
	if opts.NArg() != 1 {
		return fmt.Errorf("usage: grotz [options] story-file or grotz -gui [story-file]")
	}

	image, archive, notice, err := storyfile.OpenWithResourceNotice(opts.Arg(0), *resources)
	if err != nil {
		return err
	}
	if notice != "" && !*classicOnly && !*status {
		fmt.Fprintln(diagnostics, notice)
	}
	classic := terminal.NewClassic(input, output, files)
	classic.Diagnostics = diagnostics
	classic.Guide = guide.Lookup(image.Header())
	classic.SaveStory = image
	var host zmachine.Host = classic
	if *status {
		host = terminal.WithStatus{Classic: classic, Writer: diagnostics}
	}
	if !*classicOnly && !*status {
		if modern := terminal.TryModern(input, output, filepath.Base(opts.Arg(0)), files); modern != nil {
			modern.Guide = classic.Guide
			modern.SaveStory = image
			modern.Diagnostics = diagnostics
			modern.UseVersion(image.Header().Version, archive)
			host = modern
			defer func() { err = errors.Join(err, modern.Close()) }()
		}
	}
	machine := compatibility.NewMachine(image)
	machine.SetHost(host)
	machine.EnableUndo(*undo)
	defer func() { err = errors.Join(err, machine.Close()) }()
	for {
		err := machine.Run(65536)
		if errors.Is(err, zmachine.ErrInstructionLimit) {
			continue
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
}
