package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const testSecretKey = "test-secret"

func testPasswordHash(password string) string {
	h := sha256.New()
	h.Write([]byte(password))
	return hex.EncodeToString(h.Sum(nil))
}

func withChiURLParam(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestPostRegisterUser(t *testing.T) {
	type want struct {
		code        int
		response    string
		contentType string
	}
	tests := []struct {
		name        string
		want        want
		method      string
		contentType string
		data        string
		setup       func(m *mocks.MockUserRepository)
	}{
		{
			name: "positive test admin",
			want: want{
				code:        http.StatusOK,
				response:    "",
				contentType: "",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password","role":"ADMIN"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					Create(gomock.Any(), "user", testPasswordHash("password"), "ADMIN", 0).
					Return(1, nil)
			},
		},
		{
			name: "positive test musician",
			want: want{
				code:        http.StatusOK,
				response:    "",
				contentType: "",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"  artist  ","password":"password","role":"MUSICIAN","musician_id":5}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					Create(gomock.Any(), "artist", testPasswordHash("password"), "MUSICIAN", 5).
					Return(2, nil)
			},
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        "",
		},
		{
			name: "negative test empty login",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"","password":"password","role":"ADMIN"}`,
		},
		{
			name: "negative test empty password",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"","role":"ADMIN"}`,
		},
		{
			name: "negative test invalid role",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password","role":"admin"}`,
		},
		{
			name: "negative test musician without id",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password","role":"MUSICIAN"}`,
		},
		{
			name: "negative test login taken",
			want: want{
				code:        http.StatusConflict,
				response:    http.StatusText(http.StatusConflict) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password","role":"ADMIN"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					Create(gomock.Any(), "user", testPasswordHash("password"), "ADMIN", 0).
					Return(0, repository.ErrConflict)
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password","role":"MUSICIAN","musician_id":9}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					Create(gomock.Any(), "user", testPasswordHash("password"), "MUSICIAN", 9).
					Return(0, repository.ErrForeignKey)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password","role":"ADMIN"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					Create(gomock.Any(), "user", testPasswordHash("password"), "ADMIN", 0).
					Return(0, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			m := mocks.NewMockUserRepository(ctrl)
			if test.setup != nil {
				test.setup(m)
			}

			authService := service.NewAuthService(m, testSecretKey)
			h := NewAuth(authService)

			request := httptest.NewRequest(test.method, "/api/user/register", strings.NewReader(test.data))
			request.Header.Set("content-type", test.contentType)
			w := httptest.NewRecorder()
			h.PostRegisterUser(w, request)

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

func TestPostAuth(t *testing.T) {
	type want struct {
		code             int
		response         string
		contentType      string
		checkToken       bool
		expectUserID     int
		expectRole       string
		expectMusicianID int
	}
	tests := []struct {
		name        string
		want        want
		method      string
		contentType string
		data        string
		setup       func(m *mocks.MockUserRepository)
	}{
		{
			name: "positive test admin",
			want: want{
				code:             http.StatusOK,
				contentType:      "application/json",
				checkToken:       true,
				expectUserID:     1,
				expectRole:       "ADMIN",
				expectMusicianID: 0,
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":" user ","password":"password"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					GetByLogin(gomock.Any(), "user").
					Return(&model.User{
						ID:           1,
						Login:        "user",
						PasswordHash: testPasswordHash("password"),
						Role:         "ADMIN",
					}, nil)
			},
		},
		{
			name: "positive test musician",
			want: want{
				code:             http.StatusOK,
				contentType:      "application/json",
				checkToken:       true,
				expectUserID:     4,
				expectRole:       "MUSICIAN",
				expectMusicianID: 8,
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"artist","password":"password"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					GetByLogin(gomock.Any(), "artist").
					Return(&model.User{
						ID:           4,
						Login:        "artist",
						PasswordHash: testPasswordHash("password"),
						Role:         "MUSICIAN",
						MusicianID:   8,
					}, nil)
			},
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        "",
		},
		{
			name: "negative test empty login",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"","password":"password"}`,
		},
		{
			name: "negative test empty password",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":""}`,
		},
		{
			name: "negative test user not found",
			want: want{
				code:        http.StatusUnauthorized,
				response:    http.StatusText(http.StatusUnauthorized) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					GetByLogin(gomock.Any(), "user").
					Return(nil, repository.ErrNotFound)
			},
		},
		{
			name: "negative test wrong password",
			want: want{
				code:        http.StatusUnauthorized,
				response:    http.StatusText(http.StatusUnauthorized) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"wrong"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					GetByLogin(gomock.Any(), "user").
					Return(&model.User{
						ID:           1,
						Login:        "user",
						PasswordHash: testPasswordHash("password"),
						Role:         "ADMIN",
					}, nil)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPost,
			contentType: "application/json",
			data:        `{"login":"user","password":"password"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					GetByLogin(gomock.Any(), "user").
					Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			m := mocks.NewMockUserRepository(ctrl)
			if test.setup != nil {
				test.setup(m)
			}

			authService := service.NewAuthService(m, testSecretKey)
			h := NewAuth(authService)

			request := httptest.NewRequest(test.method, "/api/user/login", strings.NewReader(test.data))
			request.Header.Set("content-type", test.contentType)
			w := httptest.NewRecorder()
			h.PostAuth(w, request)

			res := w.Result()
			defer res.Body.Close()
			assert.Equal(t, test.want.code, res.StatusCode)
			resBody, err := io.ReadAll(res.Body)
			require.NoError(t, err)

			if test.want.checkToken {
				var got model.APIResponse[model.TokenResponse]
				require.NoError(t, json.Unmarshal(resBody, &got))
				assert.NotEmpty(t, got.Data.Token)
				claims := authService.GetJWTResponse(request.Context(), got.Data.Token)
				assert.Equal(t, test.want.expectUserID, claims.UserID)
				assert.Equal(t, test.want.expectRole, claims.Role)
				assert.Equal(t, test.want.expectMusicianID, claims.MusicianID)
			} else {
				assert.Equal(t, test.want.response, string(resBody))
			}

			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, res.Header.Get("content-type"))
			}
		})
	}
}

func TestPatchChangePassword(t *testing.T) {
	type want struct {
		code        int
		response    string
		contentType string
	}
	tests := []struct {
		name        string
		want        want
		method      string
		contentType string
		userID      string
		data        string
		setup       func(m *mocks.MockUserRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				response:    "",
				contentType: "",
			},
			method:      http.MethodPatch,
			contentType: "application/json",
			userID:      "1",
			data:        `{"password":"new-password"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					ChangePassword(gomock.Any(), 1, testPasswordHash("new-password")).
					Return(nil)
			},
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPatch,
			contentType: "application/json",
			userID:      "abc",
			data:        `{"password":"new-password"}`,
		},
		{
			name: "negative test non positive id",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPatch,
			contentType: "application/json",
			userID:      "0",
			data:        `{"password":"new-password"}`,
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPatch,
			contentType: "application/json",
			userID:      "1",
			data:        "",
		},
		{
			name: "negative test empty password",
			want: want{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPatch,
			contentType: "application/json",
			userID:      "1",
			data:        `{"password":"   "}`,
		},
		{
			name: "negative test user not found",
			want: want{
				code:        http.StatusNotFound,
				response:    http.StatusText(http.StatusNotFound) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPatch,
			contentType: "application/json",
			userID:      "7",
			data:        `{"password":"new-password"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					ChangePassword(gomock.Any(), 7, testPasswordHash("new-password")).
					Return(repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
			method:      http.MethodPatch,
			contentType: "application/json",
			userID:      "1",
			data:        `{"password":"new-password"}`,
			setup: func(m *mocks.MockUserRepository) {
				m.EXPECT().
					ChangePassword(gomock.Any(), 1, testPasswordHash("new-password")).
					Return(errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			m := mocks.NewMockUserRepository(ctrl)
			if test.setup != nil {
				test.setup(m)
			}

			authService := service.NewAuthService(m, testSecretKey)
			h := NewAuth(authService)

			request := httptest.NewRequest(test.method, "/api/user/"+test.userID+"/password", strings.NewReader(test.data))
			request.Header.Set("content-type", test.contentType)
			if test.userID != "" {
				request = withChiURLParam(request, "id", test.userID)
			}
			w := httptest.NewRecorder()
			h.PatchChangePassword(w, request)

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
