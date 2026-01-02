package models

import (
	"database/sql"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestOrganizeComments(t *testing.T) {
	tests := []struct {
		name     string
		comments []Comment
		maxDepth int
		wantRoot int
	}{
		{
			name: "Flat list, no parents",
			comments: []Comment{
				{ID: 1, Body: "c1"},
				{ID: 2, Body: "c2"},
			},
			maxDepth: 3,
			wantRoot: 2,
		},
		{
			name: "Simple hierarchy",
			comments: []Comment{
				{ID: 1, Body: "root"},
				{ID: 2, ParentID: sql.NullInt64{Int64: 1, Valid: true}, Body: "child"},
			},
			maxDepth: 3,
			wantRoot: 1,
		},
		{
			name: "Deep hierarchy with limits",
			comments: []Comment{
				{ID: 1, Body: "root"},
				{ID: 2, ParentID: sql.NullInt64{Int64: 1, Valid: true}, Body: "child1"},
				{ID: 3, ParentID: sql.NullInt64{Int64: 2, Valid: true}, Body: "child2"},
			},
			maxDepth: 3,
			wantRoot: 1,
		},
		{
			name: "Multiple roots and children",
			comments: []Comment{
				{ID: 1, Body: "r1"},
				{ID: 2, Body: "r2"},
				{ID: 3, ParentID: sql.NullInt64{Int64: 1, Valid: true}, Body: "r1c1"},
				{ID: 4, ParentID: sql.NullInt64{Int64: 2, Valid: true}, Body: "r2c1"},
			},
			maxDepth: 5,
			wantRoot: 2,
		},
		{
			name: "Orphaned child becomes root",
			comments: []Comment{
				{ID: 2, ParentID: sql.NullInt64{Int64: 1, Valid: true}, Body: "orphan"},
			},
			maxDepth: 3,
			wantRoot: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := OrganizeComments(tt.comments, tt.maxDepth)
			if len(got) != tt.wantRoot {
				t.Errorf("OrganizeComments() length = %v, want %v", len(got), tt.wantRoot)
			}

			// Verify children for "Simple hierarchy"
			if tt.name == "Simple hierarchy" && len(got) > 0 {
				if len(got[0].Children) != 1 {
					t.Errorf("Root should have 1 child, got %v", len(got[0].Children))
				}
			}

			// Verify depth 2 for "Deep hierarchy"
			if tt.name == "Deep hierarchy with limits" && len(got) > 0 {
				if len(got[0].Children) != 1 || len(got[0].Children[0].Children) != 1 {
					t.Errorf("Failed to build deep hierarchy correctly")
				}
			}
		})
	}
}
