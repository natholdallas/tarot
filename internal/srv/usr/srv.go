// Package usr registers the user API routes.
package usr

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"

	"tarot/internal/conf"
	"tarot/internal/srv/internal"
)

// jwt is built in Setup so the package never reads the configuration at
// initialization time.
var jwt fext.JWT

// userKey buckets authenticated rate limits by user ID.
func userKey(c fiber.Ctx) string {
	if claims := jwt.Claims(c); claims != nil {
		return claims.ID
	}
	return ""
}

func Setup(api fiber.Router) {
	jwt = fext.NewJWT(conf.App.SecretUsr)
	initWebSocket()
	// guard protects every authenticated group: the access-token check comes
	// first, then AccessOnly rejects a refresh token sent as a bearer token,
	// and RequireActiveUser rejects deleted (401) or banned (403) accounts.
	guard := []any{jwt.Middleware, internal.AccessOnly(&jwt), internal.RequireActiveUser(&jwt)}
	api.Group("/auth").
		Use(internal.OriginGuard).
		Use(internal.RateLimit(internal.IPKey, "usr:auth", 30, time.Minute)).
		Post("/login", Login).
		Post("/refresh", Refresh).
		Post("/logout", Logout).
		Post("/google", SignInGoogle).
		Post("/github", SignInGitHub).
		Post("/telegram", SignInTelegram)
	api.Group("/profile", guard...).
		Get("/me", FindProfile).
		Put("/me", UpdateProfile).
		Put("/password", ResetPassword).
		Post("/avatar", internal.RateLimit(userKey, "usr:avatar", 20, time.Hour), UploadAvatar).
		Delete("/avatar", DeleteAvatar).
		Put("/bind/google", BindGoogle).
		Put("/bind/github", BindGitHub).
		Put("/bind/telegram", BindTelegram).
		Delete("/bind/:platform", UnbindPlatform)
	api.Group("/media", guard...).
		Get("", ListMedia).
		Post("", internal.RateLimit(userKey, "usr:media", 30, time.Hour), UploadMedia).
		Delete("/:id", RemoveMedia)
	api.Group("/sticker", guard...).
		Get("/pack", ListStickerPacks).
		Post("/pack", CreateStickerPack).
		Put("/pack/:id", RenameStickerPack).
		Delete("/pack/:id", DeleteStickerPack).
		Post("", CreateSticker).
		Delete("/:id", DeleteSticker)
	api.Group("/user", guard...).
		Get("/search", SearchUsers).
		Get("/:id", FindUserDetail)
	api.Group("/friend", guard...).
		Get("", ListFriends).
		Get("/request", ListFriendRequests).
		Post("/request", CreateFriendRequest).
		Post("/request/:id/accept", AcceptFriendRequest).
		Post("/request/:id/reject", RejectFriendRequest).
		Delete("/request/:id", CancelFriendRequest).
		Delete("/:id", RemoveFriend)
	api.Group("/chat", guard...).
		Post("/conversation/private", CreatePrivateConversation).
		Get("/conversation", ListConversations).
		Get("/conversation/:id", FindConversation).
		Post("/conversation/:id/message", SendMessage).
		Get("/conversation/:id/message", ListMessages).
		Get("/conversation/:id/message/search", SearchMessages).
		Put("/conversation/:id/message/:messageId", EditMessage).
		Put("/conversation/:id/preference", UpdateConversationPreference).
		Put("/conversation/:id/read", ReadMessage).
		Delete("/conversation/:id/message/:messageId", RecallMessage).
		Delete("/conversation/:id/message/:messageId/hide", HideMessage).
		Post("/forward", ForwardMessages)
	api.Group("/chat/group", guard...).
		Post("", CreateGroup).
		Post("/join", JoinGroup).
		Put("/:id", UpdateGroup).
		Put("/:id/announcement", UpdateGroupAnnouncement).
		Put("/:id/settings", UpdateGroupSettings).
		Post("/:id/member", AddGroupMembers).
		Delete("/:id/member/:userId", RemoveGroupMember).
		Put("/:id/member/:userId/role", SetGroupMemberRole).
		Put("/:id/member/:userId/tag", SetGroupMemberTag).
		Put("/:id/owner", TransferGroupOwner).
		Post("/:id/leave", LeaveGroup).
		Post("/:id/code", RotateGroupCode).
		Delete("/:id", DissolveGroup)
	api.Group("/post", guard...).
		Get("/feed", ListPosts).
		Post("", CreatePost).
		Put("/:id/audience", UpdatePostAudience).
		Get("/:id/comment", ListPostComments).
		Post("/:id/comment", CreatePostComment).
		Delete("/:id/comment/:commentId", RemovePostComment).
		Put("/:id/like", LikePost).
		Delete("/:id/like", UnlikePost).
		Delete("/:id", RemovePost)
	// The attachment routes carry no group-level handlers: a Fiber group guard
	// registers a USE route on the prefix, which would also intercept the
	// signature-authenticated GET /attachment/:id below.
	uploadChain := append(append([]any{}, guard...),
		internal.RateLimit(userKey, "usr:attachment", 120, time.Hour), UploadAttachment)
	api.Post("/attachment", uploadChain[0], uploadChain[1:]...)
	urlChain := append(append([]any{}, guard...), RefreshAttachmentURL)
	api.Post("/attachment/:id/url", urlChain[0], urlChain[1:]...)
	// Signed private attachments and the WebSocket endpoint authenticate with
	// their own query credentials, so they are mounted outside the JWT guard.
	api.Get("/attachment/:id", DownloadAttachment)
	api.Group("/realtime", guard...).
		Post("/ticket", internal.RateLimit(userKey, "usr:ws-ticket", 30, time.Minute), CreateRealtimeTicket)
	api.Get("/ws", upgradeWebSocket)
}
