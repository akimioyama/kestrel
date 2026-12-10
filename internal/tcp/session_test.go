package tcp

import (
	"errors"
	"io"
	"kestrel/internal/core/broker/models/messages"
	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/models/topics"
	"slices"
	"testing"
)

type decodeRequests struct {
	request requests.Request
	error   error
}

type mockDecoder struct {
	readers        []io.Reader
	decodeRequests chan decodeRequests
}

func (d *mockDecoder) Decode(reader io.Reader) (requests.Request, error) {
	dr := <-d.decodeRequests // чтобы бесконечно не начитывать сообщения и по опустошению ждать
	d.readers = append(d.readers, reader)
	return dr.request, dr.error
}

type mockEncoder struct {
	responses []responses.Response // обработанные ответы
	raw       []byte               // закодированный ответ
	error     error                // ошибка для возврата
}

func (e *mockEncoder) Encode(response responses.Response) ([]byte, error) {
	e.responses = append(e.responses, response)
	return e.raw, e.error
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

func (h *mockHandler) Handle(request requests.Request) responses.Response {
	h.handled = append(h.handled, request)
	return h.response
}

func TestHandleRequest(test *testing.T) {
	// Arrange
	request := requests.CreateTopic{
		CorrelationID: messages.CorrelationID(20),
		TopicName:     topics.TopicName("events"),
	}

	response := responses.CreateTopicOK{CorrelationID: messages.CorrelationID(20)}
	rawResponse := []byte{4, 5, 2}

	decoder := &mockDecoder{readers: make([]io.Reader, 0), decodeRequests: make(chan decodeRequests, 1)}
	decoder.decodeRequests <- decodeRequests{request: request, error: nil}
	defer close(decoder.decodeRequests)

	encoder := &mockEncoder{responses: make([]responses.Response, 0), raw: rawResponse, error: nil}
	handler := &mockHandler{handled: make([]requests.Request, 0), response: response}
	conn := &mockConn{writedRaws: make([][]byte, 0), error: nil, writen: make(chan struct{})}

	session := NewSession(SessionID(1), decoder, encoder, handler, conn)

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

	if len(encoder.responses) != 1 {
		test.Fatalf("Encode %d times, expected 1", len(encoder.responses))
	}

	if encoder.responses[0] != response {
		test.Errorf("Encode got %+v, expected %+v", encoder.responses[0], response)
	}

	if len(conn.writedRaws) != 1 {
		test.Fatalf("Encode %d times, expected 1", len(encoder.responses))
	}

	if !slices.Equal(conn.writedRaws[0], rawResponse) {
		test.Errorf("Conn write got %+v, expected %+v", conn.writedRaws[0], rawResponse)
	}

	if !conn.closed {
		test.Errorf("Connection is not closed")
	}
}

func TestWrite(test *testing.T) {
	// Arrange

}
