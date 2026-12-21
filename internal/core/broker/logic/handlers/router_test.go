package handlers

import (
	"context"
	"kestrel/internal/core/broker/models/messages"
	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/models/topics"
	"testing"
)

type mockHandler struct {
	handled  []requests.Request // обработанные запросы
	response responses.Response // ответ на запрос
}

func (h *mockHandler) Handle(ctx context.Context, request requests.Request) responses.Response {
	h.handled = append(h.handled, request)
	return h.response
}

func TestHandleRegistredMessageType(test *testing.T) {
	// Arrange
	request := requests.CreateTopic{
		CorrelationID: messages.CorrelationID(20),
		TopicName:     topics.TopicName("events"),
	}

	expectedResponse := responses.CreateTopicOK{CorrelationID: messages.CorrelationID(20)}

	targetHandler := &mockHandler{handled: make([]requests.Request, 0), response: expectedResponse}
	otherHandler := &mockHandler{handled: make([]requests.Request, 0)}

	router := NewRouter(map[messages.MessageType]Handler{
		messages.TypeCreateTopic:   targetHandler,
		messages.TypeCreateTopicOk: otherHandler})

	// Act
	response := router.Handle(context.Background(), request)

	// Assert
	if response != expectedResponse {
		test.Errorf("got %+v, expected %+v", response, expectedResponse)
	}

	if len(targetHandler.handled) != 1 {
		test.Fatalf("Invoked target handler %d times, expected 1", len(targetHandler.handled))
	}

	if targetHandler.handled[0] != request {
		test.Errorf("handled %+v, expected %+v", targetHandler.handled[0], request)
	}

	if len(otherHandler.handled) != 0 {
		test.Errorf("Invoked other handler %d times, expected 0", len(otherHandler.handled))
	}
}

func TestDoNotHandleRegistredMessageType(test *testing.T) {
	// Arrange
	request := requests.CreateTopic{
		CorrelationID: messages.CorrelationID(20),
		TopicName:     topics.TopicName("events"),
	}

	response := responses.CreateTopicOK{CorrelationID: messages.CorrelationID(20)}

	otherHandler := &mockHandler{handled: make([]requests.Request, 0), response: response}

	router := NewRouter(
		map[messages.MessageType]Handler{messages.TypeCreateTopicOk: otherHandler})

	// Assert (паника)
	defer func() {
		r := recover()
		panicked := r != nil

		if !panicked {
			test.Errorf("Expacted panic")
		}

		if len(otherHandler.handled) != 0 {
			test.Errorf("Invoked other handler %d times, expected 0", len(otherHandler.handled))
		}
	}()

	// Act
	router.Handle(context.Background(), request)
}
