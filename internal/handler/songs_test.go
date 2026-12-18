package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var songReleasedAt = time.Date(2026, 6, 1, 18, 0, 0, 0, time.UTC)

const songJSON = `{"song_name":"Night Drive","feat":"Guest","released_at":"2026-06-01T18:00:00Z","clip_url":"https://clip.example","avatar_url":"https://img.example/a.jpg","song_url":"https://audio.example/song.mp3","audio_id":4,"song_text":"lyrics","bandlink_url":"https://band.link/song","is_published":true}`

func songRequest() model.SongRequest {
	return model.SongRequest{
		SongName:    "Night Drive",
		Feat:        "Guest",
		ReleasedAt:  songReleasedAt,
		ClipURL:     "https://clip.example",
		AvatarUrl:   "https://img.example/a.jpg",
		SongUrl:     "https://audio.example/song.mp3",
		AudioID:     4,
		SongText:    "lyrics",
		BandlinkURL: "https://band.link/song",
		IsPublished: true,
	}
}

func songResponse(id int, req model.SongRequest) model.SongResponse {
	return model.SongResponse{
		ID:          id,
		SongName:    req.SongName,
		Feat:        req.Feat,
		ReleasedAt:  req.ReleasedAt,
		ClipURL:     req.ClipURL,
		AvatarURL:   req.AvatarUrl,
		SongURL:     req.SongUrl,
		SongText:    req.SongText,
		BandlinkURL: req.BandlinkURL,
		IsPublished: req.IsPublished,
	}
}

func songPublicResponse(song model.SongResponse) model.SongPublicResponse {
	return model.SongPublicResponse{
		ID:          song.ID,
		SongName:    song.SongName,
		Feat:        song.Feat,
		ReleasedAt:  song.ReleasedAt,
		ClipURL:     song.ClipURL,
		AvatarURL:   song.AvatarURL,
		SongURL:     song.SongURL,
		BandlinkURL: song.BandlinkURL,
		IsPublished: song.IsPublished,
	}
}

