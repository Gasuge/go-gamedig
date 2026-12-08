package binreader

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func TestReaderPrimitivesAndEndianness(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteByte(0xAB)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0x1234))
	_ = binary.Write(&buf, binary.BigEndian, uint32(0xDEADBEEF))
	_ = binary.Write(&buf, binary.LittleEndian, uint64(0x0102030405060708))
	_ = binary.Write(&buf, binary.LittleEndian, int32(-42))
	_ = binary.Write(&buf, binary.LittleEndian, float32(12.5))

	r := New(buf.Bytes())

	if u8, err := r.Uint8(); err != nil || u8 != 0xAB {
		t.Fatalf("Uint8 = (%x, %v), want 0xAB", u8, err)
	}
	if u16, err := r.Uint16(); err != nil || u16 != 0x1234 {
		t.Fatalf("Uint16 = (%x, %v), want 0x1234", u16, err)
	}

	r.SetOrder(binary.BigEndian)
	if u32, err := r.Uint32(); err != nil || u32 != 0xDEADBEEF {
		t.Fatalf("Uint32 BE = (%x, %v), want 0xDEADBEEF", u32, err)
	}

	r.SetOrder(binary.LittleEndian)
	if u64, err := r.Uint64(); err != nil || u64 != 0x0102030405060708 {
		t.Fatalf("Uint64 = (%x, %v)", u64, err)
	}
	if i32, err := r.Int32(); err != nil || i32 != -42 {
		t.Fatalf("Int32 = (%d, %v), want -42", i32, err)
	}
	if f32, err := r.Float32(); err != nil || math.Abs(float64(f32)-12.5) > 1e-6 {
		t.Fatalf("Float32 = (%v, %v), want 12.5", f32, err)
	}
	if !r.Done() || r.Remaining() != 0 {
		t.Fatalf("expected Done() with 0 remaining, got remaining=%d", r.Remaining())
	}
}

func TestReaderStringsAndVarInt(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("hello\x00")
	buf.WriteString("line1\r\nline2\n")
	buf.WriteByte(4) // PascalString(1, -1) => 3 bytes ("abc")
	buf.WriteString("abc")
	buf.Write(EncodeVarInt(300))
	buf.Write(EncodeVarInt(5))
	buf.WriteString("world")

	r := New(buf.Bytes())

	if s, err := r.NullString(); err != nil || s != "hello" {
		t.Fatalf("NullString = (%q, %v)", s, err)
	}
	if s, err := r.Line(); err != nil || s != "line1" {
		t.Fatalf("Line 1 = (%q, %v)", s, err)
	}
	if s, err := r.Line(); err != nil || s != "line2" {
		t.Fatalf("Line 2 = (%q, %v)", s, err)
	}
	if s, err := r.PascalString(1, -1); err != nil || s != "abc" {
		t.Fatalf("PascalString = (%q, %v)", s, err)
	}
	if v, err := r.VarInt(); err != nil || v != 300 {
		t.Fatalf("VarInt = (%d, %v), want 300", v, err)
	}
	if s, err := r.VarIntString(); err != nil || s != "world" {
		t.Fatalf("VarIntString = (%q, %v), want world", s, err)
	}
}

func TestReaderBoundsAndSkip(t *testing.T) {
	r := New([]byte{1, 2, 3})
	if err := r.Skip(2); err != nil {
		t.Fatalf("Skip(2) failed: %v", err)
	}
	if r.Offset() != 2 || r.Remaining() != 1 {
		t.Fatalf("unexpected offset=%d remaining=%d", r.Offset(), r.Remaining())
	}
	if err := r.Skip(-1); err != nil {
		t.Fatalf("Skip(-1) failed: %v", err)
	}
	if _, err := r.Uint32(); !errors.Is(err, ErrUnexpectedEOF) {
		t.Fatalf("expected ErrUnexpectedEOF, got %v", err)
	}
	if err := r.Skip(10); !errors.Is(err, ErrUnexpectedEOF) {
		t.Fatalf("expected ErrUnexpectedEOF on Skip(10), got %v", err)
	}
	if err := r.Skip(-10); !errors.Is(err, ErrUnexpectedEOF) {
		t.Fatalf("expected ErrUnexpectedEOF on Skip(-10), got %v", err)
	}
}

func TestDecodeLatin1AndUTF16LE(t *testing.T) {
	if got := DecodeLatin1([]byte{'C', 'a', 'f', 0xe9}); got != "Café" {
		t.Fatalf("DecodeLatin1 = %q, want Café", got)
	}
	// "Hi" in UTF-16LE with trailing NUL
	u16 := []byte{'H', 0, 'i', 0, 0, 0}
	if got := DecodeUTF16LE(u16); got != "Hi" {
		t.Fatalf("DecodeUTF16LE = %q, want Hi", got)
	}
}
