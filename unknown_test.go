//go:generate go run github.com/StephenButtolph/canoto/canoto --internal $GOFILE

package canoto

import (
	"bytes"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// UnknownFieldsV1 is the old version of [UnknownFieldsV2].
type UnknownFieldsV1 struct {
	Int                  uint64            `canoto:"uint,2"`
	Value                UnknownLeafV1     `canoto:"value,7"`
	Pointer              *UnknownLeafV1    `canoto:"pointer,8"`
	RepeatedValue        []UnknownLeafV1   `canoto:"repeated value,9"`
	RepeatedPointer      []*UnknownLeafV1  `canoto:"repeated pointer,10"`
	FixedRepeatedValue   [2]UnknownLeafV1  `canoto:"fixed repeated value,11"`
	FixedRepeatedPointer [2]*UnknownLeafV1 `canoto:"fixed repeated pointer,12"`
	OneOfValue           UnknownLeafV1     `canoto:"value,13,O"`
	OneOfInt             uint64            `canoto:"uint,14,O"`
	Recursive            *UnknownFieldsV1  `canoto:"pointer,16"`
	Empty                UnknownEmpty      `canoto:"value,17"`
	Repeated             []uint64          `canoto:"repeated uint,18"`
	FixedRepeated        [2]int32          `canoto:"fixed repeated int,19"`

	canotoData canotoData_UnknownFieldsV1
}

// UnknownFieldsV2 is the new version of [UnknownFieldsV1]. Its added fields
// cover every wire type, leading, interleaved and trailing unknown fields,
// repeated entries of an unknown field, and an unknown member of a OneOf.
type UnknownFieldsV2 struct {
	Int                  uint64            `canoto:"uint,2"`
	Value                UnknownLeafV2     `canoto:"value,7"`
	Pointer              *UnknownLeafV2    `canoto:"pointer,8"`
	RepeatedValue        []UnknownLeafV2   `canoto:"repeated value,9"`
	RepeatedPointer      []*UnknownLeafV2  `canoto:"repeated pointer,10"`
	FixedRepeatedValue   [2]UnknownLeafV2  `canoto:"fixed repeated value,11"`
	FixedRepeatedPointer [2]*UnknownLeafV2 `canoto:"fixed repeated pointer,12"`
	OneOfValue           UnknownLeafV2     `canoto:"value,13,O"`
	OneOfInt             uint64            `canoto:"uint,14,O"`
	Recursive            *UnknownFieldsV2  `canoto:"pointer,16"`
	Empty                UnknownLeafV2     `canoto:"value,17"`
	Repeated             []uint64          `canoto:"repeated uint,18"`
	FixedRepeated        [2]int32          `canoto:"fixed repeated int,19"`

	// Added in V2.
	Leading  uint64   `canoto:"uint,1"`
	Fixed64  uint64   `canoto:"fint64,3"`
	Fixed32  uint32   `canoto:"fint32,4"`
	Bytes    []byte   `canoto:"bytes,5"`
	Strings  []string `canoto:"repeated string,6"`
	OneOfNew uint64   `canoto:"uint,15,O"`
	Trailing uint64   `canoto:"uint,20"`

	canotoData canotoData_UnknownFieldsV2
}

// toV1 returns the fields of v that are known to [UnknownFieldsV1], or nil if
// v is nil.
func (v *UnknownFieldsV2) toV1() *UnknownFieldsV1 {
	if v == nil {
		return nil
	}
	v1 := &UnknownFieldsV1{
		Int:           v.Int,
		Value:         v.Value.toV1(),
		Pointer:       v.Pointer.toV1Pointer(),
		OneOfValue:    v.OneOfValue.toV1(),
		OneOfInt:      v.OneOfInt,
		Recursive:     v.Recursive.toV1(),
		Repeated:      v.Repeated,
		FixedRepeated: v.FixedRepeated,
	}
	for _, leaf := range v.RepeatedValue {
		v1.RepeatedValue = append(v1.RepeatedValue, leaf.toV1())
	}
	for _, p := range v.RepeatedPointer {
		v1.RepeatedPointer = append(v1.RepeatedPointer, p.toV1Pointer())
	}
	for i, leaf := range v.FixedRepeatedValue {
		v1.FixedRepeatedValue[i] = leaf.toV1()
	}
	for i, p := range v.FixedRepeatedPointer {
		v1.FixedRepeatedPointer[i] = p.toV1Pointer()
	}
	return v1
}

// UnknownEmpty has no fields.
type UnknownEmpty struct {
	canotoData canotoData_UnknownEmpty
}

// UnknownLeafV1 is the old version of [UnknownLeafV2].
type UnknownLeafV1 struct {
	A uint32   `canoto:"uint,1"`
	C []uint32 `canoto:"repeated uint,3"`

	canotoData canotoData_UnknownLeafV1
}

// UnknownLeafV2 is the new version of [UnknownLeafV1].
type UnknownLeafV2 struct {
	A uint32   `canoto:"uint,1"`
	C []uint32 `canoto:"repeated uint,3"`

	// Added in V2.
	B uint32 `canoto:"uint,2"`

	canotoData canotoData_UnknownLeafV2
}

// toV1 returns the fields of v that are known to [UnknownLeafV1].
func (v UnknownLeafV2) toV1() UnknownLeafV1 {
	return UnknownLeafV1{A: v.A, C: v.C}
}

// toV1Pointer returns the fields of v that are known to [UnknownLeafV1], or
// nil if v is nil.
func (v *UnknownLeafV2) toV1Pointer() *UnknownLeafV1 {
	if v == nil {
		return nil
	}
	v1 := v.toV1()
	return &v1
}

func fullUnknownFieldsV2() *UnknownFieldsV2 {
	full := &UnknownFieldsV2{
		Int:                  2,
		Value:                UnknownLeafV2{A: 7, C: []uint32{7, 1 << 7}, B: 7},
		Pointer:              &UnknownLeafV2{A: 8, B: 8},
		RepeatedValue:        []UnknownLeafV2{{A: 9, B: 9}, {}, {B: 9}},
		RepeatedPointer:      []*UnknownLeafV2{{A: 10, B: 10}, nil, {B: 10}},
		FixedRepeatedValue:   [2]UnknownLeafV2{{A: 11, B: 11}, {B: 11}},
		FixedRepeatedPointer: [2]*UnknownLeafV2{{B: 12}, nil},
		OneOfValue:           UnknownLeafV2{A: 13, B: 13},
		Empty:                UnknownLeafV2{A: 17, B: 17},
		Repeated:             []uint64{18, 1 << 18, 0},
		FixedRepeated:        [2]int32{-19, 0},

		Leading:  1,
		Fixed64:  3,
		Fixed32:  4,
		Bytes:    []byte{5},
		Strings:  []string{"6", "", "6"},
		Trailing: 20,
	}
	full.Recursive = &UnknownFieldsV2{
		Value:    UnknownLeafV2{B: 7},
		OneOfNew: 15,
	}
	return full
}

// addUnknownFieldsSeeds adds encodings of [UnknownFieldsV2] to the corpus of f.
func addUnknownFieldsSeeds(f *testing.F) {
	seeds := []*UnknownFieldsV2{
		fullUnknownFieldsV2(),
		// Every nested message decodes to a zero value, so every message field
		// that is not repeated is omitted when re-marshaled.
		{
			Value:                UnknownLeafV2{B: 7},
			Pointer:              &UnknownLeafV2{B: 8},
			RepeatedValue:        []UnknownLeafV2{{B: 9}},
			RepeatedPointer:      []*UnknownLeafV2{{B: 10}},
			FixedRepeatedValue:   [2]UnknownLeafV2{{B: 11}, {B: 11}},
			FixedRepeatedPointer: [2]*UnknownLeafV2{{B: 12}, {B: 12}},
			OneOfValue:           UnknownLeafV2{B: 13},
			Recursive:            &UnknownFieldsV2{Empty: UnknownLeafV2{B: 17}},
			Empty:                UnknownLeafV2{A: 17},
		},
		{OneOfNew: 15},
		{Int: 2},
	}
	for _, seed := range seeds {
		f.Add(seed.MarshalCanoto())
	}
}

// strictReader returns a [Reader] of b with bounded memory and depth.
func strictReader(b []byte) Reader {
	return Reader{
		B:               b,
		MemoryRemaining: 1 << 20,
		DepthLimit:      16,
	}
}

// lenientReader returns a [strictReader] of b that allows unknown fields.
func lenientReader(b []byte) Reader {
	r := strictReader(b)
	r.AllowUnknownFields = true
	return r
}

// FuzzAllowUnknownFields_StrictIsSubsetOfLenient checks that allowing unknown
// fields changes nothing for input without them.
func FuzzAllowUnknownFields_StrictIsSubsetOfLenient(f *testing.F) {
	addUnknownFieldsSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		var strict UnknownFieldsV1
		if _, err := strict.UnmarshalCanotoFrom(strictReader(b)); err != nil {
			return
		}

		var lenient UnknownFieldsV1
		result, err := lenient.UnmarshalCanotoFrom(lenientReader(b))
		require.NoError(t, err)
		require.False(t, result.Skipped)
	})
}

