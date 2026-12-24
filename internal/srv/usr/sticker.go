package usr

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

const (
	maxStickerPacks    = 20
	maxStickersPerPack = 100
	maxStickerName     = 30
)

type StickerDTO struct {
	ID     uint   `json:"id"`
	PackID uint   `json:"packId"`
	Name   string `json:"name"`
	URL    string `json:"url"`
} //	@name	UsrSticker

type StickerPackDTO struct {
	ID       uint         `json:"id"`
	Name     string       `json:"name"`
	Stickers []StickerDTO `json:"stickers"`
} //	@name	UsrStickerPack

type StickerPackIn struct {
	Name string `json:"name"`
} //	@name	UsrStickerPackIn

type StickerIn struct {
	PackID    uint   `json:"packId" validate:"required,gt=0"`
	MediaID   uint   `json:"mediaId,omitempty"`
	StickerID uint   `json:"stickerId,omitempty"`
	Name      string `json:"name"`
} //	@name	UsrStickerIn

func stickerDTOOf(st db.Sticker) StickerDTO {
	return StickerDTO{ID: st.ID, PackID: st.PackID, Name: st.Name, URL: st.URL}
}

func stickerPackDTOOf(pack db.StickerPack, stickers []db.Sticker) StickerPackDTO {
	out := StickerPackDTO{ID: pack.ID, Name: pack.Name, Stickers: make([]StickerDTO, 0, len(stickers))}
	for i := range stickers {
		out.Stickers = append(out.Stickers, stickerDTOOf(stickers[i]))
	}
	return out
}

func validateStickerName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxStickerName {
		return "", &fext.Fail{Code: internal.InvalidData, Message: "name must be 1-30 characters"}
	}
	return name, nil
}

func loadPackStickers(tx *gorm.DB, packID uint) ([]db.Sticker, error) {
	var stickers []db.Sticker
	if err := tx.Where("pack_id = ? AND archived_at IS NULL", packID).Order("id ASC").Find(&stickers).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return stickers, nil
}

func loadOwnPack(tx *gorm.DB, id, viewer uint) (db.StickerPack, error) {
	pack, err := orms.First[db.StickerPack](tx, "id = ? AND user_id = ? AND archived_at IS NULL", id, viewer)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pack, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return pack, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return pack, nil
}

// ListStickerPacks godoc
//
//	@Summary		List my sticker packs
//	@Description	List the signed-in user's active sticker packs with their active stickers ordered by ID.
//	@Tags			usrSticker
//	@ID				usrListStickerPacks
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{array}		StickerPackDTO
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/sticker/pack [get]
func ListStickerPacks(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	var packs []db.StickerPack
	if err := db.Tx.Where("user_id = ? AND archived_at IS NULL", viewer).Order("id ASC").Find(&packs).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	out := make([]StickerPackDTO, 0, len(packs))
	if len(packs) == 0 {
		return c.JSON(out)
	}
	packIDs := make([]uint, 0, len(packs))
	for i := range packs {
		packIDs = append(packIDs, packs[i].ID)
	}
	var stickers []db.Sticker
	if err := db.Tx.Where("pack_id IN ? AND archived_at IS NULL", packIDs).Order("id ASC").Find(&stickers).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	byPack := map[uint][]db.Sticker{}
	for i := range stickers {
		byPack[stickers[i].PackID] = append(byPack[stickers[i].PackID], stickers[i])
	}
	for i := range packs {
		out = append(out, stickerPackDTOOf(packs[i], byPack[packs[i].ID]))
	}
	return c.JSON(out)
}

// CreateStickerPack godoc
//
//	@Summary		Create a sticker pack
//	@Description	Create a personal sticker pack owned by the signed-in user. Limited to 20 active packs; names are trimmed to 1-30 runes.
//	@Tags			usrSticker
//	@ID				usrCreateStickerPack
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		StickerPackIn	true	"Sticker pack"
//	@Success		200		{object}	StickerPackDTO
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		409		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/sticker/pack [post]
func CreateStickerPack(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[StickerPackIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	name, err := validateStickerName(d.Name)
	if err != nil {
		return err
	}
	if orms.Count[db.StickerPack](db.Tx.Where("user_id = ? AND archived_at IS NULL", viewer)) >= maxStickerPacks {
		return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "too many sticker packs"}
	}
	pack := db.StickerPack{UserID: viewer, Name: name}
	if err := orms.Create(db.Tx, &pack); err != nil {
		return &fext.Fail{Code: internal.CreateFailed, System: err}
	}
	return c.JSON(stickerPackDTOOf(pack, nil))
}