func withSongURLParams(req *http.Request, slug, songID string, setID bool) *http.Request {
	rctx := chi.NewRouteContext()
	if slug != "" {
		rctx.URLParams.Add("slug", slug)
	}
	if setID {
		rctx.URLParams.Add("id", songID)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func newSongsHandler(t *testing.T, setup func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository)) *SongsHandler {
	t.Helper()
	ctrl := gomock.NewController(t)
	songs := mocks.NewMockSongsRepository(ctrl)
	musicians := mocks.NewMockMusicianRepository(ctrl)
	if setup != nil {
		setup(songs, musicians)
	}
	return NewSongsHandler(service.NewSongsService(songs), service.NewMusicianService(musicians))
}

func TestDeleteSong(t *testing.T) {
	type want struct {
		code        int
		response    string
		contentType string
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		setID      bool
		songID     string
		setup      func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name:       "positive test",
			want:       want{code: http.StatusOK},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().DeleteSong(gomock.Any(), 7, 3).Return(nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:  true,
			songID: "3",
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "abc",
		},
		{
			name: "negative test non positive id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "0",
		},
		{
			name: "negative test missing musician",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT: true,
			setID:   true,
			songID:  "3",
		},
		{
			name: "negative test song not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().DeleteSong(gomock.Any(), 7, 3).Return(repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().DeleteSong(gomock.Any(), 7, 3).Return(errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newSongsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodDelete, "/songs/"+test.songID, nil)
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			if test.setID {
				request = withChiURLParam(request, "id", test.songID)
			}
			rec := httptest.NewRecorder()
			h.DeleteSong(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			assert.Equal(t, test.want.response, body)
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetSongs(t *testing.T) {
	published := songPublicResponse(songResponse(1, songRequest()))

	type want struct {
		code        int
		response    string
		contentType string
		checkList   bool
		list        []model.SongPublicResponse
	}
	tests := []struct {
		name  string
		want  want
		slug  string
		setup func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.SongPublicResponse{published},
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetPublicSongs(gomock.Any(), 7).Return([]model.SongPublicResponse{published}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.SongPublicResponse{},
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetPublicSongs(gomock.Any(), 7).Return([]model.SongPublicResponse{}, nil)
			},
		},
		{
			name: "negative test empty slug",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "missing",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "missing").Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test musician id is zero",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, nil)
			},
		},
		{
			name: "negative test musician internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, errors.New("db down"))
			},
		},
		{
			name: "negative test songs internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetPublicSongs(gomock.Any(), 7).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newSongsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/songs", nil)
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			rec := httptest.NewRecorder()
			h.GetSongs(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.checkList {
				var got model.APIResponse[[]model.SongPublicResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, test.want.list, got.Data)
				assert.NotContains(t, body, `"song_text"`)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetAllSongs(t *testing.T) {
	published := songResponse(1, songRequest())
	draft := songResponse(2, songRequest())
	draft.IsPublished = false

	type want struct {
		code        int
		response    string
		contentType string
		checkList   bool
		checkText   bool
		list        []model.SongResponse
	}
	tests := []struct {
		name  string
		want  want
		slug  string
		setup func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				checkText:   true,
				list:        []model.SongResponse{published, draft},
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetSongs(gomock.Any(), 7).Return([]model.SongResponse{published, draft}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.SongResponse{},
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetSongs(gomock.Any(), 7).Return([]model.SongResponse{}, nil)
			},
		},
		{
			name: "negative test empty slug",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "missing",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "missing").Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test musician id is zero",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, nil)
			},
		},
		{
			name: "negative test musician internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, errors.New("db down"))
			},
		},
		{
			name: "negative test songs internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetSongs(gomock.Any(), 7).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newSongsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/songs/all", nil)
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			rec := httptest.NewRecorder()
			h.GetAllSongs(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.checkList {
				var got model.APIResponse[[]model.SongResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, test.want.list, got.Data)
				if test.want.checkText {
					assert.Contains(t, body, `"song_text"`)
				}
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetSong(t *testing.T) {
	song := songResponse(3, songRequest())

	type want struct {
		code        int
		response    string
		contentType string
		song        *model.SongResponse
	}
	tests := []struct {
		name   string
		want   want
		slug   string
		setID  bool
		songID string
		setup  func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				song:        &song,
			},
			slug:   "artist",
			setID:  true,
			songID: "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetSong(gomock.Any(), 7, 3).Return(song, nil)
			},
		},
		{
			name: "negative test empty slug",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			songID: "3",
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			slug:   "artist",
			setID:  true,
			songID: "abc",
		},
		{
			name: "negative test non positive id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			slug:   "artist",
			setID:  true,
			songID: "0",
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug:   "missing",
			setID:  true,
			songID: "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "missing").Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test musician id is zero",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug:   "artist",
			setID:  true,
			songID: "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, nil)
			},
		},
		{
			name: "negative test musician internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug:   "artist",
			setID:  true,
			songID: "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, errors.New("db down"))
			},
		},
		{
			name: "negative test song not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug:   "artist",
			setID:  true,
			songID: "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetSong(gomock.Any(), 7, 3).Return(model.SongResponse{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug:   "artist",
			setID:  true,
			songID: "3",
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				s.EXPECT().GetSong(gomock.Any(), 7, 3).Return(model.SongResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newSongsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/songs/"+test.songID, nil)
			request = withSongURLParams(request, test.slug, test.songID, test.setID)
			rec := httptest.NewRecorder()
			h.GetSong(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.song != nil {
				var got model.APIResponse[model.SongResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.song, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPostSong(t *testing.T) {
	created := songResponse(11, songRequest())

	type want struct {
		code        int
		response    string
		contentType string
		song        *model.SongResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		data       string
		setup      func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				song:        &created,
			},
			withJWT:    true,
			musicianID: 7,
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().CreateSong(gomock.Any(), 7, songRequest()).Return(created, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			data: songJSON,
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{`,
		},
		{
			name: "negative test empty song name",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"song_name":"","released_at":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test zero date",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"song_name":"Night Drive"}`,
		},
		{
			name: "negative test missing musician",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT: true,
			data:    songJSON,
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					CreateSong(gomock.Any(), 7, songRequest()).
					Return(model.SongResponse{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test audio url mismatch",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					CreateSong(gomock.Any(), 7, songRequest()).
					Return(model.SongResponse{}, repository.ErrAudioURLMismatch)
			},
		},
		{
			name: "negative test audio not ready",
			want: want{
				code:        http.StatusConflict,
				response:    textBody("audio is not ready"),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					CreateSong(gomock.Any(), 7, songRequest()).
					Return(model.SongResponse{}, repository.ErrAudioNotReady)
			},
		},
		{
			name: "negative test audio not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					CreateSong(gomock.Any(), 7, songRequest()).
					Return(model.SongResponse{}, repository.ErrAudioNotFound)
			},
		},
		{
			name: "negative test image unavailable",
			want: want{
				code:        http.StatusConflict,
				response:    textBody("image is not available"),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					CreateSong(gomock.Any(), 7, songRequest()).
					Return(model.SongResponse{}, repository.ErrImageUnavailable)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					CreateSong(gomock.Any(), 7, songRequest()).
					Return(model.SongResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newSongsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPost, "/songs", strings.NewReader(test.data))
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			rec := httptest.NewRecorder()
			h.PostSong(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.song != nil {
				var got model.APIResponse[model.SongResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.song, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPatchSong(t *testing.T) {
	updated := songResponse(3, songRequest())

	type want struct {
		code        int
		response    string
		contentType string
		song        *model.SongResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		setID      bool
		songID     string
		data       string
		setup      func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				song:        &updated,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().PatchSong(gomock.Any(), 7, 3, songRequest()).Return(updated, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:  true,
			songID: "3",
			data:   songJSON,
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "-1",
			data:       songJSON,
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       `{`,
		},
		{
			name: "negative test invalid song",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       `{"song_name":"","released_at":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test missing musician",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT: true,
			setID:   true,
			songID:  "3",
			data:    songJSON,
		},
		{
			name: "negative test song not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					PatchSong(gomock.Any(), 7, 3, songRequest()).
					Return(model.SongResponse{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test audio url mismatch",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					PatchSong(gomock.Any(), 7, 3, songRequest()).
					Return(model.SongResponse{}, repository.ErrAudioURLMismatch)
			},
		},
		{
			name: "negative test audio not ready",
			want: want{
				code:        http.StatusConflict,
				response:    textBody("audio is not ready"),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					PatchSong(gomock.Any(), 7, 3, songRequest()).
					Return(model.SongResponse{}, repository.ErrAudioNotReady)
			},
		},
		{
			name: "negative test audio not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					PatchSong(gomock.Any(), 7, 3, songRequest()).
					Return(model.SongResponse{}, repository.ErrAudioNotFound)
			},
		},
		{
			name: "negative test image unavailable",
			want: want{
				code:        http.StatusConflict,
				response:    textBody("image is not available"),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					PatchSong(gomock.Any(), 7, 3, songRequest()).
					Return(model.SongResponse{}, repository.ErrImageUnavailable)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			songID:     "3",
			data:       songJSON,
			setup: func(s *mocks.MockSongsRepository, m *mocks.MockMusicianRepository) {
				s.EXPECT().
					PatchSong(gomock.Any(), 7, 3, songRequest()).
					Return(model.SongResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newSongsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPatch, "/songs/"+test.songID, strings.NewReader(test.data))
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			if test.setID {
				request = withChiURLParam(request, "id", test.songID)
			}
			rec := httptest.NewRecorder()
			h.PatchSong(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.song != nil {
				var got model.APIResponse[model.SongResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.song, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}
