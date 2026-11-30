package sync

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"strconv"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

const (
	maxParts        = 1024
	chaptersPerPart = 10000
)

var (
	errInvalidPart      = errors.New("invalid part")
	ErrMangaOutsidePart = fmt.Errorf("%w: a manga is outside the declared part", ErrBadPayload)
)

type Part struct {
	Index int
	Count int
}

func ParsePart(s string) (Part, error) {
	rawIndex, rawCount, ok := strings.Cut(s, "/")
	if !ok {
		return Part{}, fmt.Errorf("%w: %q is not <index>/<count>", errInvalidPart, s)
	}
	index, err := strconv.ParseUint(rawIndex, 10, 16)
	if err != nil {
		return Part{}, fmt.Errorf("%w: index %q", errInvalidPart, rawIndex)
	}
	count, err := strconv.ParseUint(rawCount, 10, 16)
	if err != nil {
		return Part{}, fmt.Errorf("%w: count %q", errInvalidPart, rawCount)
	}
	if count < 1 || count > maxParts || index >= count {
		return Part{}, fmt.Errorf("%w: %q needs 0 <= index < count <= %d", errInvalidPart, s, maxParts)
	}
	return Part{Index: int(index), Count: int(count)}, nil
}

func (p Part) String() string {
	return strconv.Itoa(p.Index) + "/" + strconv.Itoa(p.Count)
}

func (p Part) contains(mangaKey string) bool {
	return int(crc32.ChecksumIEEE([]byte(mangaKey))%uint32(p.Count)) == p.Index
}

func SuggestedParts(liveChapters int) int {
	return min(max((liveChapters+chaptersPerPart-1)/chaptersPerPart, 1), maxParts)
}

func (s *service) LiveChapterCount(ctx context.Context, apiKey string) (int, error) {
	var count int
	err := s.store.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		var err error
		count, err = tx.CountLiveOfKind(ctx, merge.KindChapter)
		return err
	})
	return count, err
}
