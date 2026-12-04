package server

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/flog"
)

var (
	ingestReceived  atomic.Int64
	ingestCreated   atomic.Int64
	ingestDuplicate atomic.Int64
)

func observeIngest(received, created, duplicates int) {
	if received > 0 {
		ingestReceived.Add(int64(received))
	}
	if created > 0 {
		ingestCreated.Add(int64(created))
	}
	if duplicates > 0 {
		ingestDuplicate.Add(int64(duplicates))
	}
}

func (a *App) handleMetrics(c fiber.Ctx) error {
	if !a.cfg.Metrics.EnabledOrDefault() {
		return c.Status(http.StatusNotFound).Send([]byte("not found"))
	}
	if want := a.cfg.Metrics.Token; want != "" {
		if !tokenEqual(want, bearerToken(c)) {
			c.Set("WWW-Authenticate", "Bearer")
			return c.Status(http.StatusUnauthorized).Send([]byte("unauthorized"))
		}
	}
	body, err := a.collectMetrics(c)
	if err != nil {
		flog.Sampled().Warn().Err(err).Msg("metrics scrape failed")
		return err
	}
	c.Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	return c.SendString(body)
}

func (a *App) collectMetrics(c fiber.Ctx) (string, error) {
	var b strings.Builder
	pgUp, redisUp := a.dependencyFlags(c)

	writePromHelp(&b, "lynx_up", "gauge", "1 if the Lynx process is up")
	appendMetric(&b, "lynx_up 1\n")

	writePromHelp(&b, "lynx_dependency_up", "gauge", "1 if the named dependency is reachable")
	appendMetric(&b, fmt.Sprintf("lynx_dependency_up{name=\"postgres\"} %d\n", bool01(pgUp)))
	appendMetric(&b, fmt.Sprintf("lynx_dependency_up{name=\"redis_stream\"} %d\n", bool01(redisUp)))

	writePromHelp(&b, "lynx_ingest_events_total", "counter", "Raw events ingested since process start, by result")
	appendMetric(&b, fmt.Sprintf("lynx_ingest_events_total{result=\"received\"} %d\n", ingestReceived.Load()))
	appendMetric(&b, fmt.Sprintf("lynx_ingest_events_total{result=\"created\"} %d\n", ingestCreated.Load()))
	appendMetric(&b, fmt.Sprintf("lynx_ingest_events_total{result=\"duplicate\"} %d\n", ingestDuplicate.Load()))

	if a.outbox != nil {
		if depth, err := a.outbox.QueueDepth(c.Context()); err == nil {
			writePromHelp(&b, "lynx_outbox_depth", "gauge", "Redis stream length of the ingest outbox (lynx.raw_events)")
			appendMetric(&b, fmt.Sprintf("lynx_outbox_depth %d\n", depth))
		}
		if depth, err := a.outbox.DLQDepth(c.Context()); err == nil {
			writePromHelp(&b, "lynx_pipeline_dlq_depth", "gauge", "Redis stream length of the pipeline dead-letter queue")
			appendMetric(&b, fmt.Sprintf("lynx_pipeline_dlq_depth %d\n", depth))
		}
	}

	if a.store != nil {
		if states, err := a.store.ListConnectorStates(c.Context()); err == nil {
			writePromHelp(&b, "lynx_connector_consecutive_failures", "gauge", "Consecutive poll failures per connector")
			for _, st := range states {
				appendMetric(&b, fmt.Sprintf("lynx_connector_consecutive_failures{connector=\"%s\"} %d\n", promLabel(st.Name), st.ConsecutiveFailures))
			}
		}
	}
	writeRuntimeMetrics(&b)
	return b.String(), nil
}

func writeRuntimeMetrics(b *strings.Builder) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	writePromHelp(b, "go_goroutines", "gauge", "Number of goroutines that currently exist")
	appendMetric(b, fmt.Sprintf("go_goroutines %d\n", runtime.NumGoroutine()))
	writePromHelp(b, "go_memstats_alloc_bytes", "gauge", "Number of bytes allocated and still in use")
	appendMetric(b, fmt.Sprintf("go_memstats_alloc_bytes %d\n", ms.Alloc))
	writePromHelp(b, "go_memstats_sys_bytes", "gauge", "Number of bytes obtained from the system")
	appendMetric(b, fmt.Sprintf("go_memstats_sys_bytes %d\n", ms.Sys))
	writePromHelp(b, "go_memstats_heap_inuse_bytes", "gauge", "Number of bytes in in-use spans")
	appendMetric(b, fmt.Sprintf("go_memstats_heap_inuse_bytes %d\n", ms.HeapInuse))
}

func writePromHelp(b *strings.Builder, name, typ, help string) {
	appendMetric(b, fmt.Sprintf("# HELP %s %s\n", name, help))
	appendMetric(b, fmt.Sprintf("# TYPE %s %s\n", name, typ))
}

func appendMetric(b *strings.Builder, s string) {
	_, _ = b.WriteString(s)
}

func bool01(v bool) int {
	if v {
		return 1
	}
	return 0
}

func promLabel(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return s
}

func tokenEqual(want, got string) bool {
	if want == "" {
		return false
	}
	wb := []byte(want)
	gb := []byte(got)
	if len(wb) != len(gb) {
		// Constant-time compare of equal-length buffers; length still leaks.
		dummy := make([]byte, len(wb))
		_ = subtle.ConstantTimeCompare(wb, dummy)
		return false
	}
	return subtle.ConstantTimeCompare(wb, gb) == 1
}
