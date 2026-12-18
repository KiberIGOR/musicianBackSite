package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/auth"
	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var concertDate = time.Date(2026, 6, 1, 18, 0, 0, 0, time.UTC)

const (
	urlConcertJSON  = `{"is_url":true,"concert_url":"https://tickets.example","city":"Moscow","concert_date":"2026-06-01T18:00:00Z","is_published":true}`
	htmlConcertJSON = `{"is_url":false,"concert_html":"<p>live</p>","city":"Kazan","concert_date":"2026-06-01T18:00:00Z","is_published":false}`
)

func urlConcertRequest() model.ConcertRequest {
	return model.ConcertRequest{
		IsURL:       true,
		ConcertURL:  "https://tickets.example",
		City:        "Moscow",
		ConcertDate: concertDate,
		IsPublished: true,
	}
}

func htmlConcertRequest() model.ConcertRequest {
	return model.ConcertRequest{
		IsURL:       false,
		ConcertHTML: "<p>live</p>",
		City:        "Kazan",
		ConcertDate: concertDate,
		IsPublished: false,
	}
}

func concertResponse(id int, req model.ConcertRequest) model.ConcertResponse {
	return model.ConcertResponse{
		ID:          id,
		IsURL:       req.IsURL,
		ConcertURL:  req.ConcertURL,
		ConcertHTML: req.ConcertHTML,
		City:        req.City,
		ConcertDate: req.ConcertDate,
		IsPublished: req.IsPublished,
	}
}

func newConcertsHandler(t *testing.T, setup func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository)) *ConcertsHandler {
	t.Helper()
	ctrl := gomock.NewController(t)
	concerts := mocks.NewMockConcertsRepository(ctrl)
	musicians := mocks.NewMockMusicianRepository(ctrl)
	if setup != nil {
		setup(concerts, musicians)
	}
	return NewConcertsHandler(service.NewConcertsService(concerts), service.NewMusicianService(musicians))
}

func withJWT(req *http.Request, musicianID int) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), auth.KeyJWTResponse, model.JWTResponse{
		MusicianID: musicianID,
	}))
}

func TestDeleteConcert(t *testing.T) {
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
		concertID  string
		setup      func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code: http.StatusOK,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "3",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				c.EXPECT().
					DeleteConcert(gomock.Any(), 7, 3).
					Return(nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			setID:     true,
			concertID: "3",
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "abc",
		},
		{
			name: "negative test non positive id",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "0",
		},
		{
			name: "negative test missing musician",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:   true,
			setID:     true,
			concertID: "3",
		},
		{
			name: "negative test concert not found",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "3",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				c.EXPECT().
					DeleteConcert(gomock.Any(), 7, 3).
					Return(repository.ErrNotFound)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newConcertsHandler(t, test.setup)

			request := httptest.NewRequest(http.MethodDelete, "/api/concerts/"+test.concertID, nil)
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			if test.setID {
				request = withChiURLParam(request, "id", test.concertID)
			}
			w := httptest.NewRecorder()
			h.DeleteConcert(w, request)

			res := w.Result()
			defer res.Body.Close()
			assert.Equal(t, test.want.code, res.StatusCode)
			resBody, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			assert.Equal(t, test.want.response, string(resBody))
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, res.Header.Get("content-type"))
			}
		})
	}
}

func TestGetConcerts(t *testing.T) {
	published := concertResponse(1, urlConcertRequest())
	draft := concertResponse(2, htmlConcertRequest())

	type want struct {
		code        int
		response    string
		contentType string
		checkList   bool
		list        []model.ConcertResponse
	}
	tests := []struct {
		name          string
		want          want
		publishedOnly bool
		slug          string
		setup         func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test published",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.ConcertResponse{published},
			},
			publishedOnly: true,
			slug:          "artist",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().
					GetMusicianIDBySlug(gomock.Any(), "artist").
					Return(7, nil)
				c.EXPECT().
					GetConcerts(gomock.Any(), 7, true).
					Return([]model.ConcertResponse{published}, nil)
			},
		},
		{
			name: "positive test all",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.ConcertResponse{published, draft},
			},
			publishedOnly: false,
			slug:          "artist",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().
					GetMusicianIDBySlug(gomock.Any(), "artist").
					Return(7, nil)
				c.EXPECT().
					GetConcerts(gomock.Any(), 7, false).
					Return([]model.ConcertResponse{published, draft}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				list:        []model.ConcertResponse{},
			},
			publishedOnly: true,
			slug:          "artist",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().
					GetMusicianIDBySlug(gomock.Any(), "artist").
					Return(7, nil)
				c.EXPECT().
					GetConcerts(gomock.Any(), 7, true).
					Return([]model.ConcertResponse{}, nil)
			},
		},
		{
			name: "negative test empty slug",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			publishedOnly: true,
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			publishedOnly: true,
			slug:          "missing",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().
					GetMusicianIDBySlug(gomock.Any(), "missing").
					Return(0, repository.ErrNotFound)
			},
		},
		{
			name: "negative test musician id is zero",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			publishedOnly: false,
			slug:          "artist",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().
					GetMusicianIDBySlug(gomock.Any(), "artist").
					Return(0, nil)
			},
		},
		{
			name: "negative test musician internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			publishedOnly: true,
			slug:          "artist",
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				m.EXPECT().
					GetMusicianIDBySlug(gomock.Any(), "artist").
					Return(0, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newConcertsHandler(t, test.setup)

			request := httptest.NewRequest(http.MethodGet, "/api/concerts", nil)
			if test.slug != "" {
				request = withChiURLParam(request, "slug", test.slug)
			}
			w := httptest.NewRecorder()
			if test.publishedOnly {
				h.GetConcerts(w, request)
			} else {
				h.GetAllConcerts(w, request)
			}

			res := w.Result()
			defer res.Body.Close()
			assert.Equal(t, test.want.code, res.StatusCode)
			resBody, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			if test.want.checkList {
				var got model.APIResponse[[]model.ConcertResponse]
				require.NoError(t, json.Unmarshal(resBody, &got))
				assert.Equal(t, test.want.list, got.Data)
			} else {
				assert.Equal(t, test.want.response, string(resBody))
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, res.Header.Get("content-type"))
			}
		})
	}
}

