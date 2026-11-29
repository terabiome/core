package consumer

import (
	"io"

	"github.com/terabiome/core/runtime/messaging"
	"github.com/terabiome/core/runtime/operations"
)

type Registry interface {
	Get(name string) (operations.Operation, error)
}

type MessagingConsumer interface {
	messaging.Consumer
	io.Closer
}

type Journaler interface {
	io.Writer
	io.Closer
}

type Handler = messaging.Processor[messaging.Message]
