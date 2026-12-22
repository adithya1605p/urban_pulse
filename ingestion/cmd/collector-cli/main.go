package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/archive"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/collector"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/demo"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/openaq"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: collector-cli <collect|watch|reconcile|discover|network|probe|noise|verify> [flags]")
	}
	switch args[0] {
	case "probe":
		if len(args) != 1 {
			return errors.New("probe reads a reviewed LIVE_CATALOG_PATH and takes no flags")
		}
		project, err := inventory.Load(os.Getenv("LIVE_CATALOG_PATH"))
		if err != nil {
			return err
		}
		client, err := openaq.New(os.Getenv("OPENAQ_API_KEY"))
		if err != nil {
			return err
		}
		job, cancel := context.WithTimeout(ctx, 11*time.Minute+30*time.Second)
		defer cancel()
		probe, err := collector.New(client).Probe(job, project.Sensors)
		if err != nil {
			return err
		}
		path, err := saveReview("out", "preview/"+probe.CheckedAt.Format("20060102T150405.000000000Z")+".json", probe)
		if err == nil {
			_, err = fmt.Fprintf(out, "Local source check saved at %s (%d sensors, excluded from LIVE history)\n", path, len(probe.Samples))
		}
		return err
	case "collect", "watch", "reconcile", "noise":
		return collect(ctx, args[0], args[1:], out)
	case "discover":
		return discover(ctx, args[1:], out)
	case "network":
		return network(ctx, args[1:], out)
	case "verify":
		if len(args) != 2 {
			return errors.New("usage: collector-cli verify <archive.json.gz>")
		}
		if err := archive.ValidateFile(args[1]); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Archive matches the pinned ingestion batch contract")
		return err
	default:
		return errors.New("unknown collector command")
	}
}

func collect(ctx context.Context, command string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	catalogPath := flags.String("catalog", os.Getenv("LIVE_CATALOG_PATH"), "reviewed backend catalog JSON")
	output := flags.String("output", "out", "local archive directory")
	tickValue := flags.String("scheduled-at", "", "logical tick in UTC RFC3339, default is the current half-hour")
	fillGaps := flags.Bool("demo-gaps", true, "write a separate DEMO archive for uncovered hour slots")
	includeNoise := flags.Bool("demo-noise", false, "write a separate scheduled DEMO noise archive on full hours")
	seed := flags.String("demo-seed", "urbanpulse-illustrative-v1", "public reproducibility seed for DEMO")
	station := flags.String("station", "", "approved station ID for reconcile")
	fromValue := flags.String("from", "", "start of reconcile window in UTC RFC3339")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *catalogPath == "" || *output == "" ||
		(command == "watch" && *tickValue != "") || (command != "reconcile" && (*station != "" || *fromValue != "")) ||
		((*fillGaps || *includeNoise || command == "noise") && *seed == "") {
		return errors.New("invalid collector flags; supply a reviewed catalog and valid command options")
	}
	project, err := inventory.Load(*catalogPath)
	if err != nil {
		return err
	}
	if len(project.Sensors) == 0 {
		return errors.New("reviewed catalog has no enabled, approved sensors")
	}
	current := time.Now().UTC()
	tick := current.Truncate(30 * time.Minute)
	if command == "noise" {
		tick = inventory.HourStart(current)
	}
	if *tickValue != "" {
		tick, err = inventory.ParseUTC(*tickValue)
		if err != nil {
			return err
		}
	}
	if command == "noise" {
		artifact, err := demo.ScheduledNoise(project, tick, current, *seed)
		if err != nil {
			return err
		}
		return save(out, *output, artifact.Key, artifact.Batch, false)
	}
	client, err := openaq.New(os.Getenv("OPENAQ_API_KEY"))
	if err != nil {
		return err
	}
	engine := collector.New(client)
	if command == "reconcile" {
		from, err := inventory.ParseUTC(*fromValue)
		if err != nil {
			return err
		}
		job, cancel := context.WithTimeout(ctx, 11*time.Minute+30*time.Second)
		defer cancel()
		b, err := engine.Reconcile(job, project, tick, *station, from)
		if err != nil {
			return err
		}
		if err := save(out, *output, archive.LiveKey(b), b, true); err != nil {
			return err
		}
		return sourceAccessError(b)
	}
	for {
		if command != "watch" || tick.After(project.T0) {
			job, cancel := context.WithTimeout(ctx, 11*time.Minute+30*time.Second)
			b, err := engine.Collect(job, project, tick)
			cancel()
			if err != nil {
				return err
			}
			if err := save(out, *output, archive.LiveKey(b), b, true); err != nil {
				return err
			}
			if *fillGaps {
				if gaps := demo.GapHours(project, b, *seed); gaps != nil {
					if err := save(out, *output, gaps.Key, gaps.Batch, false); err != nil {
						return err
					}
				}
			}
			if *includeNoise && inventory.HourBoundary(tick) && !tick.Add(-time.Hour).Before(project.T0) {
				noise, err := demo.ScheduledNoise(project, tick, time.Now().UTC(), *seed)
				if err != nil {
					return err
				}
				if err := save(out, *output, noise.Key, noise.Batch, false); err != nil {
					return err
				}
			}
			if err := sourceAccessError(b); err != nil {
				return err
			}
		}
		if command != "watch" {
			return nil
		}
		next := time.Now().UTC().Truncate(30 * time.Minute).Add(30 * time.Minute)
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
			tick = next
		}
	}
}

