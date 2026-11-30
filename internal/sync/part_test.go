package sync

import (
	"errors"
	"hash/crc32"
	"testing"
)

func TestParsePart(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    Part
		wantErr bool
	}{
		{name: "first of one", in: "0/1", want: Part{Index: 0, Count: 1}},
		{name: "middle part", in: "2/4", want: Part{Index: 2, Count: 4}},
		{name: "last part of the maximum", in: "1023/1024", want: Part{Index: 1023, Count: 1024}},
		{name: "index equal to count", in: "4/4", wantErr: true},
		{name: "index above count", in: "5/4", wantErr: true},
		{name: "zero count", in: "0/0", wantErr: true},
		{name: "count above the maximum", in: "0/1025", wantErr: true},
		{name: "negative index", in: "-1/4", wantErr: true},
		{name: "signed index", in: "+1/4", wantErr: true},
		{name: "hexadecimal index", in: "0x1/4", wantErr: true},
		{name: "missing slash", in: "14", wantErr: true},
		{name: "extra segment", in: "1/2/3", wantErr: true},
		{name: "empty", in: "", wantErr: true},
		{name: "empty index", in: "/4", wantErr: true},
		{name: "empty count", in: "1/", wantErr: true},
		{name: "spaces", in: "1 / 4", wantErr: true},
		{name: "overflowing count", in: "0/99999999999999999999", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePart(tt.in)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidPart) {
					t.Fatalf("ParsePart(%q) error = %v, want ErrInvalidPart", tt.in, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("ParsePart(%q) = %+v, %v, want %+v", tt.in, got, err, tt.want)
			}
		})
	}
}

func TestPart_StringRoundTripsThroughParsePart(t *testing.T) {
	part := Part{Index: 3, Count: 7}

	got, err := ParsePart(part.String())

	if err != nil || got != part || part.String() != "3/7" {
		t.Errorf("round trip = %+v, %v via %q, want %+v", got, err, part.String(), part)
	}
}

func TestPart_ContainsFollowsTheCRC32Bucket(t *testing.T) {
	vectors := []struct {
		mangaKey string
		crc      uint32
		count    int
		index    int
	}{
		{mangaKey: "2499283573021220255|/manga/one-piece", crc: 125998435, count: 4, index: 3},
		{mangaKey: "1|/m", crc: 354940004, count: 7, index: 6},
	}
	for _, v := range vectors {
		t.Run(v.mangaKey, func(t *testing.T) {
			if got := crc32.ChecksumIEEE([]byte(v.mangaKey)); got != v.crc {
				t.Fatalf("crc32(%q) = %d, want %d", v.mangaKey, got, v.crc)
			}

			for index := 0; index < v.count; index++ {
				if got, want := (Part{Index: index, Count: v.count}).Contains(v.mangaKey), index == v.index; got != want {
					t.Errorf("Part{%d, %d}.Contains(%q) = %v, want %v", index, v.count, v.mangaKey, got, want)
				}
			}
		})
	}
}

func TestSuggestedParts(t *testing.T) {
	tests := []struct {
		chapters int
		want     int
	}{
		{chapters: 0, want: 1},
		{chapters: 1, want: 1},
		{chapters: chaptersPerPart, want: 1},
		{chapters: chaptersPerPart + 1, want: 2},
		{chapters: 384_000, want: 39},
		{chapters: MaxParts * chaptersPerPart, want: MaxParts},
		{chapters: MaxParts*chaptersPerPart + 1, want: MaxParts},
		{chapters: -5, want: 1},
	}
	for _, tt := range tests {
		if got := SuggestedParts(tt.chapters); got != tt.want {
			t.Errorf("SuggestedParts(%d) = %d, want %d", tt.chapters, got, tt.want)
		}
	}
}
