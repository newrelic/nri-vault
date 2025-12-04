package vault

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client represents a Vault API client for fetching metrics.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	unauthMode bool
}

// ClientConfig holds configuration for creating a Vault client.
type ClientConfig struct {
	BaseURL           string
	Token             string
	Timeout           time.Duration
	UnauthModeEnabled bool
}

// NewClient creates a new Vault client with the given configuration.
func NewClient(config ClientConfig) *Client {
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}

	return &Client{
		baseURL: config.BaseURL,
		token:   config.Token,
		httpClient: &http.Client{
			Timeout: config.Timeout,
		},
		unauthMode: config.UnauthModeEnabled,
	}
}

// FetchPrometheusMetrics retrieves metrics from the Vault /v1/sys/metrics endpoint
// in Prometheus format. This is the recommended method for accurate metric collection.
//
// IMPORTANT: Vault must have prometheus_retention_time configured (e.g., "24h")
// for this endpoint to return data. The Prometheus format provides cumulative
// counters that don't suffer from the data loss issues of the JSON format.
func (c *Client) FetchPrometheusMetrics() (*PrometheusMetrics, error) {
	url := fmt.Sprintf("%s/v1/sys/metrics?format=prometheus", c.baseURL)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Add Vault token header if not in unauthenticated mode
	if !c.unauthMode && c.token != "" {
		req.Header.Set("X-Vault-Token", c.token)
	}

	// Request Prometheus/OpenMetrics format
	req.Header.Set("Accept", "text/plain")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch metrics: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status code %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Parse Prometheus format
	parser := NewPrometheusParser()
	metrics, err := parser.Parse(string(body))
	if err != nil {
		return nil, fmt.Errorf("failed to parse prometheus metrics: %w", err)
	}

	return metrics, nil
}