func sourceAccessError(b batch.Batch) error {
	for _, outcome := range b.Outcomes {
		if outcome.Reason == "SOURCE_ACCESS_DENIED" {
			return errors.New("OpenAQ denied access; available evidence was archived and the sweep stopped")
		}
	}
	return nil
}

func discover(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("discover", flag.ContinueOnError)
	draft := flags.Bool("draft", false, "also write a disabled catalog for review")
	output := flags.String("output", "out", "local metadata directory")
	location := flags.Int64("location", 0, "OpenAQ location ID from the seed registry")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *location <= 0 || *output == "" {
		return errors.New("discover requires a positive OpenAQ location ID and output directory")
	}
	client, err := openaq.New(os.Getenv("OPENAQ_API_KEY"))
	if err != nil {
		return err
	}
	metadata, err := client.Discover(ctx, *location)
	if err != nil {
		return err
	}
	base := fmt.Sprintf("%d-%s", *location, time.Now().UTC().Format("20060102T150405.000000000Z"))
	path, err := saveReview(*output, "metadata/openaq/"+base+".json", metadata)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Saved metadata for catalogue review at %s\n", path)
	if err != nil || !*draft {
		return err
	}
	review, err := inventory.NewDraft(metadata.LocationID, metadata.Location, metadata.SensorPages)
	if err != nil {
		return err
	}
	path, err = saveReview(*output, "review/"+base+".draft.json", review)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Draft with %d sensors at %s\nAll sensors disabled. Review metadata, permissions, reference instruments and start time before collection.\n", len(review.Sensors), path)
	return err
}

func save(out io.Writer, destination, key string, b batch.Batch, unique bool) error {
	content, err := archive.Encode(b)
	if err != nil {
		return err
	}
	path, created, err := archive.Write(destination, key, content)
	if err != nil {
		return err
	}
	if !created && unique {
		return errors.New("archive attempt key already exists")
	}
	if !created {
		_, err = fmt.Fprintf(out, "Kept existing %s archive %s\n", b.Dataset, path)
		return err
	}
	failed := 0
	for _, outcome := range b.Outcomes {
		if outcome.Status == "ERROR" || outcome.Status == "PARTIAL" {
			failed++
		}
	}
	_, err = fmt.Fprintf(out, "%s archive %s records=%d sensor_outcomes=%d incomplete=%d\n",
		b.Dataset, path, len(b.Records), len(b.Outcomes), failed)
	return err
}
