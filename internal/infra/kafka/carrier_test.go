package kafka_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	kafkainfra "github.com/verdex4/go-course-avito/internal/infra/kafka"
)

func TestHeadersCarrier_GetSet(t *testing.T) {
	headers := []kgo.RecordHeader{
		{Key: "existing", Value: []byte("value1")},
	}
	c := kafkainfra.NewHeadersCarrier(&headers)

	assert.Equal(t, "value1", c.Get("existing"))
	assert.Equal(t, "", c.Get("missing"))

	c.Set("traceparent", "00-abc-def-01")
	assert.Equal(t, "00-abc-def-01", c.Get("traceparent"))
	assert.Len(t, headers, 2)

	c.Set("existing", "value2")
	assert.Equal(t, "value2", c.Get("existing"))
	assert.Len(t, headers, 2)
}

func TestHeadersCarrier_Keys(t *testing.T) {
	headers := []kgo.RecordHeader{
		{Key: "a", Value: []byte("1")},
		{Key: "b", Value: []byte("2")},
	}
	c := kafkainfra.NewHeadersCarrier(&headers)

	keys := c.Keys()
	require.Len(t, keys, 2)
	assert.Contains(t, keys, "a")
	assert.Contains(t, keys, "b")
}

func TestHeadersCarrier_InjectExtract(t *testing.T) {
	headers := []kgo.RecordHeader{}
	c := kafkainfra.NewHeadersCarrier(&headers)

	traceParent := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	c.Set("traceparent", traceParent)

	c2 := kafkainfra.NewHeadersCarrier(&headers)
	assert.Equal(t, traceParent, c2.Get("traceparent"))
}
