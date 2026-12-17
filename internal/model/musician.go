package model

import "time"

type ConcertObject struct {
	IsURL       bool
	ConcertURL  string
	ConcertHTML string
	City        string
	ConcertDate time.Time
	IsPublished bool
}

type VideoObject struct {
	VideoURL    string
	VideoName   string
	AvatarUrl   string
	IsPublished bool
}

type SongObject struct {
	Feat        string
	SongName    string
	ReleasedAt  time.Time
	ClipURL     string
	AvatarUrl   string
	SongUrl     string
	SongText    string
	BandlinkURL string
	IsPublished bool
}

type MusicianObject struct {
	ArtistName   string
	Slug         string
	Telegram     string
	OtherContact string
	MonthlyFee   float64
	WebsiteURL   string
	AvatarUrl    string
	BannerUrl    string
	Description  string
	InstagramURL string
	YoutubeURL   string
	VkURL        string
	TelegramURL  string
	TwitchURL    string
	MaxURL       string
	RutubeURL    string
	DontionURL   string
	IsActive     bool
	Songs        []SongObject
	Videos       []VideoObject
	Concerts     []ConcertObject
}

// NewMusician — функция-конструктор объекта.
func NewMusician(opts ...func(*MusicianObject)) *MusicianObject {
	o := &MusicianObject{
		ArtistName:   "NoName",
		Slug:         "NoName",
		Telegram:     "",
		OtherContact: "",
		MonthlyFee:   0,
		WebsiteURL:   "",
		AvatarUrl:    "",
		BannerUrl:    "",
		Description:  "",
		InstagramURL: "https://instagram.com/testmusician",
		YoutubeURL:   "https://youtube.com/@testmusician",
		VkURL:        "https://vk.com/testmusician",
		TelegramURL:  "https://t.me/testmusician",
		TwitchURL:    "https://twitch.tv/testmusician",
		MaxURL:       "https://max.ru/testmusician",
		RutubeURL:    "https://rutube.ru/channel/testmusician",
		DontionURL:   "https://www.donationalerts.com",
		IsActive:     true,
		Songs: []SongObject{
			{
				Feat:        "Mock Guest",
				SongName:    "Тестовый трек",
				ReleasedAt:  time.Date(2024, time.March, 15, 0, 0, 0, 0, time.UTC),
				ClipURL:     "https://www.youtube.com/embed/D0PO1F4kebs?si=8so3vTQQU4IzTo0H",
				AvatarUrl:   "",
				SongUrl:     "",
				SongText:    "Это тестовый текст песни.\nПрипев.",
				BandlinkURL: "https://band.link/test-track",
				IsPublished: true,
			},
			{
				Feat:        "T.Fest",
				SongName:    "Демо-сингл",
				ReleasedAt:  time.Date(2024, time.November, 1, 0, 0, 0, 0, time.UTC),
				ClipURL:     "https://www.youtube.com/embed/D0PO1F4kebs?si=8so3vTQQU4IzTo0H",
				AvatarUrl:   "",
				SongUrl:     "",
				SongText:    "Демо-текст второго трека.",
				BandlinkURL: "https://band.link/demo-single",
				IsPublished: false,
			},
		},
		Videos: []VideoObject{
			{
				VideoURL:    "https://www.youtube.com/embed/D0PO1F4kebs?si=8so3vTQQU4IzTo0H",
				VideoName:   "Как получить embed ссылку с Youtube/Rutube",
				AvatarUrl:   "https://example.com/covers/live.jpg",
				IsPublished: true,
			},
			{
				VideoURL:    "https://www.youtube.com/embed/D0PO1F4kebs?si=8so3vTQQU4IzTo0H",
				VideoName:   "Как получить embed ссылку с Youtube/Rutub",
				AvatarUrl:   "https://example.com/covers/backstage.jpg",
				IsPublished: false,
			},
		},
		Concerts: []ConcertObject{
			{
				IsURL:       true,
				ConcertURL:  "https://afisha.yandex.ru/moscow/concert/basta-2027-07",
				ConcertHTML: "",
				City:        "Санкт-Петербург",
				ConcertDate: time.Date(2026, time.June, 20, 19, 0, 0, 0, time.UTC),
				IsPublished: true,
			},
			{
				IsURL:       false,
				ConcertURL:  "",
				ConcertHTML: `<p>Тестовый концерт в клубе «<a target="_blank" rel="noopener noreferrer" href="https://yandex.com/maps/-/CXXKBS4R">Ровесник</a>». <br>Начало в 20:00. Вход с 19:00.</p><ul><li><p>Группа A</p></li><li><p>Группа B</p></li></ul><p>Взять с собой:</p><ol><li><p>Паспорт</p></li></ol><p>Схема зала: <a target="_blank" rel="noopener noreferrer" href="https://cdnlv.redkassa.ru/live/sitenew/picture/ec090c68-169f-45f4-97d7-93e7959cdc03">карта</a></p>`,
				City:        "Москва",
				ConcertDate: time.Date(2026, time.July, 4, 17, 0, 0, 0, time.UTC),
				IsPublished: true,
			},
		},
	}

	// вызываем все указанные функции для установки параметров
	for _, opt := range opts {
		opt(o)
	}
	return o
}

// WithArtist — пример функции, которая присваивает поле an.
func WithArtist(an string) func(*MusicianObject) {
	return func(o *MusicianObject) {
		o.ArtistName = an
	}
}
func WithSlug(slug string) func(*MusicianObject) {
	return func(o *MusicianObject) {
		o.Slug = slug
	}
}
func WithTelegram(tg string) func(*MusicianObject) {
	return func(o *MusicianObject) {
		o.Telegram = tg
	}
}
func WithContact(oc string) func(*MusicianObject) {
	return func(o *MusicianObject) {
		o.OtherContact = oc
	}
}
func WithFee(mf float64) func(*MusicianObject) {
	return func(o *MusicianObject) {
		o.MonthlyFee = mf
	}
}
