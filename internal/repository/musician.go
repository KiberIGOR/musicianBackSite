package repository

import (
	"context"
	"errors"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MusicianRepo struct {
	pool *pgxpool.Pool
}

func NewMusicianRepo(pool *pgxpool.Pool) *MusicianRepo {
	return &MusicianRepo{pool: pool}
}

func (r *MusicianRepo) GetMusicianIDBySlug(ctx context.Context, slug string) (int, error) {
	var id int
	err := r.pool.QueryRow(ctx,
		`SELECT id FROM musicians WHERE slug = $1 AND deleted_at IS NULL`,
		slug,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return id, nil
}

func (r *MusicianRepo) GetBalance(ctx context.Context, musicianID int) (float64, float64, error) {
	var balance float64
	var monthlyFee float64
	err := r.pool.QueryRow(ctx,
		`SELECT balance, monthly_fee FROM musicians WHERE id = $1 AND deleted_at IS NULL`,
		musicianID,
	).Scan(&balance, &monthlyFee)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, ErrNotFound
		}
		return 0, 0, err
	}
	return balance, monthlyFee, nil
}

func (r *MusicianRepo) GetMusician(ctx context.Context, musicianID int) (model.MusicianResponse, error) {
	var musician model.MusicianResponse
	err := r.pool.QueryRow(ctx,
		`SELECT id, artist_name,
		        COALESCE(description, ''),
		        COALESCE(avatar_url, ''),
		        COALESCE(banner_url, ''),
		        COALESCE(instagram_url, ''),
		        COALESCE(youtube_url, ''),
		        COALESCE(vk_url, ''),
		        COALESCE(telegram_url, ''),
		        COALESCE(twitch_url, ''),
		        COALESCE(max_url, ''),
		        COALESCE(rutube_url, ''),
		        COALESCE(dontion_url, ''),
		        is_active
		 FROM musicians
		 WHERE id = $1 AND deleted_at IS NULL`,
		musicianID,
	).Scan(
		&musician.ID,
		&musician.ArtistName,
		&musician.Description,
		&musician.AvatarURL,
		&musician.BannerURL,
		&musician.InstagramURL,
		&musician.YoutubeURL,
		&musician.VkURL,
		&musician.TelegramURL,
		&musician.TwitchURL,
		&musician.MaxURL,
		&musician.RutubeURL,
		&musician.DontionURL,
		&musician.ISActive,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.MusicianResponse{}, ErrNotFound
		}
		return model.MusicianResponse{}, err
	}
	return musician, nil
}

