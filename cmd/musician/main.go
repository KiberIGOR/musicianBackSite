package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"log"

	"github.com/KiberIGOR/musicianBackSite/internal/audionotify"
	"github.com/KiberIGOR/musicianBackSite/internal/auth"
	"github.com/KiberIGOR/musicianBackSite/internal/compress"
	"github.com/KiberIGOR/musicianBackSite/internal/config"
	"github.com/KiberIGOR/musicianBackSite/internal/handler"
	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/KiberIGOR/musicianBackSite/internal/storage"
	"github.com/KiberIGOR/musicianBackSite/internal/workers"
	"github.com/KiberIGOR/musicianBackSite/migrations"
	"github.com/go-chi/chi/v5"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"
	"golang.org/x/crypto/acme/autocert"
	// _ "net/http/pprof" // подключаем пакет pprof
)

var (
	buildVersion string
	buildDate    string
)

func buildLabel(value string) string {
	if value == "" {
		return "N/A"
	}
	return value
}

// stub
type nilPinger struct{}

func (nilPinger) Ping(ctx context.Context) error {
	return errors.New("database is not configured")
}

func main() {
	fmt.Println("Build version:", buildLabel(buildVersion))
	fmt.Println("Build date:", buildLabel(buildDate))

	cfg := config.Parse()

	if err := logger.Initialize("info"); err != nil {
		log.Fatal(err)
	}
	initCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := runMigrations(cfg.DataBaseDSN); err != nil {
		log.Fatal("migrate: ", err)
	}

	pool, err := newPool(initCtx, cfg.DataBaseDSN)
	if err != nil {
		log.Fatal("pool: ", err)
	}
	defer pool.Close()

	userRepo := repository.NewUserRepo(pool)
	authService := service.NewAuthService(userRepo, cfg.SecretKey)
	ah := handler.NewAuth(authService)

	userService := service.NewUserService(userRepo)
	uh := handler.NewUsersHandler(userService)

	musicianRepo := repository.NewMusicianRepo(pool)
	musicianService := service.NewMusicianService(musicianRepo)
	mh := handler.NewMusicianHandler(musicianService)

	auth.Initialize(authService, musicianService, cfg.AdminPassword)

	songsRepo := repository.NewSongsRepo(pool)
	songsService := service.NewSongsService(songsRepo)
	sh := handler.NewSongsHandler(songsService, musicianService)

	videosRepo := repository.NewVideosRepo(pool)
	videosService := service.NewVideosService(videosRepo)
	vh := handler.NewVideosHandler(videosService, musicianService)

	concertsRepo := repository.NewConcertsRepo(pool)
	concertsService := service.NewConcertsService(concertsRepo)
	ch := handler.NewConcertsHandler(concertsService, musicianService)

	notificationsRepo := repository.NewNotificationsRepo(pool)
	notificationsService := service.NewNotificationsService(notificationsRepo)
	nh := handler.NewNotificationsHandler(notificationsService)
	s3storage, err := storage.NewS3(
		initCtx,
		cfg.S3Endpoint,
		cfg.S3Region,
		cfg.S3Bucket,
		cfg.S3AccessKey,
		cfg.S3SecretKey,
	)
	if err != nil {
		log.Fatal("s3: ", err)
	}
	systemRepo := repository.NewSystemRepo(pool)
	systemService := service.NewSystemService(systemRepo)
	sysh := handler.NewSystemHandler(systemService)

	filesRepo := repository.NewFilesRepo(pool)
	filesService := service.NewFilesService(filesRepo)
	audioEvents := audionotify.New()
	fh := handler.NewFilesHandler(filesService, s3storage, audioEvents)

	r := chi.NewRouter()
	r.Use(logger.RequestLogger)
	r.Use(compress.GzipMiddleware)

	r.Post("/api/v1/user/login", ah.PostAuth)

	r.Get("/api/v1/musician/{slug}", mh.GetMusician)
	r.Get("/api/v1/musician/{slug}/songs", sh.GetSongs)
	r.Get("/api/v1/musician/{slug}/song/{id}", sh.GetSong)
	r.Get("/api/v1/musician/{slug}/videos", vh.GetVideos)
	r.Get("/api/v1/musician/{slug}/concerts", ch.GetConcerts)
	r.Group(func(r chi.Router) {
		r.Use(auth.AuthUserMiddleware)

		r.Patch("/api/v1/musician/{slug}", mh.PatchMusician)
		r.Get("/api/v1/musician/{slug}/songs/all", sh.GetAllSongs)
		r.Post("/api/v1/musician/{slug}/songs", sh.PostSong)
		r.Patch("/api/v1/musician/{slug}/songs/{id}", sh.PatchSong)
		r.Delete("/api/v1/musician/{slug}/songs/{id}", sh.DeleteSong)
		r.Get("/api/v1/musician/{slug}/videos/all", vh.GetAllVideos)
		r.Post("/api/v1/musician/{slug}/videos", vh.PostVideo)
		r.Patch("/api/v1/musician/{slug}/videos/{id}", vh.PatchVideo)
		r.Delete("/api/v1/musician/{slug}/videos/{id}", vh.DeleteVideo)
		r.Get("/api/v1/musician/{slug}/concerts/all", ch.GetAllConcerts)
		r.Post("/api/v1/musician/{slug}/concerts", ch.PostConcert)
		r.Patch("/api/v1/musician/{slug}/concerts/{id}", ch.PatchConcert)
		r.Delete("/api/v1/musician/{slug}/concerts/{id}", ch.DeleteConcert)

		r.Get("/api/v1/musician/{slug}/balance", mh.GetMusicianBalance)
		r.Get("/api/v1/musician/{slug}/notifications", nh.GetNotifications)

		r.Post("/api/v1/musician/{slug}/uploadaudio", fh.UploadAudio)
		r.Get("/api/v1/musician/{slug}/audio/{id}/events", fh.AudioStatusSSEEvents)
		r.Post("/api/v1/musician/{slug}/uploadimage", fh.UploadImage)
	})
	r.Group(func(r chi.Router) {
		r.Use(auth.AuthAdminMiddleware)
		r.Get("/api/v1/musicians", mh.GetMusicians)
		r.Get("/api/v1/users", uh.GetUsers)
		r.Post("/api/v1/musician", mh.PostMusician)
		r.Post("/api/v1/user", ah.PostRegisterUser)
		r.Delete("/api/v1/musician/{slug}", mh.DeleteMusician)
		r.Delete("/api/v1/user/{id}", uh.DeleteUser)

		r.Patch("/api/v1/admin/musician/{slug}", mh.PatchAdminMusician)
		r.Patch("/api/v1/user/{id}", uh.PatchUser)
		r.Patch("/api/v1/user/{id}/password", ah.PatchChangePassword)

		r.Post("/api/v1/notification", nh.PostNotification)
		r.Patch("/api/v1/notification/{id}", nh.PatchNotification)
		r.Delete("/api/v1/notification/{id}", nh.DeleteNotification)
		r.Post("/api/v1/musician/{slug}/balance", mh.PostIncreaseBalance)
		r.Get("/api/v1/musician/debtors", mh.GetDebtors)
		r.Get("/api/v1/statistics", sysh.GetStatstics)
	})

	//workers
	workerGroup := workers.NewGroup()
	defer workerGroup.Cancel()

	// Списание месячной платы: сразу при старте и затем каждый час,
	// чтобы оборванный проход продолжился, не дожидаясь следующего месяца.
	billingTicker := time.NewTicker(time.Hour)
	defer billingTicker.Stop()
	workerGroup.Go(func(stopCtx, workCtx context.Context) {
		workers.RunWorker1(stopCtx, workCtx, musicianService, billingTicker.C)
	})

	ticker2 := time.NewTicker(5 * time.Second)
	defer ticker2.Stop()
	workerGroup.Go(func(stopCtx, workCtx context.Context) {
		workers.RunWorker2(stopCtx, workCtx, filesService, s3storage, audioEvents, ticker2)
	})
	
	workerGroup.Go(func(stopCtx, workCtx context.Context) {
		workers.RunWorker3(stopCtx, workCtx, filesService, s3storage)
	})

	workerGroup.Go(func(stopCtx, workCtx context.Context) {
		workers.RunWorker4(stopCtx, workCtx, filesService, s3storage)
	})

	// go func() {
	// 	log.Println("pprof listening on :6060")
	// 	if err := http.ListenAndServe(":6060", nil); err != nil {
	// 		log.Print("pprof: ", err)
	// 	}
	// }()

	srv, err := newHTTPServer(cfg, r)
	if err != nil {
		log.Fatal(err)
	}

	go func() {
		var listenErr error
		if cfg.EnableHTTPS {
			listenErr = srv.ListenAndServeTLS("", "")
		} else {
			listenErr = srv.ListenAndServe()
		}
		if listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
			log.Fatal(listenErr)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-quit

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = srv.Shutdown(shutdownCtx); err != nil {
		logger.Log.Error("server shutdown", zap.Error(err))
	}
	// Воркеры дописывают статусы и удаляют файлы. Пул закроется в defer после их выхода.
	workerGroup.Shutdown(workers.ShutdownGrace)
}

func newHTTPServer(cfg *config.Config, handler http.Handler) (*http.Server, error) {
	// Чтение и запись покрывают загрузку аудио: хендлер ограничен двумя минутами,
	// дедлайн считается с начала запроса. SSE снимает оба дедлайна на время потока.
	srv := &http.Server{
		Addr:              cfg.Address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2*time.Minute + 15*time.Second,
		WriteTimeout:      2*time.Minute + 15*time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	if !cfg.EnableHTTPS {
		return srv, nil
	}

	host, err := tlsHost(cfg.TLSDomain)
	if err != nil {
		return nil, fmt.Errorf("https: %w", err)
	}

	manager := &autocert.Manager{
		Cache:      autocert.DirCache("cache-dir"),
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(host),
	}
	srv.TLSConfig = manager.TLSConfig()
	return srv, nil
}

func tlsHost(domain string) (string, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return "", errors.New("public domain is required when HTTPS is enabled")
	}
	if strings.Contains(domain, "://") || strings.ContainsAny(domain, "/?#") {
		return "", fmt.Errorf("public domain %q must be a hostname, not a URL", domain)
	}
	if _, _, err := net.SplitHostPort(domain); err == nil || strings.Contains(domain, ":") {
		return "", fmt.Errorf("public domain %q must be a hostname without a port", domain)
	}
	return domain, nil
}

func runMigrations(dsn string) error {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return err
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, dsn)
	if err != nil {
		return err
	}
	defer m.Close()
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return err
	}
	return nil
}

func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 10 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}

	//Пингуем с таймаутом, чтобы сразу падать, если БД не достпна
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
