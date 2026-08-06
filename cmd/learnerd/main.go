// Command learnerd runs a local terminal application for creating question banks and taking practice exams.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/frtasoniero/learnerd/internal/seed"
	"github.com/frtasoniero/learnerd/internal/service"
	"github.com/frtasoniero/learnerd/internal/storage"
	"github.com/frtasoniero/learnerd/internal/tui"
)

var Version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "seed" {
		return runSeed(args[1:], stdout, stderr)
	}
	return runTUI(args, stdout, stderr)
}

func runTUI(args []string, stdout, stderr io.Writer) int {
	dataDir, debug, version, help, parseResult := parseCommonFlags("learnerd", args, stderr, false)
	if parseResult != 0 {
		return parseResult
	}
	if help {
		return 0
	}
	if version {
		fmt.Fprintln(stdout, Version)
		return 0
	}
	logger := loggerFor(debug, stderr)
	logger.Debug("starting learnerd", "data_dir", dataDir)
	store, err := storage.NewStore(dataDir)
	if err != nil {
		fmt.Fprintf(stderr, "learnerd: initialize storage: %v\n", err)
		return 1
	}
	application, err := service.New(store)
	if err != nil {
		fmt.Fprintf(stderr, "learnerd: initialize application: %v\n", err)
		return 1
	}
	program := tea.NewProgram(tui.New(application, Version), tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(stderr, "learnerd: run TUI: %v\n", err)
		return 1
	}
	return 0
}

func runSeed(args []string, stdout, stderr io.Writer) int {
	dataDir, debug, version, help, parseResult, force := parseSeedFlags(args, stderr)
	if parseResult != 0 {
		return parseResult
	}
	if help {
		return 0
	}
	if version {
		fmt.Fprintln(stdout, Version)
		return 0
	}
	logger := loggerFor(debug, stderr)
	store, err := storage.NewStore(dataDir)
	if err != nil {
		fmt.Fprintf(stderr, "learnerd seed: initialize storage: %v\n", err)
		return 1
	}
	application, err := service.New(store)
	if err != nil {
		fmt.Fprintf(stderr, "learnerd seed: initialize application: %v\n", err)
		return 1
	}
	if err := seed.Populate(context.Background(), application, force); err != nil {
		if errors.Is(err, seed.ErrExistingData) {
			fmt.Fprintln(stderr, "learnerd seed: data already exists; rerun with --force to add sample data")
			return 1
		}
		fmt.Fprintf(stderr, "learnerd seed: %v\n", err)
		return 1
	}
	logger.Debug("seeded sample data", "data_dir", dataDir, "force", force)
	fmt.Fprintf(stdout, "Sample data added to %s\n", dataDir)
	return 0
}

func parseCommonFlags(name string, args []string, stderr io.Writer, seedCommand bool) (string, bool, bool, bool, int) {
	dataDir, err := defaultDataDir()
	if err != nil {
		fmt.Fprintf(stderr, "%s: determine data directory: %v\n", name, err)
		return "", false, false, false, 1
	}
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&dataDir, "data-dir", dataDir, "directory for persistent data")
	debug := envEnabled("LEARNERD_DEBUG")
	flags.BoolVar(&debug, "debug", debug, "write debug logging to stderr")
	version := false
	flags.BoolVar(&version, "version", false, "print the version and exit")
	if seedCommand {
		flags.Bool("force", false, "allow seeding a non-empty data directory")
	}
	flags.Usage = func() {
		if seedCommand {
			fmt.Fprintln(stderr, "Usage: learnerd seed [--data-dir DIR] [--debug] [--force] [--version]")
			fmt.Fprintln(stderr, "\nEnvironment:")
			fmt.Fprintln(stderr, "  LEARNERD_DATA_DIR  Default directory for persistent data")
			fmt.Fprintln(stderr, "  LEARNERD_DEBUG     Enable debug logging (1, true, or yes)")
			return
		}
		fmt.Fprintln(stderr, "Usage: learnerd [--data-dir DIR] [--debug] [--version]")
		fmt.Fprintln(stderr, "       learnerd seed [--data-dir DIR] [--debug] [--force] [--version]")
		fmt.Fprintln(stderr, "\nEnvironment:")
		fmt.Fprintln(stderr, "  LEARNERD_DATA_DIR  Default directory for persistent data")
		fmt.Fprintln(stderr, "  LEARNERD_DEBUG     Enable debug logging (1, true, or yes)")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", false, false, true, 0
		}
		return "", false, false, false, 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "%s: unexpected argument %q\n", name, flags.Arg(0))
		return "", false, false, false, 2
	}
	return dataDir, debug, version, false, 0
}

func parseSeedFlags(args []string, stderr io.Writer) (string, bool, bool, bool, int, bool) {
	dataDir, err := defaultDataDir()
	if err != nil {
		fmt.Fprintf(stderr, "learnerd seed: determine data directory: %v\n", err)
		return "", false, false, false, 1, false
	}
	flags := flag.NewFlagSet("learnerd seed", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&dataDir, "data-dir", dataDir, "directory for persistent data")
	debug := envEnabled("LEARNERD_DEBUG")
	flags.BoolVar(&debug, "debug", debug, "write debug logging to stderr")
	version := false
	flags.BoolVar(&version, "version", false, "print the version and exit")
	force := false
	flags.BoolVar(&force, "force", false, "allow seeding a non-empty data directory")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: learnerd seed [--data-dir DIR] [--debug] [--force] [--version]")
		fmt.Fprintln(stderr, "\nEnvironment:")
		fmt.Fprintln(stderr, "  LEARNERD_DATA_DIR  Default directory for persistent data")
		fmt.Fprintln(stderr, "  LEARNERD_DEBUG     Enable debug logging (1, true, or yes)")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", false, false, true, 0, false
		}
		return "", false, false, false, 2, false
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "learnerd seed: unexpected argument %q\n", flags.Arg(0))
		return "", false, false, false, 2, false
	}
	return dataDir, debug, version, false, 0, force
}

func defaultDataDir() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("LEARNERD_DATA_DIR")); configured != "" {
		return configured, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "learnerd"), nil
	case "windows":
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			return filepath.Join(appData, "learnerd"), nil
		}
		return filepath.Join(home, "AppData", "Roaming", "learnerd"), nil
	default:
		if xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdgData != "" {
			return filepath.Join(xdgData, "learnerd"), nil
		}
		return filepath.Join(home, ".local", "share", "learnerd"), nil
	}
}

func envEnabled(name string) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(name)))
	return value == "1" || value == "true" || value == "yes"
}

func loggerFor(debug bool, output io.Writer) *slog.Logger {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(output, &slog.HandlerOptions{Level: level}))
}
