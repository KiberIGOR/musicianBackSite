package handler

import (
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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var musicianCreatedAt = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

const (
	createMusicianJSON = `{"artist_name":"Artist","slug":"artist","telegram":"@artist","other_contact":"mail@example.com","monthly_fee":10}`
	patchMusicianJSON  = `{"description":"bio","instagram_url":"https://instagram.com/artist"}`
	patchAdminJSON     = `{"artist_name":"Artist","slug":"artist","telegram":"@artist","other_contact":"mail@example.com","website_url":"https://artist.example","monthly_fee":10,"is_active":true}`
)

func newMusicianHandler(t *testing.T, setup func(r *mocks.MockMusicianRepository)) *MusicianHandler {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockMusicianRepository(ctrl)
	if setup != nil {
		setup(repo)
	}
	return NewMusicianHandler(service.NewMusicianService(repo))
}

func testMusicianObject() *model.MusicianObject {
	return model.NewMusician(
		model.WithArtist("Artist"),
		model.WithSlug("artist"),
		model.WithTelegram("@artist"),
		model.WithContact("mail@example.com"),
		model.WithFee(10),
	)
}

func testMusician() model.MusicianResponse {
	return model.MusicianResponse{
		ID:           7,
		ArtistName:   "Artist",
		Description:  "bio",
		InstagramURL: "https://instagram.com/artist",
		ISActive:     true,
	}
}

func testAdminMusician() model.AdminMusicianResponse {
	return model.AdminMusicianResponse{
		ID:         7,
		CreatedAT:  musicianCreatedAt,
		ArtistName: "Artist",
		Slug:       "artist",
		Balance:    100.5,
		MonthlyFee: 10,
		Telegram:   "@artist",
		ISActive:   true,
	}
}

func testPatchRequest() model.PatchMusicianRequest {
	return model.PatchMusicianRequest{
		Description:  "bio",
		InstagramURL: "https://instagram.com/artist",
	}
}

func testPatchResponse() model.PatchMusicianResponse {
	return model.PatchMusicianResponse{
		ID:           7,
		ArtistName:   "Artist",
		Description:  "bio",
		InstagramURL: "https://instagram.com/artist",
		ISActive:     true,
	}
}

func testAdminPatchRequest() model.PatchAdminMusicianRequest {
	return model.PatchAdminMusicianRequest{
		ArtistName:   "Artist",
		Slug:         "artist",
		Telegram:     "@artist",
		OtherContact: "mail@example.com",
		WebsiteURL:   "https://artist.example",
		MonthlyFee:   10,
		ISActive:     true,
	}
}

func testAdminPatchResponse() model.PatchAdminMusicianResponse {
	return model.PatchAdminMusicianResponse{
		ID:         7,
		CreatedAT:  musicianCreatedAt,
		ArtistName: "Artist",
		Slug:       "artist",
		Balance:    100.5,
		MonthlyFee: 10,
		Telegram:   "@artist",
		ISActive:   true,
	}
}

func testBalance() model.MusicianBalanceResponse {
	return model.MusicianBalanceResponse{Balance: 100.5, MonthlyFee: 10}
}

func TestDeleteMusician(t *testing.T) {
	type want struct {
		code        int
		response    string
		contentType string
	}
	tests := []struct {
		name  string
		want  want
		slug  string
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{code: http.StatusOK},
			slug: "artist",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().DeleteMusician(gomock.Any(), 7).Return(nil)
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
			name: "negative test slug not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "missing",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "missing").Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test slug lookup failed",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(0, errors.New("db down"))
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().DeleteMusician(gomock.Any(), 7).Return(repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().DeleteMusician(gomock.Any(), 7).Return(errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodDelete, "/musicians/"+test.slug, nil)
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			rec := httptest.NewRecorder()
			h.DeleteMusician(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			assert.Equal(t, test.want.response, body)
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetMusician(t *testing.T) {
	musician := testMusician()
	type want struct {
		code        int
		response    string
		contentType string
		musician    *model.MusicianResponse
	}
	tests := []struct {
		name  string
		want  want
		slug  string
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				musician:    &musician,
			},
			slug: "artist",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().GetMusician(gomock.Any(), 7).Return(musician, nil)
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
			name: "negative test slug not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "missing",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "missing").Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().GetMusician(gomock.Any(), 7).Return(model.MusicianResponse{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().GetMusician(gomock.Any(), 7).Return(model.MusicianResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/musicians/"+test.slug, nil)
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			rec := httptest.NewRecorder()
			h.GetMusician(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.musician != nil {
				var got model.APIResponse[model.MusicianResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.musician, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetMusicians(t *testing.T) {
	admin := testAdminMusician()
	type want struct {
		code        int
		response    string
		contentType string
		checkList   bool
		list        []model.AdminMusicianResponse
	}
	tests := []struct {
		name  string
		want  want
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.AdminMusicianResponse{admin},
			},
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicians(gomock.Any()).Return([]model.AdminMusicianResponse{admin}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.AdminMusicianResponse{},
			},
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicians(gomock.Any()).Return([]model.AdminMusicianResponse{}, nil)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicians(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/musicians", nil)
			rec := httptest.NewRecorder()
			h.GetMusicians(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.checkList {
				var got model.APIResponse[[]model.AdminMusicianResponse]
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

func TestPostMusician(t *testing.T) {
	created := model.CreateMusicianResponse{ID: 7}
	type want struct {
		code        int
		response    string
		contentType string
		musician    *model.CreateMusicianResponse
	}
	tests := []struct {
		name  string
		want  want
		data  string
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				musician:    &created,
			},
			data: createMusicianJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().CreateMusician(gomock.Any(), testMusicianObject()).Return(7, nil)
			},
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: `{`,
		},
		{
			name: "negative test invalid musician",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: `{"artist_name":"Artist","slug":"artist","monthly_fee":-1}`,
		},
		{
			name: "negative test slug taken",
			want: want{
				code:        http.StatusConflict,
				response:    statusBody(http.StatusConflict),
				contentType: plainType,
			},
			data: createMusicianJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().
					CreateMusician(gomock.Any(), testMusicianObject()).
					Return(0, repository.ErrConflict)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			data: createMusicianJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().
					CreateMusician(gomock.Any(), testMusicianObject()).
					Return(0, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPost, "/musicians", strings.NewReader(test.data))
			rec := httptest.NewRecorder()
			h.PostMusician(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.musician != nil {
				var got model.APIResponse[model.CreateMusicianResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.musician, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPatchMusician(t *testing.T) {
	updated := testPatchResponse()
	type want struct {
		code        int
		response    string
		contentType string
		musician    *model.PatchMusicianResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		data       string
		setup      func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				musician:    &updated,
			},
			withJWT:    true,
			musicianID: 7,
			data:       patchMusicianJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().
					PatchMusician(gomock.Any(), 7, testPatchRequest()).
					Return(updated, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			data: patchMusicianJSON,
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
			name: "negative test image unavailable",
			want: want{
				code:        http.StatusConflict,
				response:    textBody("image is not available"),
				contentType: plainType,
			},
			withJWT:    true,
			musicianID: 7,
			data:       patchMusicianJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().
					PatchMusician(gomock.Any(), 7, testPatchRequest()).
					Return(model.PatchMusicianResponse{}, repository.ErrImageUnavailable)
			},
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
			data:       patchMusicianJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().
					PatchMusician(gomock.Any(), 7, testPatchRequest()).
					Return(model.PatchMusicianResponse{}, repository.ErrNotFound)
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
			data:       patchMusicianJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().
					PatchMusician(gomock.Any(), 7, testPatchRequest()).
					Return(model.PatchMusicianResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPatch, "/musician", strings.NewReader(test.data))
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			rec := httptest.NewRecorder()
			h.PatchMusician(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.musician != nil {
				var got model.APIResponse[model.PatchMusicianResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.musician, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPatchAdminMusician(t *testing.T) {
	updated := testAdminPatchResponse()
	type want struct {
		code        int
		response    string
		contentType string
		musician    *model.PatchAdminMusicianResponse
	}
	tests := []struct {
		name  string
		want  want
		slug  string
		data  string
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				musician:    &updated,
			},
			slug: "artist",
			data: patchAdminJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().
					PatchAdminMusician(gomock.Any(), 7, testAdminPatchRequest()).
					Return(updated, nil)
			},
		},
		{
			name: "negative test empty slug",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: patchAdminJSON,
		},
		{
			name: "negative test slug not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "missing",
			data: patchAdminJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "missing").Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			slug: "artist",
			data: `{`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
			},
		},
		{
			name: "negative test invalid musician",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			slug: "artist",
			data: `{"artist_name":"","slug":"artist","monthly_fee":-1}`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
			},
		},
		{
			name: "negative test slug taken",
			want: want{
				code:        http.StatusConflict,
				response:    statusBody(http.StatusConflict),
				contentType: plainType,
			},
			slug: "artist",
			data: patchAdminJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().
					PatchAdminMusician(gomock.Any(), 7, testAdminPatchRequest()).
					Return(model.PatchAdminMusicianResponse{}, repository.ErrConflict)
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "artist",
			data: patchAdminJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().
					PatchAdminMusician(gomock.Any(), 7, testAdminPatchRequest()).
					Return(model.PatchAdminMusicianResponse{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			data: patchAdminJSON,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().
					PatchAdminMusician(gomock.Any(), 7, testAdminPatchRequest()).
					Return(model.PatchAdminMusicianResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPatch, "/musicians/"+test.slug, strings.NewReader(test.data))
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			rec := httptest.NewRecorder()
			h.PatchAdminMusician(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.musician != nil {
				var got model.APIResponse[model.PatchAdminMusicianResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.musician, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetMusicianBalance(t *testing.T) {
	balance := testBalance()
	type want struct {
		code        int
		response    string
		contentType string
		balance     *model.MusicianBalanceResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		setup      func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				balance:     &balance,
			},
			withJWT:    true,
			musicianID: 7,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetBalance(gomock.Any(), 7).Return(100.5, 10.0, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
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
			withJWT:    true,
			musicianID: 7,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetBalance(gomock.Any(), 7).Return(0.0, 0.0, repository.ErrNotFound)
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
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetBalance(gomock.Any(), 7).Return(0.0, 0.0, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/musician/balance", nil)
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			rec := httptest.NewRecorder()
			h.GetMusicianBalance(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.balance != nil {
				var got model.APIResponse[model.MusicianBalanceResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.balance, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPostIncreaseBalance(t *testing.T) {
	balance := testBalance()
	type want struct {
		code        int
		response    string
		contentType string
		balance     *model.MusicianBalanceResponse
	}
	tests := []struct {
		name  string
		want  want
		slug  string
		data  string
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				balance:     &balance,
			},
			slug: "artist",
			data: `{"add":25.5}`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().IncreaseBalance(gomock.Any(), 7, 25.5).Return(100.5, 10.0, nil)
			},
		},
		{
			name: "negative test empty slug",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: `{"add":25.5}`,
		},
		{
			name: "negative test slug not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "missing",
			data: `{"add":25.5}`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "missing").Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			slug: "artist",
			data: `{`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
			},
		},
		{
			name: "negative test zero amount",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			slug: "artist",
			data: `{"add":0}`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			slug: "artist",
			data: `{"add":25.5}`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().IncreaseBalance(gomock.Any(), 7, 25.5).Return(0.0, 0.0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			slug: "artist",
			data: `{"add":25.5}`,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicianIDBySlug(gomock.Any(), "artist").Return(7, nil)
				r.EXPECT().IncreaseBalance(gomock.Any(), 7, 25.5).Return(0.0, 0.0, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPost, "/musicians/"+test.slug+"/balance", strings.NewReader(test.data))
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			rec := httptest.NewRecorder()
			h.PostIncreaseBalance(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.balance != nil {
				var got model.APIResponse[model.MusicianBalanceResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.balance, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetDebtors(t *testing.T) {
	admin := testAdminMusician()
	type want struct {
		code        int
		response    string
		contentType string
		checkList   bool
		list        []model.AdminMusicianResponse
	}
	tests := []struct {
		name  string
		want  want
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.AdminMusicianResponse{admin},
			},
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetDebtors(gomock.Any()).Return([]model.AdminMusicianResponse{admin}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.AdminMusicianResponse{},
			},
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetDebtors(gomock.Any()).Return([]model.AdminMusicianResponse{}, nil)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetDebtors(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newMusicianHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/debtors", nil)
			rec := httptest.NewRecorder()
			h.GetDebtors(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.checkList {
				var got model.APIResponse[[]model.AdminMusicianResponse]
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
