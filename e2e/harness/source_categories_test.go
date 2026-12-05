package harness

import (
	"slices"
	"testing"
)

const sourceCategorySchema = `CREATE TABLE source_category(
	id INTEGER NOT NULL PRIMARY KEY,
	name TEXT NOT NULL UNIQUE COLLATE NOCASE,
	"order" INTEGER NOT NULL UNIQUE,
	state_version INTEGER NOT NULL DEFAULT 0,
	state_uid INTEGER NOT NULL DEFAULT 0,
	state_last_modified_at INTEGER NOT NULL DEFAULT 0,
	state_is_syncing INTEGER NOT NULL DEFAULT 0
)`

const sourceCategoryAssignmentSchema = `CREATE TABLE source_category_assignment(
	source_id INTEGER NOT NULL,
	category_id INTEGER NOT NULL,
	UNIQUE(source_id, category_id)
)`

func TestHasSourceCategoryTable(t *testing.T) {
	for _, tc := range []struct {
		name   string
		schema string
		want   bool
	}{
		{"with the table", sourceCategorySchema, true},
		{"without the table", sourceCategoryAssignmentSchema, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := HasSourceCategoryTable(seedAppDB(t, tc.schema))

			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSourceCategories(t *testing.T) {
	db := seedAppDB(t,
		sourceCategorySchema,
		sourceCategoryAssignmentSchema,
		`INSERT INTO source_category(id, name, "order", state_uid) VALUES (1, 'Alpha', 1, 111), (2, 'Gamma', 0, 222), (3, 'Empty', 2, 333)`,
		`INSERT INTO source_category_assignment(source_id, category_id) VALUES (6901, 1), (0, 1), (0, 2)`,
	)

	got, err := SourceCategories(db)

	if err != nil {
		t.Fatal(err)
	}
	want := []SourceCategory{
		{Name: "Gamma", UID: 222, SourceIDs: []int64{0}},
		{Name: "Alpha", UID: 111, SourceIDs: []int64{0, 6901}},
		{Name: "Empty", UID: 333},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d categories %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].UID != want[i].UID || !slices.Equal(got[i].SourceIDs, want[i].SourceIDs) {
			t.Errorf("category %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if names := SourceCategoryNames(got); !slices.Equal(names, []string{"Gamma", "Alpha", "Empty"}) {
		t.Errorf("names = %v", names)
	}
}

func TestSourceCategoriesEmptyTables(t *testing.T) {
	db := seedAppDB(t, sourceCategorySchema, sourceCategoryAssignmentSchema)

	got, err := SourceCategories(db)

	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("got %+v, want none", got)
	}
}

func TestSourceCategoryNamed(t *testing.T) {
	cats := []SourceCategory{{Name: "Alpha", UID: 1}, {Name: "Beta", UID: 2}}

	if c, ok := SourceCategoryNamed(cats, "Beta"); !ok || c.UID != 2 {
		t.Errorf("Beta = %+v, %v", c, ok)
	}
	if _, ok := SourceCategoryNamed(cats, "Gamma"); ok {
		t.Error("found a category that is not there")
	}
}

func TestSourceCategoriesInUIDOrder(t *testing.T) {
	tests := []struct {
		name string
		cats []SourceCategory
		want bool
	}{
		{"none", nil, true},
		{"ascending", []SourceCategory{{UID: 5}, {UID: 9}}, true},
		{"descending", []SourceCategory{{UID: 9}, {UID: 5}}, false},
	}
	for _, tt := range tests {
		if got := SourceCategoriesInUIDOrder(tt.cats); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
