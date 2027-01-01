package cmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"
)

// metricsSettings is core-api's answer to /v1/sys/metrics. Token is set only
// when a token was just made.
type metricsSettings struct {
	Enabled  bool   `json:"enabled"`
	HasToken bool   `json:"has_token"`
	Token    string `json:"token"`
}

func init() {
	metricsCmd := &cobra.Command{
		Use:     "metrics",
		Short:   "Metrics for Prometheus: turn them on or off, replace the token",
		GroupID: RootGroupID,
	}
	metricsCmd.AddCommand(
		metricsSubcommand("status", "show whether metrics are on", http.MethodGet, "", ""),
		metricsSubcommand("on", "turn metrics on; the first time, this prints the token", http.MethodPut, "", `{"enabled":true}`),
		metricsSubcommand("off", "turn metrics off; the token is kept", http.MethodPut, "", `{"enabled":false}`),
		metricsSubcommand("new-token", "replace the token; the old one stops working at once", http.MethodPost, "/token", ""),
	)
	rootCmd.AddCommand(metricsCmd)
}

func metricsSubcommand(name, short, method, path, body string) *cobra.Command {
	return &cobra.Command{
		Use:   name,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			settings, err := callMetricsSettings(method, path, body)
			if err != nil {
				return err
			}
			state := "off"
			if settings.Enabled {
				state = "on"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Metrics are %s.\n", state)
			if settings.Token != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Token (shown only now): %s\n", settings.Token)
			}
			return nil
		},
	}
}

func callMetricsSettings(method, path, body string) (*metricsSettings, error) {
	rootURL, err := rootCmd.PersistentFlags().GetString(FlagRootURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("http://%s/v1/sys/metrics%s", rootURL, path), bytes.NewBufferString(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Message string           `json:"message"`
		Data    *metricsSettings `json:"data"`
	}
	err = json.Unmarshal(data, &answer)
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s - %s", response.Status, answer.Message)
	}
	if err != nil || answer.Data == nil {
		return nil, fmt.Errorf("the NAS gave an answer this command doesn't understand")
	}
	return answer.Data, nil
}
