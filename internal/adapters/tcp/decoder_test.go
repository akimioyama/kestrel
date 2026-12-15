package tcp

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"testing"
)

type decoderTestCase struct {
	testName    string
	input       []byte
	expectedErr error
	expected    Frame
}

func TestDecoder(test *testing.T) {
	// Тип фрейма. Декодер Type не проверяет, а просто копирует в Frame.Type,
	// поэтому значение любое — берём одно на все кейсы.
	frameType := uint8(123)

	// Корректный фрейм: одно поле Topic = "orders", без Payload. Всего 21 байт:
	//
	//	| Magic | Ver | Type | Length      | HeaderLength | ID | Len   | Value    |
	//	| BE EF | 01  | 7B   | 00 00 00 0D | 00 00 00 09  | 01 | 00 06 | "orders" |
	//	|<---- фикс. заголовок, 8 байт --->|<---------- тело, 13 байт ----------->|
	//
	// Сам он не тестируется. От него отрезаем хвост и получаем поток,
	// оборванный посреди фрейма — как будто соединение закрылось.
	validFrame := buildFrame(
		test,
		frameType,
		buildHeader(
			topicField("orders")),
		nil,
	)

	// Битое поле Header: префикс обещает 10 байт значения, а за ним только 6.
	//
	//	| ID | Len = 10 | Value    |
	//	| 01 | 00 0A    | "orders" |  <- 6 байт вместо 10
	//
	// Нужно двум кейсам: без Payload и с Payload (см. ниже).
	overrunTopicField := append(
		[]byte{fieldTopic, 0x00, 0x0A},
		"orders"...)

	testCases := []decoderTestCase{
		// Валидный фрейм
		{
			"Can decode successfully",
			buildFrame(
				test,
				frameType,
				buildHeader(
					topicField("orders"),
					correlationIDField(42)),
				nil,
			),
			nil,
			Frame{
				Type: frameType,
				Header: Header{
					Topic:         new("orders"),
					CorrelationID: new(uint64(42)),
				},
				Payload: []byte{},
			},
		},
		// Payload не меняется: декодер просто копирует его в Frame.Payload, не проверяя содержимое.
		{
			"Can decode without changing payload",
			buildFrame(
				test,
				frameType,
				buildHeader(
					topicField("orders"),
					correlationIDField(42)),
				[]byte("payload"),
			),
			nil,
			Frame{
				Type: frameType,
				Header: Header{
					Topic:         new("orders"),
					CorrelationID: new(uint64(42)),
				},
				Payload: []byte("payload"),
			},
		},

		// Ошибки фикс. заголовка
		{
			"Can not decode if stream is empty",
			[]byte{},
			io.EOF,
			Frame{},
		},
		{
			"Can not decode if fixed header is truncated",
			// Первые 7 байт из 8: поток оборвался внутри Length.
			validFrame[:fixedHeaderSize-1],
			io.ErrUnexpectedEOF,
			Frame{},
		},
		{
			"Can not decode if magic is invalid",
			buildRawFrame(
				0xDEAD,
				versionCode,
				frameType,
				minLength,
				uint32Bytes(0),
			),
			ErrInvalidMagic,
			Frame{},
		},
		{
			"Can not decode if version is not supported",
			buildRawFrame(
				magicCode,
				versionCode+1,
				frameType,
				minLength,
				uint32Bytes(0),
			),
			ErrInvalidVersion,
			Frame{},
		},

		// Ошибки Length
		{
			"Can not decode if length is less than min length",
			buildRawFrame(
				magicCode,
				versionCode,
				frameType,
				minLength-1,
				[]byte{0, 0, 0},
			),
			ErrLengthTooSmall,
			Frame{},
		},
		{
			"Can not decode if length is greater than max length",
			buildRawFrame(
				magicCode,
				versionCode,
				frameType,
				maxLength+1,
				nil,
			),
			ErrLengthTooBig,
			Frame{},
		},
		{
			"Can not decode if body is shorter than length",
			// Без последнего байта: Length обещает 13 байт тела, а пришло 12.
			validFrame[:len(validFrame)-1],
			io.ErrUnexpectedEOF,
			Frame{},
		},

		// Ошибки HeaderLength
		{
			"Can not decode if header length is greater than max header length",
			buildFrame(
				test,
				frameType,
				make([]byte, maxHeaderLength+1),
				nil),
			ErrHeaderLengthTooBig,
			Frame{},
		},
		{
			"Can not decode if header length exceeds body",
			// Length = 8: HeaderLength (4) + 4 байта, но HeaderLength обещает 5.
			buildRawFrame(
				magicCode,
				versionCode,
				frameType,
				headerLengthSize+4,
				append(uint32Bytes(5), 0, 0, 0, 0)),
			ErrHeaderLengthTooBig,
			Frame{},
		},

		// Ошибки полей Header
		{
			"Can not decode if header field prefix is truncated",
			// После целого поля Topic идут 2 байта вместо 3-байтового префикса.
			buildFrame(
				test,
				frameType,
				buildHeader(
					topicField("orders"),
					[]byte{fieldTopic, 0x00}),
				nil),
			ErrHeaderFieldTruncated,
			Frame{},
		},
		{
			"Can not decode if header field value is truncated",
			// Header — только битое поле. Значению нужно 10 байт, а их 6,
			// и дальше в потоке ничего нет.
			buildFrame(
				test,
				frameType,
				overrunTopicField,
				nil),
			ErrHeaderFieldTruncated,
			Frame{},
		},
		{
			"Can not decode if header field value overruns into payload",
			// То же битое поле + 4 байта Payload. Если считать по телу, байт
			// хватает: 6 + 4 = ровно 10. Но последние 4 — это уже Payload,
			// а значение поля не может выходить за границу Header.
			buildFrame(
				test,
				frameType,
				overrunTopicField,
				[]byte("1234")),
			ErrHeaderFieldTruncated,
			Frame{},
		},
		{
			"Can not decode if correlation id is shorter than 8 bytes",
			buildFrame(
				test,
				frameType,
				buildHeader(
					buildField(
						fieldCorrelationID,
						[]byte{0, 0, 0, 42},
					)),
				nil),
			ErrInvalidFieldSize,
			Frame{},
		},
		{
			"Can not decode if correlation id is longer than 8 bytes",
			buildFrame(
				test,
				frameType,
				buildHeader(
					buildField(
						fieldCorrelationID,
						make([]byte, correlationIDSize+1),
					)),
				nil),
			ErrInvalidFieldSize,
			Frame{},
		},
	}

	decoder := &Decoder{}

	for _, tc := range testCases {
		test.Run(tc.testName, func(t *testing.T) {
			// Arrange
			reader := bytes.NewReader(tc.input)

			// Act
			result, err := decoder.Decode(reader)

			// Assert
			if !errors.Is(err, tc.expectedErr) {
				t.Errorf("Decode() error = %v, expected %v", err, tc.expectedErr)
			}
			if !reflect.DeepEqual(result, tc.expected) {
				t.Errorf("Decode() = %+v, expected %+v", result, tc.expected)
			}
		})
	}
}
