package config

import ()

// Default returns sane LAN defaults.
func Default() Config {
	return Config{
		Listen: "0.0.0.0:6123",
		Postgres: PostgresConfig{
			DSN:             "postgres://lynx:lynx@localhost:5432/lynx?sslmode=disable",
			MaxOpenConns:    25,
			MaxIdleConns:    10,
			ConnMaxLifetime: "30m",
		},
		Redis: RedisConfig{
			Addr: "localhost:6379",
		},
		Security: SecurityConfig{
			MasterKeyEnv: "LYNX_MASTER_KEY",
		},
		Retention: RetentionConfig{
			EventDays:         60,
			RawEventDays:      60,
			PipelineRunDays:   60,
			StreamMaxLen:      100000,
			PipelineDLQMaxLen: 1000,
			PipelineDLQTTL:    "168h",
			AuditDays:         90,
			OutboxDays:        7,
			CleanupBatch:      1000,
			CleanupSleep:      "50ms",
		},
		Ingest: IngestConfig{
			MaxBodyBytes:   1 << 20,
			MaxBatch:       500,
			RatePerMinute:  600,
			MaxPayloadJSON: 256 << 10,
			IdempotencyTTL: "15m",
		},
		Pipelines: PipelinesConfig{
			Retry: PipelineRetryConfig{
				Attempts: 3,
				Interval: "1s",
			},
			Workers:         2,
			RunTimeout:      "30s",
			MaxDeliveries:   5,
			ClaimIdle:       "60s",
			ShutdownTimeout: "20s",
		},
		Panel: PanelConfig{
			DefaultDays: 7,
		},
		Action: ActionConfig{
			HTTPTimeout: "10s",
			HTTPMaxBody: 2 << 20,
		},
		Log: LogConfig{
			Level: "info",
		},
	}
}
