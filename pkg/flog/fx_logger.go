package flog

import (
	"go.uber.org/fx/fxevent"
)

// FxLogger adapts Fx lifecycle events to flog with reduced verbosity.
// Successful provide/invoke/hook chatter is discarded so the debug log level
// stays usable; failures remain Error.
type FxLogger struct{}

// NewFxLogger returns an fxevent.Logger that routes Fx events through flog.
func NewFxLogger() fxevent.Logger {
	return &FxLogger{}
}

// LogEvent implements fxevent.Logger.
func (*FxLogger) LogEvent(event fxevent.Event) {
	if err := fxEventErr(event); err != nil {
		Err(err)
	}
}

// fxEventErr extracts the error carried by an fx event, or nil.
func fxEventErr(event fxevent.Event) error {
	switch e := event.(type) {
	case *fxevent.OnStartExecuted:
		return e.Err
	case *fxevent.OnStopExecuted:
		return e.Err
	case *fxevent.Provided:
		return e.Err
	case *fxevent.Supplied:
		return e.Err
	case *fxevent.Replaced:
		return e.Err
	case *fxevent.Decorated:
		return e.Err
	case *fxevent.Invoked:
		return e.Err
	case *fxevent.Started:
		return e.Err
	case *fxevent.Stopped:
		return e.Err
	case *fxevent.RolledBack:
		return e.Err
	default:
		return nil
	}
}
