// Standard build_info / in-flight / panic metrics used by all 6DAiNAS-OS services.
//
// Each service should call RegisterBuildInfo at startup and use
// PanicHandler() / InFlightMiddleware() inside its HTTP middleware chain.

package metrics

import (
	"net/http"
	"runtime/debug"
)

// RegisterBuildInfo registers a static build_info gauge labelled with version,
// commit, and the Go runtime version.  Always returns 1; the labels carry the
// information.  Call once at startup per service.
func (r *Registry) RegisterBuildInfo(service, version, commit string) {
	gv := r.NewGaugeVec(
		"dainas_build_info",
		"Static build info — value always 1; labels carry version data",
		[]string{"service", "version", "commit", "go_version"},
	)
	goVersion := "unknown"
	if bi, ok := debug.ReadBuildInfo(); ok {
		goVersion = bi.GoVersion
	}
	gv.WithLabelValues(service, version, commit, goVersion).Set(1)
}

// PanicCounter returns (creating if absent) a labelled counter incremented
// every time a panic is recovered in an HTTP handler. The label is the
// service name.
func (r *Registry) PanicCounter() *CounterVec {
	return r.NewCounterVec("dainas_panics_total",
		"HTTP handler panics recovered per service", []string{"service"})
}

// inFlightGauge keeps the number of in-flight HTTP requests.
func (r *Registry) inFlightGauge() *GaugeVec {
	return r.NewGaugeVec("dainas_http_in_flight",
		"In-flight HTTP requests per service", []string{"service"})
}

// PanicAndInFlight returns a middleware that increments dainas_http_in_flight
// for the duration of every request and increments dainas_panics_total when a
// handler panics. It re-raises the panic after recording. Pair this with the
// existing InstrumentHandler.
//
// This middleware is additive to InstrumentHandler — it should be wired in
// the same chain. If used standalone, each metric is still useful.
func (r *Registry) PanicAndInFlight(service string) HTTPMiddlewareFunc {
	inFlight := r.inFlightGauge().WithLabelValues(service)
	panicCt := r.PanicCounter().WithLabelValues(service)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			inFlight.Inc()
			defer inFlight.Dec()
			defer func() {
				if rec := recover(); rec != nil {
					panicCt.Inc()
					panic(rec) // re-raise so upstream Recover middleware logs it.
				}
			}()
			next.ServeHTTP(w, req)
		})
	}
}
