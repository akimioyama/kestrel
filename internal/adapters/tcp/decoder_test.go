package tcp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"kestrel/internal/core/broker/models/messages"
	"reflect"
	"testing"
)

// buildFrame собирает валидный фрейм целиком: фикс. заголовок + тело.
func buildFrame(t *testing.T, frameType uint8, header, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer

	// Фикс. заголовок: Magic (2) + Version (1) + Type (1) + Length (4).
	binary.Write(&buf, binary.BigEndian, uint16(magicCode))
	buf.WriteByte(versionCode)
	buf.WriteByte(frameType)

	// Length = сколько байт идёт ПОСЛЕ фикс. заголовка:
	// HeaderLength (4) + сам Header + Payload.
	binary.Write(&buf, binary.BigEndian, uint32(headerLengthSize+len(header)+len(payload)))

	// Начало тела — поле HeaderLength. Тоже выводим из len(header).
	binary.Write(&buf, binary.BigEndian, uint32(len(header)))

	// Собственно тело.
	buf.Write(header)
	buf.Write(payload)

	return buf.Bytes()
}

// buildField — одна запись Header: [ID | Length | Value].
func buildField(id uint8, value []byte) []byte {
	var buf bytes.Buffer
	buf.WriteByte(id)
	binary.Write(&buf, binary.BigEndian, uint16(len(value)))
	buf.Write(value)
	return buf.Bytes()
}

// Типизированные конструкторы: ID и размер гарантированы.
func topicField(s string) []byte { return buildField(fieldTopic, []byte(s)) }
func keyField(b []byte) []byte   { return buildField(fieldKey, b) }

func correlationIDField(v uint64) []byte {
	var b [correlationIDSize]byte
	binary.BigEndian.PutUint64(b[:], v)
	return buildField(fieldCorrelationID, b[:])
}

// buildHeader склеивает записи полей в один блок Header.
func buildHeader(fields ...[]byte) []byte {
	var buf bytes.Buffer
	for _, f := range fields {
		buf.Write(f)
	}
	return buf.Bytes()
}

type decoderTestCase struct {
	testName string
	input    []byte
	error    error
	expected Frame
}

func TestDecoder(test *testing.T) {
	testCases := []decoderTestCase{
		{
			"Can decode successfully",
			buildFrame(
				test,
				uint8(messages.TypeCreateTopic),
				buildHeader(topicField("orders"), correlationIDField(42)),
				nil,
			),
			nil,
			Frame{
				Type: uint8(messages.TypeCreateTopic),
				Header: Header{
					Topic:         new("orders"),
					CorrelationID: new(uint64(42)),
				},
				Payload: []byte{},
			},
		},
	}
	for _, tc := range testCases {
		test.Run(tc.testName, func(t *testing.T) {
			// Arrange
			decoder := NewDecoder(bytes.NewReader(tc.input))

			// Act
			result, err := decoder.Decode()

			// Assert
			if !errors.Is(err, tc.error) {
				t.Errorf("ToDomain(%+v) error = %v, expected %v", tc.input, err, tc.error)
			}
			if !reflect.DeepEqual(result, tc.expected) {
				t.Errorf("ToDomain(%+v) = %+v, expected %+v", tc.input, result, tc.expected)
			}
		})
	}
}
