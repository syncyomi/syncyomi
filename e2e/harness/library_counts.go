package harness

import (
	"database/sql"
	"fmt"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
)

type LibraryCounts struct {
	Mangas   int
	Chapters int
	History  int
}

func ReadLibraryCounts(db *sql.DB) (LibraryCounts, error) {
	var counts LibraryCounts
	if err := db.QueryRow(`SELECT COUNT(*) FROM mangas WHERE favorite = 1`).Scan(&counts.Mangas); err != nil {
		return LibraryCounts{}, fmt.Errorf("count library manga: %w", err)
	}
	err := db.QueryRow(`SELECT COUNT(*) FROM chapters c JOIN mangas m ON m._id = c.manga_id WHERE m.favorite = 1`).Scan(&counts.Chapters)
	if err != nil {
		return LibraryCounts{}, fmt.Errorf("count library chapters: %w", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM e2e_history`).Scan(&counts.History); err != nil {
		return LibraryCounts{}, fmt.Errorf("count history entries: %w", err)
	}
	return counts, nil
}

func CountLibrary(b *pb.Backup) LibraryCounts {
	var counts LibraryCounts
	for _, m := range b.BackupManga {
		counts.History += len(m.History)
		if backup.IsFavorite(m) {
			counts.Mangas++
			counts.Chapters += len(m.Chapters)
		}
	}
	return counts
}

func TotalChapters(b *pb.Backup) int {
	total := 0
	for _, m := range b.BackupManga {
		total += len(m.Chapters)
	}
	return total
}
