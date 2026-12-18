package workers

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var claimLockedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func pendingAudio() model.PandingAudioResponce {
	return model.PandingAudioResponce{
		ID:            7,
		MusicianID:    9,
		OriginalS3Key: "audio/original.wav",
		SongLimiting:  1,
	}
}

func silentWAV(samples int) []byte {
	dataLen := samples * 2
	buf := make([]byte, 44+dataLen)
	copy(buf[0:], []byte("RIFF"))
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+dataLen))
	copy(buf[8:], []byte("WAVEfmt "))
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1)
	binary.LittleEndian.PutUint16(buf[22:], 1)
	binary.LittleEndian.PutUint32(buf[24:], 8000)
	binary.LittleEndian.PutUint32(buf[28:], 16000)
	binary.LittleEndian.PutUint16(buf[32:], 2)
	binary.LittleEndian.PutUint16(buf[34:], 16)
	copy(buf[36:], []byte("data"))
	binary.LittleEndian.PutUint32(buf[40:], uint32(dataLen))
	return buf
}

func encodeAudio(t *testing.T, wav []byte, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-v", "error", "-i", "pipe:0"}, args...)...)
	cmd.Stdin = bytes.NewReader(wav)
	out, err := cmd.Output()
	require.NoError(t, err)
	return out
}

type audioEventSpy struct {
	ids []int
}

func (s *audioEventSpy) Publish(id int) {
	s.ids = append(s.ids, id)
}

type errReadCloser struct{ err error }

func (r errReadCloser) Read([]byte) (int, error) { return 0, r.err }
func (r errReadCloser) Close() error             { return nil }

func TestRunWorker2(t *testing.T) {
	t.Run("stops before the first tick", func(t *testing.T) {
		files, storage := newFilesDeps(t, nil)
		stop, cancel := context.WithCancel(context.Background())
		cancel()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		RunWorker2(stop, context.Background(), files, storage, nil, ticker)
	})

	t.Run("processes a tick and stops", func(t *testing.T) {
		started := make(chan struct{})
		files, storage := newFilesDeps(t, func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
			f.EXPECT().GetPendingAudios(gomock.Any()).DoAndReturn(
				func(context.Context) ([]model.PandingAudioResponce, error) {
					select {
					case <-started:
					default:
						close(started)
					}
					return nil, errors.New("db down")
				},
			).AnyTimes()
		})
		stop, cancel := context.WithCancel(context.Background())
		defer cancel()
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		done := make(chan struct{})
		go func() {
			RunWorker2(stop, context.Background(), files, storage, nil, ticker)
			close(done)
		}()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("worker2 did not take audios")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("worker2 did not stop")
		}
	})
}

func TestProcess2(t *testing.T) {
	tests := []struct {
		name  string
		ctx   func() context.Context
		setup func(f *mocks.MockFilesRepository)
	}{
		{
			name: "list failed",
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetPendingAudios(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
		{
			name: "empty list",
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetPendingAudios(gomock.Any()).Return([]model.PandingAudioResponce{}, nil)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, storage := newFilesDeps(t, func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				test.setup(f)
			})
			ctx := context.Background()
			if test.ctx != nil {
				ctx = test.ctx()
			}
			process2(ctx, files, storage, nil)
		})
	}
}

func TestProcess2KeepsTwoAudioWorkers(t *testing.T) {
	const filesCount = 4
	audios := make([]model.PandingAudioResponce, filesCount)
	for i := range audios {
		audios[i].ID = i + 1
	}
	entered := make(chan struct{}, filesCount)
	release := make(chan struct{})
	var (
		mu                     sync.Mutex
		inflight, max, claimed int
	)

	files, storage := newFilesDeps(t, func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
		f.EXPECT().GetPendingAudios(gomock.Any()).Return(audios, nil)
		f.EXPECT().ChangeAudioProcessing(gomock.Any(), gomock.Any()).DoAndReturn(
			func(context.Context, int) (time.Time, error) {
				mu.Lock()
				inflight++
				if inflight > max {
					max = inflight
				}
				claimed++
				mu.Unlock()
				entered <- struct{}{}
				<-release
				mu.Lock()
				inflight--
				mu.Unlock()
				return time.Time{}, errors.New("stop before storage")
			},
		).Times(filesCount)
	})

	done := make(chan struct{})
	go func() {
		process2(context.Background(), files, storage, nil)
		close(done)
	}()
	for i := 0; i < audioProcessWorkers; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("audio worker did not start")
		}
	}
	select {
	case <-entered:
		t.Fatal("more than two audios were claimed at once")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("process2 did not finish")
	}
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, audioProcessWorkers, max)
	assert.Equal(t, filesCount, claimed)
}

