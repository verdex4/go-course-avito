package kafka

import "github.com/twmb/franz-go/pkg/kgo"

type HeadersCarrier struct {
	headers *[]kgo.RecordHeader
}

func NewHeadersCarrier(headers *[]kgo.RecordHeader) *HeadersCarrier {
	return &HeadersCarrier{headers: headers}
}

func (c *HeadersCarrier) Get(key string) string {
	for _, h := range *c.headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func (c *HeadersCarrier) Set(key, value string) {
	for i, h := range *c.headers {
		if h.Key == key {
			(*c.headers)[i].Value = []byte(value)
			return
		}
	}
	*c.headers = append(*c.headers, kgo.RecordHeader{
		Key:   key,
		Value: []byte(value),
	})
}

func (c *HeadersCarrier) Keys() []string {
	keys := make([]string, len(*c.headers))
	for i, h := range *c.headers {
		keys[i] = h.Key
	}
	return keys
}
