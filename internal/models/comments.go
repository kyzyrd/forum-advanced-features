package models

//--------------------------------------------------------------------------------------|

// OrganizeComments transforms a flat slice of comments into a nested hierarchy.
func OrganizeComments(comments []Comment, maxDepth int) []Comment {
	commentMap := make(map[int]*Comment)
	for i := range comments {
		commentMap[comments[i].ID] = &comments[i]
		comments[i].MaxDepth = maxDepth
	}

	var rootComments []*Comment
	for i := range comments {
		c := &comments[i]
		if !c.ParentID.Valid {
			rootComments = append(rootComments, c)
			continue
		}

		parentID := int(c.ParentID.Int64)
		parent, exists := commentMap[parentID]
		if !exists {
			rootComments = append(rootComments, c)
			continue
		}

		parent.Children = append(parent.Children, c)
	}

	out := make([]Comment, len(rootComments))
	for i, c := range rootComments {
		out[i] = *c
	}
	return out
}
