// Package binreader provides a bounds-checked cursor reader and encoding helpers
// for parsing binary game server query packets without external dependencies.
package binreader

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ErrUnexpectedEOF is returned when a read operation extends beyond the
// remaining bytes in the buffer.
var ErrUnexpectedEOF = errors.New("binreader: unexpected end of buffer")

// Reader wraps a byte slice with a sequential cursor and configurable byte order.
// It is not safe for concurrent use without external synchronization.
type Reader struct {
	buf   []byte
	off   int
	order binary.ByteOrder
}

// New creates a new Reader over buf using little-endian byte order by default.
func New(buf []byte) *Reader {
	return &Reader{
		buf:   buf,
		order: binary.LittleEndian,
	}
}

// SetOrder configures the byte order used for multi-byte integer and float reads.
func (r *Reader) SetOrder(order binary.ByteOrder) {
	if order != nil {
		r.order = order
	}
}

// Remaining returns the number of unread bytes left in the buffer.
func (r *Reader) Remaining() int {
	if r.off >= len(r.buf) {
		return 0
	}
	return len(r.buf) - r.off
}

// Done reports whether the cursor has reached the end of the buffer.
func (r *Reader) Done() bool {
	return r.off >= len(r.buf)
}

// Offset returns the current byte offset of the cursor.
func (r *Reader) Offset() int {
	return r.off
}

// Skip advances (or rewinds, if n is negative) the cursor by n bytes.
// It returns an error if the resulting offset would fall outside [0, len(buf)].
func (r *Reader) Skip(n int) error {
	next := r.off + n
	if next < 0 || next > len(r.buf) {
		return fmt.Errorf("%w: skip %d from offset %d (len %d)", ErrUnexpectedEOF, n, r.off, len(r.buf))
	}
	r.off = next
	return nil
}

// Bytes reads exactly n bytes and advances the cursor.
func (r *Reader) Bytes(n int) ([]byte, error) {
	if n < 0 || r.Remaining() < n {
		return nil, fmt.Errorf("%w: need %d bytes, have %d", ErrUnexpectedEOF, n, r.Remaining())
	}
	out := r.buf[r.off : r.off+n]
	r.off += n
	return out, nil
}

// Rest returns all remaining bytes in the buffer and advances the cursor to the end.
func (r *Reader) Rest() []byte {
	if r.Done() {
		return nil
	}
	out := r.buf[r.off:]
	r.off = len(r.buf)
	return out
}

// Uint8 reads an unsigned 8-bit integer.
func (r *Reader) Uint8() (uint8, error) {
	if r.Remaining() < 1 {
		return 0, ErrUnexpectedEOF
	}
	v := r.buf[r.off]
	r.off++
	return v, nil
}

// Uint16 reads an unsigned 16-bit integer using the configured byte order.
func (r *Reader) Uint16() (uint16, error) {
	b, err := r.Bytes(2)
	if err != nil {
		return 0, err
	}
	return r.order.Uint16(b), nil
}

// Uint32 reads an unsigned 32-bit integer using the configured byte order.
func (r *Reader) Uint32() (uint32, error) {
	b, err := r.Bytes(4)
	if err != nil {
		return 0, err
	}
	return r.order.Uint32(b), nil
}

// Uint64 reads an unsigned 64-bit integer using the configured byte order.
func (r *Reader) Uint64() (uint64, error) {
	b, err := r.Bytes(8)
	if err != nil {
		return 0, err
	}
	return r.order.Uint64(b), nil
}

// Int32 reads a signed 32-bit integer using the configured byte order.
func (r *Reader) Int32() (int32, error) {
	v, err := r.Uint32()
	if err != nil {
		return 0, err
	}
	return int32(v), nil
}

// Float32 reads an IEEE 754 32-bit floating-point number using the configured byte order.
func (r *Reader) Float32() (float32, error) {
	v, err := r.Uint32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(v), nil
}

