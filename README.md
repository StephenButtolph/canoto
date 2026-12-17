# Canoto

Canoto is a fast, compact, and canonical serialization format for Go that is read compatible with [Protocol Buffers](https://protobuf.dev/).

## Why Canoto?

### Canonical

Every message has exactly one valid encoding, and unmarshaling rejects any other. Every correct implementation encodes a message to the same bytes, so encoded messages can be hashed, signed, and compared byte for byte.

Protocol Buffers is [not canonical](https://protobuf.dev/programming-guides/serialization-not-canonical/). A message can have many valid encodings, so decoding and re-encoding a message can change its hash, and the original bytes must be kept.

### Read Compatible with Protocol Buffers

Every Canoto encoding is also a valid Protocol Buffers encoding. An application that only reads Canoto messages can use any Protocol Buffers implementation, in any language, with the generated proto file.

### Fast

In this repository's benchmarks, Canoto encodes and decodes faster than the Go implementation of Protocol Buffers.

## Install

```sh
go install github.com/StephenButtolph/canoto/canoto@latest
canoto --version
```

32-bit architectures are not supported.

## Define Messages

A message is a Go struct whose serialized fields have a `canoto` struct tag:

```golang
type Account struct {
	ID      [32]byte `canoto:"fixed bytes,1"`
	Name    string   `canoto:"string,2"`
	Balance uint64   `canoto:"uint,3"`
	Tags    []string `canoto:"repeated string,4"`

	canotoData canotoData_Account
}
```

A tag has the form `canoto:"type,fieldNumber[,oneOf]"`:

- `type` is one of the [supported types](#supported-types).
- `fieldNumber` identifies the field in the encoding. Field numbers must be unique within a message, between 1 and 536870911, and outside of the range 19000 to 19999, which Protocol Buffers reserves.
- `oneOf` optionally adds the field to a [OneOf](#oneofs).

Fields without a `canoto` tag are not serialized.

Every message must have a `canotoData` field of type `canotoData_<struct name>`. The generator defines this type, which caches the message's encoded size and OneOf selections.

The [generated code](#generate) implements [`canoto.Message`](https://pkg.go.dev/github.com/StephenButtolph/canoto#Message).

### Supported Types

| go type         | canoto type                  | proto type            | wire type |
|-----------------|------------------------------|-----------------------|-----------|
| `int8`          | `int`                        | `sint32`              | `varint`  |
| `int16`         | `int`                        | `sint32`              | `varint`  |
| `int32`         | `int`                        | `sint32`              | `varint`  |
| `int64`         | `int`                        | `sint64`              | `varint`  |
| `uint8`         | `uint`                       | `uint32`              | `varint`  |
| `uint16`        | `uint`                       | `uint32`              | `varint`  |
| `uint32`        | `uint`                       | `uint32`              | `varint`  |
| `uint64`        | `uint`                       | `uint64`              | `varint`  |
| `int32`         | `fint32`                     | `sfixed32`            | `i32`     |
| `uint32`        | `fint32`                     | `fixed32`             | `i32`     |
| `int64`         | `fint64`                     | `sfixed64`            | `i64`     |
| `uint64`        | `fint64`                     | `fixed64`             | `i64`     |
| `bool`          | `bool`                       | `bool`                | `varint`  |
| `string`        | `string`                     | `string`              | `len`     |
| `[]byte`        | `bytes`                      | `bytes`               | `len`     |
| `[x]byte`       | `fixed bytes`                | `bytes`               | `len`     |
| `T Message`     | `value`                      | `T`                   | `len`     |
| `*T Message`    | `pointer`                    | `T`                   | `len`     |
| `[]int8`        | `repeated int`               | `repeated sint32`     | `len`     |
| `[]int16`       | `repeated int`               | `repeated sint32`     | `len`     |
| `[]int32`       | `repeated int`               | `repeated sint32`     | `len`     |
| `[]int64`       | `repeated int`               | `repeated sint64`     | `len`     |
| `[]uint8`       | `repeated uint`              | `repeated uint32`     | `len`     |
| `[]uint16`      | `repeated uint`              | `repeated uint32`     | `len`     |
| `[]uint32`      | `repeated uint`              | `repeated uint32`     | `len`     |
| `[]uint64`      | `repeated uint`              | `repeated uint64`     | `len`     |
| `[]int32`       | `repeated fint32`            | `repeated sfixed32`   | `len`     |
| `[]uint32`      | `repeated fint32`            | `repeated fixed32`    | `len`     |
| `[]int64`       | `repeated fint64`            | `repeated sfixed64`   | `len`     |
| `[]uint64`      | `repeated fint64`            | `repeated fixed64`    | `len`     |
| `[]bool`        | `repeated bool`              | `repeated bool`       | `len`     |
| `[]string`      | `repeated string`            | `repeated string`     | `len`     |
| `[][]byte`      | `repeated bytes`             | `repeated bytes`      | `len`     |
| `[][x]byte`     | `repeated fixed bytes`       | `repeated bytes`      | `len`     |
| `[]T Message`   | `repeated value`             | `repeated T`          | `len`     |
| `[]*T Message`  | `repeated pointer`           | `repeated T__Pointer` | `len`     |
| `[x]int8`       | `fixed repeated int`         | `repeated sint32`     | `len`     |
| `[x]int16`      | `fixed repeated int`         | `repeated sint32`     | `len`     |
| `[x]int32`      | `fixed repeated int`         | `repeated sint32`     | `len`     |
| `[x]int64`      | `fixed repeated int`         | `repeated sint64`     | `len`     |
| `[x]uint8`      | `fixed repeated uint`        | `repeated uint32`     | `len`     |
| `[x]uint16`     | `fixed repeated uint`        | `repeated uint32`     | `len`     |
| `[x]uint32`     | `fixed repeated uint`        | `repeated uint32`     | `len`     |
| `[x]uint64`     | `fixed repeated uint`        | `repeated uint64`     | `len`     |
| `[x]int32`      | `fixed repeated fint32`      | `repeated sfixed32`   | `len`     |
| `[x]uint32`     | `fixed repeated fint32`      | `repeated fixed32`    | `len`     |
| `[x]int64`      | `fixed repeated fint64`      | `repeated sfixed64`   | `len`     |
| `[x]uint64`     | `fixed repeated fint64`      | `repeated fixed64`    | `len`     |
| `[x]bool`       | `fixed repeated bool`        | `repeated bool`       | `len`     |
| `[x]string`     | `fixed repeated string`      | `repeated string`     | `len`     |
| `[x][]byte`     | `fixed repeated bytes`       | `repeated bytes`      | `len`     |
| `[x][y]byte`    | `fixed repeated fixed bytes` | `repeated bytes`      | `len`     |
| `[x]T Message`  | `fixed repeated value`       | `repeated T`          | `len`     |
| `[x]*T Message` | `fixed repeated pointer`     | `repeated T__Pointer` | `len`     |

`T` is a message or a [custom field](#custom-fields). `T__Pointer` is a generated proto message with a single field, `T value = 1`, so that nil entries can be encoded.

### OneOfs

Fields that share a OneOf name are mutually exclusive:

```golang
type Value struct {
	Int  int64  `canoto:"int,1,Type"`
	Text string `canoto:"string,2,Type"`

	canotoData canotoData_Value
}
```

A message with more than one field of a OneOf set is invalid. `ValidCanoto` returns false for it, and unmarshaling it returns `canoto.ErrDuplicateOneOf`.

Repeated fields cannot be in a OneOf, and a OneOf cannot have the same name as a field.

For each OneOf, the generated `WhichCanoto<OneOf>` method returns the field number of the field that is set, or 0 if none is. In the example above, `WhichCanotoType` returns 1 if `Int` is set. The result is cached, so it reflects the message as of the last call to `CacheCanoto`, `MarshalCanoto`, or unmarshaling.

### Generics

A field's type can be a type parameter `T` if the message also has a type parameter constrained by `canoto.FieldPointer[T]`:

```golang
type Box[T any, _ canoto.FieldPointer[T]] struct {
	Value   T  `canoto:"value,1"`
	Pointer *T `canoto:"pointer,2"`

	canotoData canotoData_Box
}
```

The constraint must be written as `canoto.FieldPointer[T]`. The generator does not recognize aliases or reimplementations of it.

### Custom Fields

A field can have any type that implements [`canoto.Field`](https://pkg.go.dev/github.com/StephenButtolph/canoto#Field), with the `value` or `pointer` type. Its encoding should be canonical. `DescribeCanoto` describes the field in a [`Spec`](#dynamic-messages). If it returns nil, the `Spec` describes the field as `bytes`, so a `Codec` reads its encoding as raw bytes.

`UnmarshalCanotoFrom` may be given [untrusted input](#untrusted-input). Implementations should:

- Charge any memory they allocate with `r.UseMemory` or `r.UseSliceMemory`.
- Pass fields they do not define to `r.SkipUnknownField`.
- Apply the result of unmarshaling a nested field with `r.ApplyResult`.
- Return `r.Result()` on success, after all of the above.

## Generate

```sh
canoto example.go
```

This generates `example.canoto.go`, which contains the code for every message in `example.go`.

To generate the code with `go generate ./...`, add this line to the top of `example.go`:

```golang
//go:generate go run github.com/StephenButtolph/canoto/canoto $GOFILE
```

`go run` uses the version of canoto in your `go.mod`.

`canoto` accepts these flags:

| Flag              | Description                                                                         |
|-------------------|-------------------------------------------------------------------------------------|
| `--proto`         | Also generate a [proto file](#proto-files).                                         |
| `--canoto=false`  | Do not generate the `.canoto.go` file.                                              |
| `--library=<dir>` | Generate a [standalone copy](#standalone-library) of the library in `<dir>/canoto`. |
| `--import=<path>` | Import the library from `<path>`.                                                   |
| `--format-*`      | Name generated identifiers. See [Custom Identifiers](#custom-identifiers).          |
| `--version`       | Print the version.                                                                  |

### Proto Files

With `--proto`, `canoto example.go` also generates `example.proto`, which can parse every message in `example.go`.

Each file is generated independently, so the proto file only refers to messages defined in the same file. Other messages are `bytes`. Fields whose Go type is not listed in [Supported Types](#supported-types), such as a named type or a type parameter, use a default proto type, such as `sint64` for `int`. The proto file can still parse these fields, but less specifically. The generated proto file can be edited to use more specific types.

### Standalone Library

By default, generated code imports `github.com/StephenButtolph/canoto`. To avoid this dependency, for example to use more than one version of canoto in an application, generate a copy of the library and import it instead:

```sh
canoto --library=./internal --import=example.com/app/internal/canoto example.go
```

This writes the library to `./internal/canoto` and generates `example.canoto.go`, which imports `example.com/app/internal/canoto`.

### Custom Identifiers

These flags set the names of generated identifiers:

| Flag                   | Default                                | Scope   | Names                           |
|------------------------|----------------------------------------|---------|---------------------------------|
| `--format-cache`       | `canotoData_{struct}`                  | Message | The `canotoData` field's type   |
| `--format-number`      | `canotoNumber_{cStruct}__{cField}`     | Field   | Field number constants          |
| `--format-tag`         | `canotoTag_{cStruct}__{cField}`        | Field   | Field tag constants             |
| `--format-oneof-type`  | `canotoOneOfType_{cStruct}__{cOneOf}`  | OneOf   | OneOf enum types                |
| `--format-oneof-unset` | `canotoOneOfUnset_{cStruct}__{cOneOf}` | OneOf   | OneOf enum constants for unset  |
| `--format-oneof-field` | `canotoOneOf_{cStruct}__{cField}`      | Field   | OneOf enum constants for fields |

Each flag takes a template. The variables available depend on the flag's scope:

| Scope   | Variables                                                             |
|---------|-----------------------------------------------------------------------|
| Message | `{struct}`, `{cStruct}`                                               |
| OneOf   | `{struct}`, `{cStruct}`, `{oneOf}`, `{cOneOf}`                        |
| Field   | `{struct}`, `{cStruct}`, `{oneOf}`, `{cOneOf}`, `{field}`, `{cField}` |

`{struct}`, `{oneOf}`, and `{field}` are the names from the source file. The `c` variants replace each `_` with `_1`, so that `__` can separate variables without ambiguity. For example, `{cStruct}` of `My_Struct` is `My_1Struct`.

Each OneOf has an enum type, with a constant for each of its fields and a constant for when none is set. Each field's constant equals its field number. `WhichCanoto<OneOf>` returns the enum type, unless the message is exported and the enum type is not, in which case it returns `uint32`. The default names are unexported, so an exported message only returns the enum type if `--format-oneof-type` produces an exported name.

For example:

```sh
canoto \
  --format-cache="cache_{struct}" \
  --format-number="fieldNum_{cStruct}__{cField}" \
  --format-tag="fieldTag_{cStruct}__{cField}" \
  --format-oneof-type="{struct}{oneOf}" \
  --format-oneof-unset="{struct}{oneOf}__Unset" \
  --format-oneof-field="{struct}{oneOf}__{field}" \
  example.go
```

For a struct `Foo` with a `string` field `Bar` in the OneOf `Type`, this generates:

```go
type cache_Foo struct { ... }

const (
    fieldNum_Foo__Bar = 1
    fieldTag_Foo__Bar = "\x0a"
)

type FooType uint32

const (
    FooType__Unset FooType = 0
    FooType__Bar   FooType = fieldNum_Foo__Bar
)
```

### Reserved Identifiers

Generated code uses these identifiers, so they cannot be used where listed.

#### Package-level identifiers

- `atomic`
- `canoto`
- `reflect`
- Identifiers generated by the [custom identifier](#custom-identifiers) formats

#### Message names

- `c`
- `r`
- `types`
- `T${n}`, for the `n`th type parameter of a generic message, starting at `T1`

#### Message field and method names

- `AppendCanoto`
- `CacheCanoto`
- `CheckCanoto`
- `DescribeCanoto`
- `MarshalCanoto`
- `recacheCanoto`
- `SizeCanoto`
- `UnmarshalCanoto`
- `UnmarshalCanotoFrom`
- `ValidCanoto`
- `WhichCanoto${oneOf}`, for each OneOf

## Use Messages

```golang
b := account.MarshalCanoto()

var decoded Account
if err := decoded.UnmarshalCanoto(b); err != nil {
	return err
}
```

`MarshalCanoto` assumes that the message is valid. If it may not be, such as when a string may not be valid UTF-8 or more than one field of a OneOf may be set, check it with `ValidCanoto` first.

`UnmarshalCanoto` does not limit memory usage or nesting depth. See [Untrusted Input](#untrusted-input).

### Concurrency

It is safe to marshal the same message from multiple goroutines at the same time, and to pass a message by value while another goroutine is marshaling it. The same applies to `canoto.Codec.Marshal` and `canoto.Any`, as long as an `Any` is marshaled with the same `Spec`.

### Untrusted Input

Canoto distinguishes between two kinds of input:

- **Untrusted input** is bytes that came from outside of your program, such as from the network.
- **Trusted data** is anything that your program built itself, such as a message, `Spec`, or `Any`, or that Canoto read from untrusted input.

Reading untrusted input is safe when the memory allocated and the depth of nested messages are bounded. A message bounds both by its structure when it:

- Is not recursive.
- Has no variable-length repeated fields.
- Has no custom fields with unbounded allocations or nesting depth.

Such a message can safely be read from untrusted input with `UnmarshalCanoto`. To read untrusted input into any other message, use `UnmarshalCanotoFrom` with a `canoto.Reader` whose [`MemoryRemaining`](#limiting-memory) and [`DepthLimit`](#limiting-depth) are bounded.

![Which inputs each function accepts](docs/untrusted-input.svg)

#### Limiting Memory

The memory allocated while unmarshaling a message can greatly exceed the size of the message. For example, an empty entry of a repeated message field is encoded in 2 bytes, but allocates an entire message.

`MemoryRemaining` limits the memory allocated. If an allocation would exceed the remaining memory, unmarshaling returns `canoto.ErrMemoryLimitExceeded` before allocating. The returned `canoto.UnmarshalResult` contains the remaining memory.

```golang
var msg Account
result, err := msg.UnmarshalCanotoFrom(canoto.Reader{
	B:               b,
	MemoryRemaining: 1 << 20,
	DepthLimit:      100,
})
```

Allocations are charged their Go size, which depends on the platform and the compiler. Allocator overhead, such as rounding up to a size class, is not charged, so the memory actually allocated may slightly exceed the limit.

When `Unsafe` is set, strings and bytes alias the input rather than being copied, so they are not charged.

`Codec.Unmarshal` charges the memory of the returned `Any`. It may also use temporary memory that is not charged, but it is at most proportional to the memory that is charged.

#### Limiting Depth

The stack used to unmarshal nested messages is not charged against `MemoryRemaining`. Deeply nested input can exhaust the stack, which crashes the process rather than returning an error. `DepthLimit` bounds the depth of nested messages.

### Dynamic Messages

`DescribeCanoto` returns a `canoto.Spec` that describes a message. Given a `Spec`, a `canoto.Codec` unmarshals and marshals the message as a `canoto.Any`, without its Go type:

```golang
codec, err := canoto.NewCodec(spec)
if err != nil {
	return err
}
a, result, err := codec.Unmarshal(canoto.Reader{
	B:               b,
	MemoryRemaining: 1 << 20,
	DepthLimit:      100,
})
```

A `Spec` is itself a message, so it can be sent along with the messages it describes. `NewCodec` validates the `Spec`, so it may be read from untrusted input. An `Any` can be marshaled to JSON.

A `Codec` is significantly slower than generated code, so it should only be used when the message's Go type is not known.

### Unknown Fields

By default, unmarshaling returns `canoto.ErrUnknownField` for any field that the message does not define. Setting `AllowUnknownFields` skips these fields instead:

```golang
var msg Account
result, err := msg.UnmarshalCanotoFrom(canoto.Reader{
	B:                  b,
	AllowUnknownFields: true,
	MemoryRemaining:    1 << 20,
	DepthLimit:         100,
})
```

The setting also applies to nested messages and to `Codec.Unmarshal`. Skipped fields are not charged against `MemoryRemaining`.

Skipped fields are not validated, so the input may not be canonical. `result.Skipped` reports whether any fields were skipped. If none were, the input was canonical.

### Compatibility

*Before* and *After* are two versions of a message's definition, where After is newer. The change from Before to After is:

- **Backwards compatible** if After can read messages produced by Before.
- **Forwards compatible** if Before can read messages produced by After.

Some changes are compatible because of the definitions alone. Others are only compatible if the messages actually produced meet a condition that the definitions do not enforce, which the application must maintain. Some common changes, though not the only ones:

| Before                                       | After                                   | After reads Before (backwards)                                            | Before reads After (forwards)                                            |
|----------------------------------------------|-----------------------------------------|---------------------------------------------------------------------------|--------------------------------------------------------------------------|
| —                                            | A new field                             | Yes                                                                       | If Before sets `AllowUnknownFields`                                      |
| A field                                      | —                                       | If After sets `AllowUnknownFields`                                        | Yes                                                                      |
| A varint                                     | A larger varint of the same signedness  | Yes                                                                       | If After only produces values that fit in Before's size                  |
| A varint                                     | A smaller varint of the same signedness | If Before only produces values that fit in After's size                   | Yes                                                                      |
| `bool`                                       | `uint`                                  | Yes                                                                       | If After only produces 0 or 1                                            |
| `string`                                     | `bytes`                                 | Yes                                                                       | If After only produces valid UTF-8                                       |
| `fixed bytes`                                | `bytes`                                 | Yes                                                                       | If After only produces values of the fixed length that are not all zeros |
| `bytes`                                      | `fixed bytes`                           | If Before only produces values of the fixed length that are not all zeros | Yes                                                                      |
| `value`                                      | `bytes`                                 | Yes                                                                       | If After only produces canonical encodings of the message                |
| `value`                                      | `pointer`                               | Yes                                                                       | If After never produces a pointer to a zero message                      |
| `pointer`                                    | `value`                                 | If Before never produces a pointer to a zero message                      | Yes                                                                      |
| `string`, `bytes`, `fixed bytes`, or `value` | `repeated` of the same type             | Yes                                                                       | If After never produces more than one entry, or a zero entry             |
| `repeated`                                   | `fixed repeated`                        | If Before only produces slices of the fixed length with a non-zero entry  | Yes                                                                      |
| Fields outside of a OneOf                    | The same fields in a OneOf              | If Before never sets more than one of the fields                          | Yes                                                                      |

A field whose value is the zero value of its type is never encoded, so an application can meet these conditions by leaving fields unset. For example, After can add a field but leave it unset until Before is no longer supported.
