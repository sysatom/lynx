package flog

import (
	"github.com/ThreeDotsLabs/watermill"
)

// WatermillLogger adapts Watermill logs to flog under the "outbox" module.
// Info chatter (handler wiring / subscribe noise) is discarded; errors,
// debug, and trace pass through, matching flowbot's watermill adapter.
var WatermillLogger = &watermillLogger{}

type watermillLogger struct{}

func (*watermillLogger) Error(msg string, err error, fields watermill.LogFields) {
	evt := Module("outbox").Error().Err(err)
	if mustStack() {
		evt = evt.Stack()
	}
	addFields(evt, map[string]any(fields))
	evt.Msg(msg)
}

func (*watermillLogger) Info(_ string, _ watermill.LogFields) {}

func (*watermillLogger) Debug(msg string, fields watermill.LogFields) {
	evt := Module("outbox").Debug()
	addFields(evt, map[string]any(fields))
	evt.Msg(msg)
}

func (*watermillLogger) Trace(msg string, fields watermill.LogFields) {
	evt := Module("outbox").Trace()
	addFields(evt, map[string]any(fields))
	evt.Msg(msg)
}

func (w *watermillLogger) With(_ watermill.LogFields) watermill.LoggerAdapter {
	return w
}
