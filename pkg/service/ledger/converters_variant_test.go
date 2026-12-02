package ledger

import (
	"testing"

	"github.com/noders-team/go-daml/pkg/codec"
	"github.com/noders-team/go-daml/pkg/types"
	v2 "github.com/noders-team/go-daml/proto/com/daml/ledger/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// rsShape has the shape codegen generates for a Daml variant.
type rsCircle struct {
	Owner types.PARTY `json:"owner"`
	Label types.TEXT  `json:"label"`
}

type rsShape struct {
	ShapeCircle *rsCircle   `json:"Shape_Circle,omitempty"`
	ShapeEmpty  *types.UNIT `json:"Shape_Empty,omitempty"`
}

func (v rsShape) MarshalJSON() ([]byte, error) { return codec.NewJsonCodec().Marshall(v) }
func (v *rsShape) UnmarshalJSON(b []byte) error {
	return codec.NewJsonCodec().Unmarshall(b, v)
}

func (v rsShape) GetVariantTag() string {
	switch {
	case v.ShapeCircle != nil:
		return "Shape_Circle"
	case v.ShapeEmpty != nil:
		return "Shape_Empty"
	}
	return ""
}

func (v rsShape) GetVariantValue() interface{} {
	switch {
	case v.ShapeCircle != nil:
		return v.ShapeCircle
	case v.ShapeEmpty != nil:
		return v.ShapeEmpty
	}
	return nil
}

type rsDrawing struct {
	Name    types.TEXT `json:"name"`
	Shapes  []rsShape  `json:"shapes"`
	Primary rsShape    `json:"primary"`
}

func pbField(label string, v *v2.Value) *v2.RecordField {
	return &v2.RecordField{Label: label, Value: v}
}
func pbRecord(fields ...*v2.RecordField) *v2.Value {
	return &v2.Value{Sum: &v2.Value_Record{Record: &v2.Record{Fields: fields}}}
}
func pbVariant(constructor string, value *v2.Value) *v2.Value {
	return &v2.Value{Sum: &v2.Value_Variant{Variant: &v2.Variant{Constructor: constructor, Value: value}}}
}

// RecordToStruct must fill generated variants from proto variants: the
// converters turn them into {"tag","value"} and the codec reads that back.
func TestRecordToStruct_Variant(t *testing.T) {
	circle := func(owner, label string) *v2.Value {
		return pbVariant("Shape_Circle", pbRecord(
			pbField("owner", &v2.Value{Sum: &v2.Value_Party{Party: owner}}),
			pbField("label", &v2.Value{Sum: &v2.Value_Text{Text: label}}),
		))
	}
	record := pbRecord(
		pbField("name", &v2.Value{Sum: &v2.Value_Text{Text: "m1"}}),
		pbField("shapes", &v2.Value{Sum: &v2.Value_List{List: &v2.List{Elements: []*v2.Value{
			circle("alice::1220", "first"),
			circle("bob::1220", "other"),
		}}}}),
		pbField("primary", pbVariant("Shape_Empty", &v2.Value{Sum: &v2.Value_Unit{Unit: &emptypb.Empty{}}})),
	).GetRecord()

	var got rsDrawing
	require.NoError(t, RecordToStruct(record, &got))

	assert.Equal(t, types.TEXT("m1"), got.Name)
	require.Len(t, got.Shapes, 2)
	require.NotNil(t, got.Shapes[0].ShapeCircle, "variant payload must be decoded")
	assert.Equal(t, types.PARTY("alice::1220"), got.Shapes[0].ShapeCircle.Owner)
	assert.Equal(t, types.TEXT("first"), got.Shapes[0].ShapeCircle.Label)
	assert.Equal(t, "Shape_Circle", got.Shapes[1].GetVariantTag())
	assert.Equal(t, "Shape_Empty", got.Primary.GetVariantTag())
}
