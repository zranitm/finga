package message

import (
	"google.golang.org/protobuf/proto"

	"finga/pkg/wsconn"
)

// Name is the name of the client message data is, for the metric that counts what is sent; false when data is none.
func Name(data any) (string, bool) {
	switch m := data.(type) {
	case proto.Message:
		return string(m.ProtoReflect().Descriptor().Name()), true
	case wsconn.Spliced:
		return string(m.Own.ProtoReflect().Descriptor().Name()), true
	}
	return "", false
}
