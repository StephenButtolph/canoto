//go:generate go run github.com/StephenButtolph/canoto/canoto --internal $GOFILE

package canoto

import (
	"bytes"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/thepudds/fzgen/fuzzer"
)

type validTest[T any] struct {
	hex  string
	want T
}

func (v validTest[_]) Bytes(t *testing.T) []byte {
	bytes, err := hex.DecodeString(v.hex)
	require.NoError(t, err)
	return bytes
}

type invalidTest struct {
	hex  string
	want error
}

func (v invalidTest) Bytes(t *testing.T) []byte {
	bytes, err := hex.DecodeString(v.hex)
	require.NoError(t, err)
	return bytes
}

func TestMaxVersion(t *testing.T) {
	_, version, ok := strings.Cut(Version, ".")
	require.True(t, ok, "Version %q has no minor version", Version)
	minor, _, _ := strings.Cut(version, ".")
	require.Equal(t, strconv.Itoa(MaxVersion), minor)
}

func TestIsValid(t *testing.T) {
	valid := map[WireType]bool{
		Varint: true,
		I64:    true,
		Len:    true,
		I32:    true,
	}
	for i := range 256 {
		w := WireType(i)
		require.Equal(t, valid[w], w.isValid(), "WireType(%d)", i)
	}
}

func TestReadTag(t *testing.T) {
	type tag struct {
		fieldNumber uint32
		wireType    WireType
	}
	validTests := []validTest[tag]{
		{"00", tag{fieldNumber: 0, wireType: Varint}},
		{"01", tag{fieldNumber: 0, wireType: I64}},
		{"02", tag{fieldNumber: 0, wireType: Len}},
		{"05", tag{fieldNumber: 0, wireType: I32}},
		{"08", tag{fieldNumber: 1, wireType: Varint}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			gotField, gotType, err := r.ReadTag()
			require.NoError(err)
			require.Equal(test.want, tag{fieldNumber: gotField, wireType: gotType})
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"03", ErrInvalidWireType},
		{"04", ErrInvalidWireType},
		{"", io.ErrUnexpectedEOF},
		{"80", io.ErrUnexpectedEOF},
		{"8080", io.ErrUnexpectedEOF},
		{"808080", io.ErrUnexpectedEOF},
		{"80808080", io.ErrUnexpectedEOF},
		{"8080808080", io.ErrUnexpectedEOF},
		{"808080808080", io.ErrUnexpectedEOF},
		{"80808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080", io.ErrUnexpectedEOF},
		{"808080808080808080", io.ErrUnexpectedEOF},
		{"80808080808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080808080", ErrOverflow},
		{"ffffffffffffffffff02", ErrOverflow},
		{"8180808080808080808000", ErrOverflow},
		{"8100", ErrPaddedZeroes},
		{"818000", ErrPaddedZeroes},
		{"81808000", ErrPaddedZeroes},
		{"8180808000", ErrPaddedZeroes},
		{"818080808000", ErrPaddedZeroes},
		{"81808080808000", ErrPaddedZeroes},
		{"8180808080808000", ErrPaddedZeroes},
		{"818080808080808000", ErrPaddedZeroes},
		{"81808080808080808000", ErrPaddedZeroes},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			_, _, err := r.ReadTag()
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzSizeUint_uint8(f *testing.F)  { f.Fuzz(testSizeUint[uint8]) }
func FuzzSizeUint_uint16(f *testing.F) { f.Fuzz(testSizeUint[uint16]) }
func FuzzSizeUint_uint32(f *testing.F) { f.Fuzz(testSizeUint[uint32]) }
func FuzzSizeUint_uint64(f *testing.F) { f.Fuzz(testSizeUint[uint64]) }

func testSizeUint[T Uint](t *testing.T, v T) {
	w := &Writer{}
	w.AppendUint(v)

	size := SizeUint(v)
	require.Len(t, w.B, int(size)) //#nosec G115 // False positive
}

func FuzzCountInts_uint8(f *testing.F)  { f.Fuzz(testCountInts[uint8]) }
func FuzzCountInts_uint16(f *testing.F) { f.Fuzz(testCountInts[uint16]) }
func FuzzCountInts_uint32(f *testing.F) { f.Fuzz(testCountInts[uint32]) }
func FuzzCountInts_uint64(f *testing.F) { f.Fuzz(testCountInts[uint64]) }

func testCountInts[T Uint](t *testing.T, data []byte) {
	require := require.New(t)

	var nums []T
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	w := &Writer{}
	for _, num := range nums {
		w.AppendUint(num)
	}

	count := countInts(w.B)
	require.Len(nums, int(count)) //#nosec G115 // False positive
}

func BenchmarkCountInts(b *testing.B) {
	const maxSize = 1024
	rng := rand.New(rand.NewPCG(0, 0)) //#nosec G404 // Deterministic values keep runs comparable
	w := &Writer{}
	for len(w.B) < maxSize {
		// Randomize the lengths, not just the values. Otherwise almost all of
		// the values would be large.
		w.AppendUint(rng.Uint64() >> rng.Uint64N(64))
	}

	for _, size := range []int{1, 7, 15, maxSize} {
		bytes := w.B[:size]
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			for range b.N {
				countInts(bytes)
			}
		})
	}
}

func BenchmarkReadUint(b *testing.B) {
	patterns := []struct {
		name string
		val  uint64
	}{
		{"1_byte_int", 1},
		{"2_byte_int", 1 << 7},
		{"5_byte_int", 1 << 28},
		{"10_byte_int", 1 << 63},
	}
	for _, pattern := range patterns {
		w := &Writer{}
		w.AppendUint(pattern.val)

		// Verify that the bytes decode cleanly so that the benchmark can
		// ignore the errors.
		var v uint64
		r := Reader{B: w.B}
		require.NoError(b, r.ReadUint(&v))

		b.Run(pattern.name, func(b *testing.B) {
			for range b.N {
				r := Reader{B: w.B}
				_ = r.ReadUint(&v)
			}
		})
	}
}

