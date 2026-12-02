// galihcheck looks over the game's pictures and catalog and lists what is wrong.
//
//	go run ./cmd/galihcheck             check the assets folder in the current folder
//	go run ./cmd/galihcheck -launch     the strict check before the real server
//	go run ./cmd/galihcheck -dir path   check another folder
//
// It exits with 1 when something must be fixed, so it can also run in a script.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Nadif243/fancord-bot/internal/assetcheck"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is main without the os.Exit, so a test can call it.
func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("galihcheck", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("dir", "assets", "the folder with palette.txt, catalog.json and the pictures")
	launch := fl.Bool("launch", false, "strict mode: live items without a picture are errors")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if _, err := os.Stat(*dir); err != nil {
		fmt.Fprintf(stderr, "cannot read %s: %v\n(run this from the repo's top folder, or use -dir)\n", *dir, err)
		return 2
	}

	_, rep := assetcheck.Load(os.DirFS(*dir), assetcheck.Options{Launch: *launch})
	for _, e := range rep.Errors {
		fmt.Fprintln(stdout, "ERROR  ", e)
	}
	for _, w := range rep.Warnings {
		fmt.Fprintln(stdout, "warning", w)
	}
	fmt.Fprintf(stdout, "%d errors, %d warnings\n", len(rep.Errors), len(rep.Warnings))
	if !rep.OK() {
		return 1
	}
	return 0
}
