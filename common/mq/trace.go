// copy from go-zero github.com/zeromicro/go-queue@v1.2.2/kq/internal/trace.go
package mq

import (
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/propagation"
)

var _ propagation.TextMapCarrier = (*MessageCarrier)(nil)

// MessageCarrier injects and extracts traces from a types.Message.
type MessageCarrier struct {
	msg *MessageWrapper
}

// NewMessageCarrier returns a new MessageCarrier.
func NewMessageCarrier(msg *MessageWrapper) MessageCarrier {
	return MessageCarrier{msg: msg}
}

// Get returns the value associated with the passed key.
func (m MessageCarrier) Get(key string) string {
	return m.msg.GetHeader(key)
}

// Set stores the key-value pair.
func (m MessageCarrier) Set(key string, value string) {
	m.msg.SetHeader(key, value)
}

// Keys lists the keys stored in this carrier.
func (m MessageCarrier) Keys() []string {
	out := make([]string, len(m.msg.Headers))
	for i, h := range m.msg.Headers {
		out[i] = h.Key
	}

	return out
}

type MessageWrapper struct {
	*kafka.Message
}

func NewMessageWrapper(msg *kafka.Message) *MessageWrapper {
	return &MessageWrapper{Message: msg}
}

func (m *MessageWrapper) GetHeader(key string) string {
	for _, h := range m.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func (m *MessageWrapper) SetHeader(key, val string) {
	// Ensure uniqueness of keys
	for i := 0; i < len(m.Headers); i++ {
		if m.Headers[i].Key == key {
			m.Headers = append(m.Headers[:i], m.Headers[i+1:]...)
			i--
		}
	}
	m.Headers = append(m.Headers, kafka.Header{
		Key:   key,
		Value: []byte(val),
	})
}
