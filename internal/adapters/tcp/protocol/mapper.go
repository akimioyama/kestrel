package protocol

import (
	"errors"
	"kestrel/internal/core/broker/models/messages"
	"kestrel/internal/core/broker/models/messages/requests"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/models/topics"
)

// Mapper переводит фреймы протокола в доменные запросы и ответы обратно во фреймы.
type Mapper struct{}

// Ошибки, которые возвращает Mapper при маппинге.
var (
	ErrNotFoundCorrelationID = errors.New("correlationID not found")
	ErrNotFoundTopic         = errors.New("topic not found")
	ErrUnknownRequestType    = errors.New("unknown request type")
	ErrUnknownResponseType   = errors.New("unknown response type")
)

// ToDomain превращает входящий фрейм в доменный запрос.
func (m *Mapper) ToDomain(frame Frame) (requests.Request, error) {
	switch messages.MessageType(frame.Type) {
	case messages.TypeCreateTopic:
		if frame.Header.CorrelationID == nil {
			return nil, ErrNotFoundCorrelationID
		}
		if frame.Header.Topic == nil {
			return nil, ErrNotFoundTopic
		}

		name, err := topics.NewTopicName(*frame.Header.Topic)
		if err != nil {
			return nil, err
		}

		return requests.CreateTopic{
			CorrelationID: messages.CorrelationID(*frame.Header.CorrelationID),
			TopicName:     name,
		}, nil
	// новые case запросы далее по ходу добавления
	default:
		return nil, ErrUnknownRequestType
	}
}

// ToTransport превращает доменный ответ во фрейм для отправки клиенту.
func (m *Mapper) ToTransport(response responses.Response) (Frame, error) {
	switch r := response.(type) {
	case responses.Failure:
		correlationID := uint64(r.CorrelationID)
		return Frame{
			Type: uint8(messages.TypeError),
			Header: Header{
				CorrelationID: &correlationID,
				ErrorCode:     (*uint8)(&r.Code),
				ErrorMessage:  &r.Message},
		}, nil
	case responses.CreateTopicOK:
		correlationID := uint64(r.CorrelationID)
		return Frame{
			Type:   uint8(messages.TypeCreateTopicOk),
			Header: Header{CorrelationID: &correlationID},
		}, nil
	// новые case ответы далее по ходу добавления
	default:
		return Frame{}, ErrUnknownResponseType
	}
}

// ToFailure превращает ошибку ToDomain в ответ клиенту.
// Без CorrelationID клиент не сможет сопоставить ответ с запросом,
// поэтому в этом случае возвращает false: ответ некому адресовать.
func (m *Mapper) ToFailure(frame Frame, err error) (responses.Failure, bool) {
	if frame.Header.CorrelationID == nil {
		return responses.Failure{}, false
	}

	failure := responses.NewFailure(
		messages.CorrelationID(*frame.Header.CorrelationID),
		failureCode(err),
		err.Error(),
	)

	return failure, true
}

// failureCode подбирает код ошибки протокола по ошибке ToDomain.
func failureCode(err error) responses.ErrorCode {
	switch {
	case errors.Is(err, ErrUnknownRequestType):
		return responses.CodeUnknownType
	case errors.Is(err, topics.ErrInvalidTopicName):
		return responses.CodeInvalidTopicName
	default:
		return responses.CodeInvalidHeader // не хватает поля или оно некорректное
	}
}
