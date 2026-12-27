package adm

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/pwd"
	"github.com/natholdallas/natools4go/rands"
	"github.com/natholdallas/natools4go/strs"
	"gorm.io/gorm"

	"tarot/internal/audit"
	"tarot/internal/auth"
	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type AdminQueries struct {
	orms.Sorter
	orms.Pagination
}

type AdminsPage struct {
	Total   int64      `json:"total"`
	Page    int64      `json:"page"`
	Content []db.Admin `json:"content"`
} //	@name	AdmAdminsPage

// ListAdmin godoc
//
//	@Summary		List Admins
//	@Description	List administrators with pagination and sorting. Password hashes are never returned.
//	@Tags			admAdmin
//	@ID				admListAdmins
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			column	query		string	false	"Sort column, a model field name"
//	@Param			desc	query		bool	false	"Sort descending"
//	@Param			page	query		int		false	"Page number, starting at 1"
//	@Param			size	query		int		false	"Page size, 1-100 (default 20)"
//	@Success		200		{object}	AdminsPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/admin [get]
func ListAdmin(c fiber.Ctx) error {
	q, err := fext.QueryParser[AdminQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	page, dbq := orms.Q[db.Admin](db.Tx).
		Scopes(q.Sorter.Scope).
		Paginate(q.Pagination)
	if dbq.Error != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: dbq.Error}
	}
	return c.JSON(page)
}

// FindAdmin godoc
//
//	@Summary		Find Admin by ID
//	@Description	Find one administrator by ID. Password hashes are never returned.
//	@Tags			admAdmin
//	@ID				admFindAdmin
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"Admin ID"
//	@Success		200	{object}	db.Admin
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Router			/adm/api/v1/admin/{id} [get]
func FindAdmin(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	v, err := orms.First[db.Admin](db.Tx, id)
	if err != nil {
		return &fext.Fail{Code: internal.RecordNotFound, System: err, Status: fiber.StatusNotFound}
	}
	return c.JSON(v)
}

type AdminIn struct {
	Username string `json:"username" validate:"required,max=50"`
	Password string `json:"password" validate:"required,min=4,max=72"`
} //	@name	AdmAdminIn

type AdminUpdateIn struct {
	Username string `json:"username" validate:"required,max=50"`
} //	@name	AdmAdminUpdateIn

func (s *AdminIn) Get() (*db.Admin, error) {
	hash, err := pwd.Hash(s.Password)
	if err != nil {
		return nil, err
	}
	return &db.Admin{
		Username: s.Username,
		Password: hash,
	}, nil
}

// CreateAdmin godoc
//
//	@Summary		Create Admin
//	@Description	Create an administrator. Returns an empty 200; the username must be unique.
//	@Tags			admAdmin
//	@ID				admCreateAdmin
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	AdminIn	true	"Admin object"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/admin [post]
func CreateAdmin(c fiber.Ctx) error {
	d, err := fext.BodyVarser[AdminIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	v, err := d.Get()
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if orms.Exists[db.Admin](tx.Where("username = ?", d.Username)) {
			return &fext.Fail{Code: internal.CreateFailed, Status: fiber.StatusConflict, Message: "username already exists"}
		}
		if err := orms.Create(tx, v); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionAdminCreate, "admin",
			strs.FormatUint(v.ID), map[string]any{"username": v.Username}); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// UpdateAdmin godoc
//
//	@Summary		Update Admin
//	@Description	Rename an administrator. Returns an empty 200; the username must be unique.
//	@Tags			admAdmin
//	@ID				admUpdateAdmin
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"Admin ID"
//	@Param			body	body	AdminUpdateIn	true	"Admin object"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/admin/{id} [put]
func UpdateAdmin(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[AdminUpdateIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if !orms.Exists[db.Admin](tx.Where("id = ?", id)) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		if orms.Exists[db.Admin](tx.Where("username = ? AND id <> ?", d.Username, id)) {
			return &fext.Fail{Code: internal.UpdateFailed, Status: fiber.StatusConflict, Message: "username already exists"}
		}
		if err := orms.UpdatesByID[db.Admin](tx, id, map[string]any{"username": d.Username}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionAdminUpdate, "admin",
			strs.FormatUint(id), map[string]any{"username": d.Username}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// RemoveAdmin godoc
//
//	@Summary		Remove Admin
//	@Description	Delete an administrator, its avatar file, and every refresh token issued to it.
//	@Tags			admAdmin
//	@ID				admDeleteAdmin
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Admin ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/admin/{id} [delete]
func RemoveAdmin(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	var v db.Admin
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		found, ferr := orms.First[db.Admin](tx, id)
		if ferr != nil {
			if errors.Is(ferr, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.RemoveFailed, System: ferr}
		}
		v = found
		if id == actorID {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "cannot delete your own account"}
		}
		if orms.Count[db.Admin](tx) <= 1 {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "cannot delete the last administrator"}
		}
		// Record before deleting so removing oneself still snapshots the actor.
		if err := audit.Record(c, tx, actorID, audit.ActionAdminDelete, "admin",
			strs.FormatUint(id), map[string]any{"username": v.Username}); err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		affected, derr := orms.DeleteByID[db.Admin](tx, id)
		if derr != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: derr}
		}
		if affected == 0 {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		if err := auth.Adm.RevokeAll(strs.FormatUint(id)); err != nil {
			return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	internal.RemoveMediaByURL(v.Avatar, 0, id)
	return nil
}

// TargetPasswordIn carries an optional replacement password. An empty value
// means "generate a random password".
type TargetPasswordIn struct {
	Password string `json:"password" validate:"omitempty,min=4,max=72"`
} //	@name	AdmTargetPasswordIn

type ResetAdminPasswordOut struct {
	Password string `json:"password"`
} //	@name	AdmResetAdminPasswordOut

// ResetAdminPassword godoc
//
//	@Summary		Reset Admin password
//	@Description	Reset an admin password to a new one, returned once. An empty password generates a random one.
//	@Tags			admAdmin
//	@ID				admResetAdminPassword
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int					true	"Admin ID"
//	@Param			body	body		TargetPasswordIn	true	"Password object (empty password = random)"
//	@Success		200		{object}	ResetAdminPasswordOut
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/admin/{id}/reset-password [post]
func ResetAdminPassword(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[TargetPasswordIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	plain := d.Password
	if plain == "" {
		plain = rands.Char(20)
	}
	hash, err := pwd.Hash(plain)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if !orms.Exists[db.Admin](tx.Where("id = ?", id)) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		if err := orms.UpdatesByID[db.Admin](tx, id, map[string]any{"password": hash}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionAdminResetPassword, "admin",
			strs.FormatUint(id), nil); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := auth.Adm.RevokeAll(strs.FormatUint(id)); err != nil {
			return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return c.JSON(ResetAdminPasswordOut{Password: plain})
}
