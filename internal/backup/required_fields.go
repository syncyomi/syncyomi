package backup

import (
	"slices"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// clientRequiredFields are declared without a default in TachiyomiSY, Komikku and Mihon, whose decoder rejects the whole library when one is absent; proto3 leaves them out at zero.
var clientRequiredFields = map[protoreflect.Name][]protowire.Number{
	"BackupManga":                {1, 2},
	"BackupChapter":              {1, 2},
	"BackupCategory":             {1},
	"BackupHistory":              {1, 2},
	"BackupTracking":             {1, 2},
	"BackupSource":               {2},
	"BackupSavedSearch":          {1},
	"BackupPreference":           {1},
	"BackupSourcePreferences":    {1},
	"BackupExtensionStore":       {1, 2, 4, 5},
	"BackupMergedMangaReference": {1, 2, 3, 4, 5, 6, 7, 8},
	"BackupSearchMetadata":       {2, 4},
	"BackupSearchTag":            {2, 3},
	"BackupSearchTitle":          {1, 2},
}

type restoreUnknown struct {
	message protoreflect.Message
	unknown protoreflect.RawFields
}

func encodeWithClientRequiredFields(b *pb.Backup, encode func() ([]byte, error)) ([]byte, error) {
	var changed []restoreUnknown
	writeClientRequiredFields(b.ProtoReflect(), &changed)
	defer func() {
		for _, c := range slices.Backward(changed) {
			c.message.SetUnknown(c.unknown)
		}
	}()
	return encode()
}

func writeClientRequiredFields(m protoreflect.Message, changed *[]restoreUnknown) {
	fields := m.Descriptor().Fields()
	var zeros []byte
	for _, num := range clientRequiredFields[m.Descriptor().Name()] {
		if fd := fields.ByNumber(num); !m.Has(fd) {
			zeros = append(zeros, zeroFieldValue(fd)...)
		}
	}
	if len(zeros) > 0 {
		unknown := m.GetUnknown()
		*changed = append(*changed, restoreUnknown{m, unknown})
		m.SetUnknown(append(slices.Clone(unknown), zeros...))
	}
	m.Range(func(fd protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		switch {
		case fd.Message() == nil || fd.IsMap():
		case fd.IsList():
			for i := range value.List().Len() {
				writeClientRequiredFields(value.List().Get(i).Message(), changed)
			}
		default:
			writeClientRequiredFields(value.Message(), changed)
		}
		return true
	})
}

func zeroFieldValue(fd protoreflect.FieldDescriptor) []byte {
	switch fd.Kind() {
	case protoreflect.Int32Kind, protoreflect.Int64Kind, protoreflect.BoolKind:
		return protowire.AppendVarint(protowire.AppendTag(nil, fd.Number(), protowire.VarintType), 0)
	case protoreflect.StringKind:
		return protowire.AppendString(protowire.AppendTag(nil, fd.Number(), protowire.BytesType), "")
	}
	return nil
}
