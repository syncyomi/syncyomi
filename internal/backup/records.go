package backup

import (
	"fmt"
	"math"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const minBytesPerRecord = 64

func recordBudget(maxInflatedBytes int64) int64 {
	if maxInflatedBytes <= 0 {
		return math.MaxInt64
	}
	return maxInflatedBytes / minBytesPerRecord
}

func checkRecordBudget(data []byte, maxRecords int64) error {
	remaining := maxRecords
	return countRecords(data, new(pb.Backup).ProtoReflect().Descriptor(), &remaining)
}

func countRecords(data []byte, message protoreflect.MessageDescriptor, remaining *int64) error {
	fields := message.Fields()
	for len(data) > 0 {
		number, wire, n := protowire.ConsumeTag(data)
		if n < 0 {
			return scanError(n)
		}
		data = data[n:]
		n = protowire.ConsumeFieldValue(number, wire, data)
		if n < 0 {
			return scanError(n)
		}
		value := data[:n]
		data = data[n:]

		field := fields.ByNumber(number)
		if field == nil {
			continue
		}
		if err := countField(field, wire, value, remaining); err != nil {
			return err
		}
	}
	return nil
}

func countField(field protoreflect.FieldDescriptor, wire protowire.Type, value []byte, remaining *int64) error {
	if wire != protowire.BytesType {
		if field.IsList() {
			return spend(remaining, 1)
		}
		return nil
	}
	payload, n := protowire.ConsumeBytes(value)
	if n < 0 {
		return scanError(n)
	}
	switch field.Kind() {
	case protoreflect.MessageKind:
		if field.IsList() {
			if err := spend(remaining, 1); err != nil {
				return err
			}
		}
		return countRecords(payload, field.Message(), remaining)
	case protoreflect.StringKind, protoreflect.BytesKind:
		if field.IsList() {
			return spend(remaining, 1)
		}
	default:
		if field.IsList() {
			return spend(remaining, packedElements(field.Kind(), payload))
		}
	}
	return nil
}

func packedElements(kind protoreflect.Kind, payload []byte) int64 {
	switch kind {
	case protoreflect.Fixed32Kind, protoreflect.Sfixed32Kind, protoreflect.FloatKind:
		return int64(len(payload) / 4)
	case protoreflect.Fixed64Kind, protoreflect.Sfixed64Kind, protoreflect.DoubleKind:
		return int64(len(payload) / 8)
	}
	var elements int64
	for _, b := range payload {
		if b < 0x80 {
			elements++
		}
	}
	return elements
}

func spend(remaining *int64, records int64) error {
	*remaining -= records
	if *remaining < 0 {
		return fmt.Errorf("%w: too many records", ErrTooLarge)
	}
	return nil
}

func scanError(n int) error {
	return fmt.Errorf("scan records: %w", protowire.ParseError(n))
}