func TestProcess2StopsQueueWhenContextCancelled(t *testing.T) {
	const filesCount = 6
	audios := make([]model.PandingAudioResponce, filesCount)
	for i := range audios {
		audios[i].ID = i + 1
	}
	entered := make(chan struct{}, filesCount)
	release := make(chan struct{})
	var (
		mu      sync.Mutex
		claimed int
	)

	files, storage := newFilesDeps(t, func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
		f.EXPECT().GetPendingAudios(gomock.Any()).Return(audios, nil)
		f.EXPECT().ChangeAudioProcessing(gomock.Any(), gomock.Any()).DoAndReturn(
			func(context.Context, int) (time.Time, error) {
				mu.Lock()
				claimed++
				mu.Unlock()
				entered <- struct{}{}
				<-release
				return time.Time{}, errors.New("stop before storage")
			},
		).Times(audioProcessWorkers)
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		process2(ctx, files, storage, nil)
		close(done)
	}()
	for i := 0; i < audioProcessWorkers; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("audio worker did not start")
		}
	}
	cancel()
	time.Sleep(50 * time.Millisecond)
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("process2 hung after cancel")
	}
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, audioProcessWorkers, claimed)
}

func TestProcessPendingAudio(t *testing.T) {
	wav := silentWAV(800)
	mp3 := encodeAudio(t, wav, "-f", "mp3", "pipe:1")
	aac := encodeAudio(t, wav, "-c:a", "aac", "-f", "adts", "pipe:1")

	tests := []struct {
		name    string
		cancel  bool
		audio   model.PandingAudioResponce
		events  *audioEventSpy
		wantIDs []int
		setup   func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name:   "cancelled before claim",
			cancel: true,
			audio:  pendingAudio(),
		},
		{
			name:  "claim failed",
			audio: pendingAudio(),
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().ChangeAudioProcessing(gomock.Any(), 7).Return(time.Time{}, errors.New("db down"))
			},
		},
		{
			name:    "storage get failed",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(nil, errors.New("s3 down"))
				expectFailed(f, "audio processing failed", nil)
				expectOriginalCleared(f, s, nil, nil)
			},
		},
		{
			name:    "read failed",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(errReadCloser{err: errors.New("read failed")}, nil)
				expectFailed(f, "audio processing failed", errors.New("db down"))
			},
		},
		{
			name:    "processing timed out",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(nil, context.DeadlineExceeded)
				expectFailed(f, "audio processing timed out", nil)
				s.EXPECT().Delete(gomock.Any(), "audio/original.wav").Return(errors.New("s3 down"))
			},
		},
		{
			name:    "probe failed",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader([]byte("not audio"))), nil)
				expectFailed(f, "audio processing failed", nil)
				expectOriginalCleared(f, s, nil, errors.New("db down"))
			},
		},
		{
			name:    "unsupported codec",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader(aac)), nil)
				expectFailed(f, "unsupported audio type", nil)
				expectOriginalCleared(f, s, nil, nil)
			},
		},
		{
			name:    "empty original is not deleted",
			audio:   model.PandingAudioResponce{ID: 7, MusicianID: 9, SongLimiting: 1},
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "").Return(nil, errors.New("s3 down"))
				expectFailed(f, "audio processing failed", nil)
			},
		},
		{
			name:    "wav becomes ready",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectTranscoded(f, s, wav, new(string))
			},
		},
		{
			name:    "mp3 is copied",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectTranscoded(f, s, mp3, new(string))
			},
		},
		{
			name:    "upload failed",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader(wav)), nil)
				s.EXPECT().Upload(gomock.Any(), gomock.Any(), "audio/mpeg", gomock.Any(), gomock.Any()).Return(errors.New("s3 down"))
				expectFailed(f, "audio processing failed", nil)
				expectOriginalCleared(f, s, nil, nil)
			},
		},
		{
			name:    "ready committed despite client error",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				key := new(string)
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader(wav)), nil)
				expectUpload(s, key, nil)
				f.EXPECT().ChangeAudioReady(gomock.Any(), 7, gomock.Any(), claimLockedAt).Return(errors.New("conn reset"))
				f.EXPECT().GetAudioFileState(gomock.Any(), 7).DoAndReturn(
					func(context.Context, int) (string, string, error) {
						return "Ready", *key, nil
					},
				)
				expectOriginalCleared(f, s, nil, nil)
			},
		},
		{
			name:    "ready state cannot be read",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader(wav)), nil)
				s.EXPECT().Upload(gomock.Any(), gomock.Any(), "audio/mpeg", gomock.Any(), gomock.Any()).Return(nil)
				f.EXPECT().ChangeAudioReady(gomock.Any(), 7, gomock.Any(), claimLockedAt).Return(errors.New("conn reset"))
				f.EXPECT().GetAudioFileState(gomock.Any(), 7).Return("", "", errors.New("conn reset"))
			},
		},
		{
			name:    "lock lost removes the uploaded object",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader(wav)), nil)
				s.EXPECT().Upload(gomock.Any(), gomock.Any(), "audio/mpeg", gomock.Any(), gomock.Any()).Return(nil)
				f.EXPECT().ChangeAudioReady(gomock.Any(), 7, gomock.Any(), claimLockedAt).Return(repository.ErrAudioLockLost)
				f.EXPECT().GetAudioFileState(gomock.Any(), 7).Return("", "", repository.ErrNotFound)
				s.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)
			},
		},
		{
			name:    "uncommitted upload is marked failed",
			audio:   pendingAudio(),
			events:  &audioEventSpy{},
			wantIDs: []int{7, 7},
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectClaim(f)
				s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader(wav)), nil)
				s.EXPECT().Upload(gomock.Any(), gomock.Any(), "audio/mpeg", gomock.Any(), gomock.Any()).Return(nil)
				f.EXPECT().ChangeAudioReady(gomock.Any(), 7, gomock.Any(), claimLockedAt).Return(errors.New("conn reset"))
				f.EXPECT().GetAudioFileState(gomock.Any(), 7).Return("Processing", "audio/ready/9/other.mp3", nil)
				s.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(errors.New("s3 down"))
				expectFailed(f, "audio processing failed", nil)
				expectOriginalCleared(f, s, nil, nil)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, storage := newFilesDeps(t, test.setup)
			ctx := context.Background()
			if test.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			var events AudioEvents
			if test.events != nil {
				events = test.events
			}
			processPendingAudio(ctx, files, storage, events, test.audio)
			if test.events != nil {
				assert.Equal(t, test.wantIDs, test.events.ids)
			}
		})
	}
}

