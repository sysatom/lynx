package server

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-redisstream/pkg/redisstream"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/bytedance/sonic"
	"github.com/redis/go-redis/v9"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

const (
	outboxTopic = "lynx.raw_events"
	dlqTopic    = "lynx.pipeline_dlq"
)

// RedisOutbox publishes RawEvents via Watermill Redis streams.
// Direct PublishRawEvent is kept for tests without the PG outbox drain loop.
type RedisOutbox struct {
	publisher message.Publisher
	rdb       *redis.Client
	dlqMaxLen int64
	dlqTTL    time.Duration
}

// NewRedisOutbox constructs a Watermill Redis stream publisher.
// dlqMaxLen and dlqTTL bound the pipeline DLQ stream; 0 disables that limit.
func NewRedisOutbox(rdb *redis.Client, dlqMaxLen int64, dlqTTL time.Duration) (*RedisOutbox, error) {
	pub, err := redisstream.NewPublisher(redisstream.PublisherConfig{
		Client:     rdb,
		Marshaller: redisstream.DefaultMarshallerUnmarshaller{},
	}, flog.WatermillLogger)
	if err != nil {
		return nil, err
	}
	return &RedisOutbox{publisher: pub, rdb: rdb, dlqMaxLen: dlqMaxLen, dlqTTL: dlqTTL}, nil
}

// PublishRawEvent implements event.OutboxPublisher.
func (o *RedisOutbox) PublishRawEvent(_ context.Context, re event.RawEvent) error {
	raw, err := sonic.Marshal(re)
	if err != nil {
		return err
	}
	msg := message.NewMessage(watermill.NewUUID(), raw)
	return o.publisher.Publish(outboxTopic, msg)
}

// PublishDLQ stores a failed pipeline run for later inspection.
func (o *RedisOutbox) PublishDLQ(ctx context.Context, pipelineName, rawEventID, errMsg string) error {
	raw, err := sonic.Marshal(map[string]string{
		"pipeline":     pipelineName,
		"raw_event_id": rawEventID,
		"error":        errMsg,
	})
	if err != nil {
		return err
	}
	msg := message.NewMessage(watermill.NewUUID(), raw)
	values, err := redisstream.DefaultMarshallerUnmarshaller{}.Marshal(dlqTopic, msg)
	if err != nil {
		return err
	}
	args := &redis.XAddArgs{Stream: dlqTopic, Values: values}
	if o.dlqMaxLen > 0 {
		args.MaxLen = o.dlqMaxLen
		args.Approx = true
	}
	if err := o.rdb.XAdd(ctx, args).Err(); err != nil {
		return err
	}
	return o.trimDLQ(ctx)
}

// QueueDepth returns approximate stream length for Health.
func (o *RedisOutbox) QueueDepth(ctx context.Context) (int64, error) {
	return o.rdb.XLen(ctx, outboxTopic).Result()
}

// PingStream reports whether Redis answers PING and the outbox stream
// can be addressed with XLEN. A missing stream is not an error (XLEN is 0).
func (o *RedisOutbox) PingStream(ctx context.Context) error {
	if err := o.rdb.Ping(ctx).Err(); err != nil {
		return err
	}
	if _, err := o.rdb.XLen(ctx, outboxTopic).Result(); err != nil {
		return err
	}
	return nil
}

// DLQEntry is one failed pipeline run stored on the lynx.pipeline_dlq stream.
type DLQEntry struct {
	ID         string
	UUID       string
	Pipeline   string
	RawEventID string
	Error      string
	Time       time.Time
}

// DLQDepth returns the approximate length of the pipeline DLQ stream.
func (o *RedisOutbox) DLQDepth(ctx context.Context) (int64, error) {
	if err := o.trimDLQ(ctx); err != nil {
		return 0, err
	}
	return o.rdb.XLen(ctx, dlqTopic).Result()
}

