// Package main implements the medisana-bs command line interface.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
	"github.com/jovandeginste/medisana-bs/pkg/scale"

	// Register the available plugins.
	_ "github.com/jovandeginste/medisana-bs/pkg/plugins/csv"
	_ "github.com/jovandeginste/medisana-bs/pkg/plugins/mail"
	_ "github.com/jovandeginste/medisana-bs/pkg/plugins/mqtt"
)

// version is set at build time through -ldflags.
var version = "dev"

type options struct {
	configFile string
	logLevel   string
}

// Execute runs the root command.
func Execute() error {
	return newRootCommand().Execute()
}

func newRootCommand() *cobra.Command {
	opts := options{}

	cmd := &cobra.Command{
		Use:           "medisana-bs",
		Short:         "Monitor a Medisana Bluetooth scale and publish measurements",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return setupLogger(opts.logLevel)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, opts)
		},
	}

	flags := cmd.PersistentFlags()
	flags.StringVar(&opts.configFile, "config", "config.toml", "path to the configuration file")
	flags.StringVar(&opts.logLevel, "log-level", "info", "log level (debug, info, warn, error)")

	cmd.Flags().Bool("fakeit", false, "read payloads from ./testdata instead of Bluetooth")
	cmd.Flags().String("device", "", "Bluetooth device (overrides config)")
	cmd.Flags().String("device-id", "", "Bluetooth address of the scale (overrides config)")
	cmd.Flags().String("scan-duration", "", "scan duration, e.g. 30s (overrides config)")
	cmd.Flags().String("sub", "", "time to wait before disconnecting, e.g. 15s (overrides config)")
	cmd.Flags().String("csv-dir", "", "directory with CSV history (overrides config)")
	cmd.Flags().Int("time-offset", 0, "timestamp offset in seconds (overrides config)")

	cmd.AddCommand(newDecodeCommand())

	return cmd
}

func run(cmd *cobra.Command, opts options) error {
	v, err := newViper(cmd)
	if err != nil {
		return err
	}

	cfg, err := config.Load(opts.configFile, v)
	if err != nil {
		return err
	}

	manager := plugins.NewManager(cfg, slog.Default())

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err = scale.New(cfg, manager, slog.Default()).Run(ctx)
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}

	return nil
}

// newViper binds the command line flags to the configuration keys.
// The configuration keys do not contain dashes, so every flag is bound explicitly.
func newViper(cmd *cobra.Command) (*viper.Viper, error) {
	bindings := []struct {
		flag string
		key  string
	}{
		{"device", "device"},
		{"device-id", "deviceid"},
		{"scan-duration", "scanduration"},
		{"sub", "sub"},
		{"csv-dir", "csvdir"},
		{"time-offset", "timeoffset"},
		{"fakeit", "fakeit"},
	}

	v := config.New()

	for _, binding := range bindings {
		if err := v.BindPFlag(binding.key, cmd.Flags().Lookup(binding.flag)); err != nil {
			return nil, fmt.Errorf("bind --%s: %w", binding.flag, err)
		}
	}

	return v, nil
}

func setupLogger(level string) error {
	var logLevel slog.Level

	if err := logLevel.UnmarshalText([]byte(level)); err != nil {
		return fmt.Errorf("invalid log level %q: %w", level, err)
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel})))

	return nil
}
