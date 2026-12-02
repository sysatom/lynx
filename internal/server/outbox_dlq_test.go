package server

import (
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill-redisstream/pkg/redisstream"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/bytedance/sonic"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestParseDLQStreamMessage_ReadsWatermillPayload(t *testing.T) {
	raw, err := sonic.Marshal(map[string]string{
		"pipeline":     "disk-full",
		"raw_event_id": "re-1",
		"error":        "webhook 502",
	})
	require.NoError(t, err)
	msg := message.NewMessage("msg-uuid", raw)
	values, err := redisstream.DefaultMarshallerUnmarshaller{}.Marshal(dlqTopic, msg)
	require.NoError(t, err)

	entry, err := parseDLQStreamMessage(redis.XMessage{ID: "1733126400000-0", Values: values})
	require.NoError(t, err)
	require.Equal(t, "1733126400000-0", entry.ID)
	require.Equal(t, "msg-uuid", entry.UUID)
	require.Equal(t, "disk-full", entry.Pipeline)
	require.Equal(t, "re-1", entry.RawEventID)
	require.Equal(t, "webhook 502", entry.Error)
	require.True(t, entry.Time.Equal(time.UnixMilli(1733126400000).UTC()))
}

func TestParseDLQStreamMessage_AcceptsRedisStringValues(t *testing.T) {
	raw, err := sonic.Marshal(map[string]string{
		"pipeline":     "n",
		"raw_event_id": "re",
		"error":        "boom",
	})
	require.NoError(t, err)
	msg := message.NewMessage("u", raw)
	values, err := redisstream.DefaultMarshallerUnmarshaller{}.Marshal(dlqTopic, msg)
	require.NoError(t, err)
	asStrings := make(map[string]any, len(values))
	for k, v := range values {
		switch t := v.(type) {
		case []byte:
			asStrings[k] = string(t)
		default:
			asStrings[k] = v
		}
	}

	entry, err := parseDLQStreamMessage(redis.XMessage{ID: "100-1", Values: asStrings})
	require.NoError(t, err)
	require.Equal(t, "n", entry.Pipeline)
	require.Equal(t, "boom", entry.Error)
	require.True(t, entry.Time.Equal(time.UnixMilli(100).UTC()))
}

func TestParseDLQStreamMessage_KeepsRowWhenPayloadInvalid(t *testing.T) {
	msg := message.NewMessage("u", []byte("not-json"))
	values, err := redisstream.DefaultMarshallerUnmarshaller{}.Marshal(dlqTopic, msg)
	require.NoError(t, err)

	entry, err := parseDLQStreamMessage(redis.XMessage{ID: "1-0", Values: values})
	require.NoError(t, err)
	require.Equal(t, "1-0", entry.ID)
	require.Empty(t, entry.Pipeline)
	require.Contains(t, entry.Error, "invalid dlq payload")
}

func TestStreamIDTime_ParsesMillisecondID(t *testing.T) {
	require.True(t, streamIDTime("1733126400000-7").Equal(time.UnixMilli(1733126400000).UTC()))
	require.True(t, streamIDTime("bad").IsZero())
}

func TestDLQTrimMinID(t *testing.T) {
	now := time.UnixMilli(2_000_000).UTC()
	require.Empty(t, dlqTrimMinID(now, 0))
	require.Equal(t, "1999000", dlqTrimMinID(now, time.Second))
}