func TestPostConcert(t *testing.T) {
	createdURL := concertResponse(11, urlConcertRequest())
	createdHTML := concertResponse(12, htmlConcertRequest())

	type want struct {
		code        int
		response    string
		contentType string
		concert     *model.ConcertResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		data       string
		setup      func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test url",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				concert:     &createdURL,
			},
			withJWT:    true,
			musicianID: 7,
			data:       urlConcertJSON,
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				c.EXPECT().
					CreateConcert(gomock.Any(), 7, urlConcertRequest()).
					Return(createdURL, nil)
			},
		},
		{
			name: "positive test html",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				concert:     &createdHTML,
			},
			withJWT:    true,
			musicianID: 7,
			data:       htmlConcertJSON,
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				c.EXPECT().
					CreateConcert(gomock.Any(), 7, htmlConcertRequest()).
					Return(createdHTML, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			data: urlConcertJSON,
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			data:       "",
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{`,
		},
		{
			name: "negative test empty city",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"is_url":true,"concert_url":"https://tickets.example","city":"","concert_date":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test zero date",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"is_url":true,"concert_url":"https://tickets.example","city":"Moscow"}`,
		},
		{
			name: "negative test url without link",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"is_url":true,"city":"Moscow","concert_date":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test html without body",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			data:       `{"is_url":false,"city":"Kazan","concert_date":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test missing musician",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT: true,
			data:    urlConcertJSON,
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			data:       urlConcertJSON,
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				c.EXPECT().
					CreateConcert(gomock.Any(), 7, urlConcertRequest()).
					Return(model.ConcertResponse{}, repository.ErrNotFound)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newConcertsHandler(t, test.setup)

			request := httptest.NewRequest(http.MethodPost, "/api/concerts", strings.NewReader(test.data))
			request.Header.Set("content-type", "application/json")
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			w := httptest.NewRecorder()
			h.PostConcert(w, request)

			res := w.Result()
			defer res.Body.Close()
			assert.Equal(t, test.want.code, res.StatusCode)
			resBody, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			if test.want.concert != nil {
				var got model.APIResponse[model.ConcertResponse]
				require.NoError(t, json.Unmarshal(resBody, &got))
				assert.Equal(t, *test.want.concert, got.Data)
			} else {
				assert.Equal(t, test.want.response, string(resBody))
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, res.Header.Get("content-type"))
			}
		})
	}
}

func TestPatchConcert(t *testing.T) {
	updated := concertResponse(3, urlConcertRequest())

	type want struct {
		code        int
		response    string
		contentType string
		concert     *model.ConcertResponse
	}
	tests := []struct {
		name       string
		want       want
		withJWT    bool
		musicianID int
		setID      bool
		concertID  string
		data       string
		setup      func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				concert:     &updated,
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "3",
			data:       urlConcertJSON,
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				c.EXPECT().
					PatchConcert(gomock.Any(), 7, 3, urlConcertRequest()).
					Return(updated, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			setID:     true,
			concertID: "3",
			data:      urlConcertJSON,
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "-1",
			data:       urlConcertJSON,
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "3",
			data:       "",
		},
		{
			name: "negative test invalid concert",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "3",
			data:       `{"is_url":true,"city":"Moscow","concert_date":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test missing musician",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:   true,
			setID:     true,
			concertID: "3",
			data:      urlConcertJSON,
		},
		{
			name: "negative test concert not found",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			withJWT:    true,
			musicianID: 7,
			setID:      true,
			concertID:  "3",
			data:       urlConcertJSON,
			setup: func(c *mocks.MockConcertsRepository, m *mocks.MockMusicianRepository) {
				c.EXPECT().
					PatchConcert(gomock.Any(), 7, 3, urlConcertRequest()).
					Return(model.ConcertResponse{}, repository.ErrNotFound)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newConcertsHandler(t, test.setup)

			request := httptest.NewRequest(http.MethodPatch, "/api/concerts/"+test.concertID, strings.NewReader(test.data))
			request.Header.Set("content-type", "application/json")
			if test.withJWT {
				request = withJWT(request, test.musicianID)
			}
			if test.setID {
				request = withChiURLParam(request, "id", test.concertID)
			}
			w := httptest.NewRecorder()
			h.PatchConcert(w, request)

			res := w.Result()
			defer res.Body.Close()
			assert.Equal(t, test.want.code, res.StatusCode)
			resBody, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			if test.want.concert != nil {
				var got model.APIResponse[model.ConcertResponse]
				require.NoError(t, json.Unmarshal(resBody, &got))
				assert.Equal(t, *test.want.concert, got.Data)
			} else {
				assert.Equal(t, test.want.response, string(resBody))
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, res.Header.Get("content-type"))
			}
		})
	}
}
