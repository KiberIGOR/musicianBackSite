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

const (
	patchUserAdminJSON    = `{"login":"admin","role":"ADMIN"}`
	patchUserMusicianJSON = `{"login":"artist","role":"MUSICIAN","musician_id":5}`
	patchUserTrimmedJSON  = `{"login":"  admin  ","role":"ADMIN"}`
)

func newUsersHandler(t *testing.T, setup func(r *mocks.MockUserRepository)) *UsersHandler {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockUserRepository(ctrl)
	if setup != nil {
		setup(repo)
	}
	return NewUsersHandler(service.NewUserService(repo))
}

func testUser(id int, login, role string, musicianID int) model.UserResponse {
	return model.UserResponse{
		ID:         id,
		Login:      login,
		Role:       role,
		MusicianID: musicianID,
	}
}

func TestDeleteUser(t *testing.T) {
	type want struct {
		code        int
		response    string
		contentType string
	}
	tests := []struct {
		name   string
		want   want
		setID  bool
		userID string
		setup  func(r *mocks.MockUserRepository)
	}{
		{
			name:   "positive test",
			want:   want{code: http.StatusOK},
			setID:  true,
			userID: "1",
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().DeleteUser(gomock.Any(), 1).Return(nil)
			},
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "abc",
		},
		{
			name: "negative test non positive id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "0",
		},
		{
			name: "negative test negative id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "-1",
		},
		{
			name: "negative test missing id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
		},
		{
			name: "negative test user not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			setID:  true,
			userID: "7",
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().DeleteUser(gomock.Any(), 7).Return(repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().DeleteUser(gomock.Any(), 1).Return(errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newUsersHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodDelete, "/users/"+test.userID, nil)
			if test.setID {
				request = withChiURLParam(request, "id", test.userID)
			}
			rec := httptest.NewRecorder()
			h.DeleteUser(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			assert.Equal(t, test.want.response, body)
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetUsers(t *testing.T) {
	admin := testUser(1, "admin", "ADMIN", 0)
	musician := testUser(4, "artist", "MUSICIAN", 5)

	type want struct {
		code        int
		response    string
		contentType string
		checkList   bool
		users       []model.UserResponse
	}
	tests := []struct {
		name  string
		want  want
		setup func(r *mocks.MockUserRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				users:       []model.UserResponse{admin, musician},
			},
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					GetUsers(gomock.Any()).
					Return([]model.UserResponse{admin, musician}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				checkList:   true,
				users:       []model.UserResponse{},
			},
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					GetUsers(gomock.Any()).
					Return([]model.UserResponse{}, nil)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().GetUsers(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newUsersHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/users", nil)
			rec := httptest.NewRecorder()
			h.GetUsers(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.checkList {
				var got model.APIResponse[[]model.UserResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, test.want.users, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPatchUser(t *testing.T) {
	adminReq := testUser(0, "admin", "ADMIN", 0)
	admin := testUser(1, "admin", "ADMIN", 0)
	musicianReq := testUser(0, "artist", "MUSICIAN", 5)
	musician := testUser(4, "artist", "MUSICIAN", 5)

	type want struct {
		code        int
		response    string
		contentType string
		user        *model.UserResponse
	}
	tests := []struct {
		name   string
		want   want
		setID  bool
		userID string
		data   string
		setup  func(r *mocks.MockUserRepository)
	}{
		{
			name: "positive test admin",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				user:        &admin,
			},
			setID:  true,
			userID: "1",
			data:   patchUserAdminJSON,
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					PatchUser(gomock.Any(), 1, adminReq).
					Return(admin, nil)
			},
		},
		{
			name: "positive test musician",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				user:        &musician,
			},
			setID:  true,
			userID: "4",
			data:   patchUserMusicianJSON,
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					PatchUser(gomock.Any(), 4, musicianReq).
					Return(musician, nil)
			},
		},
		{
			name: "positive test trimmed login",
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				user:        &admin,
			},
			setID:  true,
			userID: "1",
			data:   patchUserTrimmedJSON,
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					PatchUser(gomock.Any(), 1, adminReq).
					Return(admin, nil)
			},
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "abc",
			data:   patchUserAdminJSON,
		},
		{
			name: "negative test non positive id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "0",
			data:   patchUserAdminJSON,
		},
		{
			name: "negative test missing id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: patchUserAdminJSON,
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
			data:   `{`,
		},
		{
			name: "negative test empty login",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
			data:   `{"login":"   ","role":"ADMIN"}`,
		},
		{
			name: "negative test invalid role",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
			data:   `{"login":"admin","role":"admin"}`,
		},
		{
			name: "negative test musician without id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
			data:   `{"login":"artist","role":"MUSICIAN"}`,
		},
		{
			name: "negative test user not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			setID:  true,
			userID: "7",
			data:   patchUserAdminJSON,
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					PatchUser(gomock.Any(), 7, adminReq).
					Return(model.UserResponse{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test login taken",
			want: want{
				code:        http.StatusConflict,
				response:    statusBody(http.StatusConflict),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
			data:   patchUserAdminJSON,
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					PatchUser(gomock.Any(), 1, adminReq).
					Return(model.UserResponse{}, repository.ErrConflict)
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			setID:  true,
			userID: "4",
			data:   patchUserMusicianJSON,
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					PatchUser(gomock.Any(), 4, musicianReq).
					Return(model.UserResponse{}, repository.ErrForeignKey)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:  true,
			userID: "1",
			data:   patchUserAdminJSON,
			setup: func(r *mocks.MockUserRepository) {
				r.EXPECT().
					PatchUser(gomock.Any(), 1, adminReq).
					Return(model.UserResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newUsersHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPatch, "/users/"+test.userID, strings.NewReader(test.data))
			if test.setID {
				request = withChiURLParam(request, "id", test.userID)
			}
			rec := httptest.NewRecorder()
			h.PatchUser(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.user != nil {
				var got model.APIResponse[model.UserResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.user, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}
