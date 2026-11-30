package tcp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"kestrel/internal/core/broker/models/messages"
	"kestrel/internal/core/broker/models/messages/responses"
	"slices"
	"testing"
)

type encoderTestCase struct {
	testName    string
	input       Frame
	expectedErr error
	expected    []byte
}

// field собирает одно поле Header: [ FieldID | FieldLength (2 байта) | Value ].
func field(id uint8, value []byte) []byte {
	result := []byte{id}
	result = binary.BigEndian.AppendUint16(result, uint16(len(value)))
	return append(result, value...)
}

// frameBytes собирает весь фрейм: [ Magic | Version | Type | Length | HeaderLength | поля | Payload ].
func frameBytes(frameType uint8, fields []byte, payload []byte) []byte {
	result := binary.BigEndian.AppendUint16(nil, magicCode)
	result = append(result, versionCode, frameType)
	result = binary.BigEndian.AppendUint32(result, uint32(headerLengthSize+len(fields)+len(payload)))
	result = binary.BigEndian.AppendUint32(result, uint32(len(fields)))
	result = append(result, fields...)
	return append(result, payload...)
}

func TestEncod(test *testing.T) {
	testCases := []encoderTestCase{
		{
			"Can encod create topic ok correctly",
			Frame{
				Type:   uint8(messages.TypeCreateTopicOk),
				Header: Header{CorrelationID: new(uint64(123))},
			},
			nil,
			frameBytes(
				uint8(messages.TypeCreateTopicOk),
				field(fieldCorrelationID, binary.BigEndian.AppendUint64(nil, 123)),
				nil,
			),
		},
		{
			"Can encod failure correctly",
			Frame{
				Type: uint8(messages.TypeError),
				Header: Header{
					CorrelationID: new(uint64(123)),
					ErrorCode:     new(uint8(responses.CodeTopicExists)),
					ErrorMessage:  new("error"),
				},
			},
			nil,
			frameBytes(
				uint8(messages.TypeError),
				// Поля в том же порядке, в котором их пишет Encoder.
				slices.Concat(
					field(fieldCorrelationID, binary.BigEndian.AppendUint64(nil, 123)),
					field(fieldErrorCode, []byte{uint8(responses.CodeTopicExists)}),
					field(fieldErrorMessage, []byte("error")),
				),
				nil,
			),
		},
		{
			"Can not encod failure correctly if error code is undefined",
			Frame{
				Type: uint8(messages.TypeError),
				Header: Header{
					CorrelationID: new(uint64(123)),
					ErrorMessage:  new("error"),
				},
			},
			ErrIncompleteErrorFields,
			nil,
		},
		{
			"Can not encod failure correctly if error message is undefined",
			Frame{
				Type: uint8(messages.TypeError),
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
				t.Errorf("Encode(%+v) error = %v, expected %v", tc.input, err, tc.expectedErr)
			}
			if !bytes.Equal(result, tc.expected) {
				t.Errorf("Encode() = % x, expected % x", result, tc.expected)
			}
		})
	}
}
