package tcp

import (
	"context"
	"io"
	"kestrel/internal/adapters/tcp/protocol"
	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
)

// Decoder читает из потока фреймы протокола.
type Decoder interface {
	// Decode читает один фрейм. Ошибка означает, что поток повреждён или закрыт.
	Decode(reader io.Reader) (protocol.Frame, error)
}

// Encoder собирает фреймы протокола в байты.
type Encoder interface {
	// Encode собирает фрейм в байты для отправки.
	Encode(frame protocol.Frame) ([]byte, error)
}

// Mapper переводит фреймы в доменные модели и обратно.
type Mapper interface {
	// ToDomain превращает входящий фрейм в доменный запрос.
	ToDomain(frame protocol.Frame) (requests.Request, error)

	// ToTransport превращает доменный ответ во фрейм для отправки клиенту.
	ToTransport(response responses.Response) (protocol.Frame, error)

	// ToFailure превращает ошибку ToDomain в ответ клиенту.
	// Возвращает false, если ответ некому адресовать.
	ToFailure(frame protocol.Frame, err error) (responses.Failure, bool)
}

// Handler - обработчик запросов.
type Handler interface {
	// Handle обрабатывает запросы. В ctx лежит логгер сессии (ports.WithLogger).
	Handle(ctx context.Context, request requests.Request) responses.Response
}

// IDGenerator выдаёт уникальные идентификаторы.
type IDGenerator interface {
	// NextID возвращает новый ID, который ещё не выдавался.
	NextID() uint64
}
