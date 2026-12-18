package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const videoJSON = `{"video_url":"https://video.example/clip","video_name":"Clip","avatar_url":"https://img.example/a.jpg","is_published":true}`

func videoRequest() model.VideoRequest {
	return model.VideoRequest{
		VideoURL:    "https://video.example/clip",
		VideoName:   "Clip",
		AvatarUrl:   "https://img.example/a.jpg",
		IsPublished: true,
	}
}

func draftVideoRequest() model.VideoRequest {
	return model.VideoRequest{
		VideoURL:  "https://video.example/draft",
		VideoName: "Draft",
	}
}

func videoResponse(id int, req model.VideoRequest) model.VideoResponse {
	return model.VideoResponse{
		ID:          id,
		VideoURL:    req.VideoURL,
		VideoName:   req.VideoName,
		AvatarUrl:   req.AvatarUrl,
		IsPublished: req.IsPublished,
	}
}

func newVideosHandler(t *testing.T, setup func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository)) *VideosHandler {
	t.Helper()
	ctrl := gomock.NewController(t)
	videos := mocks.NewMockVideosRepository(ctrl)
	musicians := mocks.NewMockMusicianRepository(ctrl)
	if setup != nil {
		setup(videos, musicians)
	}
	return NewVideosHandler(service.NewVideosService(videos), service.NewMusicianService(musicians))
}

func TestDeleteVideo(t *testing.T) {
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
		videoID    string
		setup      func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name:       "positive test",
			want:       want{code: http.StatusOK},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			videoID:    "3",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().DeleteVideo(gomock.Any(), 7, 3).Return(nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:   true,
			videoID: "3",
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
			videoID:    "abc",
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
			videoID:    "0",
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
			videoID: "3",
		},
		{
			name: "negative test video not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			videoID:    "3",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().DeleteVideo(gomock.Any(), 7, 3).Return(repository.ErrNotFound)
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
			videoID:    "3",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().DeleteVideo(gomock.Any(), 7, 3).Return(errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newVideosHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodDelete, "/videos/"+test.videoID, nil)
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			if test.setID {
				request = withChiURLParam(request, "id", test.videoID)
			}
			rec := httptest.NewRecorder()
			h.DeleteVideo(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			assert.Equal(t, test.want.response, body)
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetVideos(t *testing.T) {
	published := videoResponse(1, videoRequest())
	draft := videoResponse(2, draftVideoRequest())

	type want struct {
		code        int
		response    string
		contentType string
		checkList   bool
		list        []model.VideoResponse
	}
	tests := []struct {
		name          string
		want          want
		publishedOnly bool
		slug          string
		setup         func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test published",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.VideoResponse{published},
			},
			publishedOnly: true,
			slug:          "artist",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				v.EXPECT().GetVideos(gomock.Any(), 7, true).Return([]model.VideoResponse{published}, nil)
			},
		},
		{
			name: "positive test all",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.VideoResponse{published, draft},
			},
			slug: "artist",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				v.EXPECT().GetVideos(gomock.Any(), 7, false).Return([]model.VideoResponse{published, draft}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.VideoResponse{},
			},
			publishedOnly: true,
			slug:          "artist",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				v.EXPECT().GetVideos(gomock.Any(), 7, true).Return([]model.VideoResponse{}, nil)
			},
		},
		{
			name: "negative test empty slug",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			publishedOnly: true,
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			publishedOnly: true,
			slug:          "missing",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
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
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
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
			publishedOnly: true,
			slug:          "artist",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, errors.New("db down"))
			},
		},
		{
			name: "negative test videos internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			publishedOnly: true,
			slug:          "artist",
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				v.EXPECT().GetVideos(gomock.Any(), 7, true).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newVideosHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/videos", nil)
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			rec := httptest.NewRecorder()
			if test.publishedOnly {
				h.GetVideos(rec, request)
			} else {
				h.GetAllVideos(rec, request)
			}

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.checkList {
				var got model.APIResponse[[]model.VideoResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, test.want.list, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPostVideo(t *testing.T) {
	created := videoResponse(11, videoRequest())

	type want struct {
		code        int
		response    string
		contentType string
		video       *model.VideoResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		data       string
		setup      func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				video:       &created,
			},
			withJWT:    true,
			musicianID: 7,
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().CreateVideo(gomock.Any(), 7, videoRequest()).Return(created, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			data: videoJSON,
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
			name: "negative test empty video name",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"video_url":"https://video.example/clip","video_name":""}`,
		},
		{
			name: "negative test empty video url",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"video_url":"","video_name":"Clip"}`,
		},
		{
			name: "negative test missing musician",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT: true,
			data:    videoJSON,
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
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().
					CreateVideo(gomock.Any(), 7, videoRequest()).
					Return(model.VideoResponse{}, repository.ErrNotFound)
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
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().
					CreateVideo(gomock.Any(), 7, videoRequest()).
					Return(model.VideoResponse{}, repository.ErrImageUnavailable)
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
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().
					CreateVideo(gomock.Any(), 7, videoRequest()).
					Return(model.VideoResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newVideosHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPost, "/videos", strings.NewReader(test.data))
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			rec := httptest.NewRecorder()
			h.PostVideo(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.video != nil {
				var got model.APIResponse[model.VideoResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.video, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPatchVideo(t *testing.T) {
	updated := videoResponse(3, videoRequest())

	type want struct {
		code        int
		response    string
		contentType string
		video       *model.VideoResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		setID      bool
		videoID    string
		data       string
		setup      func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				video:       &updated,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			videoID:    "3",
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().PatchVideo(gomock.Any(), 7, 3, videoRequest()).Return(updated, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:   true,
			videoID: "3",
			data:    videoJSON,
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
			videoID:    "abc",
			data:       videoJSON,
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
			videoID:    "0",
			data:       videoJSON,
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
			videoID:    "3",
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
			videoID:    "3",
			data:       `{`,
		},
		{
			name: "negative test invalid video",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			videoID:    "3",
			data:       `{"video_url":"https://video.example/clip","video_name":""}`,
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
			videoID: "3",
			data:    videoJSON,
		},
		{
			name: "negative test video not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			videoID:    "3",
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().
					PatchVideo(gomock.Any(), 7, 3, videoRequest()).
					Return(model.VideoResponse{}, repository.ErrNotFound)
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
			videoID:    "3",
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().
					PatchVideo(gomock.Any(), 7, 3, videoRequest()).
					Return(model.VideoResponse{}, repository.ErrImageUnavailable)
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
			videoID:    "3",
			data:       videoJSON,
			setup: func(v *mocks.MockVideosRepository, m *mocks.MockMusicianRepository) {
				v.EXPECT().
					PatchVideo(gomock.Any(), 7, 3, videoRequest()).
					Return(model.VideoResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newVideosHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPatch, "/videos/"+test.videoID, strings.NewReader(test.data))
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			if test.setID {
				request = withChiURLParam(request, "id", test.videoID)
			}
			rec := httptest.NewRecorder()
			h.PatchVideo(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.video != nil {
				var got model.APIResponse[model.VideoResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.video, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}
