package model

import "time"

type APIResponse[T any] struct {
	Data T     `json:"data"`
	Meta *Meta `json:"meta,omitempty"`
}

type Meta struct {
	Total int `json:"total,omitempty"`
	Page  int `json:"page,omitempty"`
	Limit int `json:"limit,omitempty"`
}

// AuthRequest — тело запросов POST /api/user/register и POST /api/user/login.
type AuthRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// User — пользователь.
type User struct {
	ID           int
	Login        string
	PasswordHash string
	Role         string
	MusicianID   int
}

type AuthResponse struct {
	ID         int
	Role       string
	MusicianID int
}

type TokenResponse struct {
	Token string `json:"token"`
}

type JWTResponse struct {
	UserID     int
	Role       string
	MusicianID int
}

type RegisterUserRequest struct {
	Login      string `json:"login"`
	Password   string `json:"password"`
	Role       string `json:"role"`
	MusicianID int    `json:"musician_id"`
}

type ChangePasswordRequest struct {
	Password string `json:"password"`
}

type UserResponse struct {
	ID         int    `json:"id"`
	Login      string `json:"login"`
	Role       string `json:"role"`
	MusicianID int    `json:"musician_id"`
}
type MusicianResponse struct {
	ID           int    `json:"id"`
	ArtistName   string `json:"artist_name"`
	Description  string `json:"description"`
	AvatarURL    string `json:"avatar_url"`
	BannerURL    string `json:"banner_url"`
	InstagramURL string `json:"instagram_url"`
	YoutubeURL   string `json:"youtube_url"`
	VkURL        string `json:"vk_url"`
	TelegramURL  string `json:"telegram_url"`
	TwitchURL    string `json:"twitch_url"`
	MaxURL       string `json:"max_url"`
	RutubeURL    string `json:"rutube_url"`
	DontionURL   string `json:"dontion_url"`
	ISActive     bool   `json:"is_active"`
}

type AdminMusicianResponse struct {
	ID           int       `json:"id"`
	CreatedAT    time.Time `json:"created_at"`
	ArtistName   string    `json:"artist_name"`
	Slug         string    `json:"slug"`
	Balance      float64   `json:"balance"`
	MonthlyFee   float64   `json:"monthly_fee"`
	Telegram     string    `json:"telegram"`
	OtherContact string    `json:"other_contact"`
	WebsiteURL   string    `json:"website_url"`
	ISActive     bool      `json:"is_active"`
}

type CreateMusicianRequest struct {
	ArtistName   string  `json:"artist_name"`
	Slug         string  `json:"slug"`
	Telegram     string  `json:"telegram"`
	OtherContact string  `json:"other_contact"`
	MonthlyFee   float64 `json:"monthly_fee"`
}
type CreateMusicianResponse struct {
	ID int `json:"id"`
}

type PatchMusicianRequest struct {
	AvatarUrl    string `json:"avatar_url"`
	BannerUrl    string `json:"banner_url"`
	Description  string `json:"description"`
	InstagramURL string `json:"instagram_url"`
	YoutubeURL   string `json:"youtube_url"`
	VkURL        string `json:"vk_url"`
	TelegramURL  string `json:"telegram_url"`
	TwitchURL    string `json:"twitch_url"`
	MaxURL       string `json:"max_url"`
	RutubeURL    string `json:"rutube_url"`
	DontionURL   string `json:"dontion_url"`
}
type PatchMusicianResponse struct {
	ID           int    `json:"id"`
	ArtistName   string `json:"artist_name"`
	AvatarURL    string `json:"avatar_url"`
	BannerURL    string `json:"banner_url"`
	Description  string `json:"description"`
	InstagramURL string `json:"instagram_url"`
	YoutubeURL   string `json:"youtube_url"`
	VkURL        string `json:"vk_url"`
	TelegramURL  string `json:"telegram_url"`
	TwitchURL    string `json:"twitch_url"`
	MaxURL       string `json:"max_url"`
	RutubeURL    string `json:"rutube_url"`
	DontionURL   string `json:"dontion_url"`
	ISActive     bool   `json:"is_active"`
}
type PatchAdminMusicianRequest struct {
	ArtistName   string  `json:"artist_name"`
	Slug         string  `json:"slug"`
	Telegram     string  `json:"telegram"`
	OtherContact string  `json:"other_contact"`
	WebsiteURL   string  `json:"website_url"`
	MonthlyFee   float64 `json:"monthly_fee"`
	ISActive     bool    `json:"is_active"`
}
type PatchAdminMusicianResponse struct {
	ID           int       `json:"id"`
	CreatedAT    time.Time `json:"created_at"`
	ArtistName   string    `json:"artist_name"`
	Slug         string    `json:"slug"`
	Balance      float64   `json:"balance"`
	MonthlyFee   float64   `json:"monthly_fee"`
	Telegram     string    `json:"telegram"`
	OtherContact string    `json:"other_contact"`
	WebsiteURL   string    `json:"website_url"`
	ISActive     bool      `json:"is_active"`
}

type MusicianBalanceResponse struct {
	Balance    float64 `json:"balance"`
	MonthlyFee float64 `json:"monthly_fee"`
}
type IncreaseMusicianBalanceRequest struct {
	Add float64 `json:"add"`
}