// ListDLQ returns DLQ messages newest first. When beforeID is set, only
// messages older than that Redis stream id are returned.
func (o *RedisOutbox) ListDLQ(ctx context.Context, beforeID string, limit int) ([]DLQEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	start := "+"
	if beforeID != "" {
		start = "(" + beforeID
	}
	if err := o.trimDLQ(ctx); err != nil {
		return nil, err
	}
	msgs, err := o.rdb.XRevRangeN(ctx, dlqTopic, start, "-", int64(limit)).Result()
	if err != nil {
		return nil, err
	}
	out := make([]DLQEntry, 0, len(msgs))
	for _, m := range msgs {
		entry, err := parseDLQStreamMessage(m)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, nil
}

// ListDLQMatching returns DLQ messages newest first, optionally restricted
// to one pipeline name. It may scan past unmatched messages to fill limit.
func (o *RedisOutbox) ListDLQMatching(ctx context.Context, pipelineName, beforeID string, limit int) ([]DLQEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 1000 {
		limit = 1000
	}
	out := make([]DLQEntry, 0, limit)
	cursor := beforeID
	for {
		batch, err := o.ListDLQ(ctx, cursor, 200)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			return out, nil
		}
		for _, entry := range batch {
			if pipelineName != "" && entry.Pipeline != pipelineName {
				continue
			}
			out = append(out, entry)
			if len(out) == limit {
				return out, nil
			}
		}
		cursor = batch[len(batch)-1].ID
		if len(batch) < 200 {
			return out, nil
		}
	}
}

func parseDLQStreamMessage(m redis.XMessage) (DLQEntry, error) {
	entry := DLQEntry{ID: m.ID, Time: streamIDTime(m.ID)}
	msg, err := redisstream.DefaultMarshallerUnmarshaller{}.Unmarshal(streamValuesAsStrings(m.Values))
	if err != nil {
		entry.Error = "invalid dlq message: " + err.Error()
		return entry, nil
	}
	entry.UUID = msg.UUID
	var body struct {
		Pipeline   string `json:"pipeline"`
		RawEventID string `json:"raw_event_id"`
		Error      string `json:"error"`
	}
	if err := sonic.Unmarshal(msg.Payload, &body); err != nil {
		entry.Error = "invalid dlq payload: " + err.Error()
		return entry, nil
	}
	entry.Pipeline = body.Pipeline
	entry.RawEventID = body.RawEventID
	entry.Error = body.Error
	return entry, nil
}

func streamValuesAsStrings(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for k, v := range values {
		switch t := v.(type) {
		case []byte:
			out[k] = string(t)
		default:
			out[k] = v
		}
	}
	return out
}

func streamIDTime(id string) time.Time {
	ms, _, _ := strings.Cut(id, "-")
	n, err := strconv.ParseInt(ms, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.UnixMilli(n).UTC()
}

// GetDLQ loads one DLQ stream message by id.
func (o *RedisOutbox) GetDLQ(ctx context.Context, id string) (DLQEntry, bool, error) {
	if id == "" {
		return DLQEntry{}, false, nil
	}
	msgs, err := o.rdb.XRange(ctx, dlqTopic, id, id).Result()
	if err != nil {
		return DLQEntry{}, false, err
	}
	if len(msgs) == 0 {
		return DLQEntry{}, false, nil
	}
	entry, err := parseDLQStreamMessage(msgs[0])
	if err != nil {
		return DLQEntry{}, false, err
	}
	return entry, true, nil
}

// DeleteDLQ removes the given stream ids and returns how many were deleted.
func (o *RedisOutbox) DeleteDLQ(ctx context.Context, ids ...string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	return o.rdb.XDel(ctx, dlqTopic, ids...).Result()
}

// ClearDLQ removes every message in the pipeline DLQ stream.
func (o *RedisOutbox) ClearDLQ(ctx context.Context) error {
	return o.rdb.Del(ctx, dlqTopic).Err()
}

func (o *RedisOutbox) trimDLQ(ctx context.Context) error {
	if o.dlqMaxLen > 0 {
		if err := o.rdb.XTrimMaxLenApprox(ctx, dlqTopic, o.dlqMaxLen, 0).Err(); err != nil {
			return err
		}
	}
	if o.dlqTTL > 0 {
		if err := o.rdb.XTrimMinIDApprox(ctx, dlqTopic, dlqTrimMinID(time.Now(), o.dlqTTL), 0).Err(); err != nil {
			return err
		}
	}
	return nil
}

func dlqTrimMinID(now time.Time, ttl time.Duration) string {
	if ttl <= 0 {
		return ""
	}
	return strconv.FormatInt(now.Add(-ttl).UnixMilli(), 10)
}

// Close closes the publisher.
func (o *RedisOutbox) Close() error {
	return o.publisher.Close()
}

// OutboxDrainer moves PG transactional outbox rows onto the Watermill stream.
type OutboxDrainer struct {
	store  *store.Store
	outbox *RedisOutbox
}

// NewOutboxDrainer constructs a PG→Redis outbox drainer.
func NewOutboxDrainer(st *store.Store, outbox *RedisOutbox) *OutboxDrainer {
	return &OutboxDrainer{store: st, outbox: outbox}
}

// Run polls unpublished outbox rows until ctx is done.
func (d *OutboxDrainer) Run(ctx context.Context) error {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			n, err := d.drainOnce(ctx)
			if err != nil && ctx.Err() == nil {
				// Sampled: a failing drain retries every tick and would flood the log.
				flog.Sampled().Error().Err(err).Msg("outbox drain")
			} else if n > 0 {
				flog.Module("outbox").Debug().Int("published", n).Msg("outbox drained")
			}
		}
	}
}

