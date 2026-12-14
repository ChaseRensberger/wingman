package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/internal/daemonstate"
)

const serviceKeys = "host|port|log-level|log-format|username|password"

func serviceFlags(cmd *cli.Command) map[string]string {
	values := make(map[string]string)
	for _, key := range []string{"host", "port", "log-level", "log-format"} {
		if cmd.IsSet(key) {
			values[key] = fmt.Sprint(cmd.Value(key))
		}
	}
	return values
}

func serverSetting(c *daemonstate.ServiceConfig, key string) **string {
	switch key {
	case "host":
		return &c.Host
	case "port":
		return &c.Port
	case "log-level":
		return &c.LogLevel
	case "log-format":
		return &c.LogFormat
	default:
		return nil
	}
}

func serviceServer(server daemonconfig.ServerConfig, c daemonstate.ServiceConfig) (daemonconfig.ServerConfig, error) {
	if c.Host != nil && *c.Host != "" {
		server.Host = *c.Host
	}
	if c.Port != nil && *c.Port != "" {
		port, err := strconv.Atoi(*c.Port)
		if err != nil {
			return server, errors.New("port must be an integer between 1 and 65535")
		}
		server.Port = port
	}
	if c.LogLevel != nil && *c.LogLevel != "" {
		server.LogLevel = *c.LogLevel
	}
	if c.LogFormat != nil && *c.LogFormat != "" {
		server.LogFormat = *c.LogFormat
	}
	return server, (daemonconfig.Config{Server: server}).Validate()
}

func setServerSetting(c *daemonstate.ServiceConfig, key, value string, reset bool) error {
	field := serverSetting(c, key)
	if field == nil {
		return fmt.Errorf("expected one of %s", serviceKeys)
	}
	if !reset {
		if value == "" {
			return errors.New("setting cannot be empty; use service unset")
		}
		if key == "host" {
			if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
				value = value[1 : len(value)-1]
			}
			if value == "" || strings.ContainsAny(value, "\r\n\x00") {
				return errors.New("invalid service host")
			}
			if _, err := net.ResolveIPAddr("ip", value); err != nil {
				return fmt.Errorf("invalid service host: %w", err)
			}
		}
	}
	*field = &value
	_, err := serviceServer(daemonconfig.Default().Server, *c)
	return err
}

func prepareServiceSettings(flags map[string]string, legacy bool) (daemonstate.ServiceConfig, error) {
	if len(flags) == 0 {
		return daemonstate.EnsureServiceConfig()
	}
	return daemonstate.UpdateServiceConfig(func(c *daemonstate.ServiceConfig) error {
		for key, value := range flags {
			if legacy && *serverSetting(c, key) != nil {
				continue
			}
			if err := setServerSetting(c, key, value, false); err != nil {
				return err
			}
		}
		return nil
	})
}

func serviceGet(defaults daemonconfig.ServerConfig) cli.ActionFunc {
	return func(_ context.Context, cmd *cli.Command) error {
		args := cmd.Args()
		config, err := daemonstate.ReadServiceConfig()
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err != nil {
			config.Username = "wingman"
			if args.First() == "password" {
				return errors.New("no service password configured")
			}
		}
		server, err := serviceServer(defaults, config)
		if err != nil {
			return err
		}
		values := map[string]string{
			"host": server.Host, "port": strconv.Itoa(server.Port),
			"log-level": server.LogLevel, "log-format": server.LogFormat,
			"username": config.Username, "password": "[redacted]",
		}
		out := commandWriter(cmd)
		if !args.Present() {
			if cmd.Bool("json") {
				return json.NewEncoder(out).Encode(values)
			}
			for _, key := range strings.Split(serviceKeys, "|") {
				fmt.Fprintf(out, "%-10s %s\n", key, values[key])
			}
			return nil
		}
		value, ok := values[args.First()]
		if !ok || args.Len() != 1 {
			return fmt.Errorf("usage: wingman service get [%s]", serviceKeys)
		}
		if args.First() == "password" {
			value = config.Password
		}
		if cmd.Bool("json") {
			return json.NewEncoder(out).Encode(map[string]string{args.First(): value})
		}
		_, err = fmt.Fprintln(out, value)
		return err
	}
}

func runServiceSet(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	switch {
	case args.Len() == 2 && !cmd.Bool("stdin") && args.First() != "password":
		return changeServiceSettings(ctx, cmd, func(config *daemonstate.ServiceConfig) error {
			if args.First() != "username" {
				return setServerSetting(config, args.First(), args.Get(1), false)
			}
			config.Username = args.Get(1)
			return nil
		})
	case args.First() == "password" && args.Len() == 1:
		password, err := readSecret(cmd, "password", true)
		if err != nil {
			return err
		}
		return changeServiceSettings(ctx, cmd, func(config *daemonstate.ServiceConfig) error {
			config.Password = password
			return nil
		})
	default:
		return fmt.Errorf("usage: wingman service set %s", cmd.ArgsUsage)
	}
}

func readSecret(cmd *cli.Command, label string, confirmInput bool) (string, error) {
	if cmd.Bool("stdin") {
		const max = 4096
		data, err := io.ReadAll(io.LimitReader(cmd.Root().Reader, max+3))
		if err != nil {
			return "", err
		}
		password := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		if len(password) > max {
			return "", fmt.Errorf("%s exceeds %d bytes", label, max)
		}
		return password, nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", fmt.Errorf("%s prompt requires a terminal; use --stdin", label)
	}
	prompt := func(label string) (string, error) {
		fmt.Fprint(cmd.Root().ErrWriter, label)
		data, err := term.ReadPassword(fd)
		fmt.Fprintln(cmd.Root().ErrWriter)
		return string(data), err
	}
	if !confirmInput {
		return prompt(label + ": ")
	}
	password, err := prompt("New " + label + ": ")
	if err != nil {
		return "", err
	}
	confirm, err := prompt("Confirm " + label + ": ")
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
	if args.Len() != 1 {
		return fmt.Errorf("usage: wingman service unset %s", serviceKeys)
	}
	return changeServiceSettings(ctx, cmd, func(config *daemonstate.ServiceConfig) error {
		if args.First() == "password" {
			return config.ResetPassword()
		}
		if args.First() != "username" {
			return setServerSetting(config, args.First(), "", true)
		}
		config.Username = "wingman"
		return nil
	})
}

func changeServiceSettings(ctx context.Context, cmd *cli.Command, update func(*daemonstate.ServiceConfig) error) error {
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
			return fmt.Errorf("settings saved but restart failed; run 'wingman service restart': %w", err)
		}
	}
	fmt.Fprintln(commandWriter(cmd), "Service settings updated")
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
