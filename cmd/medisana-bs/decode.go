package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jovandeginste/medisana-bs/pkg/scale"
)

func newDecodeCommand() *cobra.Command {
	var timeOffset int

	cmd := &cobra.Command{
		Use:   "decode [hex-payload...]",
		Short: "Decode raw scale payloads and print them as JSON",
		Long: "Decode raw scale payloads and print them as JSON. " +
			"Payloads can be passed as arguments or, when none are given, read from stdin.",
		RunE: func(cmd *cobra.Command, args []string) error {
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")

			if len(args) > 0 {
				return decodePayloads(encoder, args, timeOffset)
			}

			return decodeStdin(cmd, encoder, timeOffset)
		},
	}

	cmd.Flags().IntVar(&timeOffset, "time-offset", 0, "timestamp offset in seconds")

	return cmd
}

func decodePayloads(encoder *json.Encoder, payloads []string, timeOffset int) error {
	for _, payload := range payloads {
		if err := decodePayload(encoder, payload, timeOffset); err != nil {
			return err
		}
	}

	return nil
}

func decodeStdin(cmd *cobra.Command, encoder *json.Encoder, timeOffset int) error {
	scanner := bufio.NewScanner(cmd.InOrStdin())

	for scanner.Scan() {
		payload := strings.TrimSpace(scanner.Text())
		if payload == "" {
			continue
		}

		if err := decodePayload(encoder, payload, timeOffset); err != nil {
			return err
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}

	return nil
}

func decodePayload(encoder *json.Encoder, payload string, timeOffset int) error {
	data, err := hex.DecodeString(strings.TrimSpace(payload))
	if err != nil {
		return fmt.Errorf("decode hex %q: %w", payload, err)
	}

	metric, err := scale.Decode(data, timeOffset)
	if err != nil {
		return err
	}

	switch {
	case metric.Person.Valid:
		return encoder.Encode(metric.Person)
	case metric.Weight.Valid:
		return encoder.Encode(metric.Weight)
	default:
		return encoder.Encode(metric.Body)
	}
}
