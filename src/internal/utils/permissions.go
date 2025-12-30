package utils

import "src/internal/models"

//--------------------------------------------------------------------------------------|

func CanManageContent(role string, userID, authorID int) bool {
	if role == models.RoleAdmin || role == models.RoleModerator {
		return true
	}
	return userID > 0 && userID == authorID
}
