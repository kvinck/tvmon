package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"tvmon/internal/fcc"
)

// FCCExport describes the stored FCC site data.
type FCCExport struct {
	// Dated is the LMS export's publication date.
	Dated      time.Time `json:"dated"`
	Downloaded time.Time `json:"downloaded"`
	Sites      int       `json:"sites"`
}

// ReplaceFCCSites replaces all stored FCC sites with dump's.
func (s *Store) ReplaceFCCSites(ctx context.Context, dump fcc.Dump, downloaded time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM fcc_sites`); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO fcc_sites (facility_id, callsign, service, rf_channel, city, state, tsid, atsc3, lat, lon, erp_kw, haat_m)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, site := range dump.Sites {
		_, err := stmt.ExecContext(ctx, site.FacilityID, site.Callsign, site.Service, site.Channel, site.City, site.State,
			site.TSID, site.ATSC3, site.Point.Lat, site.Point.Lon, site.ERPkW, site.HAATm)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO fcc_export (id, dated, downloaded) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET dated = excluded.dated, downloaded = excluded.downloaded`,
		dump.Date.Unix(), downloaded.Unix())
	if err != nil {
		return err
	}
	return tx.Commit()
}

// FCCExport returns the stored export's details, or nil before the first download.
func (s *Store) FCCExport(ctx context.Context) (*FCCExport, error) {
	var dated, downloaded int64
	var e FCCExport
	err := s.db.QueryRowContext(ctx, `
		SELECT dated, downloaded, (SELECT count(*) FROM fcc_sites) FROM fcc_export WHERE id = 1`).
		Scan(&dated, &downloaded, &e.Sites)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.Dated, e.Downloaded = time.Unix(dated, 0).UTC(), time.Unix(downloaded, 0)
	return &e, nil
}

// FCCSites returns the stored sites on the given RF channels.
func (s *Store) FCCSites(ctx context.Context, rfChannels []int) ([]fcc.Site, error) {
	sites := []fcc.Site{}
	if len(rfChannels) == 0 {
		return sites, nil
	}
	args := make([]any, len(rfChannels))
	for i, ch := range rfChannels {
		args[i] = ch
	}
	placeholders := strings.Repeat("?, ", len(args)-1) + "?"
	rows, err := s.db.QueryContext(ctx, `
		SELECT facility_id, callsign, service, rf_channel, city, state, tsid, atsc3, lat, lon, erp_kw, haat_m
		FROM fcc_sites WHERE rf_channel IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var site fcc.Site
		var tsid sql.NullInt64
		var erp, haat sql.NullFloat64
		err := rows.Scan(&site.FacilityID, &site.Callsign, &site.Service, &site.Channel, &site.City, &site.State,
			&tsid, &site.ATSC3, &site.Point.Lat, &site.Point.Lon, &erp, &haat)
		if err != nil {
			return nil, err
		}
		if tsid.Valid {
			v := int(tsid.Int64)
			site.TSID = &v
		}
		if erp.Valid {
			site.ERPkW = &erp.Float64
		}
		if haat.Valid {
			site.HAATm = &haat.Float64
		}
		sites = append(sites, site)
	}
	return sites, rows.Err()
}

// Receiver returns the antenna's location, or nil if it has not been set.
func (s *Store) Receiver(ctx context.Context) (*fcc.Point, error) {
	var p fcc.Point
	err := s.db.QueryRowContext(ctx, `SELECT lat, lon FROM receiver WHERE id = 1`).Scan(&p.Lat, &p.Lon)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) SetReceiver(ctx context.Context, p fcc.Point) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO receiver (id, lat, lon) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET lat = excluded.lat, lon = excluded.lon`, p.Lat, p.Lon)
	return err
}
