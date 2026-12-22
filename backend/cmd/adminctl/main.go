package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) != 2 || args[0] != "validate-catalog" {
		return fmt.Errorf("usage: urbanpulse-admin validate-catalog <project-catalog.json>")
	}
	file, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer file.Close()
	project, err := catalog.LoadProject(file)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Catalog %s: %d station entries, T0 %s\n", project.Snapshot.Version(),
		len(project.Stations), project.T0.Format(time.RFC3339))
	return err
}
