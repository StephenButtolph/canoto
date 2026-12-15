//go:generate go run github.com/StephenButtolph/canoto/canoto --internal $GOFILE

package canoto

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

// UnknownFieldsV2 is a newer version of [UnknownFieldsV1]. Fields 1, 3-6, 15
// and 20 are unknown to [UnknownFieldsV1], and cover every wire type, leading,
// interleaved and trailing unknown fields, repeated entries of an unknown
// field, and an unknown member of a OneOf.
type UnknownFieldsV2 struct {
	Leading              uint64            `canoto:"uint,1"`
	Int                  uint64            `canoto:"uint,2"`
	Fixed64              uint64            `canoto:"fint64,3"`
	Fixed32              uint32            `canoto:"fint32,4"`
	Bytes                []byte            `canoto:"bytes,5"`
	Strings              []string          `canoto:"repeated string,6"`
	Value                UnknownLeafV2     `canoto:"value,7"`
	Pointer              *UnknownLeafV2    `canoto:"pointer,8"`
	RepeatedValue        []UnknownLeafV2   `canoto:"repeated value,9"`
	RepeatedPointer      []*UnknownLeafV2  `canoto:"repeated pointer,10"`
	FixedRepeatedValue   [2]UnknownLeafV2  `canoto:"fixed repeated value,11"`
	FixedRepeatedPointer [2]*UnknownLeafV2 `canoto:"fixed repeated pointer,12"`
	OneOfValue           UnknownLeafV2     `canoto:"value,13,O"`
	OneOfInt             uint64            `canoto:"uint,14,O"`
	OneOfNew             uint64            `canoto:"uint,15,O"`
	Recursive            *UnknownFieldsV2  `canoto:"pointer,16"`
	Empty                UnknownLeafV2     `canoto:"value,17"`
	Repeated             []uint64          `canoto:"repeated uint,18"`
	FixedRepeated        [2]int32          `canoto:"fixed repeated int,19"`
	Trailing             uint64            `canoto:"uint,20"`

	canotoData canotoData_UnknownFieldsV2
}

// UnknownFieldsV1 is an older version of [UnknownFieldsV2].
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
	Empty                UnknownEmptyV1    `canoto:"value,17"`
	Repeated             []uint64          `canoto:"repeated uint,18"`
	FixedRepeated        [2]int32          `canoto:"fixed repeated int,19"`

	canotoData canotoData_UnknownFieldsV1
}

// UnknownLeafV2 is a newer version of [UnknownLeafV1] and [UnknownEmptyV1].
type UnknownLeafV2 struct {
	A uint32   `canoto:"uint,1"`
	B uint32   `canoto:"uint,2"`
	C []uint32 `canoto:"repeated uint,3"`

	canotoData canotoData_UnknownLeafV2
}

// UnknownLeafV1 is an older version of [UnknownLeafV2] that does not know B.
type UnknownLeafV1 struct {
	A uint32   `canoto:"uint,1"`
	C []uint32 `canoto:"repeated uint,3"`

	canotoData canotoData_UnknownLeafV1
}

// UnknownEmptyV1 is an older version of [UnknownLeafV2] that knows no fields.
type UnknownEmptyV1 struct {
	canotoData canotoData_UnknownEmptyV1
}

func (v *UnknownLeafV2) toV1() UnknownLeafV1 {
	return UnknownLeafV1{A: v.A, C: v.C}
}

func (v *UnknownLeafV2) toV1Pointer() *UnknownLeafV1 {
	if v == nil {
		return nil
	}
	v1 := v.toV1()
	return &v1
}

// toV1 returns the fields of v that are known to [UnknownFieldsV1].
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
	for i := range v.RepeatedValue {
		v1.RepeatedValue = append(v1.RepeatedValue, v.RepeatedValue[i].toV1())
	}
	for _, p := range v.RepeatedPointer {
		v1.RepeatedPointer = append(v1.RepeatedPointer, p.toV1Pointer())
	}
	for i := range v.FixedRepeatedValue {
		v1.FixedRepeatedValue[i] = v.FixedRepeatedValue[i].toV1()
	}
	for i, p := range v.FixedRepeatedPointer {
		v1.FixedRepeatedPointer[i] = p.toV1Pointer()
	}
	return v1
}

// fullUnknownFieldsV2 returns a message that has unknown fields at every level
// of nesting.
func fullUnknownFieldsV2() *UnknownFieldsV2 {
	full := &UnknownFieldsV2{
		Leading:              1,
		Int:                  2,
		Fixed64:              3,
		Fixed32:              4,
		Bytes:                []byte{5},
		Strings:              []string{"6", "", "6"},
		Value:                UnknownLeafV2{A: 7, B: 7, C: []uint32{7, 1 << 7}},
		Pointer:              &UnknownLeafV2{A: 8, B: 8},
		RepeatedValue:        []UnknownLeafV2{{A: 9, B: 9}, {}, {B: 9}},
		RepeatedPointer:      []*UnknownLeafV2{{A: 10, B: 10}, nil, {B: 10}},
		FixedRepeatedValue:   [2]UnknownLeafV2{{A: 11, B: 11}, {B: 11}},
		FixedRepeatedPointer: [2]*UnknownLeafV2{{B: 12}, nil},
		OneOfValue:           UnknownLeafV2{A: 13, B: 13},
		Empty:                UnknownLeafV2{A: 17, B: 17},
		Repeated:             []uint64{18, 1 << 18, 0},
		FixedRepeated:        [2]int32{-19, 0},
		Trailing:             20,
	}
	full.Recursive = &UnknownFieldsV2{
		Value:    UnknownLeafV2{B: 7},
		OneOfNew: 15,
	}
	return full
}

