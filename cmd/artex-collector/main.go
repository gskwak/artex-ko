// Command artex-collector enrolls an asset and runs declarative log collection.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Autumn-27/artex/collector"
)

var version = "dev"

func usage() {
	fmt.Fprintln(os.Stderr, "usage: artex-collector <enroll|credential|run> [options]")
	fmt.Fprintln(os.Stderr, "  enroll --server https://artex.example --token TOKEN [--state PATH]")
	fmt.Fprintln(os.Stderr, "  credential --value NEW_CREDENTIAL [--state PATH]")
	fmt.Fprintln(os.Stderr, "  run [--state PATH] [--interval 10s] [--once]")
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Printf("artex-collector: %v", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return errors.New("command is required")
	}
	switch args[0] {
	case "enroll":
		return enroll(args[1:])
	case "run":
		return runCollector(args[1:])
	case "credential":
		return setCredential(args[1:])
	case "version", "--version", "-version":
		fmt.Println(version)
		return nil
	default:
		usage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func setCredential(args []string) error {
	flags := flag.NewFlagSet("credential", flag.ContinueOnError)
	value := flags.String("value", "", "new collector credential")
	statePath := flags.String("state", collector.DefaultStatePath(), "collector state file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*value) == "" {
		return errors.New("--value is required")
	}
	state, err := collector.LoadState(*statePath)
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	state.Credential = strings.TrimSpace(*value)
	if err := collector.SaveState(*statePath, state); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	fmt.Printf("collector credential updated in %s\n", *statePath)
	return nil
}

func enroll(args []string) error {
	flags := flag.NewFlagSet("enroll", flag.ContinueOnError)
	server := flags.String("server", "", "ARTEX server URL")
	token := flags.String("token", "", "one-use enrollment token")
	statePath := flags.String("state", collector.DefaultStatePath(), "collector state file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*server) == "" || strings.TrimSpace(*token) == "" {
		return errors.New("--server and --token are required")
	}
	client, err := collector.NewClient(*server, "")
	if err != nil {
		return err
	}
	template := collector.NewState(*server, "pending", 1, version)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := client.Enroll(ctx, *token, template.Hostname, template.OS, version, collector.NetworkInterfaces())
	if err != nil {
		return err
	}
	state := collector.NewState(*server, result.Credential, result.Agent.AssetID, version)
	if err := collector.SaveState(*statePath, state); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	fmt.Printf("enrolled asset %d; state saved to %s\n", state.AssetID, *statePath)
	return nil
}

func runCollector(args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	statePath := flags.String("state", collector.DefaultStatePath(), "collector state file")
	interval := flags.Duration("interval", 10*time.Second, "heartbeat and collection interval")
	once := flags.Bool("once", false, "run one collection cycle and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	state, err := collector.LoadState(*statePath)
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	state.Version = version
	client, err := collector.NewClient(state.Server, state.Credential)
	if err != nil {
		return err
	}
	runner := &collector.Runner{StatePath: *statePath, State: state, Client: client, Logger: log.Default()}
	if *once {
		// A configured capture may itself use the full 30-second bound; leave
		// enough time for config fetch, ring extraction, and bounded upload.
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return runner.RunOnce(ctx)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = runner.Run(ctx, *interval)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
