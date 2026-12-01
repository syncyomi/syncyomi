package harness

import (
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
)

func TestReadLibraryCounts_CountsLibraryMangaTheirChaptersAndAllHistory(t *testing.T) {
	tests := []struct {
		name string
		seed []string
	}{
		{
			name: "legacy schema",
			seed: []string{
				`CREATE TABLE mangas(_id INTEGER PRIMARY KEY, title TEXT, favorite INTEGER)`,
				`CREATE TABLE chapters(_id INTEGER PRIMARY KEY, manga_id INTEGER, url TEXT, read INTEGER)`,
				`CREATE TABLE history(chapter_id INTEGER, last_read INTEGER)`,
				`INSERT INTO mangas VALUES (1, 'in', 1), (2, 'in too', 1), (3, 'outside', 0)`,
				`INSERT INTO chapters VALUES (1, 1, 'a', 0), (2, 1, 'b', 1), (3, 2, 'c', 0), (4, 3, 'd', 0), (5, 3, 'e', 0)`,
				`INSERT INTO history VALUES (1, 10), (4, 20)`,
			},
		},
		{
			name: "renamed schema",
			seed: []string{
				`CREATE TABLE manga(id INTEGER PRIMARY KEY, user_title TEXT, remote_title TEXT, user_favorite_at INTEGER, state_last_modified_at INTEGER)`,
				`CREATE TABLE chapter(id INTEGER PRIMARY KEY, manga_id INTEGER, remote_url TEXT, user_read INTEGER, state_last_modified_at INTEGER)`,
				`CREATE TABLE history(chapter_id INTEGER, read_at INTEGER)`,
				`INSERT INTO manga VALUES (1, NULL, 'in', 5, 0), (2, NULL, 'in too', 6, 0), (3, NULL, 'outside', NULL, 0)`,
				`INSERT INTO chapter VALUES (1, 1, 'a', 0, 0), (2, 1, 'b', 1, 0), (3, 2, 'c', 0, 0), (4, 3, 'd', 0, 0), (5, 3, 'e', 0, 0)`,
				`INSERT INTO history VALUES (1, 10), (4, 20)`,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := seedAppDB(t, tc.seed...)

			got, err := ReadLibraryCounts(db)

			if err != nil {
				t.Fatal(err)
			}
			if want := (LibraryCounts{Mangas: 2, Chapters: 3, History: 2}); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCountLibrary_CountsFavouritesTheirChaptersAndAllHistory(t *testing.T) {
	b := FixtureBackup("count", 3, 4)
	backup.SetFavorite(b.BackupManga[2], false)
	b.BackupManga[0].History = []*pb.BackupHistory{{Url: "a"}, {Url: "b"}}
	b.BackupManga[2].History = []*pb.BackupHistory{{Url: "c"}}

	got := CountLibrary(b)

	if want := (LibraryCounts{Mangas: 2, Chapters: 8, History: 3}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
