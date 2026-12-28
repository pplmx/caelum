package server

import (
	"encoding/json"
	"reflect"

	"github.com/go-kratos/kratos/v3/encoding"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var protoMessageType = reflect.TypeFor[proto.Message]()

var (
	protoJSONMarshaler   = protojson.MarshalOptions{EmitUnpopulated: true}
	protoJSONUnmarshaler = protojson.UnmarshalOptions{DiscardUnknown: true}
)

// Kratos v3 registers standard library JSON for application/json. This service
// exposes protobuf messages over REST, so replace the "json" codec after the
// transport package initializes with a proto-aware implementation. The core
// application/protojson codec remains available for explicit protojson clients.
func init() {
	encoding.RegisterCodec(protoJSONCodec{})
}

type protoJSONCodec struct{}

func (protoJSONCodec) Name() string { return "json" }

func (protoJSONCodec) Marshal(v any) ([]byte, error) {
	if msg, ok := v.(proto.Message); ok {
		return protoJSONMarshaler.Marshal(msg)
	}
	if marshaler, ok := v.(json.Marshaler); ok {
		return marshaler.MarshalJSON()
	}
	return json.Marshal(v)
}

func (protoJSONCodec) Unmarshal(data []byte, v any) error {
	if len(data) == 0 {
		return nil
	}
	if msg, ok := v.(proto.Message); ok {
		return protoJSONUnmarshaler.Unmarshal(data, msg)
	}
	if unmarshaler, ok := v.(json.Unmarshaler); ok {
		return unmarshaler.UnmarshalJSON(data)
	}
	rv := reflect.ValueOf(v)
	if rv.IsValid() && rv.Kind() == reflect.Pointer {
		elem := rv.Elem()
		if elem.Kind() == reflect.Pointer && elem.Type().Implements(protoMessageType) {
			if elem.IsNil() {
				elem.Set(reflect.New(elem.Type().Elem()))
			}
			if msg, ok := reflect.TypeAssert[proto.Message](elem); ok {
				return protoJSONUnmarshaler.Unmarshal(data, msg)
			}
		}
	}
	return json.Unmarshal(data, v)
}
