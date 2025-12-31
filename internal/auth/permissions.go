package auth

import "forum/internal/models"

//--------------------------------------------------------------------------------------|

// CanManageContent checks if a user has the authority to manage (edit/delete) a piece of content.
func CanManageContent(identity *models.UserIdentity, authorID int) bool {
	if identity.Role == models.RoleAdmin || identity.Role == models.RoleModerator {
		return true
	}
	return identity.ID > 0 && identity.ID == authorID
}
