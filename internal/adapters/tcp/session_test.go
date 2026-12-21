package tcp

import (
	"context"
	"errors"
	"io"
	"kestrel/internal/adapters/logging"
	"kestrel/internal/adapters/tcp/protocol"
	"kestrel/internal/core/broker/models/messages"
	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/models/topics"
	"reflect"
	"slices"
	"testing"

	"go.uber.org/zap"
)

type decodeResult struct {
	frame protocol.Frame
	error error
}

type mockDecoder struct {
	readers       []io.Reader
	decodeResults chan decodeResult
}

// newMockDecoder создаёт декодер, который по очереди вернёт results, а потом будет ждать.
func newMockDecoder(results ...decodeResult) *mockDecoder {
	decoder := &mockDecoder{decodeResults: make(chan decodeResult, len(results))}
	for _, result := range results {
		decoder.decodeResults <- result
	}
	return decoder
}

func (d *mockDecoder) Decode(reader io.Reader) (protocol.Frame, error) {
	dr, ok := <-d.decodeResults // чтобы бесконечно не начитывать фреймы и по опустошению ждать
	if !ok {
		return protocol.Frame{}, io.EOF // канал закрыт — как будто клиент отключился
	}

	d.readers = append(d.readers, reader)
	return dr.frame, dr.error
}

type mockEncoder struct {
	frames []protocol.Frame // полученные фреймы
	raw    []byte           // закодированный ответ
	error  error            // ошибка для возврата
}

func (e *mockEncoder) Encode(frame protocol.Frame) ([]byte, error) {
	e.frames = append(e.frames, frame)
	return e.raw, e.error
}

type mockMapper struct {
	request     requests.Request  // результат ToDomain
	domainError error             // ошибка ToDomain
	failure     responses.Failure // результат ToFailure
	canFail     bool              // второй результат ToFailure: есть ли кому ответить
	frame       protocol.Frame    // результат ToTransport

	toDomainFrames       []protocol.Frame     // фреймы, пришедшие в ToDomain
	toFailureErrors      []error              // ошибки, пришедшие в ToFailure
	toTransportResponses []responses.Response // ответы, пришедшие в ToTransport
}

func (m *mockMapper) ToDomain(frame protocol.Frame) (requests.Request, error) {
	m.toDomainFrames = append(m.toDomainFrames, frame)
	return m.request, m.domainError
}

func (m *mockMapper) ToFailure(frame protocol.Frame, err error) (responses.Failure, bool) {
	m.toFailureErrors = append(m.toFailureErrors, err)
	return m.failure, m.canFail
}

func (m *mockMapper) ToTransport(response responses.Response) (protocol.Frame, error) {
	m.toTransportResponses = append(m.toTransportResponses, response)
	return m.frame, nil
}

type mockConn struct {
	writedRaws [][]byte      // записи
	error      error         // ошибка для возврата
	writen     chan struct{} // закрывается после вызова Write
	closed     bool
}

func (c *mockConn) Read(p []byte) (n int, err error) {
	panic("Dont have implementation")
}

func (c *mockConn) Write(p []byte) (n int, err error) {
	if c.closed {
		return 0, errors.New("Conn closed")
	}

	c.writedRaws = append(c.writedRaws, p)
	defer close(c.writen)
	return len(p), c.error
}

func (c *mockConn) Close() error {
	if c.closed {
		return errors.New("Conn closed")
	}

	c.closed = true
	return nil
}

type mockHandler struct { // копирка с router_test, но мало ли разъедутся моки по логике
	handled  []requests.Request // обработанные запросы
	response responses.Response // ответ на запрос
}

func (h *mockHandler) Handle(ctx context.Context, request requests.Request) responses.Response {
	h.handled = append(h.handled, request)
	return h.response
}

func TestHandleRequest(test *testing.T) {
	// Arrange
	requestFrame := protocol.Frame{Type: uint8(messages.TypeCreateTopic)}
	request := requests.CreateTopic{
		CorrelationID: messages.CorrelationID(20),
		TopicName:     topics.TopicName("events"),
	}

	response := responses.CreateTopicOK{CorrelationID: messages.CorrelationID(20)}
	responseFrame := protocol.Frame{Type: uint8(messages.TypeCreateTopicOk)}
	rawResponse := []byte{4, 5, 2}

	decoder := newMockDecoder(decodeResult{frame: requestFrame, error: nil})
	defer close(decoder.decodeResults)

	mapper := &mockMapper{request: request, frame: responseFrame}
	encoder := &mockEncoder{raw: rawResponse, error: nil}
	handler := &mockHandler{response: response}
	conn := &mockConn{error: nil, writen: make(chan struct{})}

	session := NewSession(SessionID(1), decoder, encoder, mapper, handler, conn, logging.NewZapLogger(zap.NewNop()))

	// Act
	session.Run()
	<-conn.writen // завершение записи
	session.Close()

	// Assert
	select {
	case <-session.Done():
		break
	default:
		test.Errorf("Session is not closed")
	}

	if len(decoder.readers) != 1 {
		test.Fatalf("Decode %d times, expected 1", len(decoder.readers))
	}

	if decoder.readers[0] != conn {
		test.Errorf("Decode got %+v, expected %+v", decoder.readers[0], conn)
	}

	if len(mapper.toDomainFrames) != 1 {
		test.Fatalf("ToDomain %d times, expected 1", len(mapper.toDomainFrames))
	}

	if !reflect.DeepEqual(mapper.toDomainFrames[0], requestFrame) {
		test.Errorf("ToDomain got %+v, expected %+v", mapper.toDomainFrames[0], requestFrame)
	}

	if len(handler.handled) != 1 {
		test.Fatalf("Handle %d times, expected 1", len(handler.handled))
	}

	if handler.handled[0] != request {
		test.Errorf("Handle got %+v, expected %+v", handler.handled[0], request)
	}

	if len(mapper.toTransportResponses) != 1 {
		test.Fatalf("ToTransport %d times, expected 1", len(mapper.toTransportResponses))
	}

	if mapper.toTransportResponses[0] != response {
		test.Errorf("ToTransport got %+v, expected %+v", mapper.toTransportResponses[0], response)
	}

	if len(encoder.frames) != 1 {
		test.Fatalf("Encode %d times, expected 1", len(encoder.frames))
	}

	if !reflect.DeepEqual(encoder.frames[0], responseFrame) {
		test.Errorf("Encode got %+v, expected %+v", encoder.frames[0], responseFrame)
	}

	if len(conn.writedRaws) != 1 {
		test.Fatalf("Conn write %d times, expected 1", len(conn.writedRaws))
	}

	if !slices.Equal(conn.writedRaws[0], rawResponse) {
		test.Errorf("Conn write got %+v, expected %+v", conn.writedRaws[0], rawResponse)
	}

	if !conn.closed {
		test.Errorf("Connection is not closed")
	}
}

