package tcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/ports"
	"net"
	"sync"
)

// SessionID - идентификатор сессии.
type SessionID uint64

// Session - сессия работы с подключением.
type Session struct {
	id              SessionID
	decoder         Decoder
	encoder         Encoder
	mapper          Mapper
	handler         Handler
	readWriteCloser io.ReadWriteCloser
	responces       chan responses.Response
	done            chan struct{}
	closureExecutor sync.Once
	logger          ports.Logger
}

// NewSession создаёт новую Session.
// logger должен уже содержать данные сессии (sessionID и т.п.) — сессия их не добавляет.
func NewSession(
	id SessionID,
	decoder Decoder,
	encoder Encoder,
	mapper Mapper,
	handler Handler,
	readWriteCloser io.ReadWriteCloser,
	logger ports.Logger) *Session {
	return &Session{
		id:              id,
		decoder:         decoder,
		encoder:         encoder,
		mapper:          mapper,
		handler:         handler,
		readWriteCloser: readWriteCloser,
		logger:          logger,
		responces:       make(chan responses.Response, 20), // [todo] сделать конфигурируемым параметром? что делать при переполнении очереди из-за медленной рассылки? сейчас закрытие
		done:            make(chan struct{}),
	}
}

// ID предоставляет id сессии
func (session *Session) ID() SessionID { return session.id }

// Done возвращает канал, который закрывается при закрытии сессии.
func (session *Session) Done() <-chan struct{} { return session.done }

// Write пишет ответы.
func (session *Session) Write(response responses.Response) {
	select {
	case session.responces <- response:
		return
	case <-session.done:
		return
	default:
		session.logger.Warn("Response queue is full, closing session")
		go session.Close()
	}
}

// Close закрывает сессию.
func (session *Session) Close() {
	session.closureExecutor.Do(
		func() {
			session.readWriteCloser.Close()
			close(session.done)
			session.logger.Info("Session closed")
		})
}

// Run запускает сессию.
func (session *Session) Run() {
	go session.runReader()
	go session.runWriter()

}

func (session *Session) runReader() {
	// Начало цепочки логгеров: дальше по ctx каждый слой добавляет свои поля.
	ctx := ports.WithLogger(context.Background(), session.logger)

	for {
		frame, err := session.decoder.Decode(session.readWriteCloser)

		if err != nil {
			// Поток повреждён или закрыт: где начинается следующий фрейм, неизвестно.
			if isClosedConnection(err) {
				session.logger.Debug("Connection closed")
			} else {
				session.logger.Warn("Failed to decode frame, closing session", "error", err)
			}

			session.Close()
			return
		}

		var response responses.Response

		request, err := session.mapper.ToDomain(frame)

		if err == nil {
			response = session.handler.Handle(ctx, request)
		} else {
			// Фрейм прочитан целиком, но запрос некорректный: поток цел, отвечаем ошибкой.
			failure, ok := session.mapper.ToFailure(frame, err)

			if !ok {
				session.logger.Warn("Invalid request without recipient, closing session", "error", err)
				session.Close()
				return
			}

			session.logger.Warn(
				"Invalid request, responding with failure",
				"correlationID", failure.CorrelationID,
				"error", err)
			response = failure
		}

		select {
		case <-session.done:
			return
		case session.responces <- response: // основная ветка выполнения, продолжаем цикл
		}
	}
}

func (session *Session) runWriter() {
	var response responses.Response
	for {
		select {
		case <-session.done:
			return
		case response = <-session.responces: // основная ветка выполнения, продолжаем цикл
		}

		frame, err := session.mapper.ToTransport(response)

		if err != nil {
			// Свой же ответ не смогли превратить во фрейм — это баг сервера, а не клиента.
			session.logger.Error(
				"Failed to map response, closing session",
				"responseType", fmt.Sprintf("%T", response),
				"error", err)
			session.Close()
			return
		}

		encodedResponce, err := session.encoder.Encode(frame)

		if err != nil {
			session.logger.Error("Failed to encode response, closing session", "error", err)
			session.Close()
			return
		}

		_, err = session.readWriteCloser.Write(encodedResponce)

		if err != nil {
			if !isClosedConnection(err) {
				session.logger.Warn("Failed to write response, closing session", "error", err)
			}

			session.Close()
			return
		}
	}
}

// isClosedConnection сообщает, что соединение закрыто штатно:
// клиент отключился (io.EOF) или мы сами закрыли сессию (net.ErrClosed).
func isClosedConnection(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}
