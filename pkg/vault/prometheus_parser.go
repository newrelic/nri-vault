package vault

import (
	"fmt"
	"math"
	"strings"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

// PrometheusParser parses Prometheus text format metrics using the expfmt library.
// It aggregates Summary and Histogram metrics into single composite metrics
// that preserve the relationship between count, sum, and quantiles/buckets.
type PrometheusParser struct {
	labelsToIgnore map[string]bool
}

// NewPrometheusParser creates a new Prometheus format parser.
func NewPrometheusParser() *PrometheusParser {
	return &PrometheusParser{
		labelsToIgnore: make(map[string]bool),
	}
}

// NewPrometheusParserWithIgnoredLabels creates a parser that filters out specified labels.
func NewPrometheusParserWithIgnoredLabels(labelsToIgnore []string) *PrometheusParser {
	ignore := make(map[string]bool)
	for _, l := range labelsToIgnore {
		ignore[l] = true
	}
	return &PrometheusParser{
		labelsToIgnore: ignore,
	}
}

// Parse parses Prometheus text format into structured metrics.
// Summaries and Histograms are returned as aggregated composite metrics.
func (p *PrometheusParser) Parse(data string) (*PrometheusMetrics, error) {
	// Use the official Prometheus text parser
	parser := expfmt.NewTextParser(model.LegacyValidation)
	families, err := parser.TextToMetricFamilies(strings.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse prometheus metrics: %w", err)
	}

	result := &PrometheusMetrics{
		Metrics: make([]PrometheusMetric, 0),
	}

	// Convert each metric family to our internal format
	for _, mf := range families {
		metrics := p.convertFamily(mf)
		result.Metrics = append(result.Metrics, metrics...)
	}

	return result, nil
}

// convertFamily converts a Prometheus MetricFamily to our internal PrometheusMetric format.
// For Summary and Histogram types, it creates aggregated metrics with all quantiles/buckets.
func (p *PrometheusParser) convertFamily(mf *dto.MetricFamily) []PrometheusMetric {
	var metrics []PrometheusMetric

	name := mf.GetName()
	help := mf.GetHelp()

	for _, m := range mf.GetMetric() {
		labels := p.extractLabels(m.GetLabel())

		switch mf.GetType() {
		case dto.MetricType_GAUGE:
			value := m.GetGauge().GetValue()
			if isValidValue(value) {
				metrics = append(metrics, PrometheusMetric{
					Name:   name,
					Type:   MetricTypeGauge,
					Help:   help,
					Labels: labels,
					Value:  value,
				})
			}

		case dto.MetricType_COUNTER:
			value := m.GetCounter().GetValue()
			if isValidValue(value) {
				metrics = append(metrics, PrometheusMetric{
					Name:   name,
					Type:   MetricTypeCounter,
					Help:   help,
					Labels: labels,
					Value:  value,
				})
			}

		case dto.MetricType_SUMMARY:
			// Create an aggregated summary metric with all quantiles
			summary := m.GetSummary()
			metric := PrometheusMetric{
				Name:        name,
				Type:        MetricTypeSummary,
				Help:        help,
				Labels:      labels,
				SampleCount: summary.GetSampleCount(),
				SampleSum:   summary.GetSampleSum(),
				Quantiles:   make([]SummaryQuantile, 0),
			}

			// Add all quantiles
			for _, q := range summary.GetQuantile() {
				value := q.GetValue()
				if isValidValue(value) {
					metric.Quantiles = append(metric.Quantiles, SummaryQuantile{
						Quantile: q.GetQuantile(),
						Value:    value,
					})
				}
			}

			metrics = append(metrics, metric)

		case dto.MetricType_HISTOGRAM:
			// Create an aggregated histogram metric with all buckets
			hist := m.GetHistogram()
			metric := PrometheusMetric{
				Name:        name,
				Type:        MetricTypeHistogram,
				Help:        help,
				Labels:      labels,
				SampleCount: hist.GetSampleCount(),
				SampleSum:   hist.GetSampleSum(),
				Buckets:     make([]HistogramBucket, 0),
			}

			// Add all buckets (excluding +Inf which is handled by count)
			for _, b := range hist.GetBucket() {
				upperBound := b.GetUpperBound()
				// Include +Inf bucket as it's part of the histogram structure
				metric.Buckets = append(metric.Buckets, HistogramBucket{
					UpperBound:      upperBound,
					CumulativeCount: b.GetCumulativeCount(),
				})
			}

			metrics = append(metrics, metric)

		default: // UNTYPED - gauge or counter as fallback
			if gauge := m.GetGauge(); gauge != nil {
				value := gauge.GetValue()
				if isValidValue(value) {
					metrics = append(metrics, PrometheusMetric{
						Name:   name,
						Type:   MetricTypeUntyped,
						Help:   help,
						Labels: labels,
						Value:  value,
					})
				}
			} else if counter := m.GetCounter(); counter != nil {
				value := counter.GetValue()
				if isValidValue(value) {
					metrics = append(metrics, PrometheusMetric{
						Name:   name,
						Type:   MetricTypeUntyped,
						Help:   help,
						Labels: labels,
						Value:  value,
					})
				}
			}
		}
	}

	return metrics
}

// extractLabels extracts labels from Prometheus LabelPairs, filtering ignored labels.
func (p *PrometheusParser) extractLabels(pairs []*dto.LabelPair) map[string]string {
	labels := make(map[string]string)
	for _, lp := range pairs {
		name := lp.GetName()
		if !p.labelsToIgnore[name] {
			labels[name] = lp.GetValue()
		}
	}
	return labels
}

// isValidValue checks if a float64 value is valid for New Relic (not NaN or Inf).
func isValidValue(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// copyLabels creates a copy of a labels map.
func copyLabels(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