func FuzzAllowUnknownFields(f *testing.F) {
	f.Add(fullUnknownFieldsV2().MarshalCanoto())
	// Every nested message decodes to a zero value, so every message field
	// that is not repeated is omitted when re-marshaled.
	f.Add((&UnknownFieldsV2{
		Value:                UnknownLeafV2{B: 7},
		Pointer:              &UnknownLeafV2{B: 8},
		RepeatedValue:        []UnknownLeafV2{{B: 9}},
		RepeatedPointer:      []*UnknownLeafV2{{B: 10}},
		FixedRepeatedValue:   [2]UnknownLeafV2{{B: 11}, {B: 11}},
		FixedRepeatedPointer: [2]*UnknownLeafV2{{B: 12}, {B: 12}},
		OneOfValue:           UnknownLeafV2{B: 13},
		Recursive:            &UnknownFieldsV2{Empty: UnknownLeafV2{B: 17}},
		Empty:                UnknownLeafV2{A: 17},
	}).MarshalCanoto())
	f.Add((&UnknownFieldsV2{OneOfNew: 15}).MarshalCanoto())
	f.Add((&UnknownFieldsV2{Int: 2}).MarshalCanoto())

	var v1 UnknownFieldsV1
	codec, err := NewCodec(v1.DescribeCanoto())
	require.NoError(f, err)

	f.Fuzz(func(t *testing.T, b []byte) {
		require := require.New(t)

		const (
			memoryLimit = 1 << 20
			depthLimit  = 16
		)
		strictReader := Reader{
			B:               b,
			MemoryRemaining: memoryLimit,
			DepthLimit:      depthLimit,
		}
		lenientReader := strictReader
		lenientReader.AllowUnknownFields = true

		var v2 UnknownFieldsV2
		_, v2Err := v2.UnmarshalCanotoFrom(strictReader)

		var strict UnknownFieldsV1
		_, strictErr := strict.UnmarshalCanotoFrom(strictReader)

		var lenient UnknownFieldsV1
		result, err := lenient.UnmarshalCanotoFrom(lenientReader)

		a, codecResult, codecErr := codec.Unmarshal(lenientReader)
		require.Equal(err, codecErr)
		require.Equal(result.Skipped, codecResult.Skipped)

		// Allowing unknown fields must not reject anything that was accepted
		// without them.
		if strictErr == nil {
			require.NoError(err)
		}
		// An old message must accept anything a newer message accepts.
		if v2Err == nil {
			require.NoError(err)
		}
		if err != nil {
			return
		}

		// The caches populated during unmarshaling must be exactly the caches
		// that CacheCanoto would populate.
		var (
			size        = lenient.SizeCanoto()
			whichO      = lenient.WhichCanotoO()
			appended    = lenient.AppendCanoto(Writer{B: []byte{}}).B
			remarshaled = lenient.MarshalCanoto()
		)
		require.Equal(remarshaled, appended)
		require.Equal(uint64(len(remarshaled)), size)
		require.Equal(lenient.WhichCanotoO(), whichO)

		// Fields are reported as skipped exactly when the input was not the
		// canonical encoding of the unmarshaled message.
		require.Equal(result.Skipped, !bytes.Equal(b, remarshaled))
		if strictErr == nil {
			require.False(result.Skipped)
		}
		if v2Err == nil {
			require.Equal(v2.toV1().MarshalCanoto(), remarshaled)
		}

		// The re-marshaled message must be canonical, and skipped fields must
		// not have been charged any memory.
		var roundTrip UnknownFieldsV1
		roundTripResult, err := roundTrip.UnmarshalCanotoFrom(Reader{
			B:               remarshaled,
			MemoryRemaining: memoryLimit,
			DepthLimit:      depthLimit,
		})
		require.NoError(err)
		require.Equal(roundTripResult.MemoryRemaining, result.MemoryRemaining)

		// The Codec is not checked to charge exactly the same memory, because a
		// message field that becomes zero is only omitted after its memory was
		// charged.
		codecBytes, err := codec.Marshal(a)
		require.NoError(err)
		require.Equal(remarshaled, codecBytes)
	})
}

func BenchmarkAllowUnknownFields(b *testing.B) {
	newReader := func(bytes []byte, allowUnknownFields bool) Reader {
		return Reader{
			B:                  bytes,
			AllowUnknownFields: allowUnknownFields,
			MemoryRemaining:    DefaultMemoryLimit,
			DepthLimit:         DefaultDepthLimit,
		}
	}

	unknownBytes := fullUnknownFieldsV2().MarshalCanoto()
	var v1 UnknownFieldsV1
	_, err := v1.UnmarshalCanotoFrom(newReader(unknownBytes, true))
	require.NoError(b, err)
	knownBytes := v1.MarshalCanoto()

	// A leading unknown field forces a large packed field to be recached.
	packed := &UnknownFieldsV2{
		Leading:  1,
		Repeated: make([]uint64, 1024),
	}
	for i := range packed.Repeated {
		packed.Repeated[i] = uint64(i) << (i % 64)
	}
	packedBytes := packed.MarshalCanoto()

	benchmarks := []struct {
		name string
		r    Reader
	}{
		{
			name: "known/strict",
			r:    newReader(knownBytes, false),
		},
		{
			name: "known/allowUnknownFields",
			r:    newReader(knownBytes, true),
		},
		{
			name: "unknown/allowUnknownFields",
			r:    newReader(unknownBytes, true),
		},
		{
			name: "unknownPacked/allowUnknownFields",
			r:    newReader(packedBytes, true),
		},
	}
	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			msg := new(UnknownFieldsV1)
			for b.Loop() {
				_, _ = msg.UnmarshalCanotoFrom(bm.r)
			}
		})
	}
}
