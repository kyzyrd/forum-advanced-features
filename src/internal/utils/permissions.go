package utils

import "src/internal/models"

//--------------------------------------------------------------------------------------|

// CanManageContent checks if a user has permission to manage (edit/delete) a piece of content.
// A user can manage content if they are the author, or if they are a moderator or administrator.
func CanManageContent(role string, userID, authorID int) bool {
	if role == models.RoleAdmin || role == models.RoleModerator {
		return true
	}
	return userID > 0 && userID == authorID
}
