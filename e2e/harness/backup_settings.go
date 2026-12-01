package harness

import (
	"fmt"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/proto"
)

func StripBackupForRestore(b *pb.Backup) (*pb.Backup, error) {
	kept := &pb.Backup{
		BackupManga:      b.BackupManga,
		BackupCategories: b.BackupCategories,
		BackupSources:    b.BackupSources,
	}
	encoded, err := proto.Marshal(kept)
	if err != nil {
		return nil, fmt.Errorf("encode the kept sections: %w", err)
	}
	stripped := &pb.Backup{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(encoded, stripped); err != nil {
		return nil, fmt.Errorf("decode the kept sections: %w", err)
	}
	for _, m := range stripped.BackupManga {
		m.ThumbnailUrl = nil
		m.CustomThumbnailUrl = nil
	}
	return stripped, nil
}
