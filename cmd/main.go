package main

import (
	"os"

	"github.com/newrelic/infra-integrations-sdk/v4/integration"
	"github.com/newrelic/infra-integrations-sdk/v4/log"
	"github.com/newrelic/nri-hashicorp-vault/pkg/config"
	"github.com/newrelic/nri-hashicorp-vault/pkg/metrics"
	"github.com/newrelic/nri-hashicorp-vault/pkg/vault"
)

const (
	IntegrationName    = "com.newrelic.labs.hashicorp-vault"
	IntegrationVersion = "0.1.1"
	EntityType         = "vault-server"
)

// Exit codes for different error scenarios
const (
	ExitSuccess       = 0
	ErrNewIntegration = 1
	ErrConfig         = 2
	ErrNewEntity      = 3
	ErrFetchMetrics   = 4
	ErrConvertMetrics = 5
)

func main() {
	// Create integration using SDK v4
	i, err := integration.New(IntegrationName, IntegrationVersion)
	if err != nil {
		log.Error("Error creating integration: %v", err)
		os.Exit(ErrNewIntegration)
	}

	// Load configuration from environment
	cfg := config.LoadFromEnv()

	// Validate configuration
	if err := cfg.Validate(); err != nil {
		log.Error("Configuration error: %v", err)
		os.Exit(ErrConfig)
	}

	// Create Vault client
	vaultClient := vault.NewClient(vault.ClientConfig{
		BaseURL:           cfg.VaultAddr,
		Token:             cfg.VaultToken,
		Timeout:           cfg.Timeout,
		UnauthModeEnabled: cfg.UnauthMetricsAccessEnabled,
	})

	// Create entity for this Vault instance
	// Entity name should be unique per Vault instance
	entityName := "vault:" + cfg.VaultAddr
	entity, err := i.NewEntity(entityName, EntityType, "HashiCorp Vault")
	if err != nil {
		log.Error("Error creating entity: %v", err)
		os.Exit(ErrNewEntity)
	}

	// Don't ignore entity - we want it registered in New Relic
	entity.SetIgnoreEntity(true)

	// Add metadata about the Vault instance
	// entity.AddMetadata("vault.address", cfg.VaultAddr)

	// Fetch metrics from Vault in Prometheus format
	log.Debug("Fetching Prometheus metrics from Vault at %s", cfg.VaultAddr)
	prometheusMetrics, err := vaultClient.FetchPrometheusMetrics()
	if err != nil {
		log.Error("Error fetching Vault metrics: %v", err)
		log.Error("Ensure prometheus_retention_time is configured in Vault's telemetry stanza")
		os.Exit(ErrFetchMetrics)
	}

	log.Debug("Received %d metrics from Vault Prometheus endpoint", len(prometheusMetrics.Metrics))

	// Convert metrics using Infra SDK v4
	// This uses:
	// - CumulativeCount for Prometheus counters (SDK calculates deltas automatically)
	// - Gauge for Prometheus gauges
	// - PrometheusSummary for Prometheus summaries (with quantiles)
	// - PrometheusHistogram for Prometheus histograms (with buckets)
	converter := metrics.NewSDKConverter(cfg.MetricsToIgnore, cfg.LabelsToIgnore)
	if err := converter.ConvertToSDKMetrics(entity, prometheusMetrics); err != nil {
		log.Error("Error converting metrics: %v", err)
		os.Exit(ErrConvertMetrics)
	}

	// Add entity to integration
	i.AddEntity(entity)

	// Publish metrics
	if err := i.Publish(); err != nil {
		log.Error("Error publishing metrics: %v", err)
	}

	log.Debug("Successfully published Vault metrics")
}