// FuzzAllowUnknownFields_ForwardCompatible checks that an old message can read
// anything a new message can.
func FuzzAllowUnknownFields_ForwardCompatible(f *testing.F) {
	addUnknownFieldsSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		var v2 UnknownFieldsV2
		if _, err := v2.UnmarshalCanotoFrom(strictReader(b)); err != nil {
			return
		}

		var v1 UnknownFieldsV1
		_, err := v1.UnmarshalCanotoFrom(lenientReader(b))
		require.NoError(t, err)
		require.Equal(t, v2.toV1().MarshalCanoto(), v1.MarshalCanoto())
	})
}

// FuzzAllowUnknownFields_CacheIsValid checks that skipping fields leaves the
// caches correct.
func FuzzAllowUnknownFields_CacheIsValid(f *testing.F) {
	addUnknownFieldsSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		var msg UnknownFieldsV1
		if _, err := msg.UnmarshalCanotoFrom(lenientReader(b)); err != nil {
			return
		}

		// MarshalCanoto recomputes the caches, so they are read first.
		var (
			size      = msg.SizeCanoto()
			oneOf     = msg.WhichCanotoO()
			appended  = msg.AppendCanoto(Writer{B: []byte{}}).B
			marshaled = msg.MarshalCanoto()
		)
		require.Equal(t, marshaled, appended)
		require.Equal(t, uint64(len(marshaled)), size)
		require.Equal(t, msg.WhichCanotoO(), oneOf)
	})
}

