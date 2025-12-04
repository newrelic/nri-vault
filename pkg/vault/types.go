// Package vault provides types and functions for interacting with HashiCorp Vault metrics API.
package vault

// PrometheusMetric represents a single metric parsed from Prometheus format.
// For Summary and Histogram types, this represents the complete aggregated metric
// with all quantiles/buckets, count, and sum.
type PrometheusMetric struct {
	Name   string            // Metric name (e.g., "vault_core_active")
	Type   MetricType        // Type: counter, gauge, summary, histogram
	Help   string            // Help text/description
	Labels map[string]string // Metric labels/dimensions
	Value  float64           // Metric value (for gauges and counters)

	// Summary-specific fields (aggregated)
	SampleCount uint64            // For summaries/histograms: total count
	SampleSum   float64           // For summaries/histograms: sum of observations
	Quantiles   []SummaryQuantile // For summaries: quantile values

	// Histogram-specific fields (aggregated)
	Buckets []HistogramBucket // For histograms: bucket data
}

// SummaryQuantile represents a quantile in a Prometheus summary.
type SummaryQuantile struct {
	Quantile float64 // The quantile (e.g., 0.5, 0.9, 0.99)
	Value    float64 // The value at this quantile
}

// HistogramBucket represents a histogram bucket.
type HistogramBucket struct {
	UpperBound      float64
	CumulativeCount uint64
}

// MetricType represents the type of a Prometheus metric.
type MetricType string

const (
	MetricTypeCounter   MetricType = "counter"
	MetricTypeGauge     MetricType = "gauge"
	MetricTypeSummary   MetricType = "summary"
	MetricTypeHistogram MetricType = "histogram"
	MetricTypeUntyped   MetricType = "untyped"
)

// PrometheusMetrics is a collection of Prometheus metrics.
type PrometheusMetrics struct {
	Metrics []PrometheusMetric
}