func expectClaim(f *mocks.MockFilesRepository) {
	f.EXPECT().ChangeAudioProcessing(gomock.Any(), 7).Return(claimLockedAt, nil)
}

func expectFailed(f *mocks.MockFilesRepository, message string, err error) {
	f.EXPECT().ChangeAudioFailed(gomock.Any(), 7, message, claimLockedAt).Return(err)
}

func expectOriginalCleared(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage, deleteErr, clearErr error) {
	s.EXPECT().Delete(gomock.Any(), "audio/original.wav").Return(deleteErr)
	if deleteErr == nil {
		f.EXPECT().ClearOriginalAudio(gomock.Any(), 7, "audio/original.wav").Return(clearErr)
	}
}

func expectUpload(s *mocks.MockObjectStorage, key *string, err error) {
	s.EXPECT().Upload(gomock.Any(), gomock.Any(), "audio/mpeg", gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, uploaded, _ string, _ io.Reader, size int64) error {
			if !strings.HasPrefix(uploaded, "audio/ready/9/") || !strings.HasSuffix(uploaded, ".mp3") || size <= 0 {
				return errors.New("unexpected upload " + uploaded)
			}
			*key = uploaded
			return err
		},
	)
}

func expectTranscoded(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage, body []byte, key *string) {
	expectClaim(f)
	s.EXPECT().Get(gomock.Any(), "audio/original.wav").Return(io.NopCloser(bytes.NewReader(body)), nil)
	expectUpload(s, key, nil)
	f.EXPECT().ChangeAudioReady(gomock.Any(), 7, gomock.Any(), claimLockedAt).DoAndReturn(
		func(_ context.Context, _ int, url string, _ time.Time) error {
			if url != *key {
				return errors.New("unexpected ready key " + url)
			}
			return nil
		},
	)
	expectOriginalCleared(f, s, nil, nil)
}