// FuzzAllowUnknownFields_SkippedIffNonCanonical checks that Skipped is false
// exactly when re-marshaling the message reproduces the input.
func FuzzAllowUnknownFields_SkippedIffNonCanonical(f *testing.F) {
	addUnknownFieldsSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		var msg UnknownFieldsV1
		result, err := msg.UnmarshalCanotoFrom(lenientReader(b))
		if err != nil {
			return
		}

		require.Equal(t, !bytes.Equal(b, msg.MarshalCanoto()), result.Skipped)
	})
}

// FuzzAllowUnknownFields_SkippedFieldsAreFree checks that skipped fields are
// not charged memory.
func FuzzAllowUnknownFields_SkippedFieldsAreFree(f *testing.F) {
	addUnknownFieldsSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		var msg UnknownFieldsV1
		result, err := msg.UnmarshalCanotoFrom(lenientReader(b))
		if err != nil {
			return
		}

		var canonical UnknownFieldsV1
		canonicalResult, err := canonical.UnmarshalCanotoFrom(strictReader(msg.MarshalCanoto()))
		require.NoError(t, err)
		require.Equal(t, canonicalResult.MemoryRemaining, result.MemoryRemaining)
	})
}

// FuzzAllowUnknownFields_CodecMatchesGenerated checks that a [Codec] handles
// unknown fields the same as the generated code.
//
// The Codec charges memory differently than the generated code, so memory is
// neither compared nor limited.
func FuzzAllowUnknownFields_CodecMatchesGenerated(f *testing.F) {
	addUnknownFieldsSeeds(f)
	// The generated code charges more memory than the Codec for empty entries
	// of RepeatedValue.
	f.Add(bytes.Repeat([]byte{0x4a, 0x00}, 22_000))

	var spec UnknownFieldsV1
	codec, err := NewCodec(spec.DescribeCanoto())
	require.NoError(f, err)

	f.Fuzz(func(t *testing.T, b []byte) {
		r := lenientReader(b)
		r.MemoryRemaining = math.MaxUint64
		var msg UnknownFieldsV1
		result, err := msg.UnmarshalCanotoFrom(r)
		codecMsg, codecResult, codecErr := codec.Unmarshal(r)
		require.Equal(t, err, codecErr)
		if err != nil {
			return
		}
		require.Equal(t, result.Skipped, codecResult.Skipped)

		codecBytes, err := codec.Marshal(codecMsg)
		require.NoError(t, err)
		require.Equal(t, msg.MarshalCanoto(), codecBytes)
	})
}

