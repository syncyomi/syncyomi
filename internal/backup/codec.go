package backup

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

var gzipMagic = []byte{0x1f, 0x8b}

const NoLimit int64 = 0

var ErrTooLarge = errors.New("backup too large")

// Decode inflates gzip transparently because .tachibk files are gzipped while sync payloads are raw.
func Decode(data []byte, maxInflatedBytes int64) (*pb.Backup, error) {
	return decode(data, maxInflatedBytes, recordBudget(maxInflatedBytes))
}

func decode(data []byte, maxInflatedBytes, maxRecords int64) (*pb.Backup, error) {
	if bytes.HasPrefix(data, gzipMagic) {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("gunzip backup: %w", err)
		}
		defer gz.Close()
		if data, err = inflate(gz, maxInflatedBytes); err != nil {
			return nil, fmt.Errorf("gunzip backup: %w", err)
		}
	}

	if err := checkRecordBudget(data, maxRecords); err != nil {
		return nil, fmt.Errorf("decode backup: %w", err)
	}

	b := &pb.Backup{}
	if err := proto.Unmarshal(data, b); err != nil {
		return nil, fmt.Errorf("decode backup: %w", err)
	}
	return b, nil
}

func inflate(gz io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return io.ReadAll(gz)
	}
	data, err := io.ReadAll(io.LimitReader(gz, maxBytes+1))
	if err == nil && int64(len(data)) > maxBytes {
		return nil, ErrTooLarge
	}
	return data, err
}

func Encode(b *pb.Backup) ([]byte, error) {
	return encodeWithClientRequiredFields(b, func() ([]byte, error) {
		return proto.MarshalOptions{Deterministic: true}.Marshal(b)
	})
}

func EncodeGzip(b *pb.Backup) ([]byte, error) {
	raw, err := Encode(b)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(raw); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func MangaKey(source int64, url string) string {
	return fmt.Sprintf("%d|%s", source, url)
}

// IsFavorite honours the Kotlin default: an absent field means true.
func IsFavorite(m *pb.BackupManga) bool {
	return m.Favorite == nil || *m.Favorite
}

func IsFavoritePayload(payload []byte) (bool, error) {
	var m pb.BackupManga
	if err := proto.Unmarshal(payload, &m); err != nil {
		return false, fmt.Errorf("decode manga: %w", err)
	}
	return IsFavorite(&m), nil
}

const chapterReadFieldNumber protowire.Number = 4

func IsReadChapterPayload(payload []byte) (bool, error) {
	read := false
	for len(payload) > 0 {
		number, wireType, n := protowire.ConsumeTag(payload)
		if n < 0 {
			return false, fmt.Errorf("decode chapter: %w", protowire.ParseError(n))
		}
		payload = payload[n:]
		if number == chapterReadFieldNumber && wireType == protowire.VarintType {
			value, n := protowire.ConsumeVarint(payload)
			if n < 0 {
				return false, fmt.Errorf("decode chapter: %w", protowire.ParseError(n))
			}
			read = value != 0
			payload = payload[n:]
			continue
		}
		n = protowire.ConsumeFieldValue(number, wireType, payload)
		if n < 0 {
			return false, fmt.Errorf("decode chapter: %w", protowire.ParseError(n))
		}
		payload = payload[n:]
	}
	return read, nil
}

func SetFavorite(m *pb.BackupManga, favorite bool) {
	m.Favorite = proto.Bool(favorite)
}