func (r *MusicianRepo) GetMusicians(ctx context.Context) ([]model.AdminMusicianResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, created_at, artist_name, slug, balance, monthly_fee,
		        COALESCE(telegram, ''),
		        COALESCE(other_contact, ''),
		        COALESCE(website_url, ''),
		        is_active
		 FROM musicians
		 WHERE deleted_at IS NULL
		 ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	musicians := make([]model.AdminMusicianResponse, 0)
	for rows.Next() {
		var musician model.AdminMusicianResponse
		if err := rows.Scan(
			&musician.ID,
			&musician.CreatedAT,
			&musician.ArtistName,
			&musician.Slug,
			&musician.Balance,
			&musician.MonthlyFee,
			&musician.Telegram,
			&musician.OtherContact,
			&musician.WebsiteURL,
			&musician.ISActive,
		); err != nil {
			return nil, err
		}
		musicians = append(musicians, musician)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return musicians, nil
}

func (r *MusicianRepo) GetDebtors(ctx context.Context) ([]model.AdminMusicianResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, created_at, artist_name, slug, balance, monthly_fee,
		        COALESCE(telegram, ''),
		        COALESCE(other_contact, ''),
		        COALESCE(website_url, ''),
		        is_active
		 FROM musicians
		 WHERE deleted_at IS NULL AND balance < 0
		 ORDER BY balance, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	musicians := make([]model.AdminMusicianResponse, 0)
	for rows.Next() {
		var musician model.AdminMusicianResponse
		if err := rows.Scan(
			&musician.ID,
			&musician.CreatedAT,
			&musician.ArtistName,
			&musician.Slug,
			&musician.Balance,
			&musician.MonthlyFee,
			&musician.Telegram,
			&musician.OtherContact,
			&musician.WebsiteURL,
			&musician.ISActive,
		); err != nil {
			return nil, err
		}
		musicians = append(musicians, musician)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return musicians, nil
}

func (r *MusicianRepo) DeleteMusician(ctx context.Context, musicianID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE musicians
		 SET deleted_at = NOW(), is_active = FALSE
		 WHERE id = $1 AND deleted_at IS NULL`,
		musicianID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MusicianRepo) CreateMusician(ctx context.Context, musician *model.MusicianObject) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var id int
	err = tx.QueryRow(ctx,
		`INSERT INTO musicians (
			artist_name, slug, monthly_fee, telegram, other_contact,
			website_url, avatar_url, banner_url, description,
			instagram_url, youtube_url, vk_url, telegram_url,
			twitch_url, max_url, rutube_url, dontion_url, is_active
		) VALUES (
			$1, $2, $3, NULLIF($4, ''), NULLIF($5, ''),
			NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''),
			NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''), NULLIF($13, ''),
			NULLIF($14, ''), NULLIF($15, ''), NULLIF($16, ''), NULLIF($17, ''), $18
		) RETURNING id`,
		musician.ArtistName,
		musician.Slug,
		musician.MonthlyFee,
		musician.Telegram,
		musician.OtherContact,
		musician.WebsiteURL,
		musician.AvatarUrl,
		musician.BannerUrl,
		musician.Description,
		musician.InstagramURL,
		musician.YoutubeURL,
		musician.VkURL,
		musician.TelegramURL,
		musician.TwitchURL,
		musician.MaxURL,
		musician.RutubeURL,
		musician.DontionURL,
		musician.IsActive,
	).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return 0, ErrConflict
		}
		return 0, err
	}

	for _, song := range musician.Songs {
		_, err = tx.Exec(ctx,
			`INSERT INTO songs (
				feat, song_name, released_at, avatar_url, song_url, clip_url,
				song_text, bandlink_url, is_published, musician_id
			) VALUES (
				NULLIF($1, ''), $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''),
				NULLIF($7, ''), NULLIF($8, ''), $9, $10
			)`,
			song.Feat,
			song.SongName,
			song.ReleasedAt,
			song.AvatarUrl,
			song.SongUrl,
			song.ClipURL,
			song.SongText,
			song.BandlinkURL,
			song.IsPublished,
			id,
		)
		if err != nil {
			return 0, err
		}
	}

	for _, video := range musician.Videos {
		_, err = tx.Exec(ctx,
			`INSERT INTO videos (video_url, video_name, avatar_url, is_published, musician_id)
			 VALUES (NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), $4, $5)`,
			video.VideoURL,
			video.VideoName,
			video.AvatarUrl,
			video.IsPublished,
			id,
		)
		if err != nil {
			return 0, err
		}
	}

	for _, concert := range musician.Concerts {
		_, err = tx.Exec(ctx,
			`INSERT INTO concerts (
				is_url, concert_url, concert_html, city, concert_date, is_published, musician_id
			) VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), $4, $5, $6, $7)`,
			concert.IsURL,
			concert.ConcertURL,
			concert.ConcertHTML,
			concert.City,
			concert.ConcertDate,
			concert.IsPublished,
			id,
		)
		if err != nil {
			return 0, err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *MusicianRepo) PatchMusician(ctx context.Context, musicianID int, req model.PatchMusicianRequest) (model.PatchMusicianResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.PatchMusicianResponse{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var oldAvatar, oldBanner string
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(avatar_url, ''), COALESCE(banner_url, '')
		 FROM musicians
		 WHERE id = $1 AND deleted_at IS NULL
		 FOR UPDATE`,
		musicianID,
	).Scan(&oldAvatar, &oldBanner)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.PatchMusicianResponse{}, ErrNotFound
		}
		return model.PatchMusicianResponse{}, err
	}

	var musician model.PatchMusicianResponse
	err = tx.QueryRow(ctx,
		`UPDATE musicians
		 SET avatar_url = NULLIF($2, ''),
		     banner_url = NULLIF($3, ''),
		     description = NULLIF($4, ''),
		     instagram_url = NULLIF($5, ''),
		     youtube_url = NULLIF($6, ''),
		     vk_url = NULLIF($7, ''),
		     telegram_url = NULLIF($8, ''),
		     twitch_url = NULLIF($9, ''),
		     max_url = NULLIF($10, ''),
		     rutube_url = NULLIF($11, ''),
		     dontion_url = NULLIF($12, '')
		 WHERE id = $1 AND deleted_at IS NULL
		 RETURNING id, artist_name,
		           COALESCE(avatar_url, ''),
		           COALESCE(banner_url, ''),
		           COALESCE(description, ''),
		           COALESCE(instagram_url, ''),
		           COALESCE(youtube_url, ''),
		           COALESCE(vk_url, ''),
		           COALESCE(telegram_url, ''),
		           COALESCE(twitch_url, ''),
		           COALESCE(max_url, ''),
		           COALESCE(rutube_url, ''),
		           COALESCE(dontion_url, ''),
		           is_active`,
		musicianID,
		req.AvatarUrl,
		req.BannerUrl,
		req.Description,
		req.InstagramURL,
		req.YoutubeURL,
		req.VkURL,
		req.TelegramURL,
		req.TwitchURL,
		req.MaxURL,
		req.RutubeURL,
		req.DontionURL,
	).Scan(
		&musician.ID,
		&musician.ArtistName,
		&musician.AvatarURL,
		&musician.BannerURL,
		&musician.Description,
		&musician.InstagramURL,
		&musician.YoutubeURL,
		&musician.VkURL,
		&musician.TelegramURL,
		&musician.TwitchURL,
		&musician.MaxURL,
		&musician.RutubeURL,
		&musician.DontionURL,
		&musician.ISActive,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.PatchMusicianResponse{}, ErrNotFound
		}
		return model.PatchMusicianResponse{}, err
	}
	if err = syncImageFileStatus(ctx, tx, musicianID,
		imageURLChange{oldURL: oldAvatar, newURL: req.AvatarUrl},
		imageURLChange{oldURL: oldBanner, newURL: req.BannerUrl},
	); err != nil {
		return model.PatchMusicianResponse{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return model.PatchMusicianResponse{}, err
	}
	return musician, nil
}

