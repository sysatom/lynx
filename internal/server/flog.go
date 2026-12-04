package server

import (
	"time"

	"github.com/rs/zerolog"
	"go.uber.org/fx"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/flog"
)

// FlogModule provides the zerolog.Logger to the Fx graph. It converts
// config.Log into flog.Options and calls flog.Init before returning.
var FlogModule = fx.Module("flog",
	fx.Provide(func(cfg config.Config) (zerolog.Logger, error) {
		flog.Init(FlogOptions(cfg.Log))
		return flog.GetLogger(), nil
	}),
)

// FlogOptions converts the config file's log section to flog.Options.
func FlogOptions(logCfg config.LogConfig) flog.Options {
	fc := flog.Options{
		Level:       logCfg.Level,
		Caller:      logCfg.Caller,
		StackTrace:  logCfg.StackTrace,
		JSONOutput:  logCfg.JSONOutput,
		FileLog:     logCfg.FileLog,
		FileLogPath: logCfg.FileLogPath,
		ModuleLevel: logCfg.ModuleLevel,
	}
	if logCfg.Sampling != nil {
		fc.Sampling = &flog.SamplingConfig{
			Burst:  logCfg.Sampling.Burst,
			Period: time.Duration(logCfg.Sampling.Period) * time.Second,
		}
	}
	if logCfg.Rotation != nil {
		fc.Rotation = &flog.RotationConfig{
			MaxSize:    logCfg.Rotation.MaxSize,
			MaxAge:     logCfg.Rotation.MaxAge,
			MaxBackups: logCfg.Rotation.MaxBackups,
			Compress:   logCfg.Rotation.Compress,
		}
	}
	return fc
}