// NullString reads bytes up to the next NUL (0x00) byte or end of buffer.
// The NUL terminator is consumed if present.
func (r *Reader) NullString() (string, error) {
	if r.Done() {
		return "", ErrUnexpectedEOF
	}
	start := r.off
	for r.off < len(r.buf) {
		if r.buf[r.off] == 0x00 {
			s := string(r.buf[start:r.off])
			r.off++
			return s, nil
		}
		r.off++
	}
	return string(r.buf[start:]), nil
}

// Line reads bytes up to the next '\n' (or end of buffer), trimming a trailing '\r'.
func (r *Reader) Line() (string, error) {
	if r.Done() {
		return "", ErrUnexpectedEOF
	}
	start := r.off
	for r.off < len(r.buf) {
		if r.buf[r.off] == '\n' {
			line := string(r.buf[start:r.off])
			r.off++
			return strings.TrimSuffix(line, "\r"), nil
		}
		r.off++
	}
	return strings.TrimSuffix(string(r.buf[start:]), "\r"), nil
}

// PascalString reads a length-prefixed string where lenBytes is 1, 2, or 4.
// lenAdjust is added to the decoded length (for example -1 in the ASE protocol,
// where the length byte includes itself).
func (r *Reader) PascalString(lenBytes int, lenAdjust int) (string, error) {
	var rawLen int
	switch lenBytes {
	case 1:
		v, err := r.Uint8()
		if err != nil {
			return "", err
		}
		rawLen = int(v)
	case 2:
		v, err := r.Uint16()
		if err != nil {
			return "", err
		}
		rawLen = int(v)
	case 4:
		v, err := r.Uint32()
		if err != nil {
			return "", err
		}
		rawLen = int(v)
	default:
		return "", fmt.Errorf("binreader: unsupported pascal length size %d", lenBytes)
	}

	n := rawLen + lenAdjust
	if n <= 0 {
		return "", nil
	}
	b, err := r.Bytes(n)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// VarInt decodes a Minecraft-style 7-bit little-endian continuation VarInt (up to 5 bytes).
func (r *Reader) VarInt() (int32, error) {
	var numRead uint
	var result uint32
	for {
		b, err := r.Uint8()
		if err != nil {
			return 0, err
		}
		value := uint32(b & 0x7F)
		result |= value << (7 * numRead)
		numRead++
		if numRead > 5 {
			return 0, errors.New("binreader: varint is too big")
		}
		if b&0x80 == 0 {
			break
		}
	}
	return int32(result), nil
}

// VarIntString reads a VarInt length prefix followed by that many UTF-8 bytes.
func (r *Reader) VarIntString() (string, error) {
	length, err := r.VarInt()
	if err != nil {
		return "", err
	}
	if length < 0 {
		return "", fmt.Errorf("binreader: negative varint string length %d", length)
	}
	b, err := r.Bytes(int(length))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// EncodeVarInt encodes a signed 32-bit integer into Minecraft VarInt format.
func EncodeVarInt(v int32) []byte {
	u := uint32(v)
	out := make([]byte, 0, 5)
	for {
		temp := byte(u & 0x7F)
		u >>= 7
		if u != 0 {
			temp |= 0x80
		}
		out = append(out, temp)
		if u == 0 {
			break
		}
	}
	return out
}

// DecodeLatin1 converts ISO-8859-1 (Latin-1) bytes into a valid UTF-8 string.
func DecodeLatin1(b []byte) string {
	if utf8.Valid(b) {
		// Fast path only if all bytes are ASCII (<0x80); otherwise Latin-1 bytes
		// 0x80..0xFF differ from multi-byte UTF-8 sequences.
		ascii := true
		for _, c := range b {
			if c >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii {
			return string(b)
		}
	}
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

// DecodeUTF16LE decodes little-endian UTF-16 / UCS-2 bytes into a UTF-8 string,
// trimming any trailing NUL characters.
func DecodeUTF16LE(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	n := len(b) / 2
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = binary.LittleEndian.Uint16(b[i*2 : i*2+2])
	}
	s := string(utf16.Decode(u16))
	return strings.TrimRight(s, "\x00")
}