func (r *MusicianRepo) PatchAdminMusician(ctx context.Context, musicianID int, req model.PatchAdminMusicianRequest) (model.PatchAdminMusicianResponse, error) {
	var musician model.PatchAdminMusicianResponse
	err := r.pool.QueryRow(ctx,
		`UPDATE musicians
		 SET artist_name = $2,
		     slug = $3,
		     telegram = NULLIF($4, ''),
		     other_contact = NULLIF($5, ''),
		     website_url = NULLIF($6, ''),
		     monthly_fee = $7,
		     is_active = $8
		 WHERE id = $1 AND deleted_at IS NULL
		 RETURNING id, created_at, artist_name, slug, balance, monthly_fee,
		           COALESCE(telegram, ''),
		           COALESCE(other_contact, ''),
		           COALESCE(website_url, ''),
		           is_active`,
		musicianID,
		req.ArtistName,
		req.Slug,
		req.Telegram,
		req.OtherContact,
		req.WebsiteURL,
		req.MonthlyFee,
		req.ISActive,
	).Scan(
		&musician.ID,
		&musician.CreatedAT,
		&musician.ArtistName,
		&musician.Slug,
		&musician.Balance,
		&musician.MonthlyFee,
		&musician.Telegram,
		&musician.OtherContact,
		&musician.WebsiteURL,
		&musician.ISActive,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return model.PatchAdminMusicianResponse{}, ErrConflict
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return model.PatchAdminMusicianResponse{}, ErrNotFound
		}
		return model.PatchAdminMusicianResponse{}, err
	}
	return musician, nil
}