func TestReadUint_uint32(t *testing.T) {
	validTests := []validTest[uint32]{
		{"00", 0},
		{"01", 1},
		{"7f", 0x7f},
		{"8001", 0x7f + 1},
		{"9601", 150},
		{"ff7f", 0x3fff},
		{"808001", 0x3fff + 1},
		{"ffff7f", 0x1fffff},
		{"80808001", 0x1fffff + 1},
		{"ffffff7f", 0xfffffff},
		{"8080808001", 0xfffffff + 1},
		{"ffffffff0f", math.MaxUint32},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got uint32
			require.NoError(r.ReadUint(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"80", io.ErrUnexpectedEOF},
		{"8080", io.ErrUnexpectedEOF},
		{"808080", io.ErrUnexpectedEOF},
		{"80808080", io.ErrUnexpectedEOF},
		{"8080808080", io.ErrUnexpectedEOF},
		{"808080808080", io.ErrUnexpectedEOF},
		{"80808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080", io.ErrUnexpectedEOF},
		{"808080808080808080", io.ErrUnexpectedEOF},
		{"80808080808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080808080", ErrOverflow},
		{"8080808080808080808080", ErrOverflow},
		{"ffffffff10", ErrOverflow},
		{"8180808080808080808000", ErrOverflow},
		{"8100", ErrPaddedZeroes},
		{"818000", ErrPaddedZeroes},
		{"81808000", ErrPaddedZeroes},
		{"8180808000", ErrPaddedZeroes},
		{"818080808000", ErrPaddedZeroes},
		{"81808080808000", ErrPaddedZeroes},
		{"8180808080808000", ErrPaddedZeroes},
		{"818080808080808000", ErrPaddedZeroes},
		{"81808080808080808000", ErrPaddedZeroes},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadUint(new(uint32))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestReadUint_uint64(t *testing.T) {
	validTests := []validTest[uint64]{
		{"00", 0},
		{"01", 1},
		{"7f", 0x7f},
		{"8001", 0x7f + 1},
		{"9601", 150},
		{"ff7f", 0x3fff},
		{"808001", 0x3fff + 1},
		{"ffff7f", 0x1fffff},
		{"80808001", 0x1fffff + 1},
		{"ffffff7f", 0xfffffff},
		{"8080808001", 0xfffffff + 1},
		{"ffffffff7f", 0x7ffffffff},
		{"808080808001", 0x7ffffffff + 1},
		{"ffffffffff7f", 0x3ffffffffff},
		{"80808080808001", 0x3ffffffffff + 1},
		{"ffffffffffff7f", 0x1ffffffffffff},
		{"8080808080808001", 0x1ffffffffffff + 1},
		{"ffffffffffffff7f", 0xffffffffffffff},
		{"808080808080808001", 0xffffffffffffff + 1},
		{"ffffffffffffffff7f", 0x7fffffffffffffff},
		{"80808080808080808001", 0x7fffffffffffffff + 1},
		{"ffffffffffffffffff01", math.MaxUint64},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got uint64
			require.NoError(r.ReadUint(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"80", io.ErrUnexpectedEOF},
		{"8080", io.ErrUnexpectedEOF},
		{"808080", io.ErrUnexpectedEOF},
		{"80808080", io.ErrUnexpectedEOF},
		{"8080808080", io.ErrUnexpectedEOF},
		{"808080808080", io.ErrUnexpectedEOF},
		{"80808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080", io.ErrUnexpectedEOF},
		{"808080808080808080", io.ErrUnexpectedEOF},
		{"80808080808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080808080", ErrOverflow},
		{"ffffffffffffffffff02", ErrOverflow},
		{"8180808080808080808000", ErrOverflow},
		{"8100", ErrPaddedZeroes},
		{"818000", ErrPaddedZeroes},
		{"81808000", ErrPaddedZeroes},
		{"8180808000", ErrPaddedZeroes},
		{"818080808000", ErrPaddedZeroes},
		{"81808080808000", ErrPaddedZeroes},
		{"8180808080808000", ErrPaddedZeroes},
		{"818080808080808000", ErrPaddedZeroes},
		{"81808080808080808000", ErrPaddedZeroes},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadUint(new(uint64))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzAppendInt_uint8(f *testing.F)  { f.Fuzz(testAppendUint[uint8]) }
func FuzzAppendInt_uint16(f *testing.F) { f.Fuzz(testAppendUint[uint16]) }
func FuzzAppendInt_uint32(f *testing.F) { f.Fuzz(testAppendUint[uint32]) }
func FuzzAppendInt_uint64(f *testing.F) { f.Fuzz(testAppendUint[uint64]) }

func testAppendUint[T Uint](t *testing.T, v T) {
	require := require.New(t)

	w := &Writer{}
	w.AppendUint(v)

	r := &Reader{B: w.B}
	var got T
	require.NoError(r.ReadUint(&got))
	require.Equal(v, got)
	require.Empty(r.B)
}

func TestReadUints_uint32(t *testing.T) {
	validTests := []validTest[[]uint32]{
		{"00", []uint32{}},
		{"0100", []uint32{0}},
		{"02ac02", []uint32{300}},
		{"05ffffffff0f", []uint32{math.MaxUint32}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []uint32
			length, err := r.ReadUints(&got)
			require.NoError(err)
			require.Equal(uint64(len(test.Bytes(t))-1), length) //#nosec G115 // False positive
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"058080808010", ErrOverflow},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			_, err := r.ReadUints(new([]uint32))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestReadUints_uint64(t *testing.T) {
	validTests := []validTest[[]uint64]{
		{"00", []uint64{}},
		{"0100", []uint64{0}},
		{"017f", []uint64{0x7f}},
		{"028001", []uint64{0x80}},
		{"03808001", []uint64{0x4000}},
		{"047f800100", []uint64{0x7f, 0x80, 0}},
		{"0affffffffffffffffff01", []uint64{math.MaxUint64}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []uint64
			length, err := r.ReadUints(&got)
			require.NoError(err)
			require.Equal(uint64(len(test.Bytes(t))-1), length) //#nosec G115 // False positive
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"01", io.ErrUnexpectedEOF},
		{"8100", ErrPaddedZeroes},
		{"0180", ErrInvalidLength},
		{"03808080", ErrInvalidLength},
		{"028000", ErrPaddedZeroes},
		{"0affffffffffffffffff02", ErrOverflow},
		{"0b8080808080808080808000", ErrOverflow},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			_, err := r.ReadUints(new([]uint64))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadUints_uint8(f *testing.F)  { f.Fuzz(testReadUints[[]uint8]) }
func FuzzReadUints_uint16(f *testing.F) { f.Fuzz(testReadUints[[]uint16]) }
func FuzzReadUints_uint32(f *testing.F) { f.Fuzz(testReadUints[[]uint32]) }
func FuzzReadUints_uint64(f *testing.F) { f.Fuzz(testReadUints[[]uint64]) }

func testReadUints[S ~[]E, E Uint](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	values := &Writer{}
	for _, num := range nums {
		values.AppendUint(num)
	}
	w := &Writer{}
	w.AppendBytes(values.B)

	r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	length, err := r.ReadUints(&got)
	require.NoError(err)
	require.Equal(uint64(len(values.B)), length) //#nosec G115 // False positive
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)

	// Dropping the last byte must invalidate the length.
	r = &Reader{B: w.B[:len(w.B)-1], MemoryRemaining: DefaultMemoryLimit}
	_, err = r.ReadUints(&got)
	require.ErrorIs(err, io.ErrUnexpectedEOF)
}

func FuzzAppendUints_uint8(f *testing.F)  { f.Fuzz(testAppendUints[[]uint8]) }
func FuzzAppendUints_uint16(f *testing.F) { f.Fuzz(testAppendUints[[]uint16]) }
func FuzzAppendUints_uint32(f *testing.F) { f.Fuzz(testAppendUints[[]uint32]) }
func FuzzAppendUints_uint64(f *testing.F) { f.Fuzz(testAppendUints[[]uint64]) }

func testAppendUints[S ~[]E, E Uint](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	// The bulk append must produce the same bytes as appending each value
	// individually.
	expected := &Writer{}
	for _, num := range nums {
		expected.AppendUint(num)
	}

	w := &Writer{}
	w.AppendUints(nums)
	require.Equal(expected.B, w.B)

	// The bulk append must round trip through the bulk read.
	prefixed := &Writer{}
	prefixed.AppendBytes(w.B)

	r := &Reader{B: prefixed.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	_, err := r.ReadUints(&got)
	require.NoError(err)
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)
}

func FuzzAppendInts_int8(f *testing.F)  { f.Fuzz(testAppendInts[[]int8]) }
func FuzzAppendInts_int16(f *testing.F) { f.Fuzz(testAppendInts[[]int16]) }
func FuzzAppendInts_int32(f *testing.F) { f.Fuzz(testAppendInts[[]int32]) }
func FuzzAppendInts_int64(f *testing.F) { f.Fuzz(testAppendInts[[]int64]) }

func testAppendInts[S ~[]E, E Int](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	// The bulk append must produce the same bytes as appending each value
	// individually.
	expected := &Writer{}
	for _, num := range nums {
		expected.AppendInt(num)
	}

	w := &Writer{}
	w.AppendInts(nums)
	require.Equal(expected.B, w.B)

	// The bulk append must round trip through the bulk read.
	prefixed := &Writer{}
	prefixed.AppendBytes(w.B)

	r := &Reader{B: prefixed.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	_, err := r.ReadInts(&got)
	require.NoError(err)
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)
}

func FuzzSizeInt_int8(f *testing.F)  { f.Fuzz(testSizeInt[int8]) }
func FuzzSizeInt_int16(f *testing.F) { f.Fuzz(testSizeInt[int16]) }
func FuzzSizeInt_int32(f *testing.F) { f.Fuzz(testSizeInt[int32]) }
func FuzzSizeInt_int64(f *testing.F) { f.Fuzz(testSizeInt[int64]) }

func testSizeInt[T Int](t *testing.T, v T) {
	w := &Writer{}
	w.AppendInt(v)

	size := SizeInt(v)
	require.Len(t, w.B, int(size)) //#nosec G115 // False positive
}

func TestReadInt_int32(t *testing.T) {
	validTests := []validTest[int32]{
		{"00", 0},
		{"01", -1},
		{"02", +1},
		{"03", -2},
		{"04", +2},
		{"05", -3},
		{"06", +3},
		{"06", +3},
		{"faffffff0f", math.MaxInt32 - 2},
		{"fbffffff0f", math.MinInt32 + 2},
		{"fcffffff0f", math.MaxInt32 - 1},
		{"fdffffff0f", math.MinInt32 + 1},
		{"feffffff0f", math.MaxInt32},
		{"ffffffff0f", math.MinInt32},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got int32
			require.NoError(r.ReadInt(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"80", io.ErrUnexpectedEOF},
		{"8080", io.ErrUnexpectedEOF},
		{"808080", io.ErrUnexpectedEOF},
		{"80808080", io.ErrUnexpectedEOF},
		{"8080808080", io.ErrUnexpectedEOF},
		{"808080808080", io.ErrUnexpectedEOF},
		{"80808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080", io.ErrUnexpectedEOF},
		{"808080808080808080", io.ErrUnexpectedEOF},
		{"80808080808080808080", io.ErrUnexpectedEOF},
		{"ffffffff10", ErrOverflow},
		{"8080808080808080808080", ErrOverflow},
		{"ffffffffffffffffff02", ErrOverflow},
		{"8180808080808080808000", ErrOverflow},
		{"8100", ErrPaddedZeroes},
		{"818000", ErrPaddedZeroes},
		{"81808000", ErrPaddedZeroes},
		{"8180808000", ErrPaddedZeroes},
		{"818080808000", ErrPaddedZeroes},
		{"81808080808000", ErrPaddedZeroes},
		{"8180808080808000", ErrPaddedZeroes},
		{"818080808080808000", ErrPaddedZeroes},
		{"81808080808080808000", ErrPaddedZeroes},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadInt(new(int32))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestReadInt_int64(t *testing.T) {
	validTests := []validTest[int64]{
		{"00", 0},
		{"01", -1},
		{"02", +1},
		{"03", -2},
		{"04", +2},
		{"05", -3},
		{"06", +3},
		{"06", +3},
		{"faffffffffffffffff01", math.MaxInt64 - 2},
		{"fbffffffffffffffff01", math.MinInt64 + 2},
		{"fcffffffffffffffff01", math.MaxInt64 - 1},
		{"fdffffffffffffffff01", math.MinInt64 + 1},
		{"feffffffffffffffff01", math.MaxInt64},
		{"ffffffffffffffffff01", math.MinInt64},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got int64
			require.NoError(r.ReadInt(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"80", io.ErrUnexpectedEOF},
		{"8080", io.ErrUnexpectedEOF},
		{"808080", io.ErrUnexpectedEOF},
		{"80808080", io.ErrUnexpectedEOF},
		{"8080808080", io.ErrUnexpectedEOF},
		{"808080808080", io.ErrUnexpectedEOF},
		{"80808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080", io.ErrUnexpectedEOF},
		{"808080808080808080", io.ErrUnexpectedEOF},
		{"80808080808080808080", io.ErrUnexpectedEOF},
		{"8080808080808080808080", ErrOverflow},
		{"ffffffffffffffffff02", ErrOverflow},
		{"8180808080808080808000", ErrOverflow},
		{"8100", ErrPaddedZeroes},
		{"818000", ErrPaddedZeroes},
		{"81808000", ErrPaddedZeroes},
		{"8180808000", ErrPaddedZeroes},
		{"818080808000", ErrPaddedZeroes},
		{"81808080808000", ErrPaddedZeroes},
		{"8180808080808000", ErrPaddedZeroes},
		{"818080808080808000", ErrPaddedZeroes},
		{"81808080808080808000", ErrPaddedZeroes},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadInt(new(int64))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzAppendInt_int8(f *testing.F)  { f.Fuzz(testAppendInt[int8]) }
func FuzzAppendInt_int16(f *testing.F) { f.Fuzz(testAppendInt[int16]) }
func FuzzAppendInt_int32(f *testing.F) { f.Fuzz(testAppendInt[int32]) }
func FuzzAppendInt_int64(f *testing.F) { f.Fuzz(testAppendInt[int64]) }

func testAppendInt[T Int](t *testing.T, v T) {
	require := require.New(t)

	w := &Writer{}
	w.AppendInt(v)

	r := &Reader{B: w.B}
	var got T
	require.NoError(r.ReadInt(&got))
	require.Equal(v, got)
	require.Empty(r.B)
}

func TestReadInts_int32(t *testing.T) {
	validTests := []validTest[[]int32]{
		{"00", []int32{}},
		{"0103", []int32{-2}},
		{"05feffffff0f", []int32{math.MaxInt32}},
		{"05ffffffff0f", []int32{math.MinInt32}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []int32
			length, err := r.ReadInts(&got)
			require.NoError(err)
			require.Equal(uint64(len(test.Bytes(t))-1), length) //#nosec G115 // False positive
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"058080808010", ErrOverflow},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			_, err := r.ReadInts(new([]int32))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestReadInts_int64(t *testing.T) {
	validTests := []validTest[[]int64]{
		{"00", []int64{}},
		{"0100", []int64{0}},
		{"0101", []int64{-1}},
		{"0102", []int64{1}},
		{"03010203", []int64{-1, 1, -2}},
		{"0afeffffffffffffffff01", []int64{math.MaxInt64}},
		{"0affffffffffffffffff01", []int64{math.MinInt64}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []int64
			length, err := r.ReadInts(&got)
			require.NoError(err)
			require.Equal(uint64(len(test.Bytes(t))-1), length) //#nosec G115 // False positive
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"01", io.ErrUnexpectedEOF},
		{"8100", ErrPaddedZeroes},
		{"0180", ErrInvalidLength},
		{"03808080", ErrInvalidLength},
		{"028000", ErrPaddedZeroes},
		{"0affffffffffffffffff02", ErrOverflow},
		{"0b8080808080808080808000", ErrOverflow},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			_, err := r.ReadInts(new([]int64))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadInts_int8(f *testing.F)  { f.Fuzz(testReadInts[[]int8]) }
func FuzzReadInts_int16(f *testing.F) { f.Fuzz(testReadInts[[]int16]) }
func FuzzReadInts_int32(f *testing.F) { f.Fuzz(testReadInts[[]int32]) }
func FuzzReadInts_int64(f *testing.F) { f.Fuzz(testReadInts[[]int64]) }

func testReadInts[S ~[]E, E Int](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	values := &Writer{}
	for _, num := range nums {
		values.AppendInt(num)
	}
	w := &Writer{}
	w.AppendBytes(values.B)

	r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	length, err := r.ReadInts(&got)
	require.NoError(err)
	require.Equal(uint64(len(values.B)), length) //#nosec G115 // False positive
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)

	// Dropping the last byte must invalidate the length.
	r = &Reader{B: w.B[:len(w.B)-1], MemoryRemaining: DefaultMemoryLimit}
	_, err = r.ReadInts(&got)
	require.ErrorIs(err, io.ErrUnexpectedEOF)
}

func TestReadFint32_int32(t *testing.T) {
	validTests := []validTest[int32]{
		{"00000080", math.MinInt32},
		{"ffffffff", -1},
		{"00000000", 0},
		{"01000000", 1},
		{"ffffff7f", math.MaxInt32},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got int32
			require.NoError(r.ReadFint32(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"00", io.ErrUnexpectedEOF},
		{"0000", io.ErrUnexpectedEOF},
		{"000000", io.ErrUnexpectedEOF},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadFint32(new(int32))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestReadFint32_uint32(t *testing.T) {
	validTests := []validTest[uint32]{
		{"00000000", 0},
		{"01000000", 1},
		{"ffffffff", math.MaxUint32},
		{"c3d2e1f0", 0xf0e1d2c3},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got uint32
			require.NoError(r.ReadFint32(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"00", io.ErrUnexpectedEOF},
		{"0000", io.ErrUnexpectedEOF},
		{"000000", io.ErrUnexpectedEOF},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadFint32(new(uint32))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzAppendFint32_int32(f *testing.F)  { f.Fuzz(testAppendFint32[int32]) }
func FuzzAppendFint32_uint32(f *testing.F) { f.Fuzz(testAppendFint32[uint32]) }

func testAppendFint32[T Int32](t *testing.T, v T) {
	require := require.New(t)

	w := &Writer{}
	w.AppendFint32(v)
	require.Len(w.B, SizeFint32)

	r := &Reader{B: w.B}
	var got T
	require.NoError(r.ReadFint32(&got))
	require.Equal(v, got)
	require.Empty(r.B)
}

func TestReadFint32s_int32(t *testing.T) {
	validTests := []validTest[[]int32]{
		{"00", []int32{}},
		{"0400000080", []int32{math.MinInt32}},
		{"08ffffffff01000000", []int32{-1, 1}},
		{"0cffffff7f0000008000000000", []int32{math.MaxInt32, math.MinInt32, 0}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []int32
			require.NoError(r.ReadFint32s(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}
}

func TestReadFint32s_uint32(t *testing.T) {
	validTests := []validTest[[]uint32]{
		{"00", []uint32{}},
		{"0401000000", []uint32{1}},
		{"0887a5c3e1ffffffff", []uint32{0xe1c3a587, math.MaxUint32}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []uint32
			require.NoError(r.ReadFint32s(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"04", io.ErrUnexpectedEOF},
		{"04000000", io.ErrUnexpectedEOF},
		{"0100", ErrInvalidLength},
		{"06000000000000", ErrInvalidLength},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			err := r.ReadFint32s(new([]uint32))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadFint32s_int32(f *testing.F)  { f.Fuzz(testReadFint32s[[]int32]) }
func FuzzReadFint32s_uint32(f *testing.F) { f.Fuzz(testReadFint32s[[]uint32]) }

func testReadFint32s[S ~[]E, E Int32](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	values := &Writer{}
	for _, num := range nums {
		values.AppendFint32(num)
	}
	w := &Writer{}
	w.AppendBytes(values.B)

	r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	require.NoError(r.ReadFint32s(&got))
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)

	// Dropping the last byte must invalidate the length.
	r = &Reader{B: w.B[:len(w.B)-1], MemoryRemaining: DefaultMemoryLimit}
	require.ErrorIs(r.ReadFint32s(&got), io.ErrUnexpectedEOF)
}

func TestReadFint32sInto(t *testing.T) {
	validTests := []validTest[[]uint32]{
		{"00", []uint32{}},
		{"0401000000", []uint32{1}},
		{"0887a5c3e1ffffffff", []uint32{0xe1c3a587, math.MaxUint32}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			got := make([]uint32, len(test.want))
			require.NoError(r.ReadFint32sInto(got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []struct {
		hex    string
		length int
		want   error
	}{
		{"", 1, io.ErrUnexpectedEOF},
		{"04", 1, io.ErrUnexpectedEOF},
		{"04000000", 1, io.ErrUnexpectedEOF},
		{"00", 1, ErrInvalidLength},
		{"0401000000", 0, ErrInvalidLength},
		{"0401000000", 2, ErrInvalidLength},
		{"0100", 1, ErrInvalidLength},
	}
	for _, test := range invalidTests {
		t.Run(test.hex+"/"+strconv.Itoa(test.length), func(t *testing.T) {
			bytes, err := hex.DecodeString(test.hex)
			require.NoError(t, err)

			r := &Reader{B: bytes}
			err = r.ReadFint32sInto(make([]uint32, test.length))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadFint32sInto_int32(f *testing.F)  { f.Fuzz(testReadFint32sInto[[]int32]) }
func FuzzReadFint32sInto_uint32(f *testing.F) { f.Fuzz(testReadFint32sInto[[]uint32]) }

func testReadFint32sInto[S ~[]E, E Int32](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	w := &Writer{}
	w.AppendFint32s(nums)

	r := &Reader{B: w.B}
	got := make(S, len(nums))
	require.NoError(r.ReadFint32sInto(got))
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)

	// Reading into a slice of any other length must fail.
	r = &Reader{B: w.B}
	require.ErrorIs(r.ReadFint32sInto(make(S, len(nums)+1)), ErrInvalidLength)
	if len(nums) > 0 {
		r = &Reader{B: w.B}
		require.ErrorIs(r.ReadFint32sInto(make(S, len(nums)-1)), ErrInvalidLength)
	}

	// Dropping the last byte must invalidate the length.
	r = &Reader{B: w.B[:len(w.B)-1]}
	require.ErrorIs(r.ReadFint32sInto(got), io.ErrUnexpectedEOF)
}

func TestAppendFint32s(t *testing.T) {
	writers := map[string]*Writer{
		"empty":            {},
		"has capacity":     {B: make([]byte, 0, 64)},
		"existing content": {B: []byte{0x2a}},
	}
	for name, w := range writers {
		t.Run(name, func(t *testing.T) {
			require := require.New(t)

			prefix := hex.EncodeToString(w.B)
			w.AppendFint32s([]uint32{1, math.MaxUint32})
			require.Equal(prefix+"0801000000ffffffff", hex.EncodeToString(w.B))
		})
	}
}

func FuzzAppendFint32s_int32(f *testing.F)  { f.Fuzz(testAppendFint32s[[]int32]) }
func FuzzAppendFint32s_uint32(f *testing.F) { f.Fuzz(testAppendFint32s[[]uint32]) }

func testAppendFint32s[S ~[]E, E Int32](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	// The bulk append must produce the same bytes as appending each value
	// individually.
	values := &Writer{}
	for _, num := range nums {
		values.AppendFint32(num)
	}
	expected := &Writer{}
	expected.AppendBytes(values.B)

	w := &Writer{}
	w.AppendFint32s(nums)
	require.Equal(expected.B, w.B)

	r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	require.NoError(r.ReadFint32s(&got))
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)
}

func TestReadFint64_int64(t *testing.T) {
	validTests := []validTest[int64]{
		{"0000000000000080", math.MinInt64},
		{"ffffffffffffffff", -1},
		{"0000000000000000", 0},
		{"0100000000000000", 1},
		{"ffffffffffffff7f", math.MaxInt64},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got int64
			require.NoError(r.ReadFint64(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"00", io.ErrUnexpectedEOF},
		{"0000", io.ErrUnexpectedEOF},
		{"000000", io.ErrUnexpectedEOF},
		{"00000000", io.ErrUnexpectedEOF},
		{"0000000000", io.ErrUnexpectedEOF},
		{"000000000000", io.ErrUnexpectedEOF},
		{"00000000000000", io.ErrUnexpectedEOF},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadFint64(new(int64))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestReadFint64_uint64(t *testing.T) {
	validTests := []validTest[uint64]{
		{"0000000000000000", 0},
		{"0100000000000000", 1},
		{"ffffffffffffffff", math.MaxUint64},
		{"8796a5b4c3d2e1f0", 0xf0e1d2c3b4a59687},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got uint64
			require.NoError(r.ReadFint64(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"00", io.ErrUnexpectedEOF},
		{"0000", io.ErrUnexpectedEOF},
		{"000000", io.ErrUnexpectedEOF},
		{"00000000", io.ErrUnexpectedEOF},
		{"0000000000", io.ErrUnexpectedEOF},
		{"000000000000", io.ErrUnexpectedEOF},
		{"00000000000000", io.ErrUnexpectedEOF},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadFint64(new(uint64))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzAppendFint64_int64(f *testing.F)  { f.Fuzz(testAppendFint64[int64]) }
func FuzzAppendFint64_uint64(f *testing.F) { f.Fuzz(testAppendFint64[uint64]) }

func testAppendFint64[T Int64](t *testing.T, v T) {
	require := require.New(t)

	w := &Writer{}
	w.AppendFint64(v)
	require.Len(w.B, SizeFint64)

	r := &Reader{B: w.B}
	var got T
	require.NoError(r.ReadFint64(&got))
	require.Equal(v, got)
	require.Empty(r.B)
}

func TestReadFint64s_int64(t *testing.T) {
	validTests := []validTest[[]int64]{
		{"00", []int64{}},
		{"080000000000000080", []int64{math.MinInt64}},
		{"10ffffffffffffffff0100000000000000", []int64{-1, 1}},
		{"18ffffffffffffff7f00000000000000800000000000000000", []int64{math.MaxInt64, math.MinInt64, 0}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []int64
			require.NoError(r.ReadFint64s(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}
}

func TestReadFint64s_uint64(t *testing.T) {
	validTests := []validTest[[]uint64]{
		{"00", []uint64{}},
		{"080100000000000000", []uint64{1}},
		{"108796a5b4c3d2e1f0ffffffffffffffff", []uint64{0xf0e1d2c3b4a59687, math.MaxUint64}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []uint64
			require.NoError(r.ReadFint64s(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"08", io.ErrUnexpectedEOF},
		{"0800000000000000", io.ErrUnexpectedEOF},
		{"0100", ErrInvalidLength},
		{"0400000000", ErrInvalidLength},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			err := r.ReadFint64s(new([]uint64))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadFint64s_int64(f *testing.F)  { f.Fuzz(testReadFint64s[[]int64]) }
func FuzzReadFint64s_uint64(f *testing.F) { f.Fuzz(testReadFint64s[[]uint64]) }

func testReadFint64s[S ~[]E, E Int64](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	values := &Writer{}
	for _, num := range nums {
		values.AppendFint64(num)
	}
	w := &Writer{}
	w.AppendBytes(values.B)

	r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	require.NoError(r.ReadFint64s(&got))
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)

	// Dropping the last byte must invalidate the length.
	r = &Reader{B: w.B[:len(w.B)-1], MemoryRemaining: DefaultMemoryLimit}
	require.ErrorIs(r.ReadFint64s(&got), io.ErrUnexpectedEOF)
}

func TestReadFint64sInto(t *testing.T) {
	validTests := []validTest[[]uint64]{
		{"00", []uint64{}},
		{"080100000000000000", []uint64{1}},
		{"108796a5b4c3d2e1f0ffffffffffffffff", []uint64{0xf0e1d2c3b4a59687, math.MaxUint64}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			got := make([]uint64, len(test.want))
			require.NoError(r.ReadFint64sInto(got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []struct {
		hex    string
		length int
		want   error
	}{
		{"", 1, io.ErrUnexpectedEOF},
		{"08", 1, io.ErrUnexpectedEOF},
		{"0800000000000000", 1, io.ErrUnexpectedEOF},
		{"00", 1, ErrInvalidLength},
		{"080100000000000000", 0, ErrInvalidLength},
		{"080100000000000000", 2, ErrInvalidLength},
		{"0400000000", 1, ErrInvalidLength},
	}
	for _, test := range invalidTests {
		t.Run(test.hex+"/"+strconv.Itoa(test.length), func(t *testing.T) {
			bytes, err := hex.DecodeString(test.hex)
			require.NoError(t, err)

			r := &Reader{B: bytes}
			err = r.ReadFint64sInto(make([]uint64, test.length))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadFint64sInto_int64(f *testing.F)  { f.Fuzz(testReadFint64sInto[[]int64]) }
func FuzzReadFint64sInto_uint64(f *testing.F) { f.Fuzz(testReadFint64sInto[[]uint64]) }

func testReadFint64sInto[S ~[]E, E Int64](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	w := &Writer{}
	w.AppendFint64s(nums)

	r := &Reader{B: w.B}
	got := make(S, len(nums))
	require.NoError(r.ReadFint64sInto(got))
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)

	// Reading into a slice of any other length must fail.
	r = &Reader{B: w.B}
	require.ErrorIs(r.ReadFint64sInto(make(S, len(nums)+1)), ErrInvalidLength)
	if len(nums) > 0 {
		r = &Reader{B: w.B}
		require.ErrorIs(r.ReadFint64sInto(make(S, len(nums)-1)), ErrInvalidLength)
	}

	// Dropping the last byte must invalidate the length.
	r = &Reader{B: w.B[:len(w.B)-1]}
	require.ErrorIs(r.ReadFint64sInto(got), io.ErrUnexpectedEOF)
}

func TestAppendFint64s(t *testing.T) {
	writers := map[string]*Writer{
		"empty":            {},
		"has capacity":     {B: make([]byte, 0, 64)},
		"existing content": {B: []byte{0x2a}},
	}
	for name, w := range writers {
		t.Run(name, func(t *testing.T) {
			require := require.New(t)

			prefix := hex.EncodeToString(w.B)
			w.AppendFint64s([]uint64{1, math.MaxUint64})
			require.Equal(prefix+"100100000000000000ffffffffffffffff", hex.EncodeToString(w.B))
		})
	}
}

func FuzzAppendFint64s_int64(f *testing.F)  { f.Fuzz(testAppendFint64s[[]int64]) }
func FuzzAppendFint64s_uint64(f *testing.F) { f.Fuzz(testAppendFint64s[[]uint64]) }

func testAppendFint64s[S ~[]E, E Int64](t *testing.T, data []byte) {
	require := require.New(t)

	var nums S
	fz := fuzzer.NewFuzzer(data)
	fz.Fill(&nums)

	// The bulk append must produce the same bytes as appending each value
	// individually.
	values := &Writer{}
	for _, num := range nums {
		values.AppendFint64(num)
	}
	expected := &Writer{}
	expected.AppendBytes(values.B)

	w := &Writer{}
	w.AppendFint64s(nums)
	require.Equal(expected.B, w.B)

	r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
	var got S
	require.NoError(r.ReadFint64s(&got))
	require.True(slices.Equal(nums, got))
	require.Empty(r.B)
}

func TestReadBool(t *testing.T) {
	validTests := []validTest[bool]{
		{"00", false},
		{"01", true},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			var got bool
			require.NoError(r.ReadBool(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"02", ErrInvalidBool},
		{"ff", ErrInvalidBool},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t)}
			err := r.ReadBool(new(bool))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestAppendBool(t *testing.T) {
	for _, b := range []bool{false, true} {
		t.Run(strconv.FormatBool(b), func(t *testing.T) {
			require := require.New(t)

			w := &Writer{}
			w.AppendBool(b)
			require.Len(w.B, SizeBool)

			r := &Reader{B: w.B}
			var got bool
			require.NoError(r.ReadBool(&got))
			require.Equal(b, got)
			require.Empty(r.B)
		})
	}
}

func TestReadBools(t *testing.T) {
	validTests := []validTest[[]bool]{
		{"00", []bool{}},
		{"0100", []bool{false}},
		{"0101", []bool{true}},
		{"03010001", []bool{true, false, true}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []bool
			require.NoError(r.ReadBools(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"01", io.ErrUnexpectedEOF},
		{"0102", ErrInvalidBool},
		{"01ff", ErrInvalidBool},
		{"03010002", ErrInvalidBool},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			err := r.ReadBools(new([]bool))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadBools(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		require := require.New(t)

		var nums []bool
		fz := fuzzer.NewFuzzer(data)
		fz.Fill(&nums)

		values := &Writer{}
		for _, num := range nums {
			values.AppendBool(num)
		}
		w := &Writer{}
		w.AppendBytes(values.B)

		r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
		var got []bool
		require.NoError(r.ReadBools(&got))
		require.True(slices.Equal(nums, got))
		require.Empty(r.B)

		// Dropping the last byte must invalidate the length.
		r = &Reader{B: w.B[:len(w.B)-1], MemoryRemaining: DefaultMemoryLimit}
		require.ErrorIs(r.ReadBools(&got), io.ErrUnexpectedEOF)
	})
}

func TestReadBoolsInto(t *testing.T) {
	validTests := []validTest[[]bool]{
		{"00", []bool{}},
		{"0100", []bool{false}},
		{"0101", []bool{true}},
		{"03010001", []bool{true, false, true}},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t)}
			got := make([]bool, len(test.want))
			require.NoError(r.ReadBoolsInto(got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []struct {
		hex    string
		length int
		want   error
	}{
		{"", 1, io.ErrUnexpectedEOF},
		{"01", 1, io.ErrUnexpectedEOF},
		{"0102", 1, ErrInvalidBool},
		{"01ff", 1, ErrInvalidBool},
		{"03010002", 3, ErrInvalidBool},
		{"00", 1, ErrInvalidLength},
		{"0101", 0, ErrInvalidLength},
		{"0101", 2, ErrInvalidLength},
		// The length is checked before the values.
		{"0102", 2, ErrInvalidLength},
	}
	for _, test := range invalidTests {
		t.Run(test.hex+"/"+strconv.Itoa(test.length), func(t *testing.T) {
			bytes, err := hex.DecodeString(test.hex)
			require.NoError(t, err)

			r := &Reader{B: bytes}
			err = r.ReadBoolsInto(make([]bool, test.length))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzReadBoolsInto(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		require := require.New(t)

		var nums []bool
		fz := fuzzer.NewFuzzer(data)
		fz.Fill(&nums)

		w := &Writer{}
		w.AppendBools(nums)

		r := &Reader{B: w.B}
		got := make([]bool, len(nums))
		require.NoError(r.ReadBoolsInto(got))
		require.True(slices.Equal(nums, got))
		require.Empty(r.B)

		// Reading into a slice of any other length must fail.
		r = &Reader{B: w.B}
		require.ErrorIs(r.ReadBoolsInto(make([]bool, len(nums)+1)), ErrInvalidLength)
		if len(nums) > 0 {
			r = &Reader{B: w.B}
			require.ErrorIs(r.ReadBoolsInto(make([]bool, len(nums)-1)), ErrInvalidLength)
		}

		// Dropping the last byte must invalidate the length.
		r = &Reader{B: w.B[:len(w.B)-1]}
		require.ErrorIs(r.ReadBoolsInto(got), io.ErrUnexpectedEOF)
	})
}

func TestAppendBools(t *testing.T) {
	writers := map[string]*Writer{
		"empty":            {},
		"has capacity":     {B: make([]byte, 0, 64)},
		"existing content": {B: []byte{0x2a}},
	}
	for name, w := range writers {
		t.Run(name, func(t *testing.T) {
			require := require.New(t)

			prefix := hex.EncodeToString(w.B)
			w.AppendBools([]bool{true, false, true})
			require.Equal(prefix+"03010001", hex.EncodeToString(w.B))
		})
	}
}

func FuzzAppendBools(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		require := require.New(t)

		var nums []bool
		fz := fuzzer.NewFuzzer(data)
		fz.Fill(&nums)

		// The bulk append must produce the same bytes as appending each value
		// individually.
		values := &Writer{}
		for _, num := range nums {
			values.AppendBool(num)
		}
		expected := &Writer{}
		expected.AppendBytes(values.B)

		w := &Writer{}
		w.AppendBools(nums)
		require.Equal(expected.B, w.B)

		r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
		var got []bool
		require.NoError(r.ReadBools(&got))
		require.True(slices.Equal(nums, got))
		require.Empty(r.B)
	})
}

func FuzzSizeBytes_string(f *testing.F) { f.Fuzz(testSizeBytes[string]) }
func FuzzSizeBytes_bytes(f *testing.F)  { f.Fuzz(testSizeBytes[[]byte]) }

func testSizeBytes[T Bytes](t *testing.T, v T) {
	w := &Writer{}
	w.AppendBytes(v)

	size := SizeBytes(v)
	require.Len(t, w.B, int(size)) //#nosec G115 // False positive
}

func FuzzCountBytes(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		require := require.New(t)

		var (
			tag   string
			bytes [][]byte
		)
		fz := fuzzer.NewFuzzer(data)
		fz.Fill(&tag, &bytes)
		if len(tag) == 0 {
			return
		}

		w := &Writer{}
		for _, v := range bytes {
			w.Append(tag)
			w.AppendBytes(v)
		}

		count, err := CountBytes(w.B, tag)
		require.NoError(err)
		require.Len(bytes, int(count)) //#nosec G115 // False positive

		// A truncated entry must report the number of entries before it.
		w.Append(tag)
		w.AppendUint(uint64(1))
		count, err = CountBytes(w.B, tag)
		require.ErrorIs(err, io.ErrUnexpectedEOF)
		require.Len(bytes, int(count)) //#nosec G115 // False positive
	})
}

func TestReadString(t *testing.T) {
	validTests := []validTest[string]{
		{"00", ""},
		{"0774657374696e67", "testing"},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got string
			require.NoError(r.ReadString(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"870074657374696e67", ErrPaddedZeroes},
		{"ffffffffffffffffff01", io.ErrUnexpectedEOF},
		{"01", io.ErrUnexpectedEOF},
		{"01C2", ErrStringNotUTF8},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			err := r.ReadString(new(string))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestReadBytes(t *testing.T) {
	validTests := []validTest[[]byte]{
		{"00", []byte{}},
		{"0774657374696e67", []byte("testing")},
	}
	for _, test := range validTests {
		t.Run(test.hex, func(t *testing.T) {
			require := require.New(t)

			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			var got []byte
			require.NoError(r.ReadBytes(&got))
			require.Equal(test.want, got)
			require.Empty(r.B)
		})
	}

	invalidTests := []invalidTest{
		{"", io.ErrUnexpectedEOF},
		{"870074657374696e67", ErrPaddedZeroes},
		{"ffffffffffffffffff01", io.ErrUnexpectedEOF},
		{"01", io.ErrUnexpectedEOF},
	}
	for _, test := range invalidTests {
		t.Run(test.hex, func(t *testing.T) {
			r := &Reader{B: test.Bytes(t), MemoryRemaining: DefaultMemoryLimit}
			err := r.ReadBytes(new([]byte))
			require.ErrorIs(t, err, test.want)
		})
	}
}

func FuzzAppendBytes_string(f *testing.F) {
	f.Fuzz(func(t *testing.T, v string) {
		if !ValidString(v) {
			return
		}

		require := require.New(t)

		w := &Writer{}
		w.AppendBytes(v)

		r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
		var got string
		require.NoError(r.ReadString(&got))
		require.Equal(v, got)
		require.Empty(r.B)
	})
}

func FuzzAppendBytes_bytes(f *testing.F) {
	f.Fuzz(func(t *testing.T, v []byte) {
		require := require.New(t)

		w := &Writer{}
		w.AppendBytes(v)

		r := &Reader{B: w.B, MemoryRemaining: DefaultMemoryLimit}
		var got []byte
		require.NoError(r.ReadBytes(&got))
		require.Equal(v, got)
		require.Empty(r.B)
	})
}

func TestIsSigned(t *testing.T) {
	require := require.New(t)

	require.True(isSigned[int8]())
	require.True(isSigned[int16]())
	require.True(isSigned[int32]())
	require.True(isSigned[int64]())

	require.False(isSigned[uint8]())
	require.False(isSigned[uint16]())
	require.False(isSigned[uint32]())
	require.False(isSigned[uint64]())
}

func TestSizeOf(t *testing.T) {
	require := require.New(t)

	require.Equal(SizeEnum8, SizeOf[int8](0))
	require.Equal(SizeEnum8, SizeOf[uint8](0))

	require.Equal(SizeEnum16, SizeOf[int16](0))
	require.Equal(SizeEnum16, SizeOf[uint16](0))

	require.Equal(SizeEnum32, SizeOf[int32](0))
	require.Equal(SizeEnum32, SizeOf[uint32](0))

	require.Equal(SizeEnum64, SizeOf[int64](0))
	require.Equal(SizeEnum64, SizeOf[uint64](0))
}

func TestIsBytesEmpty(t *testing.T) {
	require := require.New(t)

	require.True(isBytesEmpty(make([]byte, 0)))
	require.True(isBytesEmpty(make([]byte, 10)))

	require.False(isBytesEmpty([]byte{0: 1}))
	require.False(isBytesEmpty([]byte{10: 1}))
}

func TestAnyMarshalJSON_EscapesNames(t *testing.T) {
	a := Any{Fields: []AnyField{
		{Name: `f":0,"admin":true,"x`, Value: true},
		{Name: "a\\b\nc", Value: uint64(1)},
	}}
	b, err := json.Marshal(a)
	require.NoError(t, err)
	require.JSONEq(
		t,
		`{
			"f\":0,\"admin\":true,\"x":true,
			"a\\b\nc":1
		}`,
		string(b),
	)
}

func TestAnyMarshalJSON(t *testing.T) {
	a := Any{Fields: []AnyField{
		{Name: "<html>", Value: "<&>"},
		{Name: "empty", Value: Any{}},
		{Name: "nilValues", Value: []Any(nil)},
		{Name: "emptyValues", Value: []Any{}},
		{Name: "values", Value: []Any{{}, {Fields: []AnyField{{Name: "a", Value: int8(-1)}}}}},
		{Name: "nilPointers", Value: []*Any(nil)},
		{Name: "pointers", Value: []*Any{nil, {}, {Fields: []AnyField{{Name: "b", Value: []byte{1}}}}}},
		{Name: "nilBytes", Value: []byte(nil)},
		{Name: "nilStrings", Value: []string(nil)},
		{Name: "bytes", Value: []*[]byte{nil, {2}}},
	}}
	tests := []struct {
		name string
		opts []json.Options
		want string
	}{
		{
			name: "default",
			want: `{
				"<html>":"<&>",
				"empty":{},
				"nilValues":[],
				"emptyValues":[],
				"values":[{},{"a":-1}],
				"nilPointers":[],
				"pointers":[null,{},{"b":"AQ=="}],
				"nilBytes":"",
				"nilStrings":[],
				"bytes":[null,"Ag=="]
			}`,
		},
		{
			name: "nil_as_null",
			opts: []json.Options{
				json.FormatNilSliceAsNull(true),
			},
			want: `{
				"<html>":"<&>",
				"empty":{},
				"nilValues":null,
				"emptyValues":[],
				"values":[{},{"a":-1}],
				"nilPointers":null,
				"pointers":[null,{},{"b":"AQ=="}],
				"nilBytes":null,
				"nilStrings":null,
				"bytes":[null,"Ag=="]
			}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := json.Marshal(a, test.opts...)
			require.NoError(t, err)
			require.JSONEq(t, test.want, string(got))
		})
	}
}

// BenchmarkAnyMarshalJSON marshals Anys to JSON, both with every kind of value
// and with deeply nested messages.
func BenchmarkAnyMarshalJSON(b *testing.B) {
	v := fullSpecFuzzer(b)
	codec, err := NewCodec(v.DescribeCanoto())
	require.NoError(b, err)

	full, _, err := codec.Unmarshal(Reader{
		B:               v.MarshalCanoto(),
		MemoryRemaining: DefaultMemoryLimit,
		DepthLimit:      DefaultDepthLimit,
	})
	require.NoError(b, err)
	b.Run("full", func(b *testing.B) {
		for b.Loop() {
			_, _ = full.MarshalJSON()
		}
	})

	for _, depth := range []int{1, 16, 128} {
		nested := Any{Fields: []AnyField{
			{Name: "value", Value: strings.Repeat("a", 1024)},
		}}
		for range depth {
			nested = Any{Fields: []AnyField{
				{Name: "next", Value: nested},
			}}
		}
		b.Run("nested/depth="+strconv.Itoa(depth), func(b *testing.B) {
			for b.Loop() {
				_, _ = nested.MarshalJSON()
			}
		})
	}
}

type SpecFuzzer struct {
	Int8           int8                        `canoto:"int,1"`
	Int16          int16                       `canoto:"int,2"`
	Int32          int32                       `canoto:"int,3"`
	Int64          int64                       `canoto:"int,4"`
	Uint8          uint8                       `canoto:"uint,5"`
	Uint16         uint16                      `canoto:"uint,6"`
	Uint32         uint32                      `canoto:"uint,7"`
	Uint64         uint64                      `canoto:"uint,8"`
	Sfixed32       int32                       `canoto:"fint32,9"`
	Fixed32        uint32                      `canoto:"fint32,10"`
	Sfixed64       int64                       `canoto:"fint64,11"`
	Fixed64        uint64                      `canoto:"fint64,12"`
	Bool           bool                        `canoto:"bool,13"`
	String         string                      `canoto:"string,14"`
	Bytes          []byte                      `canoto:"bytes,15"`
	FixedBytes     [32]byte                    `canoto:"fixed bytes,16"`
	Value          LargestFieldNumber[uint32]  `canoto:"value,17"`
	Pointer        *LargestFieldNumber[uint32] `canoto:"pointer,18"`
	OneOf          *OneOf                      `canoto:"pointer,19"`
	Recursive      *SpecFuzzer                 `canoto:"pointer,20"`
	ValueRecursive *SpecFuzzerPointer          `canoto:"pointer,21"`

	RepeatedInt8           []int8                        `canoto:"repeated int,22"`
	RepeatedInt16          []int16                       `canoto:"repeated int,23"`
	RepeatedInt32          []int32                       `canoto:"repeated int,24"`
	RepeatedInt64          []int64                       `canoto:"repeated int,25"`
	RepeatedUint8          []uint8                       `canoto:"repeated uint,26"`
	RepeatedUint16         []uint16                      `canoto:"repeated uint,27"`
	RepeatedUint32         []uint32                      `canoto:"repeated uint,28"`
	RepeatedUint64         []uint64                      `canoto:"repeated uint,29"`
	RepeatedSfixed32       []int32                       `canoto:"repeated fint32,30"`
	RepeatedFixed32        []uint32                      `canoto:"repeated fint32,31"`
	RepeatedSfixed64       []int64                       `canoto:"repeated fint64,32"`
	RepeatedFixed64        []uint64                      `canoto:"repeated fint64,33"`
	RepeatedBool           []bool                        `canoto:"repeated bool,34"`
	RepeatedString         []string                      `canoto:"repeated string,35"`
	RepeatedBytes          [][]byte                      `canoto:"repeated bytes,36"`
	RepeatedFixedBytes     [][32]byte                    `canoto:"repeated fixed bytes,37"`
	RepeatedValue          []LargestFieldNumber[uint32]  `canoto:"repeated value,38"`
	RepeatedPointer        []*LargestFieldNumber[uint32] `canoto:"repeated pointer,39"`
	RepeatedOneOf          []*OneOf                      `canoto:"repeated pointer,40"`
	RepeatedRecursive      []*SpecFuzzer                 `canoto:"repeated pointer,41"`
	RepeatedValueRecursive []*SpecFuzzerPointer          `canoto:"repeated pointer,42"`

	FixedRepeatedInt8           [3]int8                        `canoto:"fixed repeated int,43"`
	FixedRepeatedInt16          [3]int16                       `canoto:"fixed repeated int,44"`
	FixedRepeatedInt32          [3]int32                       `canoto:"fixed repeated int,45"`
	FixedRepeatedInt64          [3]int64                       `canoto:"fixed repeated int,46"`
	FixedRepeatedUint8          [3]uint8                       `canoto:"fixed repeated uint,47"`
	FixedRepeatedUint16         [3]uint16                      `canoto:"fixed repeated uint,48"`
	FixedRepeatedUint32         [3]uint32                      `canoto:"fixed repeated uint,49"`
	FixedRepeatedUint64         [3]uint64                      `canoto:"fixed repeated uint,50"`
	FixedRepeatedSfixed32       [3]int32                       `canoto:"fixed repeated fint32,51"`
	FixedRepeatedFixed32        [3]uint32                      `canoto:"fixed repeated fint32,52"`
	FixedRepeatedSfixed64       [3]int64                       `canoto:"fixed repeated fint64,53"`
	FixedRepeatedFixed64        [3]uint64                      `canoto:"fixed repeated fint64,54"`
	FixedRepeatedBool           [3]bool                        `canoto:"fixed repeated bool,55"`
	FixedRepeatedString         [3]string                      `canoto:"fixed repeated string,56"`
	FixedRepeatedBytes          [3][]byte                      `canoto:"fixed repeated bytes,57"`
	FixedRepeatedFixedBytes     [3][32]byte                    `canoto:"fixed repeated fixed bytes,58"`
	FixedRepeatedValue          [3]LargestFieldNumber[uint32]  `canoto:"fixed repeated value,59"`
	FixedRepeatedPointer        [3]*LargestFieldNumber[uint32] `canoto:"fixed repeated pointer,60"`
	FixedRepeatedOneOf          [3]*OneOf                      `canoto:"fixed repeated pointer,61"`
	FixedRepeatedRecursive      [3]*SpecFuzzer                 `canoto:"fixed repeated pointer,62"`
	FixedRepeatedValueRecursive [3]*SpecFuzzerPointer          `canoto:"fixed repeated pointer,63"`

	canotoData canotoData_SpecFuzzer
}

func fullSpecFuzzer(tb testing.TB) SpecFuzzer {
	v := SpecFuzzer{
		Int8:       -31,
		Int16:      -2164,
		Int32:      -12786345,
		Int64:      98761243,
		Uint8:      254,
		Uint16:     21645,
		Uint32:     32485976,
		Uint64:     287634,
		Sfixed32:   -21348976,
		Fixed32:    98765234,
		Sfixed64:   98756432,
		Fixed64:    1234576,
		Bool:       true,
		String:     "hi my name is Bob",
		Bytes:      []byte("hi my name is Bob too"),
		FixedBytes: [32]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32},
		Value:      LargestFieldNumber[uint32]{Uint: 216457},
		Pointer:    &LargestFieldNumber[uint32]{Uint: 216457},
		OneOf:      &OneOf{A1: 1, B2: 2, C: 3, D: 4},

		RepeatedInt8:       []int8{1, 2, 3},
		RepeatedInt16:      []int16{1, 2, 3},
		RepeatedInt32:      []int32{1, 2, 3},
		RepeatedInt64:      []int64{1, 2, 3},
		RepeatedUint8:      []uint8{1, 2, 3},
		RepeatedUint16:     []uint16{1, 2, 3},
		RepeatedUint32:     []uint32{1, 2, 3},
		RepeatedUint64:     []uint64{1, 2, 3},
		RepeatedSfixed32:   []int32{1, 2, 3},
		RepeatedFixed32:    []uint32{1, 2, 3},
		RepeatedSfixed64:   []int64{1, 2, 3},
		RepeatedFixed64:    []uint64{1, 2, 3},
		RepeatedBool:       []bool{true, false, true},
		RepeatedString:     []string{"hi", "my", "name", "is", "Bob"},
		RepeatedBytes:      [][]byte{{1, 2, 3}, {4, 5, 6}},
		RepeatedFixedBytes: [][32]byte{{1, 2, 3}, {4, 5, 6}},
		RepeatedValue:      []LargestFieldNumber[uint32]{{Uint: 123455}, {Uint: 876523}},
		RepeatedPointer:    []*LargestFieldNumber[uint32]{{Uint: 123455}, nil, {}},
		RepeatedOneOf:      []*OneOf{{A1: 1}, {A2: 5}},

		FixedRepeatedInt8:       [3]int8{1, 2, 3},
		FixedRepeatedInt16:      [3]int16{1, 2, 3},
		FixedRepeatedInt32:      [3]int32{1, 2, 3},
		FixedRepeatedInt64:      [3]int64{1, 2, 3},
		FixedRepeatedUint8:      [3]uint8{1, 2, 3},
		FixedRepeatedUint16:     [3]uint16{1, 2, 3},
		FixedRepeatedUint32:     [3]uint32{1, 2, 3},
		FixedRepeatedUint64:     [3]uint64{1, 2, 3},
		FixedRepeatedSfixed32:   [3]int32{1, 2, 3},
		FixedRepeatedFixed32:    [3]uint32{1, 2, 3},
		FixedRepeatedSfixed64:   [3]int64{1, 2, 3},
		FixedRepeatedFixed64:    [3]uint64{1, 2, 3},
		FixedRepeatedBool:       [3]bool{true, true, true},
		FixedRepeatedString:     [3]string{"a", "b", "c"},
		FixedRepeatedBytes:      [3][]byte{{1, 2}, {3, 4}, {5, 6}},
		FixedRepeatedFixedBytes: [3][32]byte{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}},
		FixedRepeatedValue:      [3]LargestFieldNumber[uint32]{{Uint: 1}, {Uint: 2}, {Uint: 3}},
		FixedRepeatedPointer:    [3]*LargestFieldNumber[uint32]{{Uint: 1}, nil, {}},
		FixedRepeatedOneOf:      [3]*OneOf{{A1: 1}, {B1: 2}, {C: 3}},
	}
	b := v.MarshalCanoto()

	v.ValueRecursive = &SpecFuzzerPointer{}
	require.NoError(tb, v.ValueRecursive.Value.UnmarshalCanoto(b))
	v.RepeatedValueRecursive = []*SpecFuzzerPointer{v.ValueRecursive, nil, {}}
	v.FixedRepeatedValueRecursive = [3]*SpecFuzzerPointer{v.ValueRecursive, nil, {}}

	v.Recursive = &v.ValueRecursive.Value
	v.RepeatedRecursive = []*SpecFuzzer{v.Recursive, nil, {}}
	v.FixedRepeatedRecursive = [3]*SpecFuzzer{v.Recursive, nil, {}}
	return v
}

type LargestFieldNumber[T Uint] struct {
	Uint T `canoto:"uint,536870911" json:"Uint,omitempty"`

	canotoData canotoData_LargestFieldNumber
}

type SpecFuzzerPointer struct {
	Value SpecFuzzer `canoto:"value,1"`

	canotoData canotoData_SpecFuzzerPointer
}

type OneOf struct {
	A1 int32 `canoto:"int,1,A" json:"A1,omitempty"`
	B1 int32 `canoto:"int,3,B" json:"B1,omitempty"`
	B2 int64 `canoto:"int,4,B" json:"B2,omitempty"`
	C  int32 `canoto:"int,5"   json:"C,omitempty"`
	D  int64 `canoto:"int,6"   json:"D,omitempty"`
	A2 int64 `canoto:"int,7,A" json:"A2,omitempty"`

	canotoData canotoData_OneOf
}

func FuzzSpec(f *testing.F) {
	// Regression tests for incorrect unsafe handling of zero-length slices and
	// nil pointers.
	f.Add((&SpecFuzzer{
		RepeatedValue:      []LargestFieldNumber[uint32]{{}, {}},
		FixedRepeatedBytes: [3][]byte{{1, 2}},
	}).MarshalCanoto())
	f.Add((&SpecFuzzer{
		RepeatedPointer:    []*LargestFieldNumber[uint32]{nil, nil},
		FixedRepeatedBytes: [3][]byte{{1, 2}},
	}).MarshalCanoto())
	f.Add((&SpecFuzzer{
		FixedRepeatedValue:     [3]LargestFieldNumber[uint32]{{Uint: 1}, {}, {}},
		FixedRepeatedRecursive: [3]*SpecFuzzer{{String: "a"}},
	}).MarshalCanoto())
	f.Add((&SpecFuzzer{
		FixedRepeatedPointer:   [3]*LargestFieldNumber[uint32]{{Uint: 1}, nil, nil},
		FixedRepeatedRecursive: [3]*SpecFuzzer{{String: "a"}},
	}).MarshalCanoto())

	full := fullSpecFuzzer(f)
	f.Add(full.MarshalCanoto())

	f.Fuzz(func(t *testing.T, b []byte) {
		require := require.New(t)

		// Verify that unmarshalling the message using [Codec.Unmarshal] returns
		// the same error as unmarshalling the message directly.
		var (
			msg              SpecFuzzer
			unmarshaledBytes = slices.Clone(b)
		)
		codec, err := NewCodec(msg.DescribeCanoto())
		require.NoError(err)
		expectedErr := msg.UnmarshalCanoto(unmarshaledBytes)
		require.Equal(b, unmarshaledBytes)
		anyMSG, _, actualErr := codec.Unmarshal(Reader{
			B:               unmarshaledBytes,
			MemoryRemaining: DefaultMemoryLimit,
			DepthLimit:      DefaultDepthLimit,
		})
		require.Equal(b, unmarshaledBytes)
		require.Equal(expectedErr, actualErr)

		if expectedErr != nil {
			return
		}

		// Modify the bytes to ensure that [Codec.Unmarshal] does not hold a
		// reference to the provided slice.
		for i := range unmarshaledBytes {
			unmarshaledBytes[i]++
		}

		// Ensure the generated code isn't impacted by the mutation of b.
		require.True(bytes.Equal(b, msg.MarshalCanoto()))

		// Verify that re-marshalling the unmarshalled message returns the same
		// bytes as the original message.
		actualBytes, err := codec.Marshal(anyMSG)
		require.NoError(err)
		require.True(bytes.Equal(b, actualBytes))
	})
}

func FuzzSpec_DepthLimit(f *testing.F) {
	f.Add((&SpecFuzzer{
		Recursive: &SpecFuzzer{
			Recursive: &SpecFuzzer{
				Recursive: &SpecFuzzer{String: "a"},
			},
		},
	}).MarshalCanoto(), uint8(2))
	f.Add((&SpecFuzzer{
		RepeatedRecursive: []*SpecFuzzer{
			{RepeatedRecursive: []*SpecFuzzer{nil, {}}},
		},
	}).MarshalCanoto(), uint8(1))

	var msg SpecFuzzer
	codec, err := NewCodec(msg.DescribeCanoto())
	require.NoError(f, err)
	f.Fuzz(func(t *testing.T, b []byte, depthLimit uint8) {
		reader := Reader{
			B:               b,
			MemoryRemaining: DefaultMemoryLimit,
			DepthLimit:      uint64(depthLimit),
		}
		_, expectedErr := msg.UnmarshalCanotoFrom(reader)
		_, _, actualErr := codec.Unmarshal(reader)
		require.Equal(t, expectedErr, actualErr)
	})
}

func FuzzUnmarshalUntrustedSpec(f *testing.F) {
	const (
		memoryLimit = 1 << 20
		depthLimit  = 16
	)

	// A recursive message nested deeper than the depth limit.
	nested := &SpecFuzzer{String: "a"}
	for range 2 * depthLimit {
		nested = &SpecFuzzer{Recursive: nested}
	}
	f.Add(nested.DescribeCanoto().MarshalCanoto(), nested.MarshalCanoto())

	full := fullSpecFuzzer(f)
	f.Add(full.DescribeCanoto().MarshalCanoto(), full.MarshalCanoto())

	f.Fuzz(func(t *testing.T, specBytes []byte, anyBytes []byte) {
		var spec Spec
		_, err := spec.UnmarshalCanotoFrom(Reader{
			B:               specBytes,
			MemoryRemaining: memoryLimit,
			DepthLimit:      depthLimit,
		})
		if err != nil {
			t.Skipf("invalid spec: %v", err)
		}

		codec, err := NewCodec(&spec)
		if err != nil {
			t.Skipf("invalid codec: %v", err)
		}

		a, result, err := codec.Unmarshal(Reader{
			B:               anyBytes,
			MemoryRemaining: memoryLimit,
			DepthLimit:      depthLimit,
		})
		if err != nil {
			t.Skipf("invalid any: %v", err)
		}

		actualBytes, err := codec.Marshal(a)
		require.NoError(t, err)
		require.Equal(t, anyBytes, actualBytes)

		actualJSON, err := a.MarshalJSON()
		require.NoError(t, err)
		require.True(t, jsontext.Value(actualJSON).IsValid())

		// Unmarshaling must succeed with exactly the memory that it reported
		// using, and fail with any less.
		memoryUsed := memoryLimit - result.MemoryRemaining
		_, result, err = codec.Unmarshal(Reader{
			B:               anyBytes,
			MemoryRemaining: memoryUsed,
			DepthLimit:      depthLimit,
		})
		require.NoError(t, err)
		require.Zero(t, result.MemoryRemaining)

		if memoryUsed == 0 {
			return
		}
		_, _, err = codec.Unmarshal(Reader{
			B:               anyBytes,
			MemoryRemaining: memoryUsed - 1,
			DepthLimit:      depthLimit,
		})
		require.ErrorIs(t, err, ErrMemoryLimitExceeded)
	})
}

func TestNewCodec(t *testing.T) {
	tests := []struct {
		name string
		spec *Spec
		want error
	}{
		{
			name: "empty name",
			spec: &Spec{},
			want: ErrInvalidSpec,
		},
		{
			name: "nested empty name",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeMessage: &Spec{},
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "zero field number",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 0,
						Name:        "a",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "field number too large",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: MaxFieldNumber + 1,
						Name:        "a",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "field number before reserved range",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: FirstReservedFieldNumber - 1,
						Name:        "a",
						TypeBool:    true,
					},
				},
			},
		},
		{
			name: "first reserved field number",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: FirstReservedFieldNumber,
						Name:        "a",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "last reserved field number",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: LastReservedFieldNumber,
						Name:        "a",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "field number after reserved range",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: LastReservedFieldNumber + 1,
						Name:        "a",
						TypeBool:    true,
					},
				},
			},
		},
		{
			name: "duplicate field number",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeBool:    true,
					},
					{
						FieldNumber: 1,
						Name:        "b",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "unsorted field numbers",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 2,
						Name:        "a",
						TypeBool:    true,
					},
					{
						FieldNumber: 1,
						Name:        "b",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "empty field name",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "duplicate field name",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeBool:    true,
					},
					{
						FieldNumber: 2,
						Name:        "a",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "invalid UTF-8 field name",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "\xff",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "no type",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
					},
				},
			},
			want: ErrUnknownFieldType,
		},
		{
			name: "multiple types",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeBool:    true,
						TypeString:  true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "invalid int size",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeInt:     SizeEnum64 + 1,
					},
				},
			},
			want: ErrUnexpectedFieldSize,
		},
		{
			name: "invalid uint size",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeUint:    SizeEnum64 + 1,
					},
				},
			},
			want: ErrUnexpectedFieldSize,
		},
		{
			name: "invalid fixed int size",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber:  1,
						Name:         "a",
						TypeFixedInt: SizeEnum16,
					},
				},
			},
			want: ErrUnexpectedFieldSize,
		},
		{
			name: "invalid fixed uint size",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber:   1,
						Name:          "a",
						TypeFixedUint: SizeEnum8,
					},
				},
			},
			want: ErrUnexpectedFieldSize,
		},
		{
			name: "recursive depth too large",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber:   1,
						Name:          "a",
						TypeRecursive: 2,
					},
				},
			},
			want: ErrInvalidRecursiveDepth,
		},
		{
			name: "nested recursive depth too large",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeMessage: &Spec{
							Name: "a",
							Fields: []FieldType{
								{
									FieldNumber:   1,
									Name:          "b",
									TypeRecursive: 3,
								},
							},
						},
					},
				},
			},
			want: ErrInvalidRecursiveDepth,
		},
		{
			name: "nested invalid field",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						TypeMessage: &Spec{
							Name: "a",
							Fields: []FieldType{
								{
									FieldNumber: 0,
									Name:        "b",
									TypeBool:    true,
								},
							},
						},
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "fixed length without repeated",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						FixedLength: 1,
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "repeated oneof",
			spec: &Spec{
				Name: "a", Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						Repeated:    true,
						OneOf:       "b",
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
		{
			name: "pointer to non-message",
			spec: &Spec{
				Name: "a",
				Fields: []FieldType{
					{
						FieldNumber: 1,
						Name:        "a",
						Pointer:     true,
						TypeBool:    true,
					},
				},
			},
			want: ErrInvalidSpec,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewCodec(test.spec)
			require.ErrorIs(t, err, test.want)
		})
	}
}

// TestCodec_Marshal_Invalid verifies that [Codec.Marshal] rejects values that
// [Codec.Unmarshal] could not unmarshal.
func TestCodec_Marshal_Invalid(t *testing.T) {
	message := &Spec{
		Name: "Message",
		Fields: []FieldType{
			{
				FieldNumber: 1,
				Name:        "a",
				TypeUint:    SizeEnum64,
			},
		},
	}
	tests := []struct {
		name   string
		fields []FieldType
		value  Any
		want   error
	}{
		{
			name: "duplicate oneof",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					OneOf:       "oneOf",
					TypeUint:    SizeEnum64,
				},
				{
					FieldNumber: 2,
					Name:        "b",
					OneOf:       "oneOf",
					TypeUint:    SizeEnum64,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: uint64(1),
					},
					{
						Name:  "b",
						Value: uint64(1),
					},
				},
			},
			want: ErrDuplicateOneOf,
		},
		{
			name: "zero uint",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					TypeUint:    SizeEnum64,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: uint64(0),
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "wrong int size",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					TypeInt:     SizeEnum8,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: int64(1),
					},
				},
			},
			want: ErrInvalidFieldType,
		},
		{
			name: "empty string",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					TypeString:  true,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: "",
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "empty bytes",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					TypeBytes:   true,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []byte{},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "zero fixed bytes",
			fields: []FieldType{
				{
					FieldNumber:    1,
					Name:           "a",
					TypeFixedBytes: 2,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []byte{0, 0},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "empty message",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					TypeMessage: message,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: Any{},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "empty repeated uint",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					Repeated:    true,
					TypeUint:    SizeEnum64,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []uint64{},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "empty repeated string",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					Repeated:    true,
					TypeString:  true,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []string{},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "empty repeated message",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					Repeated:    true,
					TypeMessage: message,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []Any{},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "empty repeated pointer message",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					Repeated:    true,
					Pointer:     true,
					TypeMessage: message,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []*Any{},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "fixed repeated uint wrong length",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					TypeUint:    SizeEnum64,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []uint64{1},
					},
				},
			},
			want: ErrInvalidLength,
		},
		{
			name: "fixed repeated string wrong length",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					TypeString:  true,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []string{"a"},
					},
				},
			},
			want: ErrInvalidLength,
		},
		{
			name: "fixed repeated message wrong length",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					TypeMessage: message,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []Any{{}},
					},
				},
			},
			want: ErrInvalidLength,
		},
		{
			name: "fixed repeated pointer message wrong length",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					Pointer:     true,
					TypeMessage: message,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []*Any{nil},
					},
				},
			},
			want: ErrInvalidLength,
		},
		{
			name: "fixed repeated uint all zero",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					TypeUint:    SizeEnum64,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []uint64{0, 0},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "fixed repeated string all empty",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					TypeString:  true,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []string{"", ""},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "fixed repeated pointer bytes all nil",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					Pointer:     true,
					TypeBytes:   true,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []*[]byte{nil, nil},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "fixed repeated fixed bytes all zero",
			fields: []FieldType{
				{
					FieldNumber:    1,
					Name:           "a",
					FixedLength:    2,
					Repeated:       true,
					TypeFixedBytes: 1,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: [][]byte{{0}, {0}},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "fixed repeated message all empty",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					TypeMessage: message,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []Any{{}, {}},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "fixed repeated pointer message all nil",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					FixedLength: 2,
					Repeated:    true,
					Pointer:     true,
					TypeMessage: message,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []*Any{nil, nil},
					},
				},
			},
			want: ErrZeroValue,
		},
		{
			name: "invalid utf8 string",
			fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "a",
					TypeString:  true,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: "\xff",
					},
				},
			},
			want: ErrStringNotUTF8,
		},
		{
			name: "fixed bytes wrong length",
			fields: []FieldType{
				{
					FieldNumber:    1,
					Name:           "a",
					TypeFixedBytes: 2,
				},
			},
			value: Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: []byte{1},
					},
				},
			},
			want: ErrInvalidLength,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			codec, err := NewCodec(&Spec{
				Name:   "Spec",
				Fields: test.fields,
			})
			require.NoError(t, err)

			_, err = codec.Marshal(test.value)
			require.ErrorIs(t, err, test.want)
		})
	}
}

func TestCodec_IntTypes(t *testing.T) {
	tests := []struct {
		name  string
		field FieldType
		value any
	}{
		{name: "int8", field: FieldType{TypeInt: SizeEnum8}, value: int8(-1)},
		{name: "int16", field: FieldType{TypeInt: SizeEnum16}, value: int16(-1)},
		{name: "int32", field: FieldType{TypeInt: SizeEnum32}, value: int32(-1)},
		{name: "int64", field: FieldType{TypeInt: SizeEnum64}, value: int64(-1)},
		{name: "uint8", field: FieldType{TypeUint: SizeEnum8}, value: uint8(1)},
		{name: "uint16", field: FieldType{TypeUint: SizeEnum16}, value: uint16(1)},
		{name: "uint32", field: FieldType{TypeUint: SizeEnum32}, value: uint32(1)},
		{name: "uint64", field: FieldType{TypeUint: SizeEnum64}, value: uint64(1)},
		{name: "fixed int32", field: FieldType{TypeFixedInt: SizeEnum32}, value: int32(-1)},
		{name: "fixed int64", field: FieldType{TypeFixedInt: SizeEnum64}, value: int64(-1)},
		{name: "fixed uint32", field: FieldType{TypeFixedUint: SizeEnum32}, value: uint32(1)},
		{name: "fixed uint64", field: FieldType{TypeFixedUint: SizeEnum64}, value: uint64(1)},
		{name: "repeated int8", field: FieldType{TypeInt: SizeEnum8, Repeated: true}, value: []int8{-1, 0}},
		{name: "repeated int16", field: FieldType{TypeInt: SizeEnum16, Repeated: true}, value: []int16{-1, 0}},
		{name: "repeated int32", field: FieldType{TypeInt: SizeEnum32, Repeated: true}, value: []int32{-1, 0}},
		{name: "repeated int64", field: FieldType{TypeInt: SizeEnum64, Repeated: true}, value: []int64{-1, 0}},
		{name: "repeated uint8", field: FieldType{TypeUint: SizeEnum8, Repeated: true}, value: []uint8{1, 0}},
		{name: "repeated uint16", field: FieldType{TypeUint: SizeEnum16, Repeated: true}, value: []uint16{1, 0}},
		{name: "repeated uint32", field: FieldType{TypeUint: SizeEnum32, Repeated: true}, value: []uint32{1, 0}},
		{name: "repeated uint64", field: FieldType{TypeUint: SizeEnum64, Repeated: true}, value: []uint64{1, 0}},
		{name: "repeated fixed int32", field: FieldType{TypeFixedInt: SizeEnum32, Repeated: true}, value: []int32{-1, 0}},
		{name: "repeated fixed int64", field: FieldType{TypeFixedInt: SizeEnum64, Repeated: true}, value: []int64{-1, 0}},
		{name: "repeated fixed uint32", field: FieldType{TypeFixedUint: SizeEnum32, Repeated: true}, value: []uint32{1, 0}},
		{name: "repeated fixed uint64", field: FieldType{TypeFixedUint: SizeEnum64, Repeated: true}, value: []uint64{1, 0}},
		{name: "fixed repeated int8", field: FieldType{TypeInt: SizeEnum8, Repeated: true, FixedLength: 2}, value: []int8{-1, 0}},
		{name: "fixed repeated fixed uint32", field: FieldType{TypeFixedUint: SizeEnum32, Repeated: true, FixedLength: 2}, value: []uint32{1, 0}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require := require.New(t)

			test.field.FieldNumber = 1
			test.field.Name = "a"
			codec, err := NewCodec(&Spec{
				Name:   "Spec",
				Fields: []FieldType{test.field},
			})
			require.NoError(err)

			want := Any{
				Fields: []AnyField{
					{
						Name:  "a",
						Value: test.value,
					},
				},
			}
			b, err := codec.Marshal(want)
			require.NoError(err)

			got, _, err := codec.Unmarshal(Reader{
				B:               b,
				MemoryRemaining: DefaultMemoryLimit,
				DepthLimit:      DefaultDepthLimit,
			})
			require.NoError(err)
			require.Equal(want, got)
		})
	}
}

// TestFixedRepeatedFixedSize_InvalidLength verifies that a packed fixed size
// field whose length doesn't match the array is rejected with
// [ErrInvalidLength], both by the generated code and by [Codec.Unmarshal].
func TestFixedRepeatedFixedSize_InvalidLength(t *testing.T) {
	tests := []struct {
		name    string
		tag     string
		payload string
	}{
		{"fixed32/short", canotoTag_SpecFuzzer__FixedRepeatedFixed32, "0100000002000000"},
		{"fixed32/long", canotoTag_SpecFuzzer__FixedRepeatedFixed32, "01000000020000000300000004000000"},
		{"fixed64/short", canotoTag_SpecFuzzer__FixedRepeatedFixed64, "01000000000000000200000000000000"},
		{"fixed64/long", canotoTag_SpecFuzzer__FixedRepeatedFixed64, "0100000000000000020000000000000003000000000000000400000000000000"},
		{"bool/short", canotoTag_SpecFuzzer__FixedRepeatedBool, "0100"},
		{"bool/long", canotoTag_SpecFuzzer__FixedRepeatedBool, "01000101"},
		{"bool/short invalid", canotoTag_SpecFuzzer__FixedRepeatedBool, "0102"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require := require.New(t)

			payload, err := hex.DecodeString(test.payload)
			require.NoError(err)

			w := &Writer{}
			w.Append(test.tag)
			w.AppendBytes(payload)

			var msg SpecFuzzer
			require.ErrorIs(msg.UnmarshalCanoto(w.B), ErrInvalidLength)

			codec, err := NewCodec(msg.DescribeCanoto())
			require.NoError(err)

			_, _, err = codec.Unmarshal(Reader{
				B:               w.B,
				MemoryRemaining: DefaultMemoryLimit,
				DepthLimit:      DefaultDepthLimit,
			})
			require.ErrorIs(err, ErrInvalidLength)
		})
	}
}

func TestMarshalConcurrent(t *testing.T) {
	v := fullSpecFuzzer(t)
	codec, err := NewCodec(v.DescribeCanoto())
	require.NoError(t, err)

	a, _, err := codec.Unmarshal(Reader{
		B:               v.MarshalCanoto(),
		MemoryRemaining: DefaultMemoryLimit,
		DepthLimit:      DefaultDepthLimit,
	})
	require.NoError(t, err)

	// Marshal the same Any value concurrently from multiple goroutines to
	// verify there are no data races.
	const goroutines = 10
	errs := make(chan error, goroutines)
	for range goroutines {
		go func() {
			_, err := codec.Marshal(a)
			errs <- err
		}()
	}
	for range goroutines {
		require.NoError(t, <-errs)
	}
}

func BenchmarkSpec(b *testing.B) {
	v := fullSpecFuzzer(b)
	codec, err := NewCodec(v.DescribeCanoto())
	require.NoError(b, err)

	bytes := v.MarshalCanoto()
	r := Reader{
		B:               bytes,
		MemoryRemaining: DefaultMemoryLimit,
		DepthLimit:      DefaultDepthLimit,
	}
	a, _, err := codec.Unmarshal(r)
	require.NoError(b, err)

	b.Run("marshal", func(b *testing.B) {
		b.Run("baseline", func(b *testing.B) {
			for b.Loop() {
				_ = v.MarshalCanoto()
			}
		})
		b.Run("any", func(b *testing.B) {
			for b.Loop() {
				_, _ = codec.Marshal(a)
			}
		})
	})
	b.Run("unmarshal", func(b *testing.B) {
		b.Run("baseline", func(b *testing.B) {
			var msg SpecFuzzer
			for b.Loop() {
				_ = msg.UnmarshalCanoto(bytes)
			}
		})
		b.Run("any", func(b *testing.B) {
			for b.Loop() {
				_, _, _ = codec.Unmarshal(r)
			}
		})
	})
}

// BenchmarkCacheCanoto_RepeatedMessages caches a message with a repeated
// message field of varying length.
func BenchmarkCacheCanoto_RepeatedMessages(b *testing.B) {
	for _, numFields := range []uint32{1, 16, 1024, 65536} {
		spec := &Spec{
			Name:   "Message",
			Fields: make([]FieldType, numFields),
		}
		for i := range numFields {
			spec.Fields[i] = FieldType{
				FieldNumber: i + 1,
				Name:        strconv.FormatUint(uint64(i), 10),
				TypeUint:    SizeEnum64,
			}
		}
		b.Run("numFields="+strconv.FormatUint(uint64(numFields), 10), func(b *testing.B) {
			for b.Loop() {
				spec.CacheCanoto()
			}
		})
	}
}

// BenchmarkWideSpec marshals and unmarshals many small messages whose spec
// contains many fields.
func BenchmarkWideSpec(b *testing.B) {
	const numFields uint32 = 1024
	fields := make([]FieldType, numFields)
	for i := range numFields {
		fields[i] = FieldType{
			FieldNumber: i + 1,
			Name:        strconv.FormatUint(uint64(i), 10),
			TypeUint:    SizeEnum64,
		}
	}
	codec, err := NewCodec(&Spec{
		Name: "Messages",
		Fields: []FieldType{
			{
				FieldNumber: 1,
				Name:        "messages",
				Repeated:    true,
				TypeMessage: &Spec{
					Name:   "Message",
					Fields: fields,
				},
			},
		},
	})
	require.NoError(b, err)

	tests := []struct {
		name  string
		field string
	}{
		{
			name:  "first",
			field: fields[0].Name,
		},
		{
			name:  "last",
			field: fields[numFields-1].Name,
		},
	}
	for _, test := range tests {
		const numMessages = 1024
		messages := make([]Any, numMessages)
		for i := range messages {
			messages[i] = Any{
				Fields: []AnyField{
					{
						Name:  test.field,
						Value: uint64(1),
					},
				},
			}
		}
		a := Any{
			Fields: []AnyField{
				{
					Name:  "messages",
					Value: messages,
				},
			},
		}
		bytes, err := codec.Marshal(a)
		require.NoError(b, err)

		b.Run("marshal/"+test.name, func(b *testing.B) {
			for b.Loop() {
				_, _ = codec.Marshal(a)
			}
		})
		b.Run("unmarshal/"+test.name, func(b *testing.B) {
			r := Reader{
				B:               bytes,
				MemoryRemaining: DefaultMemoryLimit,
				DepthLimit:      DefaultDepthLimit,
			}
			for b.Loop() {
				_, _, _ = codec.Unmarshal(r)
			}
		})
	}
}

// BenchmarkNewCodec_DeepSpec creates a codec for a deeply nested spec whose
// innermost message contains many message fields.
func BenchmarkNewCodec_DeepSpec(b *testing.B) {
	// The depth is chosen so that a slice of the innermost message's ancestors
	// is full when it is grown one element at a time.
	const depth uint32 = 1023
	fields := make([]FieldType, depth)
	for i := range depth {
		fields[i] = FieldType{
			FieldNumber: i + 1,
			Name:        strconv.FormatUint(uint64(i), 10),
			TypeMessage: &Spec{
				Name: "Empty",
			},
		}
	}
	spec := &Spec{
		Name:   "Leaf",
		Fields: fields,
	}
	for range depth - 1 {
		spec = &Spec{
			Name: "Node",
			Fields: []FieldType{
				{
					FieldNumber: 1,
					Name:        "next",
					TypeMessage: spec,
				},
			},
		}
	}
	_, err := NewCodec(spec)
	require.NoError(b, err)

	for b.Loop() {
		_, _ = NewCodec(spec)
	}
}

// BenchmarkUnmarshal_LongOneOf unmarshals many small messages whose only field
// is part of a oneof with a long name.
func BenchmarkUnmarshal_LongOneOf(b *testing.B) {
	codec, err := NewCodec(&Spec{
		Name: "Messages",
		Fields: []FieldType{
			{
				FieldNumber: 1,
				Name:        "messages",
				Repeated:    true,
				TypeMessage: &Spec{
					Name: "Message",
					Fields: []FieldType{
						{
							FieldNumber: 1,
							Name:        "value",
							OneOf:       strings.Repeat("a", 1024),
							TypeUint:    SizeEnum64,
						},
					},
				},
			},
		},
	})
	require.NoError(b, err)

	const numMessages = 1024
	messages := make([]Any, numMessages)
	for i := range messages {
		messages[i] = Any{
			Fields: []AnyField{
				{
					Name:  "value",
					Value: uint64(1),
				},
			},
		}
	}
	bytes, err := codec.Marshal(Any{
		Fields: []AnyField{
			{
				Name:  "messages",
				Value: messages,
			},
		},
	})
	require.NoError(b, err)

	r := Reader{
		B:               bytes,
		MemoryRemaining: DefaultMemoryLimit,
		DepthLimit:      DefaultDepthLimit,
	}
	for b.Loop() {
		_, _, _ = codec.Unmarshal(r)
	}
}

// A field with a long name, repeated in thousands of nested messages. If the
// name were not charged for every field, this would unmarshal and
// [Any.MarshalJSON] would produce gigabytes of output.
func TestCodecUnmarshal_LongFieldName(t *testing.T) {
	name := strings.Repeat("a", 1<<19)
	codec, err := NewCodec(&Spec{
		Name: "a",
		Fields: []FieldType{{
			FieldNumber:   1,
			Name:          name,
			Repeated:      true,
			TypeRecursive: 1,
		}},
	})
	require.NoError(t, err)

	entry := Any{Fields: []AnyField{{
		Name:  name,
		Value: []Any{{}},
	}}}
	msgBytes, err := codec.Marshal(Any{Fields: []AnyField{{
		Name:  name,
		Value: slices.Repeat([]Any{entry}, 8000),
	}}})
	require.NoError(t, err)

	_, _, err = codec.Unmarshal(Reader{
		B:               msgBytes,
		MemoryRemaining: 1 << 20,
		DepthLimit:      DefaultDepthLimit,
	})
	require.ErrorIs(t, err, ErrMemoryLimitExceeded)
}
