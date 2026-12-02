package codec

import (
	"encoding/json"
	"testing"

	. "github.com/noders-team/go-daml/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The types below have exactly the shape internal/codegen/source.go.tpl
// generates: a variant is a struct with one pointer field per constructor,
// json-tagged with the constructor name, value-owner VARIANT methods and
// codec-backed (Un)MarshalJSON.

type vtCircle struct {
	Owner PARTY `json:"owner"`
	Label TEXT  `json:"label"`
}

func (t vtCircle) MarshalJSON() ([]byte, error) { return NewJsonCodec().Marshall(t) }
func (t *vtCircle) UnmarshalJSON(b []byte) error {
	return NewJsonCodec().Unmarshall(b, t)
}

// vtShape: constructors with a record, a primitive and a unit payload.
type vtShape struct {
	ShapeCircle *vtCircle `json:"Shape_Circle,omitempty"`
	ShapeLabel  *TEXT     `json:"Shape_Label,omitempty"`
	ShapeEmpty  *UNIT     `json:"Shape_Empty,omitempty"`
}

func (v vtShape) MarshalJSON() ([]byte, error) { return NewJsonCodec().Marshall(v) }
func (v *vtShape) UnmarshalJSON(b []byte) error {
	return NewJsonCodec().Unmarshall(b, v)
}

func (v vtShape) GetVariantTag() string {
	switch {
	case v.ShapeCircle != nil:
		return "Shape_Circle"
	case v.ShapeLabel != nil:
		return "Shape_Label"
	case v.ShapeEmpty != nil:
		return "Shape_Empty"
	}
	return ""
}

func (v vtShape) GetVariantValue() interface{} {
	switch {
	case v.ShapeCircle != nil:
		return v.ShapeCircle
	case v.ShapeLabel != nil:
		return v.ShapeLabel
	case v.ShapeEmpty != nil:
		return v.ShapeEmpty
	}
	return nil
}

var _ VARIANT = (*vtShape)(nil)

// vtNested: a variant whose payload is another variant.
type vtNested struct {
	Inner *vtShape `json:"Inner,omitempty"`
}

func (v vtNested) GetVariantTag() string {
	if v.Inner != nil {
		return "Inner"
	}
	return ""
}

func (v vtNested) GetVariantValue() interface{} {
	if v.Inner != nil {
		return v.Inner
	}
	return nil
}

// vtDrawing: a record holding variants in a list, a plain field and an optional.
type vtDrawing struct {
	Name     TEXT      `json:"name"`
	Shapes   []vtShape `json:"shapes"`
	Primary  vtShape   `json:"primary"`
	Fallback *vtShape  `json:"fallback"`
	Wrapped  vtNested  `json:"wrapped"`
}

func (m vtDrawing) MarshalJSON() ([]byte, error) { return NewJsonCodec().Marshall(m) }
func (m *vtDrawing) UnmarshalJSON(b []byte) error {
	return NewJsonCodec().Unmarshall(b, m)
}

func label(s string) *TEXT { t := TEXT(s); return &t }

func TestJsonCodec_Unmarshall_Variant_Constructors(t *testing.T) {
	codec := NewJsonCodec()
	tests := []struct {
		name  string
		input string
		want  vtShape
	}{
		{
			name:  "record payload",
			input: `{"tag":"Shape_Circle","value":{"owner":"alice::1220","label":"first"}}`,
			want:  vtShape{ShapeCircle: &vtCircle{Owner: "alice::1220", Label: "first"}},
		},
		{
			name:  "primitive payload",
			input: `{"tag":"Shape_Label","value":"hello"}`,
			want:  vtShape{ShapeLabel: label("hello")},
		},
		{
			name:  "unit payload as the ledger converters send it",
			input: `{"tag":"Shape_Empty","value":{"_type":"unit"}}`,
			want:  vtShape{ShapeEmpty: &UNIT{}},
		},
		{
			name:  "unit payload as null",
			input: `{"tag":"Shape_Empty","value":null}`,
			want:  vtShape{ShapeEmpty: &UNIT{}},
		},
		{
			name:  "empty object is the zero variant",
			input: `{}`,
			want:  vtShape{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got vtShape
			require.NoError(t, codec.Unmarshall([]byte(tt.input), &got))
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want.GetVariantTag(), got.GetVariantTag())
		})
	}
}

