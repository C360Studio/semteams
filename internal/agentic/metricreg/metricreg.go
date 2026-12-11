// Package metricreg adapts the absorbed agent-runtime processors' metric
// registration to SemEngine's metric.RegisterOrGet.
package metricreg

import (
	"github.com/c360studio/semengine/metric"
	"github.com/prometheus/client_golang/prometheus"
)

// Keep registers candidate under serviceName.metricName and returns the
// collector the registry gathers for that key, which is an earlier
// registration's collector when one exists (SemEngine keeps one canonical
// collector per key). On a refused registration it returns candidate: the
// frozen SemStreams processors ignored registration errors, so metrics then
// stay local and unscraped, as before.
func Keep[C prometheus.Collector](r *metric.MetricsRegistry, serviceName, metricName string, candidate C) C {
	canonical, err := metric.RegisterOrGet(r, serviceName, metricName, candidate)
	if err != nil {
		return candidate
	}
	return canonical
}
