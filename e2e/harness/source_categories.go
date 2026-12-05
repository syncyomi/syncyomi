package harness

import (
	"database/sql"
	"slices"
)

const (
	LocalSourceID           int64 = 0
	EHentaiSourceID         int64 = 6901
	SourceCategoryKind            = "sy.source_category"
	SourceCategoryOrderKind       = "sy.source_category_order"
)

type SourceCategory struct {
	Name      string
	UID       int64
	SourceIDs []int64
}

func SourceCategories(db *sql.DB) ([]SourceCategory, error) {
	rows, err := db.Query(`SELECT id, name, state_uid FROM main.source_category ORDER BY "order"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[int64]int{}
	var out []SourceCategory
	for rows.Next() {
		var id int64
		var c SourceCategory
		if err := rows.Scan(&id, &c.Name, &c.UID); err != nil {
			return nil, err
		}
		ids[id] = len(out)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	assignments, err := db.Query(`SELECT category_id, source_id FROM main.source_category_assignment ORDER BY source_id`)
	if err != nil {
		return nil, err
	}
	defer assignments.Close()
	for assignments.Next() {
		var categoryID, sourceID int64
		if err := assignments.Scan(&categoryID, &sourceID); err != nil {
			return nil, err
		}
		if i, ok := ids[categoryID]; ok {
			out[i].SourceIDs = append(out[i].SourceIDs, sourceID)
		}
	}
	return out, assignments.Err()
}

func HasSourceCategoryTable(db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM main.sqlite_master WHERE type = 'table' AND name = 'source_category'`).Scan(&n)
	return n > 0, err
}

func SourceCategoryNames(cats []SourceCategory) []string {
	names := make([]string, 0, len(cats))
	for _, c := range cats {
		names = append(names, c.Name)
	}
	return names
}

func SourceCategoryNamed(cats []SourceCategory, name string) (SourceCategory, bool) {
	i := slices.IndexFunc(cats, func(c SourceCategory) bool { return c.Name == name })
	if i < 0 {
		return SourceCategory{}, false
	}
	return cats[i], true
}

func SourceCategoriesInUIDOrder(cats []SourceCategory) bool {
	return slices.IsSortedFunc(cats, func(a, b SourceCategory) int {
		switch {
		case a.UID < b.UID:
			return -1
		case a.UID > b.UID:
			return 1
		}
		return 0
	})
}
