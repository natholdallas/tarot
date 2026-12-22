package usr

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type UserSearchQueries struct {
	Keyword string `query:"keyword"`
} //	@name	UsrUserSearchQueries

type UserSearchItem struct {
	PublicUser
	Relation string `json:"relation"`
} //	@name	UsrUserSearchItem

type UserSearchOut struct {
	Content []UserSearchItem `json:"content"`
} //	@name	UsrUserSearchOut

type UserDetailOut struct {
	PublicUser
	Relation string `json:"relation"`
} //	@name	UsrUserDetail

// SearchUsers godoc
//
//	@Summary		Search users
//	@Description	Search users by username substring, excluding the current user. Returns at most 20 matches with the relation to the viewer. An empty keyword returns an empty list.
//	@Tags			usrUser
//	@ID				usrSearchUsers
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			keyword	query		string	false	"Username substring"
//	@Success		200		{object}	UserSearchOut
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/user/search [get]
func SearchUsers(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	q, err := fext.QueryParser[UserSearchQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	content := []UserSearchItem{}
	keyword := strings.TrimSpace(q.Keyword)
	if keyword == "" {
		return c.JSON(UserSearchOut{Content: content})
	}
	var users []db.User
	if err := db.Tx.Model(&db.User{}).
		Where("id <> ? AND username LIKE ?", viewer, "%"+keyword+"%").
		Order("username ASC").
		Limit(20).
		Find(&users).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	ids := make([]uint, 0, len(users))
	for i := range users {
		ids = append(ids, users[i].ID)
	}
	relations := relationsFor(viewer, ids)
	for i := range users {
		rel := relations[users[i].ID]
		if rel == "" {
			rel = "none"
		}
		content = append(content, UserSearchItem{
			PublicUser: publicUser(users[i]),
			Relation:   rel,
		})
	}
	return c.JSON(UserSearchOut{Content: content})
}

// FindUserDetail godoc
//
//	@Summary		Get a user's public profile
//	@Description	Return the public profile of a user and the viewer's relation to them. Ban state and credentials are never exposed.
//	@Tags			usrUser
//	@ID				usrFindUserDetail
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"User ID"
//	@Success		200	{object}	UserDetailOut
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Router			/usr/api/v1/user/{id} [get]
func FindUserDetail(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	u, err := orms.First[db.User](db.Tx, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return c.JSON(UserDetailOut{
		PublicUser: publicUser(u),
		Relation:   relationOf(viewer, u.ID),
	})
}