func TestJsonCodec_Unmarshall_Variant_Errors(t *testing.T) {
	codec := NewJsonCodec()
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{"unknown constructor", `{"tag":"Shape_Square","value":{}}`, `no constructor "Shape_Square"`},
		{"missing tag", `{"value":"x"}`, "variant missing tag field"},
		{"not an object", `"Shape_Label"`, "expected object for variant"},
		{"payload of the wrong type", `{"tag":"Shape_Label","value":{"a":1}}`, "constructor Shape_Label"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got vtShape
			err := codec.Unmarshall([]byte(tt.input), &got)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestJsonCodec_Unmarshall_Variant_InsideRecord(t *testing.T) {
	input := `{
		"name": "m1",
		"shapes": [
			{"tag":"Shape_Circle","value":{"owner":"a::1","label":"first"}},
			{"tag":"Shape_Label","value":"second"}
		],
		"primary": {"tag":"Shape_Empty","value":{"_type":"unit"}},
		"fallback": {"tag":"Shape_Circle","value":{"owner":"b::2","label":"fb"}},
		"wrapped": {"tag":"Inner","value":{"tag":"Shape_Label","value":"deep"}}
	}`
	var got vtDrawing
	require.NoError(t, NewJsonCodec().Unmarshall([]byte(input), &got))

	assert.Equal(t, TEXT("m1"), got.Name)
	require.Len(t, got.Shapes, 2)
	assert.Equal(t, &vtCircle{Owner: "a::1", Label: "first"}, got.Shapes[0].ShapeCircle)
	assert.Nil(t, got.Shapes[0].ShapeLabel)
	assert.Equal(t, label("second"), got.Shapes[1].ShapeLabel)
	assert.Nil(t, got.Shapes[1].ShapeCircle)
	assert.Equal(t, "Shape_Empty", got.Primary.GetVariantTag())
	require.NotNil(t, got.Fallback)
	assert.Equal(t, PARTY("b::2"), got.Fallback.ShapeCircle.Owner)
	require.NotNil(t, got.Wrapped.Inner)
	assert.Equal(t, label("deep"), got.Wrapped.Inner.ShapeLabel)
}

func TestJsonCodec_Unmarshall_Variant_NullOptional(t *testing.T) {
	input := `{"name":"m1","shapes":[],"primary":{},"fallback":null,"wrapped":{}}`
	var got vtDrawing
	require.NoError(t, NewJsonCodec().Unmarshall([]byte(input), &got))
	assert.Nil(t, got.Fallback)
	assert.Empty(t, got.Primary.GetVariantTag())
}

// Marshall writes {"tag","value"}; Unmarshall must read back exactly that.
func TestJsonCodec_RoundTrip_Variant(t *testing.T) {
	codec := NewJsonCodec()
	in := vtDrawing{
		Name: "m1",
		Shapes: []vtShape{
			{ShapeCircle: &vtCircle{Owner: "a::1", Label: "first"}},
			{ShapeLabel: label("second")},
			{ShapeEmpty: &UNIT{}},
		},
		Primary:  vtShape{ShapeLabel: label("p")},
		Fallback: &vtShape{ShapeCircle: &vtCircle{Owner: "b::2", Label: "fb"}},
		Wrapped:  vtNested{Inner: &vtShape{ShapeLabel: label("deep")}},
	}
	data, err := codec.Marshall(in)
	require.NoError(t, err)

	var wire map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &wire))
	shape0 := wire["shapes"].([]interface{})[0].(map[string]interface{})
	assert.Equal(t, "Shape_Circle", shape0["tag"], "wire form is {tag, value}")

	var out vtDrawing
	require.NoError(t, codec.Unmarshall(data, &out))
	assert.Equal(t, in, out)
}

// The generated UnmarshalJSON calls back into the codec; encoding/json
// entering through it must decode, not recurse.
func TestJsonCodec_Variant_GeneratedUnmarshalJSON(t *testing.T) {
	var v vtShape
	require.NoError(t, json.Unmarshal([]byte(`{"tag":"Shape_Label","value":"via encoding/json"}`), &v))
	assert.Equal(t, label("via encoding/json"), v.ShapeLabel)

	var m vtDrawing
	require.NoError(t, json.Unmarshal([]byte(`{"name":"m","shapes":[{"tag":"Shape_Label","value":"x"}],"primary":{},"fallback":null,"wrapped":{}}`), &m))
	require.Len(t, m.Shapes, 1)
	assert.Equal(t, label("x"), m.Shapes[0].ShapeLabel)
}

// Decoding into a variant that already holds another constructor replaces it.
func TestJsonCodec_Unmarshall_Variant_ReplacesPreviousConstructor(t *testing.T) {
	v := vtShape{ShapeCircle: &vtCircle{Owner: "old::1"}}
	require.NoError(t, NewJsonCodec().Unmarshall([]byte(`{"tag":"Shape_Label","value":"new"}`), &v))
	assert.Nil(t, v.ShapeCircle)
	assert.Equal(t, label("new"), v.ShapeLabel)
}
