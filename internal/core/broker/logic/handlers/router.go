package handlers

import (
	"context"
	"fmt"
	"kestrel/internal/core/broker/models/messages"
	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/ports"
)

// Router - верхнеуровневый обработчик запросов.
type Router struct {
	handlers map[messages.MessageType]Handler
}

// NewRouter создаёт новый Router
func NewRouter(handlers map[messages.MessageType]Handler) *Router {
	return &Router{handlers: handlers}
}

// Handle перенаправляет запрос нужному обработчику
// прокидываем контекст с логгером, который уже содержит correlationID и requestType
func (router *Router) Handle(ctx context.Context, request requests.Request) responses.Response {
	logger := ports.LoggerFrom(ctx).Scope("requestType", request.Type())
	handler, ok := router.handlers[request.Type()]

	if !ok {
		logger.Error("No handler found for request type")
		panic(fmt.Sprintf("Unexpected message type %v", request.Type()))
	}

	logger.Debug("Routing request")

	// Кладём дополненный логгер с requestType обратно в ctx.
	return handler.Handle(ports.WithLogger(ctx, logger), request)
}