func TestInvalidRequestRespondsFailure(test *testing.T) {
	// Arrange
	domainError := errors.New("unknown request type")
	failure := responses.NewFailure(messages.CorrelationID(20), responses.CodeUnknownType, "unknown request type")

	decoder := newMockDecoder(decodeResult{frame: protocol.Frame{}, error: nil})
	defer close(decoder.decodeResults)

	mapper := &mockMapper{domainError: domainError, failure: failure, canFail: true}
	encoder := &mockEncoder{raw: []byte{1}, error: nil}
	handler := &mockHandler{}
	conn := &mockConn{error: nil, writen: make(chan struct{})}

	session := NewSession(SessionID(1), decoder, encoder, mapper, handler, conn, logging.NewZapLogger(zap.NewNop()))

	// Act
	session.Run()

	// Ждём либо записи ответа, либо закрытия сессии — иначе при ошибке тест зависнет.
	select {
	case <-conn.writen:
	case <-session.Done():
		test.Fatalf("Session closed on invalid request, expected failure response")
	}

	// Assert
	// Сессия должна остаться открытой и ждать следующий запрос.
	select {
	case <-session.Done():
		test.Errorf("Session closed after invalid request, expected to stay open")
	default:
	}

	session.Close()

	if len(handler.handled) != 0 {
		test.Errorf("Handle %d times, expected 0", len(handler.handled))
	}

	if len(mapper.toFailureErrors) != 1 {
		test.Fatalf("ToFailure %d times, expected 1", len(mapper.toFailureErrors))
	}

	if mapper.toFailureErrors[0] != domainError {
		test.Errorf("ToFailure got %v, expected %v", mapper.toFailureErrors[0], domainError)
	}

	if len(mapper.toTransportResponses) != 1 {
		test.Fatalf("ToTransport %d times, expected 1", len(mapper.toTransportResponses))
	}

	if mapper.toTransportResponses[0] != failure {
		test.Errorf("ToTransport got %+v, expected %+v", mapper.toTransportResponses[0], failure)
	}
}

func TestInvalidRequestWithoutRecipientClosesSession(test *testing.T) {
	// Arrange
	decoder := newMockDecoder(decodeResult{frame: protocol.Frame{}, error: nil})
	defer close(decoder.decodeResults)

	mapper := &mockMapper{domainError: errors.New("correlationID not found"), canFail: false}
	encoder := &mockEncoder{}
	handler := &mockHandler{}
	conn := &mockConn{error: nil, writen: make(chan struct{})}

	session := NewSession(SessionID(1), decoder, encoder, mapper, handler, conn, logging.NewZapLogger(zap.NewNop()))

	// Act
	session.Run()

	select {
	case <-session.Done():
	case <-conn.writen:
		test.Fatalf("Session wrote response, expected to close without response")
	}

	// Assert
	if len(handler.handled) != 0 {
		test.Errorf("Handle %d times, expected 0", len(handler.handled))
	}

	if len(conn.writedRaws) != 0 {
		test.Errorf("Conn write %d times, expected 0", len(conn.writedRaws))
	}

	if !conn.closed {
		test.Errorf("Connection is not closed")
	}
}

func TestDecodeErrorClosesSession(test *testing.T) {
	// Arrange
	decoder := newMockDecoder(decodeResult{frame: protocol.Frame{}, error: errors.New("invalid magic")})
	defer close(decoder.decodeResults)

	mapper := &mockMapper{}
	encoder := &mockEncoder{}
	handler := &mockHandler{}
	conn := &mockConn{error: nil, writen: make(chan struct{})}

	session := NewSession(SessionID(1), decoder, encoder, mapper, handler, conn, logging.NewZapLogger(zap.NewNop()))

	// Act
	session.Run()

	select {
	case <-session.Done():
	case <-conn.writen:
		test.Fatalf("Session wrote response, expected to close without response")
	}

	// Assert
	if len(mapper.toDomainFrames) != 0 {
		test.Errorf("ToDomain %d times, expected 0", len(mapper.toDomainFrames))
	}

	if len(conn.writedRaws) != 0 {
		test.Errorf("Conn write %d times, expected 0", len(conn.writedRaws))
	}

	if !conn.closed {
		test.Errorf("Connection is not closed")
	}
}

func TestWrite(test *testing.T) {
	// Arrange

}
