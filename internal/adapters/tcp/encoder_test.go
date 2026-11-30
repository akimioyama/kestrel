package tcp

import (
	"bytes"
	"errors"
	"kestrel/internal/core/broker/models/messages/responses"
	"testing"
)

type encoderTestCase struct {
	testName    string
	input       Frame
	expectedErr error
	expected    []byte
}

func TestEncoder(test *testing.T) {
	// Тип фрейма. Encoder Type не проверяет, а просто пишет его в 4-й байт,
	// поэтому значение любое — берём одно на все кейсы.
	frameType := uint8(123)

	testCases := []encoderTestCase{
		{
			"Can encode frame without header and payload",
			// Header пустой: HeaderLength = 0, Length = 4 (только поле HeaderLength).
			Frame{Type: frameType},
			nil,
			buildFrame(
				test,
				frameType,
				nil,
				nil),
		},
		{
			"Can encode correlation id",
			Frame{
				Type:   frameType,
				Header: Header{CorrelationID: new(uint64(123))},
			},
			nil,
			buildFrame(
				test,
				frameType,
				buildHeader(
					correlationIDField(123)),
				nil),
		},
		{
			"Can encode error fields",
			Frame{
				Type: frameType,
				Header: Header{
					CorrelationID: new(uint64(123)),
					ErrorCode:     new(uint8(responses.CodeTopicExists)),
					ErrorMessage:  new("error"),
				},
			},
			nil,
			buildFrame(
				test,
				frameType,
				// Поля в том же порядке, в котором их пишет Encoder.
				buildHeader(
					correlationIDField(123),
					errorCodeField(uint8(responses.CodeTopicExists)),
					errorMessageField("error")),
				nil),
		},
		{
			"Can encode all fields in order with payload",
			Frame{
				Type: frameType,
				Header: Header{
					Topic:         new("orders"),
					CorrelationID: new(uint64(123)),
					Key:           []byte("key"),
					ErrorCode:     new(uint8(responses.CodeTopicExists)),
					ErrorMessage:  new("error"),
					MessageID:     new(uint64(456)),
				},
				Payload: []byte("payload"),
			},
			nil,
			buildFrame(
				test,
				frameType,
				buildHeader(
					correlationIDField(123),
					topicField("orders"),
					keyField([]byte("key")),
					messageIDField(456),
					errorCodeField(uint8(responses.CodeTopicExists)),
					errorMessageField("error")),
				[]byte("payload")),
		},
		{
			"Can not encode if error message is set without error code",
			Frame{
				Type: frameType,
				Header: Header{
					CorrelationID: new(uint64(123)),
					ErrorMessage:  new("error"),
				},
			},
			ErrIncompleteErrorFields,
			nil,
		},
		{
			"Can not encode if error code is set without error message",
			Frame{
				Type: frameType,
				Header: Header{
					CorrelationID: new(uint64(123)),
					ErrorCode:     new(uint8(responses.CodeTopicExists)),
				},
			},
			ErrIncompleteErrorFields,
			nil,
		},
	}

	for _, tc := range testCases {
		test.Run(tc.testName, func(t *testing.T) {
			// Arrange
			encoder := Encoder{}

			// Act
			result, err := encoder.Encode(tc.input)

			// Assert
			if !errors.Is(err, tc.expectedErr) {
				t.Errorf("Encode() error = %v, expected %v", err, tc.expectedErr)
			}
			if !bytes.Equal(result, tc.expected) {
				t.Errorf("Encode() = % x, expected % x", result, tc.expected)
			}
		})
	}
}