// TestAllowUnknownFields_FieldZeroIsInvalid checks that field 0 is never
// skipped.
func TestAllowUnknownFields_FieldZeroIsInvalid(t *testing.T) {
	tests := []struct {
		name string
		msg  Field
	}{
		{
			name: "empty",
			msg:  &UnknownEmpty{},
		},
		{
			name: "normal",
			msg:  &UnknownFieldsV1{},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := lenientReader(
				[]byte{0x00, 0x01}, // Field 0 with a varint value of 1.
			)

			t.Run("generated", func(t *testing.T) {
				_, err := test.msg.UnmarshalCanotoFrom(r)
				require.ErrorIs(t, err, ErrUnknownField)
			})
			t.Run("codec", func(t *testing.T) {
				codec, err := NewCodec(test.msg.DescribeCanoto())
				require.NoError(t, err)

				_, _, err = codec.Unmarshal(r)
				require.ErrorIs(t, err, ErrUnknownField)
			})

		})
	}
}

func BenchmarkAllowUnknownFields(b *testing.B) {
	packed := &UnknownFieldsV2{
		Leading:  1,
		Repeated: make([]uint64, 1024),
	}
	for i := range packed.Repeated {
		packed.Repeated[i] = uint64(i) << (i % 64)
	}

	messages := []struct {
		name string
		msg  *UnknownFieldsV2
	}{
		{
			name: "full",
			msg:  fullUnknownFieldsV2(),
		},
		{
			name: "packed",
			msg:  packed,
		},
	}
	for _, m := range messages {
		var (
			knownBytes   = m.msg.toV1().MarshalCanoto()
			unknownBytes = m.msg.MarshalCanoto()
		)
		benchmarks := []struct {
			name               string
			bytes              []byte
			allowUnknownFields bool
		}{
			{
				name:               "known/strict",
				bytes:              knownBytes,
				allowUnknownFields: false,
			},
			{
				name:               "known/allowUnknownFields",
				bytes:              knownBytes,
				allowUnknownFields: true,
			},
			{
				name:               "unknown/allowUnknownFields",
				bytes:              unknownBytes,
				allowUnknownFields: true,
			},
		}
		for _, bm := range benchmarks {
			b.Run(m.name+"/"+bm.name, func(b *testing.B) {
				r := Reader{
					B:                  bm.bytes,
					AllowUnknownFields: bm.allowUnknownFields,
					MemoryRemaining:    DefaultMemoryLimit,
					DepthLimit:         DefaultDepthLimit,
				}
				msg := new(UnknownFieldsV1)
				_, err := msg.UnmarshalCanotoFrom(r)
				require.NoError(b, err)

				for b.Loop() {
					_, _ = msg.UnmarshalCanotoFrom(r)
				}
			})
		}
	}
}