func TestFFmpegArgs(t *testing.T) {
	pcm := []string{"-i", "in", "-map", "0:a:0", "-vn", "-c:a", "libmp3lame", "-b:a", "192k", "-y", "out"}
	tests := []struct {
		name    string
		codec   string
		limit   int
		want    []string
		wantErr bool
	}{
		{name: "mp3 copy", codec: "mp3", want: []string{"-i", "in", "-map", "0:a:0", "-vn", "-c:a", "copy", "-y", "out"}},
		{name: "mp3 limited", codec: "mp3", limit: 30, want: []string{"-i", "in", "-t", "30", "-map", "0:a:0", "-vn", "-c:a", "copy", "-y", "out"}},
		{name: "pcm 16", codec: "pcm_s16le", want: pcm},
		{name: "pcm 24", codec: "pcm_s24le", want: pcm},
		{name: "pcm 32", codec: "pcm_s32le", want: pcm},
		{name: "pcm u8", codec: "pcm_u8", want: pcm},
		{name: "pcm f32", codec: "pcm_f32le", want: pcm},
		{name: "pcm f64", codec: "pcm_f64le", want: pcm},
		{name: "unsupported", codec: "aac", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ffmpegArgs("in", "out", test.codec, test.limit)
			if test.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestAudioFailedMessage(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "deadline", err: context.DeadlineExceeded, want: "audio processing timed out"},
		{name: "wrapped deadline", err: errors.Join(errors.New("ffmpeg"), context.DeadlineExceeded), want: "audio processing timed out"},
		{name: "other", err: errors.New("boom"), want: "audio processing failed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, audioFailedMessage(test.err))
		})
	}
}

func TestMakeFileName(t *testing.T) {
	name, err := makeFileName()
	require.NoError(t, err)
	assert.Len(t, name, 32)
}

func TestPublishAudioEvent(t *testing.T) {
	publishAudioEvent(nil, 7)
	spy := &audioEventSpy{}
	publishAudioEvent(spy, 7)
	assert.Equal(t, []int{7}, spy.ids)
}

func TestDeleteOriginalAudio(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		setup func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{name: "empty key"},
		{
			name: "delete failed",
			key:  "audio/original.wav",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().Delete(gomock.Any(), "audio/original.wav").Return(errors.New("s3 down"))
			},
		},
		{
			name: "clear failed",
			key:  "audio/original.wav",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().Delete(gomock.Any(), "audio/original.wav").Return(nil)
				f.EXPECT().ClearOriginalAudio(gomock.Any(), 7, "audio/original.wav").Return(errors.New("db down"))
			},
		},
		{
			name: "cleared",
			key:  "audio/original.wav",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				expectOriginalCleared(f, s, nil, nil)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, storage := newFilesDeps(t, test.setup)
			deleteOriginalAudio(context.Background(), files, storage, 7, test.key)
		})
	}
}

func TestConfirmReadyUpload(t *testing.T) {
	const key = "audio/ready/1/file.mp3"
	tests := []struct {
		name      string
		audioID   int
		setup     func(f *mocks.MockFilesRepository)
		committed bool
		absent    bool
	}{
		{
			name:    "committed",
			audioID: 1,
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetAudioFileState(gomock.Any(), 1).Return("Ready", key, nil)
			},
			committed: true,
		},
		{
			name:    "not written",
			audioID: 1,
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetAudioFileState(gomock.Any(), 1).Return("Processing", "audio/ready/1/other.mp3", nil)
			},
			absent: true,
		},
		{
			name:    "other key",
			audioID: 1,
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetAudioFileState(gomock.Any(), 1).Return("Ready", "audio/ready/1/other.mp3", nil)
			},
			absent: true,
		},
		{
			name:    "key kept after ready",
			audioID: 1,
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetAudioFileState(gomock.Any(), 1).Return("Deleted", key, nil)
			},
		},
		{
			name:    "row missing",
			audioID: 1,
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetAudioFileState(gomock.Any(), 1).Return("", "", repository.ErrNotFound)
			},
			absent: true,
		},
		{
			name:    "read failed",
			audioID: 1,
			setup: func(f *mocks.MockFilesRepository) {
				f.EXPECT().GetAudioFileState(gomock.Any(), 1).Return("", "", errors.New("conn reset"))
			},
		},
		{
			name:    "invalid id",
			audioID: 0,
			absent:  true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, _ := newFilesDeps(t, func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				if test.setup != nil {
					test.setup(f)
				}
			})
			committed, absent := confirmReadyUpload(context.Background(), files, test.audioID, key)
			assert.Equal(t, test.committed, committed)
			assert.Equal(t, test.absent, absent)
		})
	}
}
