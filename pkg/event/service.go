package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/sysatom/lynx/pkg/redact"
)

// Service writes RawEvents and projects Events.
type Service struct {
	raw        RawEventStore
	batch      BatchRawEventStore
	events     EventStore
	outbox     OutboxPublisher
	stats      StatsStore
	catalog    *Catalog
	maxPayload int
	redact     redact.Config
	afterWrite func()
}

// NewService constructs an event service.
func NewService(raw RawEventStore, events EventStore, outbox OutboxPublisher, catalog *Catalog, maxPayload int) *Service {
	if catalog == nil {
		catalog = DefaultCatalog()
	}
	if maxPayload <= 0 {
		maxPayload = 256 << 10
	}
	svc := &Service{raw: raw, events: events, outbox: outbox, catalog: catalog, maxPayload: maxPayload}
	if b, ok := raw.(BatchRawEventStore); ok {
		svc.batch = b
	}
	return svc
}

// SetStats attaches optional rollup writer.
func (s *Service) SetStats(stats StatsStore) {
	s.stats = stats
}

// SetRedaction installs payload redaction applied before persist.
func (s *Service) SetRedaction(cfg redact.Config) {
	s.redact = cfg
}

// SetAfterWrite registers a hook invoked after a batch that created at
// least one RawEvent (used to wake the outbox drainer).
func (s *Service) SetAfterWrite(fn func()) {
	s.afterWrite = fn
}

func (s *Service) notifyAfterWrite(created bool) {
	if created && s.afterWrite != nil {
		s.afterWrite()
	}
}

// WriteResult is the outcome of one ingest item.
type WriteResult struct {
	RawEventID string `json:"raw_event_id"`
	Created    bool   `json:"created"`
}

// WriteRawEvent persists one fact idempotently and enqueues outbox when created.
func (s *Service) WriteRawEvent(ctx context.Context, item IngestItem) (WriteResult, error) {
	results, err := s.WriteRawEventBatch(ctx, []IngestItem{item})
	if err != nil {
		return WriteResult{}, err
	}
	if len(results) == 0 {
		return WriteResult{}, errors.New("empty write result")
	}
	return results[0], nil
}

// WriteRawEventBatch writes many items in one store transaction when supported.
func (s *Service) WriteRawEventBatch(ctx context.Context, items []IngestItem) ([]WriteResult, error) {
	if len(items) == 0 {
		return nil, nil
	}
	events, err := s.buildRawEvents(items)
	if err != nil {
		return nil, err
	}
	if s.batch != nil {
		return s.writeViaBatchStore(ctx, events)
	}
	return s.writeSequentially(ctx, events)
}

func (s *Service) buildRawEvents(items []IngestItem) ([]RawEvent, error) {
	now := time.Now().UTC()
	events := make([]RawEvent, 0, len(items))
	for _, item := range items {
		if err := validateItem(item, s.maxPayload); err != nil {
			return nil, err
		}
		occurred := now
		if item.OccurredAt != nil {
			occurred = item.OccurredAt.UTC()
		}
		payload := item.Payload
		if len(payload) == 0 {
			payload = json.RawMessage(`{}`)
		}
		payload = redact.Payload(payload, s.redact)
		events = append(events, RawEvent{
			ID:         uuid.NewString(),
			Source:     strings.TrimSpace(item.Source),
			ExternalID: strings.TrimSpace(item.ExternalID),
			Type:       strings.TrimSpace(item.Type),
			Payload:    payload,
			Title:      strings.TrimSpace(item.Title),
			OccurredAt: occurred,
			ReceivedAt: now,
		})
	}
	return events, nil
}

func (s *Service) writeViaBatchStore(ctx context.Context, events []RawEvent) ([]WriteResult, error) {
	batchResults, err := s.batch.InsertRawEventBatch(ctx, events)
	if err != nil {
		return nil, fmt.Errorf("insert raw event batch: %w", err)
	}
	out := make([]WriteResult, 0, len(batchResults))
	anyCreated := false
	for _, br := range batchResults {
		if br.Created && s.outbox == nil {
			if perr := s.ProjectEvent(ctx, br.RawEvent); perr != nil {
				return out, perr
			}
		}
		out = append(out, WriteResult{RawEventID: br.RawEvent.ID, Created: br.Created})
		if br.Created {
			anyCreated = true
		}
	}
	s.notifyAfterWrite(anyCreated)
	return out, nil
}

func (s *Service) writeSequentially(ctx context.Context, events []RawEvent) ([]WriteResult, error) {
	out := make([]WriteResult, 0, len(events))
	anyCreated := false
	for _, re := range events {
		stored, created, err := s.raw.InsertRawEvent(ctx, re)
		if err != nil {
			return nil, fmt.Errorf("insert raw event: %w", err)
		}
		if created && s.outbox != nil {
			if perr := s.outbox.PublishRawEvent(ctx, stored); perr != nil {
				return nil, fmt.Errorf("publish outbox: %w", perr)
			}
		} else if created && s.outbox == nil {
			if perr := s.ProjectEvent(ctx, stored); perr != nil {
				return nil, perr
			}
		}
		out = append(out, WriteResult{RawEventID: stored.ID, Created: created})
		if created {
			anyCreated = true
		}
	}
	s.notifyAfterWrite(anyCreated)
	return out, nil
}

// ProjectEvent materializes the Event row for a RawEvent.
func (s *Service) ProjectEvent(ctx context.Context, re RawEvent) error {
	if existing, err := s.events.GetEventByRawID(ctx, re.ID); err == nil && existing != nil {
		return nil
	}
	var payloadMap map[string]any
	if len(re.Payload) > 0 {
		if err := sonic.Unmarshal(re.Payload, &payloadMap); err != nil {
			payloadMap = map[string]any{}
		}
	}
	entry := s.catalog.Lookup(re.Type)
	title := s.catalog.RenderTitle(re.Type, re.Title, payloadMap)
	now := time.Now().UTC()
	ev := Event{
		ID:          uuid.NewString(),
		RawEventID:  re.ID,
		Type:        re.Type,
		Source:      re.Source,
		Icon:        IconForSource(re.Source),
		Title:       title,
		Severity:    entry.Severity,
		Status:      EventStatusUnread,
		UpstreamURL: UpstreamURL(re.Source, re.Type, re.Payload),
		OccurredAt:  re.OccurredAt,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.events.InsertEvent(ctx, ev); err != nil {
		return fmt.Errorf("insert event: %w", err)
	}
	if s.stats != nil {
		bucket := re.OccurredAt.UTC().Truncate(time.Hour)
		if err := s.stats.UpsertRollup(ctx, bucket, re.Type, re.Source, entry.Severity, 1); err != nil {
			return fmt.Errorf("upsert rollup: %w", err)
		}
	}
	return nil
}

func validateItem(item IngestItem, maxPayload int) error {
	if strings.TrimSpace(item.Source) == "" {
		return errors.New("source is required")
	}
	if strings.TrimSpace(item.ExternalID) == "" {
		return errors.New("external_id is required")
	}
	if strings.TrimSpace(item.Type) == "" {
		return errors.New("type is required")
	}
	if len(item.Payload) > maxPayload {
		return errors.New("payload exceeds max size")
	}
	if len(item.Payload) > 0 && !json.Valid(item.Payload) {
		return errors.New("payload must be valid JSON")
	}
	return nil
}
