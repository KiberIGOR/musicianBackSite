package workers

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
)

type pendingAudioFake struct {
	filesServiceStub
	audios  []model.PandingAudioResponce
	entered chan struct{}
	release chan struct{}

	mu       sync.Mutex
	inflight int
	max      int
	claimed  int
}

func (f *pendingAudioFake) GetPandingAudios(context.Context) ([]model.PandingAudioResponce, error) {
	return f.audios, nil
}

func (f *pendingAudioFake) ChangeAudioProcessing(context.Context, int) (time.Time, error) {
	f.mu.Lock()
	f.inflight++
	if f.inflight > f.max {
		f.max = f.inflight
	}
	f.claimed++
	f.mu.Unlock()

	f.entered <- struct{}{}
	<-f.release

	f.mu.Lock()
	f.inflight--
	f.mu.Unlock()
	return time.Time{}, errors.New("stop before storage")
}

func (f *pendingAudioFake) stats() (max, claimed int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.max, f.claimed
}

func TestProcess2KeepsTwoAudioWorkers(t *testing.T) {
	const files = 4
	fake := &pendingAudioFake{
		audios:  make([]model.PandingAudioResponce, files),
		entered: make(chan struct{}, files),
		release: make(chan struct{}),
	}
	for i := range fake.audios {
		fake.audios[i].ID = i + 1
	}

	done := make(chan struct{})
	go func() {
		process2(context.Background(), fake, nil, nil)
		close(done)
	}()

	for i := 0; i < audioProcessWorkers; i++ {
		select {
		case <-fake.entered:
		case <-time.After(2 * time.Second):
			t.Fatal("audio worker did not start")
		}
	}
	select {
	case <-fake.entered:
		t.Fatal("more than two audios were claimed at once")
	case <-time.After(50 * time.Millisecond):
	}

	close(fake.release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("process2 did not finish")
	}

	max, claimed := fake.stats()
	if max != audioProcessWorkers {
		t.Fatalf("max in-flight claims = %d, want %d", max, audioProcessWorkers)
	}
	if claimed != files {
		t.Fatalf("claimed %d audios, want %d", claimed, files)
	}
}

func TestProcess2StopsQueueWhenContextCancelled(t *testing.T) {
	const files = 6
	fake := &pendingAudioFake{
		audios:  make([]model.PandingAudioResponce, files),
		entered: make(chan struct{}, files),
		release: make(chan struct{}),
	}
	for i := range fake.audios {
		fake.audios[i].ID = i + 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		process2(ctx, fake, nil, nil)
		close(done)
	}()

	for i := 0; i < audioProcessWorkers; i++ {
		select {
		case <-fake.entered:
		case <-time.After(2 * time.Second):
			t.Fatal("audio worker did not start")
		}
	}
	cancel()
	// Воркеры ещё стоят в claim, поэтому отправитель может выйти только по ctx.Done().
	time.Sleep(50 * time.Millisecond)
	close(fake.release)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("process2 hung after cancel")
	}

	_, claimed := fake.stats()
	if claimed != audioProcessWorkers {
		t.Fatalf("claimed %d audios after cancel, want %d", claimed, audioProcessWorkers)
	}
}

type filesServiceStub struct{}

func (filesServiceStub) GetPandingAudios(context.Context) ([]model.PandingAudioResponce, error) {
	panic("unexpected GetPandingAudios")
}

func (filesServiceStub) ChangeAudioProcessing(context.Context, int) (time.Time, error) {
	panic("unexpected ChangeAudioProcessing")
}

func (filesServiceStub) ChangeAudioReady(context.Context, int, string, time.Time) error {
	panic("unexpected ChangeAudioReady")
}

func (filesServiceStub) GetAudioFileState(context.Context, int) (string, string, error) {
	panic("unexpected GetAudioFileState")
}

func (filesServiceStub) ChangeAudioFailed(context.Context, int, string, time.Time) error {
	panic("unexpected ChangeAudioFailed")
}

func (filesServiceStub) ChangeAudioDeleting(context.Context, int) error {
	panic("unexpected ChangeAudioDeleting")
}

func (filesServiceStub) ChangeAudioDelete(context.Context, int) error {
	panic("unexpected ChangeAudioDelete")
}

func (filesServiceStub) RestoreAudioReady(context.Context, int) error {
	panic("unexpected RestoreAudioReady")
}

func (filesServiceStub) GetAudiosToDelete(context.Context) ([]model.AudioDeleteResponce, error) {
	panic("unexpected GetAudiosToDelete")
}

func (filesServiceStub) GetOriginalsToDelete(context.Context) ([]model.AudioDeleteResponce, error) {
	panic("unexpected GetOriginalsToDelete")
}

func (filesServiceStub) ClearOriginalAudio(context.Context, int, string) error {
	panic("unexpected ClearOriginalAudio")
}

func (filesServiceStub) GetImagesToDelete(context.Context) ([]model.ImageDeleteResponce, error) {
	panic("unexpected GetImagesToDelete")
}

func (filesServiceStub) ChangeImageDeleting(context.Context, int) error {
	panic("unexpected ChangeImageDeleting")
}

func (filesServiceStub) ChangeImageDelete(context.Context, int) error {
	panic("unexpected ChangeImageDelete")
}

func (filesServiceStub) RestoreImagePending(context.Context, int) error {
	panic("unexpected RestoreImagePending")
}

type audioStateFake struct {
	filesServiceStub
	status string
	key    string
	err    error
}

func (f audioStateFake) GetAudioFileState(context.Context, int) (string, string, error) {
	return f.status, f.key, f.err
}

func TestConfirmReadyUpload(t *testing.T) {
	const key = "audio/ready/1/file.mp3"
	tests := []struct {
		name      string
		status    string
		storedKey string
		err       error
		committed bool
		absent    bool
	}{
		{name: "committed", status: "Ready", storedKey: key, committed: true},
		{name: "not written", status: "Processing", absent: true},
		{name: "other key", status: "Ready", storedKey: "audio/ready/1/other.mp3", absent: true},
		{name: "key kept after ready", status: "Deleted", storedKey: key},
		{name: "row missing", err: service.ErrAudioNotFound, absent: true},
		{name: "read failed", err: errors.New("conn reset")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			committed, absent := confirmReadyUpload(context.Background(), audioStateFake{
				status: tt.status,
				key:    tt.storedKey,
				err:    tt.err,
			}, 1, key)
			if committed != tt.committed || absent != tt.absent {
				t.Fatalf("committed=%v absent=%v, want committed=%v absent=%v", committed, absent, tt.committed, tt.absent)
			}
		})
	}
}
