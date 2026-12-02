package flog

import (
	"time"

	"github.com/rs/zerolog"
	"go.uber.org/fx"

	"github.com/sysatom/lynx/pkg/config"
)

// FxModule provides the zerolog.Logger to the Fx dependency injection graph.
// It reads log configuration from config.Config and calls Init before returning.
var FxModule = fx.Module("flog",
	fx.Provide(func(cfg config.Config) (zerolog.Logger, error) {
		Init(FromConfig(cfg.Log))
		return GetLogger(), nil
	}),
)

// FromConfig converts the config file's log section to a flog Config.
func FromConfig(logCfg config.LogConfig) Config {
	fc := Config{
		Level:       logCfg.Level,
		Caller:      logCfg.Caller,
		StackTrace:  logCfg.StackTrace,
		JSONOutput:  logCfg.JSONOutput,
		FileLog:     logCfg.FileLog,
		FileLogPath: logCfg.FileLogPath,
		ModuleLevel: logCfg.ModuleLevel,
	}
	if logCfg.Sampling != nil {
		fc.Sampling = &SamplingConfig{
			Burst:  logCfg.Sampling.Burst,
			Period: time.Duration(logCfg.Sampling.Period) * time.Second,
		}
	}
	if logCfg.Rotation != nil {
		fc.Rotation = &RotationConfig{
			MaxSize:    logCfg.Rotation.MaxSize,
			MaxAge:     logCfg.Rotation.MaxAge,
			MaxBackups: logCfg.Rotation.MaxBackups,
			Compress:   logCfg.Rotation.Compress,
		}
	}
	return fc
}
