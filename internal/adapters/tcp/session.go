package tcp

import (
	"io"
	"kestrel/internal/core/broker/models/messages/responses"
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
}

// NewSession создаёт новую Session.
func NewSession(id SessionID, decoder Decoder, encoder Encoder, mapper Mapper, handler Handler, readWriteCloser io.ReadWriteCloser) *Session {
	return &Session{
		id:              id,
		decoder:         decoder,
		encoder:         encoder,
		mapper:          mapper,
		handler:         handler,
		readWriteCloser: readWriteCloser,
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
		go session.Close()
	}
}

// Close закрывает сессию.
func (session *Session) Close() {
	session.closureExecutor.Do(
		func() {
			session.readWriteCloser.Close()
			close(session.done)
		})
}

// Run запускает сессию.
func (session *Session) Run() {
	go session.runReader()
	go session.runWriter()

}

func (session *Session) runReader() {
	for {
		frame, err := session.decoder.Decode(session.readWriteCloser)

		if err != nil {
			// Поток повреждён или закрыт: где начинается следующий фрейм, неизвестно.
			session.Close()
			return
		}

		var response responses.Response

		request, err := session.mapper.ToDomain(frame)

		if err == nil {
			response = session.handler.Handle(request)
		} else {
			// Фрейм прочитан целиком, но запрос некорректный: поток цел, отвечаем ошибкой.
			failure, ok := session.mapper.ToFailure(frame, err)

			if !ok {
				session.Close()
				return
			}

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
			session.Close()
			return
		}

		encodedResponce, err := session.encoder.Encode(frame)

		if err != nil {
			session.Close()
			return
		}

		_, err = session.readWriteCloser.Write(encodedResponce)

		if err != nil {
			session.Close()
			return
		}
	}
}
