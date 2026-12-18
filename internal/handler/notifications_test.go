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

var notificationDate = time.Date(2026, 6, 1, 18, 0, 0, 0, time.UTC)

const notificationJSON = `{"title":"Release","new_message":"New album","new_date":"2026-06-01T18:00:00Z"}`

func notificationRequest() model.NotificationRequest {
	return model.NotificationRequest{
		Title:      "Release",
		NewMessage: "New album",
		NewDate:    notificationDate,
	}
}

func notificationResponse(id int) model.NotificationResponse {
	req := notificationRequest()
	return model.NotificationResponse{
		ID:         id,
		Title:      req.Title,
		NewMessage: req.NewMessage,
		NewDate:    req.NewDate,
	}
}

func newNotificationsHandler(t *testing.T, setup func(r *mocks.MockNotificationsRepository)) *NotificationsHandler {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockNotificationsRepository(ctrl)
	if setup != nil {
		setup(repo)
	}
	return NewNotificationsHandler(service.NewNotificationsService(repo))
}

func TestDeleteNotification(t *testing.T) {
	type want struct {
		code        int
		response    string
		contentType string
	}
	tests := []struct {
		name           string
		want           want
		setID          bool
		notificationID string
		setup          func(r *mocks.MockNotificationsRepository)
	}{
		{
			name:           "positive test",
			want:           want{code: http.StatusOK},
			setID:          true,
			notificationID: "3",
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().DeleteNotification(gomock.Any(), 3).Return(nil)
			},
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "abc",
		},
		{
			name: "negative test non positive id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "0",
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
			name: "negative test notification not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "3",
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().DeleteNotification(gomock.Any(), 3).Return(repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "3",
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().DeleteNotification(gomock.Any(), 3).Return(errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newNotificationsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodDelete, "/notifications/"+test.notificationID, nil)
			if test.setID {
				request = withChiURLParam(request, "id", test.notificationID)
			}
			rec := httptest.NewRecorder()
			h.DeleteNotification(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			assert.Equal(t, test.want.response, body)
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestGetNotifications(t *testing.T) {
	published := notificationResponse(1)
	draft := notificationResponse(2)

	type want struct {
		code          int
		response      string
		contentType   string
		checkList     bool
		notifications []model.NotificationResponse
	}
	tests := []struct {
		name  string
		want  want
		setup func(r *mocks.MockNotificationsRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:          http.StatusOK,
				contentType:   "application/json",
				checkList:     true,
				notifications: []model.NotificationResponse{published, draft},
			},
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().
					GetNotifications(gomock.Any()).
					Return([]model.NotificationResponse{published, draft}, nil)
			},
		},
		{
			name: "positive test empty list",
			want: want{
				code:          http.StatusOK,
				contentType:   "application/json",
				checkList:     true,
				notifications: []model.NotificationResponse{},
			},
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().
					GetNotifications(gomock.Any()).
					Return([]model.NotificationResponse{}, nil)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().GetNotifications(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newNotificationsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/notifications", nil)
			rec := httptest.NewRecorder()
			h.GetNotifications(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.checkList {
				var got model.APIResponse[[]model.NotificationResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, test.want.notifications, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPostNotification(t *testing.T) {
	created := notificationResponse(11)

	type want struct {
		code         int
		response     string
		contentType  string
		notification *model.NotificationResponse
	}
	tests := []struct {
		name  string
		want  want
		data  string
		setup func(r *mocks.MockNotificationsRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:         http.StatusCreated,
				contentType:  "application/json",
				notification: &created,
			},
			data: notificationJSON,
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().
					CreateNotification(gomock.Any(), notificationRequest()).
					Return(created, nil)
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
			name: "negative test empty title",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: `{"title":"","new_message":"New album","new_date":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test empty message",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: `{"title":"Release","new_message":"","new_date":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test zero date",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: `{"title":"Release","new_message":"New album"}`,
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			data: notificationJSON,
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().
					CreateNotification(gomock.Any(), notificationRequest()).
					Return(model.NotificationResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newNotificationsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPost, "/notifications", strings.NewReader(test.data))
			rec := httptest.NewRecorder()
			h.PostNotification(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.notification != nil {
				var got model.APIResponse[model.NotificationResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.notification, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestPatchNotification(t *testing.T) {
	updated := notificationResponse(3)

	type want struct {
		code         int
		response     string
		contentType  string
		notification *model.NotificationResponse
	}
	tests := []struct {
		name           string
		want           want
		setID          bool
		notificationID string
		data           string
		setup          func(r *mocks.MockNotificationsRepository)
	}{
		{
			name: "positive test",
			want: want{
				code:         http.StatusOK,
				contentType:  "application/json",
				notification: &updated,
			},
			setID:          true,
			notificationID: "3",
			data:           notificationJSON,
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().
					PatchNotification(gomock.Any(), 3, notificationRequest()).
					Return(updated, nil)
			},
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "-1",
			data:           notificationJSON,
		},
		{
			name: "negative test missing id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			data: notificationJSON,
		},
		{
			name: "negative test no body",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "3",
		},
		{
			name: "negative test invalid json",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "3",
			data:           `{`,
		},
		{
			name: "negative test invalid notification",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "3",
			data:           `{"title":"","new_message":"New album","new_date":"2026-06-01T18:00:00Z"}`,
		},
		{
			name: "negative test notification not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "3",
			data:           notificationJSON,
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().
					PatchNotification(gomock.Any(), 3, notificationRequest()).
					Return(model.NotificationResponse{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:          true,
			notificationID: "3",
			data:           notificationJSON,
			setup: func(r *mocks.MockNotificationsRepository) {
				r.EXPECT().
					PatchNotification(gomock.Any(), 3, notificationRequest()).
					Return(model.NotificationResponse{}, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newNotificationsHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodPatch, "/notifications/"+test.notificationID, strings.NewReader(test.data))
			if test.setID {
				request = withChiURLParam(request, "id", test.notificationID)
			}
			rec := httptest.NewRecorder()
			h.PatchNotification(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.notification != nil {
				var got model.APIResponse[model.NotificationResponse]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.notification, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}
