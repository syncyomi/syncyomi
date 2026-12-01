package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParsePartMerges_ReadsOnlySuccessfulPartMergesInLogOrder(t *testing.T) {
	file, err := os.Open(filepath.Join("testdata", "server_merge_lines.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	got, err := ParsePartMerges(file)

	if err != nil {
		t.Fatal(err)
	}
	want := []PartMerge{
		{Device: "device one", Index: 0, Count: 3, Total: 12 * time.Millisecond, HasTotal: true},
		{Device: "device one", Index: 1, Count: 3, Total: 12 * time.Millisecond, HasTotal: true},
		{Device: "device one", Index: 2, Count: 3, Total: 12 * time.Millisecond, HasTotal: true},
		{Device: "phone-b", Index: 0, Count: 2, Total: 12 * time.Millisecond, HasTotal: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParsePartMerges_IgnoresMergesWithoutPartFields(t *testing.T) {
	line := "INF merged cursor=0 device=a full=true part=1\nINF merged device=a full=true parts=2\n"

	got, err := ParsePartMerges(strings.NewReader(line))

	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v, want no part merges", got, err)
	}
}

func TestParsePartMerges_ReadsAnUncoloredLine(t *testing.T) {
	line := "<nil> INF merged cursor=0 device=phone full=true part=3 parts=5 seq=1\n"

	got, err := ParsePartMerges(strings.NewReader(line))

	want := []PartMerge{{Device: "phone", Index: 3, Count: 5}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
}

func TestPartCoverage(t *testing.T) {
	tests := []struct {
		name      string
		merges    []PartMerge
		wantCount int
		wantErr   bool
	}{
		{name: "every index once, in any order", merges: []PartMerge{{Index: 1, Count: 3}, {Index: 0, Count: 3}, {Index: 2, Count: 3}}, wantCount: 3},
		{name: "a single part", merges: []PartMerge{{Index: 0, Count: 1}}, wantCount: 1},
		{name: "no merges", merges: nil, wantErr: true},
		{name: "a missing index", merges: []PartMerge{{Index: 0, Count: 3}, {Index: 2, Count: 3}}, wantErr: true},
		{name: "a retried index", merges: []PartMerge{{Index: 0, Count: 2}, {Index: 1, Count: 2}, {Index: 1, Count: 2}}, wantCount: 2},
		{name: "every index retried", merges: []PartMerge{{Index: 0, Count: 2}, {Index: 0, Count: 2}, {Index: 1, Count: 2}, {Index: 1, Count: 2}}, wantCount: 2},
		{name: "two different counts", merges: []PartMerge{{Index: 0, Count: 2}, {Index: 1, Count: 3}}, wantErr: true},
		{name: "an index past the count", merges: []PartMerge{{Index: 0, Count: 1}, {Index: 1, Count: 1}}, wantErr: true},
		{name: "a negative index", merges: []PartMerge{{Index: -1, Count: 1}, {Index: 0, Count: 1}}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotCount, err := PartCoverage(tc.merges)

			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error %v", err, tc.wantErr)
			}
			if gotCount != tc.wantCount {
				t.Errorf("count = %d, want %d", gotCount, tc.wantCount)
			}
		})
	}
}

func TestSyncServerPartMerges_ReadsTheServerLog(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "server.log")
	if err := os.WriteFile(logPath, []byte("INF merged device=d full=true part=0 parts=2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := &SyncServer{LogPath: logPath}

	got, err := srv.PartMerges()

	want := []PartMerge{{Device: "d", Index: 0, Count: 2}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
}

func TestPartMergesOf_KeepsOnlyTheNamedDevicesMerges(t *testing.T) {
	merges := []PartMerge{
		{Device: "a", Index: 0, Count: 2},
		{Device: "b", Index: 0, Count: 3},
		{Device: "a", Index: 1, Count: 2},
	}

	got := PartMergesOf(merges, "a")

	want := []PartMerge{{Device: "a", Index: 0, Count: 2}, {Device: "a", Index: 1, Count: 2}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParsePartMerges_ReadsTheTotalAsMilliseconds(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		want     time.Duration
		wantHave bool
	}{
		{name: "a whole number", line: "INF merged device=a part=0 parts=2 total=250", want: 250 * time.Millisecond, wantHave: true},
		{name: "a fraction", line: "INF merged device=a part=0 parts=2 total=1234.5", want: 1234500 * time.Microsecond, wantHave: true},
		{name: "a zero total", line: "INF merged device=a part=0 parts=2 total=0", want: 0, wantHave: true},
		{name: "no total", line: "INF merged device=a part=0 parts=2", want: 0, wantHave: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParsePartMerges(strings.NewReader(tc.line + "\n"))

			if err != nil || len(got) != 1 {
				t.Fatalf("got %v, %v, want one merge", got, err)
			}
			if got[0].Total != tc.want || got[0].HasTotal != tc.wantHave {
				t.Errorf("total = %v (known %v), want %v (known %v)", got[0].Total, got[0].HasTotal, tc.want, tc.wantHave)
			}
		})
	}
}

func TestSlowestMerge(t *testing.T) {
	tests := []struct {
		name    string
		merges  []PartMerge
		want    time.Duration
		wantHas bool
	}{
		{name: "the longest known total", merges: []PartMerge{{Total: time.Second, HasTotal: true}, {Total: 3 * time.Second, HasTotal: true}, {Total: 2 * time.Second, HasTotal: true}}, want: 3 * time.Second, wantHas: true},
		{name: "ignores a merge without a total", merges: []PartMerge{{Total: 0}, {Total: time.Second, HasTotal: true}}, want: time.Second, wantHas: true},
		{name: "no merge has a total", merges: []PartMerge{{Index: 0}, {Index: 1}}, wantHas: false},
		{name: "no merges", merges: nil, wantHas: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, has := SlowestMerge(tc.merges)

			if got != tc.want || has != tc.wantHas {
				t.Errorf("got %v, %v, want %v, %v", got, has, tc.want, tc.wantHas)
			}
		})
	}
}

func TestMergesOf_KeepsTheNamedDevicesMergesInLogOrder(t *testing.T) {
	file, err := os.Open(filepath.Join("testdata", "server_merge_lines.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	merges, err := ParseMerges(file)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		device string
		want   []Merge
	}{
		{device: "phone-b", want: []Merge{{Device: "phone-b", Full: true}, {Device: "phone-b", Full: false}}},
		{device: "e2e-synthetic-seed", want: []Merge{{Device: "e2e-synthetic-seed", Full: true}}},
		{device: "nobody", want: nil},
	}
	for _, tc := range tests {
		t.Run(tc.device, func(t *testing.T) {
			if got := MergesOf(merges, tc.device); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseMerges_SkipsFailedMergesAndLinesWithoutAFullField(t *testing.T) {
	log := "ERR merge failed device=a full=true\nINF merged device=b\nINF merged device=c full=false\n"

	got, err := ParseMerges(strings.NewReader(log))

	want := []Merge{{Device: "c", Full: false}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
}
