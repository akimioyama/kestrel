package handlers

import (
	"context"
	"errors"
	"fmt"

	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/models/topics"
	"kestrel/internal/core/broker/ports"
)

// CreateTopicHandler обрабатывает запросы на создание топиков.
type CreateTopicHandler struct {
	idGenerator ports.IDGenerator
	repository  ports.TopicRepository
}

// NewCreateTopicHandler создаёт новый обработчик запросов на создание топиков.
func NewCreateTopicHandler(idGenerator ports.IDGenerator, repository ports.TopicRepository) *CreateTopicHandler {
	return &CreateTopicHandler{
		idGenerator: idGenerator,
		repository:  repository,
	}
}

// Handle создаёт топик и сохраняет его в репозиторий.
func (handler *CreateTopicHandler) Handle(ctx context.Context, request requests.Request) responses.Response {
	createTopicRequest, ok := request.(requests.CreateTopic)
	logger := ports.LoggerFrom(ctx)

	if !ok {
		logger.Error("CreateTopicHandler: unexpected request type", "requestType", fmt.Sprintf("%T", request))
		panic(
			fmt.Sprintf(
				"CreateTopicHandler: unexpected request type %T",
				request))
	}

	return handler.handleCore(logger, createTopicRequest)
}

func (handler *CreateTopicHandler) handleCore(logger ports.Logger, request requests.CreateTopic) responses.Response {
	scopeLogger := logger.Scope("correlationID", request.CorrelationID)

	newTopic := topics.NewTopic(
		topics.TopicID(handler.idGenerator.NextID()),
		request.TopicName,
	)
	scopeLogger = scopeLogger.Scope("topicID", newTopic.ID, "topicName", newTopic.Name)
	scopeLogger.Debug("Create new topic")

	err := handler.repository.Add(newTopic)

	if err != nil {

		// Ожидаемый отказ — топик уже есть; всё остальное — сбой сервера.
		code := responses.CodeInternal

		if errors.Is(err, ports.ErrTopicAlreadyExists) {
			scopeLogger.Warn("Topic already exists")
			code = responses.CodeTopicExists
		} else {
			scopeLogger.Error("Failed to add topic", "error", err)
		}

		return responses.NewFailure(
			request.CorrelationID,
			code,
			fmt.Sprintf("failed to add topic: %v", err))
	}

	scopeLogger.Info("Topic created successfully")
	return responses.CreateTopicOK{
		CorrelationID: request.CorrelationID,
	}
}
