package metrics

import (
	"math"
	"strings"
	"time"

	"github.com/newrelic/infra-integrations-sdk/v4/data/metric"
	"github.com/newrelic/infra-integrations-sdk/v4/integration"
	"github.com/newrelic/nri-hashicorp-vault/pkg/vault"
)

// SDKConverter handles conversion of Vault Prometheus metrics to New Relic format
// using the infra-integrations-sdk v4.
type SDKConverter struct {
	metricsToIgnore map[string]bool
	labelsToIgnore  map[string]bool
}

// NewSDKConverter creates a new SDK-based metrics converter.
func NewSDKConverter(metricsToIgnore, labelsToIgnore []string) *SDKConverter {
	metricsMap := make(map[string]bool)
	for _, m := range metricsToIgnore {
		metricsMap[m] = true
	}

	labelsMap := make(map[string]bool)
	for _, l := range labelsToIgnore {
		labelsMap[l] = true
	}

	return &SDKConverter{
		metricsToIgnore: metricsMap,
		labelsToIgnore:  labelsMap,
	}
}

// getBaseMetricName returns the base name of a metric, stripping common suffixes.
// This helps match metrics like "vault_cache_hit_total" when "vault_cache_hit" is in the ignore list.
func getBaseMetricName(name string) string {
	suffixes := []string{"_total", "_count", "_sum", "_bucket"}
	for _, suffix := range suffixes {
		if strings.HasSuffix(name, suffix) {
			return strings.TrimSuffix(name, suffix)
		}
	}
	return name
}

// shouldIgnoreMetric checks if a metric should be ignored based on configuration.
func (c *SDKConverter) shouldIgnoreMetric(name string) bool {
	if c.metricsToIgnore[name] {
		return true
	}
	baseName := getBaseMetricName(name)
	return c.metricsToIgnore[baseName]
}

// filterLabels removes labels that should be ignored.
func (c *SDKConverter) filterLabels(labels map[string]string) map[string]string {
	filtered := make(map[string]string)
	for k, v := range labels {
		if !c.labelsToIgnore[k] {
			filtered[k] = v
		}
	}
	return filtered
}

// addDimensions adds filtered labels as dimensions to a metric.
func (c *SDKConverter) addDimensions(m metric.Metric, labels map[string]string) {
	for key, value := range c.filterLabels(labels) {
		m.AddDimension(key, value)
	}
}

// isValidFloat checks if a float64 value is valid (not NaN or Inf).
func isValidFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// ConvertToSDKMetrics converts Vault Prometheus metrics to infra-integrations-sdk v4 format.
//
// Metric Type Mapping (SDK v4):
//   - Prometheus Gauge → SDK Gauge: Point-in-time values
//   - Prometheus Counter → SDK CumulativeCount: The SDK automatically calculates deltas
//   - Prometheus Summary → SDK PrometheusSummary: Native Prometheus summary support
//   - Prometheus Histogram → SDK PrometheusHistogram: Native Prometheus histogram support
//   - Prometheus Untyped → Inferred as Gauge or Counter based on naming conventions
func (c *SDKConverter) ConvertToSDKMetrics(entity *integration.Entity, prometheusMetrics *vault.PrometheusMetrics) error {
	now := time.Now()

	for _, pm := range prometheusMetrics.Metrics {
		if c.shouldIgnoreMetric(pm.Name) {
			continue
		}

		// Skip metrics with invalid values
		if !isValidFloat(pm.Value) {
			continue
		}

		switch pm.Type {
		case vault.MetricTypeCounter:
			// Use CumulativeCount - the SDK will automatically calculate deltas
			// between successive values
			m, err := metric.NewCumulativeCount(now, pm.Name, pm.Value)
			if err != nil {
				continue
			}
			m.AddDimension("prometheus_type", "counter")
			c.addDimensions(m, pm.Labels)
			entity.AddMetric(m)

		case vault.MetricTypeGauge:
			// Gauges are point-in-time values
			m, err := metric.NewGauge(now, pm.Name, pm.Value)
			if err != nil {
				continue
			}
			m.AddDimension("prometheus_type", "gauge")
			c.addDimensions(m, pm.Labels)
			entity.AddMetric(m)

		case vault.MetricTypeSummary:
			// Use native PrometheusSummary type
			summary, err := metric.NewPrometheusSummary(now, pm.Name, uint64(pm.SampleCount), pm.SampleSum)
			if err != nil {
				continue
			}
			// Add all quantiles from the Prometheus summary
			for _, q := range pm.Quantiles {
				if isValidFloat(q.Value) {
					summary.AddQuantile(q.Quantile, q.Value)
				}
			}
			summary.AddDimension("prometheus_type", "summary")
			for key, value := range c.filterLabels(pm.Labels) {
				summary.AddDimension(key, value)
			}
			entity.AddMetric(summary)

		case vault.MetricTypeHistogram:
			// Use native PrometheusHistogram type
			histogram, err := metric.NewPrometheusHistogram(now, pm.Name, uint64(pm.SampleCount), pm.SampleSum)
			if err != nil {
				continue
			}
			// Add all buckets from the Prometheus histogram
			for _, b := range pm.Buckets {
				histogram.AddBucket(uint64(b.CumulativeCount), b.UpperBound)
			}
			histogram.AddDimension("prometheus_type", "histogram")
			for key, value := range c.filterLabels(pm.Labels) {
				histogram.AddDimension(key, value)
			}
			entity.AddMetric(histogram)

		default:
			// Untyped metrics - infer from naming conventions
			if strings.HasSuffix(pm.Name, "_total") || strings.HasSuffix(pm.Name, "_count") || strings.HasSuffix(pm.Name, "_sum") {
				// Looks like a counter
				m, err := metric.NewCumulativeCount(now, pm.Name, pm.Value)
				if err != nil {
					continue
				}
				m.AddDimension("prometheus_type", "counter")
				c.addDimensions(m, pm.Labels)
				entity.AddMetric(m)
			} else {
				// When in doubt, default to gauge
				m, err := metric.NewGauge(now, pm.Name, pm.Value)
				if err != nil {
					continue
				}
				m.AddDimension("prometheus_type", "untyped")
				c.addDimensions(m, pm.Labels)
				entity.AddMetric(m)
			}
		}
	}

	return nil
}
