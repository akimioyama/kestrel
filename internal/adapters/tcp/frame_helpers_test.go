package tcp

import (
	"bytes"
	"encoding/binary"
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

// buildRawFrame собирает фрейм без автоподсчёта длин: все поля фикс. заголовка
// и тело берутся как есть. Нужен для невалидных фреймов, которые buildFrame собрать не может.
func buildRawFrame(magic uint16, version, frameType uint8, length uint32, body []byte) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.BigEndian, magic)
	buf.WriteByte(version)
	buf.WriteByte(frameType)
	binary.Write(&buf, binary.BigEndian, length)
	buf.Write(body)
	return buf.Bytes()
}

// uint32Bytes — число в big-endian, например для поля HeaderLength в сыром теле.
func uint32Bytes(v uint32) []byte {
	return binary.BigEndian.AppendUint32(nil, v)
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
func topicField(s string) []byte        { return buildField(fieldTopic, []byte(s)) }
func keyField(b []byte) []byte          { return buildField(fieldKey, b) }
func errorCodeField(c uint8) []byte     { return buildField(fieldErrorCode, []byte{c}) }
func errorMessageField(s string) []byte { return buildField(fieldErrorMessage, []byte(s)) }

func correlationIDField(v uint64) []byte {
	var b [correlationIDSize]byte
	binary.BigEndian.PutUint64(b[:], v)
	return buildField(fieldCorrelationID, b[:])
}

func messageIDField(v uint64) []byte {
	var b [messageIDSize]byte
	binary.BigEndian.PutUint64(b[:], v)
	return buildField(fieldMessageID, b[:])
}

// buildHeader склеивает записи полей в один блок Header.
func buildHeader(fields ...[]byte) []byte {
	var buf bytes.Buffer
	for _, f := range fields {
		buf.Write(f)
	}
	return buf.Bytes()
}