const (
	balanceDeposit    = "Deposit"
	balanceWithdrawal = "Withdrawal"
)

func (r *MusicianRepo) IncreaseBalance(ctx context.Context, musicianID int, add float64) (float64, float64, error) {
	txType := balanceDeposit
	if add < 0 {
		txType = balanceWithdrawal
	}
	return r.changeBalance(ctx, musicianID, add, txType)
}

func (r *MusicianRepo) DecreaseBalance(ctx context.Context, musicianID int, reduce float64) (float64, float64, error) {
	return r.changeBalance(ctx, musicianID, -reduce, balanceWithdrawal)
}

func (r *MusicianRepo) changeBalance(ctx context.Context, musicianID int, delta float64, txType string) (float64, float64, error) {
	amount := delta
	if amount < 0 {
		amount = -amount
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(1)); err != nil {
		return 0, 0, err
	}

	var balance float64
	var monthlyFee float64
	err = tx.QueryRow(ctx,
		`UPDATE musicians
		 SET balance = balance + $2
		 WHERE id = $1 AND deleted_at IS NULL
		 RETURNING balance, monthly_fee`,
		musicianID, delta,
	).Scan(&balance, &monthlyFee)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, ErrNotFound
		}
		return 0, 0, err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO transactions (id, amount, type, musician_id)
		 VALUES ((SELECT COALESCE(MAX(id), 0) + 1 FROM transactions), $1, $2, $3)`,
		amount, txType, musicianID,
	)
	if err != nil {
		return 0, 0, err
	}

	if err = tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return balance, monthlyFee, nil
}

func (r *MusicianRepo) ListMonthlyChargePeriods(ctx context.Context) (map[int]map[string]struct{}, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT musician_id, to_char(period, 'YYYY-MM-DD')
		 FROM monthly_fee_charges`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	periods := make(map[int]map[string]struct{})
	for rows.Next() {
		var musicianID int
		var period string
		if err := rows.Scan(&musicianID, &period); err != nil {
			return nil, err
		}
		if periods[musicianID] == nil {
			periods[musicianID] = make(map[string]struct{})
		}
		periods[musicianID][period] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return periods, nil
}

// ApplyMonthlyCharge закрывает один расчётный период.
// Повторный вызов для той же пары музыкант-период ничего не меняет.
// Неактивному музыканту и нулевой плате период закрывается суммой 0, без проводки.
func (r *MusicianRepo) ApplyMonthlyCharge(ctx context.Context, musicianID int, period string) error {
	if _, err := time.Parse("2006-01-02", period); err != nil {
		return err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// Тот же замок, что у changeBalance: номер проводки берётся как MAX(id)+1.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(1)); err != nil {
		return err
	}

	var isActive bool
	var monthlyFee float64
	err = tx.QueryRow(ctx,
		`SELECT is_active, monthly_fee
		 FROM musicians
		 WHERE id = $1 AND deleted_at IS NULL
		 FOR UPDATE`,
		musicianID,
	).Scan(&isActive, &monthlyFee)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}

	amount := 0.0
	if isActive && monthlyFee > 0 {
		amount = monthlyFee
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO monthly_fee_charges (musician_id, period, amount)
		 VALUES ($1, $2::date, $3)
		 ON CONFLICT (musician_id, period) DO NOTHING`,
		musicianID, period, amount,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if amount == 0 {
		return tx.Commit(ctx)
	}

	tag, err = tx.Exec(ctx,
		`UPDATE musicians
		 SET balance = balance - $2
		 WHERE id = $1 AND deleted_at IS NULL`,
		musicianID, amount,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO transactions (id, amount, type, musician_id)
		 VALUES ((SELECT COALESCE(MAX(id), 0) + 1 FROM transactions), $1, $2, $3)`,
		amount, balanceWithdrawal, musicianID,
	)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
