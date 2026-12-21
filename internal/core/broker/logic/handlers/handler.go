package handlers

import (
	"context"

	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
)

// Handler - обрабатчик запросов.
type Handler interface {
	// Handle обрабатывает запросы. Логгер запроса берётся из ctx.
	Handle(ctx context.Context, request requests.Request) responses.Response
}