func (d *OutboxDrainer) drainOnce(ctx context.Context) (int, error) {
	rows, err := d.store.ClaimOutboxBatch(ctx, 32)
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		var re event.RawEvent
		if err := sonic.Unmarshal(row.Payload, &re); err != nil {
			return 0, fmt.Errorf("outbox %s: %w", row.ID, err)
		}
		if err := d.outbox.PublishRawEvent(ctx, re); err != nil {
			return 0, err
		}
		if err := d.store.MarkOutboxPublished(ctx, row.ID); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

// OutboxWorker consumes the Watermill stream and projects + runs pipelines.
type OutboxWorker struct {
	subscriber message.Subscriber
	events     *event.Service
	runner     *pipeline.Runner
	outbox     *RedisOutbox
}

// NewOutboxWorker constructs a Watermill consumer.
func NewOutboxWorker(rdb *redis.Client, events *event.Service, runner *pipeline.Runner, outbox *RedisOutbox) (*OutboxWorker, error) {
	sub, err := redisstream.NewSubscriber(redisstream.SubscriberConfig{
		Client:        rdb,
		Unmarshaller:  redisstream.DefaultMarshallerUnmarshaller{},
		ConsumerGroup: "lynx",
		Consumer:      "worker-1",
	}, flog.WatermillLogger)
	if err != nil {
		return nil, err
	}
	return &OutboxWorker{subscriber: sub, events: events, runner: runner, outbox: outbox}, nil
}

// Run starts the consumer loop until ctx is done.
func (w *OutboxWorker) Run(ctx context.Context) error {
	msgs, err := w.subscriber.Subscribe(ctx, outboxTopic)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-msgs:
			if !ok {
				return nil
			}
			if err := w.handle(ctx, msg); err != nil {
				flog.Module("outbox").Error().Err(err).Msg("outbox handle")
				msg.Nack()
				continue
			}
			msg.Ack()
		}
	}
}

func (w *OutboxWorker) handle(ctx context.Context, msg *message.Message) error {
	var re event.RawEvent
	if err := sonic.Unmarshal(msg.Payload, &re); err != nil {
		return err
	}
	if err := w.events.ProjectEvent(ctx, re); err != nil {
		return err
	}
	if w.runner == nil {
		return nil
	}
	result, err := w.runner.HandleRawEvent(ctx, re)
	if err != nil {
		return err
	}
	for _, f := range result.Failed {
		errMsg := ""
		if f.Err != nil {
			errMsg = f.Err.Error()
		}
		if w.outbox != nil {
			if derr := w.outbox.PublishDLQ(ctx, f.PipelineName, f.RawEventID, errMsg); derr != nil {
				return derr
			}
			// The failure detail lives in the DLQ payload; the log only
			// points at it, since pipeline errors may echo vendor bodies.
			flog.Module("outbox").Warn().Str("pipeline", f.PipelineName).Str("raw_event_id", f.RawEventID).Msg("pipeline run failed; sent to dlq")
		}
	}
	return nil
}

// Close closes the subscriber.
func (w *OutboxWorker) Close() error {
	return w.subscriber.Close()
}