type SongResponse struct {
	ID          int       `json:"id"`
	SongName    string    `json:"song_name"`
	Feat        string    `json:"feat"`
	ReleasedAt  time.Time `json:"released_at"`
	ClipURL     string    `json:"clip_url"`
	AvatarURL   string    `json:"avatar_url"`
	SongURL     string    `json:"song_url"`
	SongText    string    `json:"song_text"`
	BandlinkURL string    `json:"bandlink_url"`
	IsPublished bool      `json:"is_published"`
}

type SongPublicResponse struct {
	ID          int       `json:"id"`
	SongName    string    `json:"song_name"`
	Feat        string    `json:"feat"`
	ReleasedAt  time.Time `json:"released_at"`
	ClipURL     string    `json:"clip_url"`
	AvatarURL   string    `json:"avatar_url"`
	SongURL     string    `json:"song_url"`
	BandlinkURL string    `json:"bandlink_url"`
	IsPublished bool      `json:"is_published"`
}
type SongRequest struct {
	SongName    string    `json:"song_name"`
	Feat        string    `json:"feat"`
	ReleasedAt  time.Time `json:"released_at"`
	ClipURL     string    `json:"clip_url"`
	AvatarUrl   string    `json:"avatar_url"`
	SongUrl     string    `json:"song_url"`
	AudioID     int       `json:"audio_id"`
	SongText    string    `json:"song_text"`
	BandlinkURL string    `json:"bandlink_url"`
	IsPublished bool      `json:"is_published"`
}

type VideoResponse struct {
	ID          int    `json:"id"`
	VideoURL    string `json:"video_url"`
	VideoName   string `json:"video_name"`
	AvatarUrl   string `json:"avatar_url"`
	IsPublished bool   `json:"is_published"`
}
type VideoRequest struct {
	VideoURL    string `json:"video_url"`
	VideoName   string `json:"video_name"`
	AvatarUrl   string `json:"avatar_url"`
	IsPublished bool   `json:"is_published"`
}

type ConcertResponse struct {
	ID          int       `json:"id"`
	IsURL       bool      `json:"is_url"`
	ConcertURL  string    `json:"concert_url"`
	ConcertHTML string    `json:"concert_html"`
	City        string    `json:"city"`
	ConcertDate time.Time `json:"concert_date"`
	IsPublished bool      `json:"is_published"`
}
type ConcertRequest struct {
	IsURL       bool      `json:"is_url"`
	ConcertURL  string    `json:"concert_url"`
	ConcertHTML string    `json:"concert_html"`
	City        string    `json:"city"`
	ConcertDate time.Time `json:"concert_date"`
	IsPublished bool      `json:"is_published"`
}

type NotificationResponse struct {
	ID         int       `json:"id"`
	Title      string    `json:"title"`
	NewMessage string    `json:"new_message"`
	NewDate    time.Time `json:"new_date"`
}

type NotificationRequest struct {
	Title      string    `json:"title"`
	NewMessage string    `json:"new_message"`
	NewDate    time.Time `json:"new_date"`
}

type UploadAudioResponce struct {
	ID     int    `json:"id"`
	Status string `json:"status"`
}
type PandingAudioResponce struct {
	ID            int
	Status        string
	LockedAt      time.Time
	OriginalS3Key string
	SongLimiting  int
	MusicianID    int
}
type StatusAudioResponce struct {
	ID     int    `json:"id"`
	Status string `json:"status"`
	URL    string `json:"url,omitempty"`
	Error  string `json:"error,omitempty"`
}

type AudioDeleteResponce struct {
	ID            int
	S3Key         string
	OriginalS3Key string
}

type UploadImageResponce struct {
	URL string `json:"url"`
}

type ImageDeleteResponce struct {
	ID    int
	S3Key string
}

type StatisticsResponse struct {
	Users        EntityStatistics `json:"users"`
	Musicians    EntityStatistics `json:"musicians"`
	Songs        EntityStatistics `json:"songs"`
	Videos       EntityStatistics `json:"videos"`
	Concerts     EntityStatistics `json:"concerts"`
	Files        FileStatistics   `json:"files"`
	MoneyAdded   EntityStatistics `json:"money_added"`
	MoneyReduced EntityStatistics `json:"money_reduced"`

	// Overview  OverviewStatistics `json:"overview"`
}

type EntityStatistics struct {
	Total     int64 `json:"total"`
	Today     int64 `json:"today"`
	ThisWeek  int64 `json:"this_week"`
	ThisMonth int64 `json:"this_month"`
}

type FileStatistics struct {
	Audio  FileKindStatistics `json:"audio"`
	Images FileKindStatistics `json:"images"`
}

type FileKindStatistics struct {
	Uploaded EntityStatistics `json:"uploaded"`
	Deleted  EntityStatistics `json:"deleted"`
}

// type OverviewStatistics struct {
//     TotalViews      int64 `json:"total_views"`
//     TotalLikes      int64 `json:"total_likes"`
//     TotalComments   int64 `json:"total_comments"`
//     TotalPlays      int64 `json:"total_plays"`
// }
