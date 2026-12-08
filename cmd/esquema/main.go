package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/diagnostic"
	"github.com/dcaceresc/esquema/internal/ui"
)

func main() {
	if code := run(os.Args[1:], os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", config.DefaultPath(), "configuration file")
	ver := flags.Bool("version", false, "print version")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *ver {
		fmt.Println("esquema " + ui.Version)
		return 0
	}
	c, err := config.Load(*path)
	logMode := diagnostic.LogSummary
	if err == nil {
		logMode = c.DiagnosticLog
		var application *ui.UI
		application, err = ui.NewWithNeovim(*path, c)
		if err == nil {
			err = application.Run()
		}
	}
	if err != nil {
		_ = diagnostic.LogError(*path, "Startup", logMode, err)
		fmt.Fprintln(stderr, "esquema:", err)
		return 1
	}
	return 0
}
