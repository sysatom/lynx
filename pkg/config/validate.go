package config

import ()

func (c Config) normalize() Config {
	c.Retention = c.Retention.normalize(c.Retention.EventDays)
	c.Postgres = c.Postgres.normalize()
	c.Pipelines = c.Pipelines.normalize()
	if c.Action.HTTPMaxBody <= 0 {
		c.Action.HTTPMaxBody = 2 << 20
	}
	if c.Ingest.IdempotencyTTL == "" {
		c.Ingest.IdempotencyTTL = "15m"
	}
	if c.Panel.DefaultDays <= 0 {
		c.Panel.DefaultDays = 7
	}
	if c.Panel.DefaultDays > c.Retention.EventDays {
		c.Panel.DefaultDays = c.Retention.EventDays
	}
	if c.Log.Level == "" {
		c.Log.Level = "info"
	}
	return c
}

func (c RetentionConfig) normalize(eventDays int) RetentionConfig {
	if eventDays <= 0 {
		eventDays = 60
	}
	c.EventDays = eventDays
	if c.RawEventDays <= 0 {
		c.RawEventDays = c.EventDays
	}
	if c.PipelineRunDays <= 0 {
		c.PipelineRunDays = c.EventDays
	}
	// 0 (omitted) uses the 100_000 default; a negative value disables trim.
	if c.StreamMaxLen == 0 {
		c.StreamMaxLen = 100000
	}
	if c.StreamMaxLen < 0 {
		c.StreamMaxLen = 0
	}
	if c.AuditDays <= 0 {
		c.AuditDays = 90
	}
	if c.OutboxDays <= 0 {
		c.OutboxDays = 7
	}
	if c.CleanupBatch <= 0 {
		c.CleanupBatch = 1000
	}
	if c.CleanupSleep == "" {
		c.CleanupSleep = "50ms"
	}
	return c
}

func (c PostgresConfig) normalize() PostgresConfig {
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = 25
	}
	if c.MaxIdleConns <= 0 {
		c.MaxIdleConns = 10
	}
	if c.ConnMaxLifetime == "" {
		c.ConnMaxLifetime = "30m"
	}
	return c
}

func (c PipelinesConfig) normalize() PipelinesConfig {
	if c.Workers <= 0 {
		c.Workers = 2
	}
	if c.Workers > 16 {
		c.Workers = 16
	}
	if c.MaxDeliveries <= 0 {
		c.MaxDeliveries = 5
	}
	if c.RunTimeout == "" {
		c.RunTimeout = "30s"
	}
	if c.ClaimIdle == "" {
		c.ClaimIdle = "60s"
	}
	if c.ShutdownTimeout == "" {
		c.ShutdownTimeout = "20s"
	}
	if c.Retry.Attempts <= 0 {
		c.Retry.Attempts = 3
	}
	if c.Retry.Interval == "" {
		c.Retry.Interval = "1s"
	}
	return c
}
