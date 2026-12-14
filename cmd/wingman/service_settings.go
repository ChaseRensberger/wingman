package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/chaserensberger/wingman/internal/daemonstate"
)

func runServiceGet(_ context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	if args.Len() > 1 || (args.Present() && args.First() != "username" && args.First() != "password") {
		return errors.New("usage: wingman service get [username|password]")
	}
	config, err := daemonstate.ReadServiceConfig()
	if err != nil {
		return err
	}
	out := commandWriter(cmd)
	switch args.First() {
	case "username":
		_, err = fmt.Fprintln(out, config.Username)
	case "password":
		_, err = fmt.Fprintln(out, config.Password)
	default:
		_, err = fmt.Fprintf(out, "username  %s\npassword  [redacted]\n", config.Username)
	}
	return err
}

func runServiceSet(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	switch {
	case args.First() == "username" && args.Len() == 2 && !cmd.Bool("stdin"):
		return changeCredentials(ctx, cmd, func(config *daemonstate.ServiceConfig) error {
			config.Username = args.Get(1)
			return nil
		})
	case args.First() == "password" && args.Len() == 1:
		password, err := readServicePassword(cmd)
		if err != nil {
			return err
		}
		return changeCredentials(ctx, cmd, func(config *daemonstate.ServiceConfig) error {
			config.Password = password
			return nil
		})
	default:
		return errors.New("usage: wingman service set username <value> | password [--stdin]")
	}
}

func readServicePassword(cmd *cli.Command) (string, error) {
	if cmd.Bool("stdin") {
		const max = 4096
		data, err := io.ReadAll(io.LimitReader(cmd.Root().Reader, max+3))
		if err != nil {
			return "", err
		}
		password := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		if len(password) > max {
			return "", fmt.Errorf("password exceeds %d bytes", max)
		}
		return password, nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("password prompt requires a terminal; use --stdin")
	}
	prompt := func(label string) (string, error) {
		fmt.Fprint(cmd.Root().ErrWriter, label)
		data, err := term.ReadPassword(fd)
		fmt.Fprintln(cmd.Root().ErrWriter)
		return string(data), err
	}
	password, err := prompt("New password: ")
	if err != nil {
		return "", err
	}
	confirm, err := prompt("Confirm password: ")
	if err != nil {
		return "", err
	}
	if password != confirm {
		return "", errors.New("passwords do not match")
	}
	return password, nil
}

func runServiceUnset(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	if args.Len() != 1 || (args.First() != "username" && args.First() != "password") {
		return errors.New("usage: wingman service unset username|password")
	}
	return changeCredentials(ctx, cmd, func(config *daemonstate.ServiceConfig) error {
		if args.First() == "password" {
			return config.ResetPassword()
		}
		config.Username = "wingman"
		return nil
	})
}

func changeCredentials(ctx context.Context, cmd *cli.Command, update func(*daemonstate.ServiceConfig) error) error {
	dir, err := managedStateDir()
	if err != nil {
		return err
	}
	lock, err := daemonstate.New(dir).AcquireLock()
	if err != nil && !errors.Is(err, daemonstate.ErrLocked) {
		return err
	}
	if lock != nil {
		defer lock.Release()
	}
	if _, err := daemonstate.UpdateServiceConfig(update); err != nil {
		return err
	}
	if lock == nil {
		if err := restartServiceAndWait(ctx, dir); err != nil {
			return fmt.Errorf("credentials saved but restart failed; run 'wingman service restart': %w", err)
		}
	}
	fmt.Fprintln(commandWriter(cmd), "Service credentials updated")
	return nil
}

func runServiceLogs(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Present() || cmd.Int("lines") < 0 {
		return errors.New("usage: wingman service logs [--lines N] [--follow]")
	}
	dir, err := managedStateDir()
	if err != nil {
		return err
	}
	args := []string{"-n", strconv.Itoa(cmd.Int("lines"))}
	if cmd.Bool("follow") {
		args = append(args, "-f")
	}
	tail := exec.CommandContext(ctx, "tail", append(args, filepath.Join(dir, "wingman.log"))...)
	tail.Stdout = commandWriter(cmd)
	tail.Stderr = cmd.Root().ErrWriter
	return tail.Run()
}
