package adm

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"

	"tarot/internal/conf"
	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type Stats struct {
	Admins        int64 `json:"admins"`
	Users         int64 `json:"users"`
	BannedUsers   int64 `json:"bannedUsers"`
	NewUsersToday int64 `json:"newUsersToday"`
	MessagesToday int64 `json:"messagesToday"`
	PostsToday    int64 `json:"postsToday"`
} //	@name	AdmStats

type SeriesQueries struct {
	Days int `query:"days"`
} //	@name	AdmStatSeriesQueries

type SeriesPoint struct {
	Date     string `json:"date"`
	Users    int64  `json:"users"`
	Messages int64  `json:"messages"`
	Posts    int64  `json:"posts"`
	Logins   int64  `json:"logins"`
} //	@name	AdmStatSeriesPoint

type Series struct {
	Days   int           `json:"days"`
	Points []SeriesPoint `json:"points"`
} //	@name	AdmStatSeries

type GeoQueries struct {
	Days  int `query:"days"`
	Limit int `query:"limit"`
} //	@name	AdmStatGeoQueries

type CountryCount struct {
	Country string `json:"country"`
	Count   int64  `json:"count"`
} //	@name	AdmStatCountryCount

type IPCount struct {
	IP      string `json:"ip"`
	Country string `json:"country"`
	Count   int64  `json:"count"`
} //	@name	AdmStatIPCount

type GeoStats struct {
	Countries []CountryCount `json:"countries"`
	IPs       []IPCount      `json:"ips"`
} //	@name	AdmStatGeo

// utcTodayStart returns 00:00 UTC of today.
func utcTodayStart() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// normalizeWindow normalizes days to 1..365 (default 30).
func normalizeWindow(days int) int {
	if days < 1 {
		return 30
	}
	if days > 365 {
		return 365
	}
	return days
}

// dayExpr returns the dialect-specific DATE(created_at) expression.
func dayExpr() string {
	switch strings.ToLower(conf.App.DBDriver) {
	case "postgres", "postgresql", "sqlserver":
		return "CAST(created_at AS DATE)"
	case "clickhouse":
		return "toDate(created_at)"
	default: // mysql, mariadb, sqlite, sqlite3
		return "DATE(created_at)"
	}
}

// seriesBucket scans the day as a string: database/sql converts a driver
// time.Time into an RFC3339-like string and leaves sqlite/clickhouse strings
// untouched, so one field works across dialects.
type seriesBucket struct {
	Day   string `gorm:"column:day"`
	Count int64  `gorm:"column:count"`
}

func formatBucketDay(v string) string {
	return normalizeDayString(v)
}

func normalizeDayString(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		if _, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return s[:10]
		}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format("2006-01-02")
		}
	}
	return ""
}

func countByDay(table string, start, end time.Time) (map[string]int64, error) {
	expr := dayExpr()
	var rows []seriesBucket
	err := db.Tx.Table(table).
		Select(expr+" AS day, COUNT(*) AS count").
		Where("created_at >= ? AND created_at < ?", start, end).
		Group(expr).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for i := range rows {
		if d := formatBucketDay(rows[i].Day); d != "" {
			out[d] = rows[i].Count
		}
	}
	return out, nil
}

// GetStats godoc
//
//	@Summary		Get system stats
//	@Description	Return administrator, user, ban and today (UTC) activity counts for the dashboard.
//	@Tags			admStat
//	@ID				admGetStats
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{object}	Stats
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/stat [get]
func GetStats(c fiber.Ctx) error {
	var s Stats
	start := utcTodayStart()
	end := start.AddDate(0, 0, 1)
	if err := db.Tx.Model(&db.Admin{}).Count(&s.Admins).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if err := db.Tx.Model(&db.User{}).Count(&s.Users).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if err := db.Tx.Model(&db.User{}).Where("is_banned = ?", true).Count(&s.BannedUsers).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if err := db.Tx.Model(&db.User{}).Where("created_at >= ? AND created_at < ?", start, end).Count(&s.NewUsersToday).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if err := db.Tx.Model(&db.Message{}).Where("created_at >= ? AND created_at < ?", start, end).Count(&s.MessagesToday).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if err := db.Tx.Model(&db.Post{}).Where("created_at >= ? AND created_at < ?", start, end).Count(&s.PostsToday).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return c.JSON(s)
}

// GetStatSeries godoc
//
//	@Summary		Get daily activity series
//	@Description	Return zero-filled daily counts of new users, messages, posts and logins for the last days UTC days.
//	@Tags			admStat
//	@ID				admGetStatSeries
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			days	query		int	false	"Number of days, 1-365 (default 30)"
//	@Success		200		{object}	Series
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/stat/series [get]
func GetStatSeries(c fiber.Ctx) error {
	q, err := fext.QueryParser[SeriesQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	days := normalizeWindow(q.Days)
	today := utcTodayStart()
	start := today.AddDate(0, 0, -(days - 1))
	end := today.AddDate(0, 0, 1)
	users, err := countByDay("users", start, end)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	messages, err := countByDay("messages", start, end)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	posts, err := countByDay("posts", start, end)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	logins, err := countByDay("login_records", start, end)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	points := make([]SeriesPoint, 0, days)
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		points = append(points, SeriesPoint{
			Date:     d,
			Users:    users[d],
			Messages: messages[d],
			Posts:    posts[d],
			Logins:   logins[d],
		})
	}
	return c.JSON(Series{Days: days, Points: points})
}

// GetStatGeo godoc
//
//	@Summary		Get sign-in geography
//	@Description	Aggregate successful sign-ins in the time window by country and by IP address. Empty country means unknown.
//	@Tags			admStat
//	@ID				admGetStatGeo
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			days	query		int	false	"Number of days, 1-365 (default 30)"
//	@Param			limit	query		int	false	"Max rows per list, 1-100 (default 10)"
//	@Success		200		{object}	GeoStats
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/stat/geo [get]
func GetStatGeo(c fiber.Ctx) error {
	q, err := fext.QueryParser[GeoQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	days := normalizeWindow(q.Days)
	limit := q.Limit
	if limit < 1 {
		limit = 10
	} else if limit > 100 {
		limit = 100
	}
	start := utcTodayStart().AddDate(0, 0, -(days - 1))
	end := utcTodayStart().AddDate(0, 0, 1)
	countries := []CountryCount{}
	if err := db.Tx.Model(&db.LoginRecord{}).
		Select("country, COUNT(*) AS count").
		Where("created_at >= ? AND created_at < ?", start, end).
		Group("country").
		Order("count DESC").
		Order("country ASC").
		Limit(limit).
		Scan(&countries).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	ips := []IPCount{}
	if err := db.Tx.Model(&db.LoginRecord{}).
		Select("ip, country, COUNT(*) AS count").
		Where("created_at >= ? AND created_at < ?", start, end).
		Group("ip, country").
		Order("count DESC").
		Order("ip ASC").
		Limit(limit).
		Scan(&ips).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return c.JSON(GeoStats{Countries: countries, IPs: ips})
}
