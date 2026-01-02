package auth

import "forum/internal/models"

//--------------------------------------------------------------------------------------|

func CanManageContent(identity *models.UserIdentity, authorID int) bool {
	if identity.Role == models.RoleAdmin || identity.Role == models.RoleModerator {
		return true
	}
	return identity.ID > 0 && identity.ID == authorID
}