// RenameStickerPack godoc
//
//	@Summary		Rename a sticker pack
//	@Description	Rename one of the signed-in user's active sticker packs.
//	@Tags			usrSticker
//	@ID				usrRenameStickerPack
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int				true	"Sticker pack ID"
//	@Param			body	body		StickerPackIn	true	"Sticker pack"
//	@Success		200		{object}	StickerPackDTO
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		409		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/sticker/pack/{id} [put]
func RenameStickerPack(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[StickerPackIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	name, err := validateStickerName(d.Name)
	if err != nil {
		return err
	}
	pack, err := loadOwnPack(db.Tx, id, viewer)
	if err != nil {
		return err
	}
	if err := orms.UpdateByID[db.StickerPack](db.Tx, id, "name", name); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	pack.Name = name
	stickers, serr := loadPackStickers(db.Tx, id)
	if serr != nil {
		return serr
	}
	return c.JSON(stickerPackDTOOf(pack, stickers))
}

// DeleteStickerPack godoc
//
//	@Summary		Delete a sticker pack
//	@Description	Archive one of the signed-in user's sticker packs and all its stickers. Already-sent sticker messages keep resolving.
//	@Tags			usrSticker
//	@ID				usrDeleteStickerPack
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Sticker pack ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/sticker/pack/{id} [delete]
func DeleteStickerPack(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, perr := loadOwnPack(tx, id, viewer); perr != nil {
			return perr
		}
		now := nowUTC()
		if err := tx.Model(&db.Sticker{}).
			Where("pack_id = ? AND archived_at IS NULL", id).
			Update("archived_at", now).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := orms.UpdatesByID[db.StickerPack](tx, id, map[string]any{"archived_at": now}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// CreateSticker godoc
//
//	@Summary		Add a sticker
//	@Description	Add one of the signed-in user's uploaded image media or an existing sticker to one of their active sticker packs. Limited to 100 active stickers per pack.
//	@Tags			usrSticker
//	@ID				usrCreateSticker
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		StickerIn	true	"Sticker"
//	@Success		200		{object}	StickerDTO
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		409		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/sticker [post]
func CreateSticker(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[StickerIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if (d.MediaID == 0) == (d.StickerID == 0) {
		return &fext.Fail{Code: internal.InvalidData, Message: "provide either mediaId or stickerId"}
	}
	name, err := validateStickerName(d.Name)
	if err != nil {
		return err
	}
	var sticker db.Sticker
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, perr := loadOwnPack(tx, d.PackID, viewer); perr != nil {
			return perr
		}
		if orms.Count[db.Sticker](tx.Where("pack_id = ? AND archived_at IS NULL", d.PackID)) >= maxStickersPerPack {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "too many stickers"}
		}
		var url string
		if d.StickerID != 0 {
			src, serr := orms.First[db.Sticker](tx, "id = ?", d.StickerID)
			if serr != nil || src.URL == "" {
				return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusBadRequest, Message: "invalid sticker"}
			}
			url = src.URL
		} else {
			media, merr := orms.First[db.Media](tx, "id = ? AND user_id = ? AND kind = ?", d.MediaID, viewer, internal.MediaKindImage)
			if merr != nil || media.URL == "" {
				return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusBadRequest, Message: "invalid sticker media"}
			}
			url = media.URL
		}
		sticker = db.Sticker{PackID: d.PackID, Name: name, URL: url}
		if err := orms.Create(tx, &sticker); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return c.JSON(stickerDTOOf(sticker))
}

// DeleteSticker godoc
//
//	@Summary		Delete a sticker
//	@Description	Archive one of the signed-in user's stickers. Already-sent sticker messages keep resolving.
//	@Tags			usrSticker
//	@ID				usrDeleteSticker
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Sticker ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/sticker/{id} [delete]
func DeleteSticker(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	st, err := orms.First[db.Sticker](db.Tx, "id = ?", id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	pack, err := orms.First[db.StickerPack](db.Tx, "id = ?", st.PackID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if pack.UserID != viewer {
		return &fext.Fail{Status: fiber.StatusForbidden}
	}
	if err := orms.UpdateByID[db.Sticker](db.Tx, id, "archived_at", nowUTC()); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	return nil
}
