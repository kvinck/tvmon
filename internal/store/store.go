// Package store persists discovered transmitters, periodic signal samples
// and band scans in SQLite.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"tvmon/internal/hdhr"
)

const schema = `
CREATE TABLE IF NOT EXISTS transmitters (
	freq_hz    INTEGER PRIMARY KEY,
	rf_channel INTEGER NOT NULL,
	standard   TEXT    NOT NULL CHECK (standard IN ('atsc1', 'atsc3')),
	tsid       INTEGER,
	l1detail   TEXT,
	first_seen INTEGER NOT NULL,
	last_seen  INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS services (
	freq_hz   INTEGER NOT NULL REFERENCES transmitters (freq_hz) ON DELETE CASCADE,
	program   INTEGER NOT NULL,
	vchannel  TEXT    NOT NULL,
	name      TEXT    NOT NULL,
	encrypted INTEGER NOT NULL,
	PRIMARY KEY (freq_hz, program)
);
CREATE TABLE IF NOT EXISTS samples (
	id          INTEGER PRIMARY KEY,
	freq_hz     INTEGER NOT NULL REFERENCES transmitters (freq_hz) ON DELETE CASCADE,
	ts          INTEGER NOT NULL,
	tuner       INTEGER NOT NULL,
	locked      INTEGER NOT NULL,
	signal_dbm  REAL    NOT NULL,
	snr_db      REAL    NOT NULL,
	snr_min_db  REAL    NOT NULL,
	seq_pct     REAL    NOT NULL,
	seq_min_pct INTEGER NOT NULL,
	demod_bps   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS samples_freq_ts ON samples (freq_hz, ts);
CREATE TABLE IF NOT EXISTS plp_samples (
	sample_id        INTEGER NOT NULL REFERENCES samples (id) ON DELETE CASCADE,
	plp_id           INTEGER NOT NULL,
	subframe         INTEGER NOT NULL,
	modulation       TEXT    NOT NULL,
	code_rate        TEXT    NOT NULL,
	layer            TEXT    NOT NULL,
	time_interleaver TEXT    NOT NULL,
	lls              INTEGER NOT NULL,
	locked           INTEGER, -- NULL when the PLP was not selected
	PRIMARY KEY (sample_id, plp_id)
);
CREATE TABLE IF NOT EXISTS scans (
	id       INTEGER PRIMARY KEY,
	started  INTEGER NOT NULL,
	finished INTEGER
);
CREATE TABLE IF NOT EXISTS scan_points (
	scan_id    INTEGER NOT NULL REFERENCES scans (id) ON DELETE CASCADE,
	rf_channel INTEGER NOT NULL,
	freq_hz    INTEGER NOT NULL,
	standard   TEXT CHECK (standard IN ('atsc1', 'atsc3')), -- NULL when nothing locked
	signal_dbm REAL    NOT NULL,
	snr_db     REAL    NOT NULL,
	PRIMARY KEY (scan_id, rf_channel)
);
CREATE TABLE IF NOT EXISTS fcc_sites (
	facility_id INTEGER NOT NULL,
	callsign    TEXT    NOT NULL,
	service     TEXT    NOT NULL,
	rf_channel  INTEGER NOT NULL,
	city        TEXT    NOT NULL,
	state       TEXT    NOT NULL,
	tsid        INTEGER,
	atsc3       INTEGER NOT NULL,
	lat         REAL    NOT NULL,
	lon         REAL    NOT NULL,
	erp_kw      REAL,
	haat_m      REAL
);
CREATE INDEX IF NOT EXISTS fcc_sites_rf ON fcc_sites (rf_channel);
-- The LMS export fcc_sites came from; at most one row.
CREATE TABLE IF NOT EXISTS fcc_export (
	id         INTEGER PRIMARY KEY CHECK (id = 1),
	dated      INTEGER NOT NULL,
	downloaded INTEGER NOT NULL
);
-- Where the antenna is; at most one row.
CREATE TABLE IF NOT EXISTS receiver (
	id  INTEGER PRIMARY KEY CHECK (id = 1),
	lat REAL NOT NULL,
	lon REAL NOT NULL
);
`

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: apply schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Transmitter is one RF channel carrying an ATSC 1.0 or 3.0 broadcast.
type Transmitter struct {
	FreqHz    int64         `json:"freqHz"`
	RFChannel int           `json:"rfChannel"`
	Standard  hdhr.Standard `json:"standard"`
	// TSID is the ATSC 1.0 TSID or ATSC 3.0 BSID; nil until received.
	TSID *int `json:"tsid"`
	// L1Detail is the raw base64 ATSC 3.0 L1 signaling; empty for ATSC 1.0.
	L1Detail  string         `json:"-"`
	FirstSeen time.Time      `json:"firstSeen"`
	LastSeen  time.Time      `json:"lastSeen"`
	Services  []hdhr.Service `json:"services"`
}

// TransmitterUpdate records a successful lock on a transmitter. Optional
// fields that are empty leave the stored values unchanged, because a short
// visit may lock before the service tables have been received.
type TransmitterUpdate struct {
	FreqHz   int64
	Standard hdhr.Standard
	TSID     *int
	L1Detail string
	Services []hdhr.Service
	Seen     time.Time
}

func (s *Store) RecordTransmitter(ctx context.Context, u TransmitterUpdate) error {
	rf, ok := hdhr.ChannelForHz(u.FreqHz)
	if !ok {
		return fmt.Errorf("store: %d Hz is not a us-bcast channel", u.FreqHz)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var l1 *string
	if u.L1Detail != "" {
		l1 = &u.L1Detail
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO transmitters (freq_hz, rf_channel, standard, tsid, l1detail, first_seen, last_seen)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (freq_hz) DO UPDATE SET
			standard  = excluded.standard,
			tsid      = COALESCE(excluded.tsid, tsid),
			l1detail  = COALESCE(excluded.l1detail, l1detail),
			last_seen = excluded.last_seen`,
		u.FreqHz, rf, u.Standard, u.TSID, l1, u.Seen.Unix(), u.Seen.Unix())
	if err != nil {
		return err
	}
	if len(u.Services) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM services WHERE freq_hz = ?`, u.FreqHz); err != nil {
			return err
		}
		for _, svc := range u.Services {
			_, err := tx.ExecContext(ctx,
				`INSERT INTO services (freq_hz, program, vchannel, name, encrypted) VALUES (?, ?, ?, ?, ?)`,
				u.FreqHz, svc.Program, svc.VChannel, svc.Name, svc.Encrypted)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteTransmitter(ctx context.Context, freqHz int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM transmitters WHERE freq_hz = ?`, freqHz)
	return err
}

func (s *Store) Transmitters(ctx context.Context) ([]Transmitter, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT freq_hz, rf_channel, standard, tsid, COALESCE(l1detail, ''), first_seen, last_seen
		FROM transmitters ORDER BY freq_hz`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var txs []Transmitter
	byFreq := map[int64]int{}
	for rows.Next() {
		var t Transmitter
		var tsid sql.NullInt64
		var first, last int64
		if err := rows.Scan(&t.FreqHz, &t.RFChannel, &t.Standard, &tsid, &t.L1Detail, &first, &last); err != nil {
			return nil, err
		}
		if tsid.Valid {
			v := int(tsid.Int64)
			t.TSID = &v
		}
		t.FirstSeen, t.LastSeen = time.Unix(first, 0), time.Unix(last, 0)
		t.Services = []hdhr.Service{}
		byFreq[t.FreqHz] = len(txs)
		txs = append(txs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	svcRows, err := s.db.QueryContext(ctx,
		`SELECT freq_hz, program, vchannel, name, encrypted FROM services ORDER BY freq_hz, program`)
	if err != nil {
		return nil, err
	}
	defer svcRows.Close()
	for svcRows.Next() {
		var freq int64
		var svc hdhr.Service
		if err := svcRows.Scan(&freq, &svc.Program, &svc.VChannel, &svc.Name, &svc.Encrypted); err != nil {
			return nil, err
		}
		if i, ok := byFreq[freq]; ok {
			txs[i].Services = append(txs[i].Services, svc)
		}
	}
	return txs, svcRows.Err()
}

// Sample is one monitoring visit to a transmitter, aggregated over the
// readings taken while tuned.
type Sample struct {
	FreqHz    int64     `json:"freqHz"`
	Time      time.Time `json:"time"`
	Tuner     int       `json:"tuner"`
	Locked    bool      `json:"locked"`
	SignalDBm float64   `json:"signalDbm"`
	SNRdB     float64   `json:"snrDb"`
	SNRMinDB  float64   `json:"snrMinDb"`
	SEQPct    float64   `json:"seqPct"`
	SEQMinPct int       `json:"seqMinPct"`
	DemodBPS  int64     `json:"demodBps"`
	// PLPs is empty for ATSC 1.0.
	PLPs []hdhr.PLP `json:"plps"`
}

func (s *Store) AddSample(ctx context.Context, smp Sample) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO samples (freq_hz, ts, tuner, locked, signal_dbm, snr_db, snr_min_db, seq_pct, seq_min_pct, demod_bps)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		smp.FreqHz, smp.Time.Unix(), smp.Tuner, smp.Locked, smp.SignalDBm, smp.SNRdB, smp.SNRMinDB,
		smp.SEQPct, smp.SEQMinPct, smp.DemodBPS)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, p := range smp.PLPs {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO plp_samples (sample_id, plp_id, subframe, modulation, code_rate, layer, time_interleaver, lls, locked)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, p.ID, p.Subframe, p.Modulation, p.CodeRate, p.Layer, p.TimeInterleaver, p.LLS, p.Locked)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Samples returns samples taken at or after since, oldest first. A zero
// freqHz returns samples for every transmitter.
func (s *Store) Samples(ctx context.Context, freqHz int64, since time.Time) ([]Sample, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, freq_hz, ts, tuner, locked, signal_dbm, snr_db, snr_min_db, seq_pct, seq_min_pct, demod_bps
		FROM samples WHERE ts >= ? AND (? = 0 OR freq_hz = ?) ORDER BY ts, id`,
		since.Unix(), freqHz, freqHz)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sample
	byID := map[int64]int{}
	for rows.Next() {
		var smp Sample
		var id, ts int64
		if err := rows.Scan(&id, &smp.FreqHz, &ts, &smp.Tuner, &smp.Locked, &smp.SignalDBm, &smp.SNRdB,
			&smp.SNRMinDB, &smp.SEQPct, &smp.SEQMinPct, &smp.DemodBPS); err != nil {
			return nil, err
		}
		smp.Time = time.Unix(ts, 0)
		smp.PLPs = []hdhr.PLP{}
		byID[id] = len(out)
		out = append(out, smp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	plpRows, err := s.db.QueryContext(ctx, `
		SELECT p.sample_id, p.plp_id, p.subframe, p.modulation, p.code_rate, p.layer, p.time_interleaver, p.lls, p.locked
		FROM plp_samples p JOIN samples s ON s.id = p.sample_id
		WHERE s.ts >= ? AND (? = 0 OR s.freq_hz = ?) ORDER BY p.sample_id, p.plp_id`,
		since.Unix(), freqHz, freqHz)
	if err != nil {
		return nil, err
	}
	defer plpRows.Close()
	for plpRows.Next() {
		var id int64
		var p hdhr.PLP
		var locked sql.NullBool
		if err := plpRows.Scan(&id, &p.ID, &p.Subframe, &p.Modulation, &p.CodeRate, &p.Layer,
			&p.TimeInterleaver, &p.LLS, &locked); err != nil {
			return nil, err
		}
		if locked.Valid {
			p.Locked = &locked.Bool
		}
		if i, ok := byID[id]; ok {
			out[i].PLPs = append(out[i].PLPs, p)
		}
	}
	return out, plpRows.Err()
}

// ScanPoint is the result of probing one RF channel during a band scan.
type ScanPoint struct {
	RFChannel int   `json:"rfChannel"`
	FreqHz    int64 `json:"freqHz"`
	// Standard is nil when neither ATSC 1.0 nor 3.0 locked.
	Standard  *hdhr.Standard `json:"standard"`
	SignalDBm float64        `json:"signalDbm"`
	SNRdB     float64        `json:"snrDb"`
}

type Scan struct {
	ID       int64       `json:"id"`
	Started  time.Time   `json:"started"`
	Finished *time.Time  `json:"finished"`
	Points   []ScanPoint `json:"points"`
}

func (s *Store) BeginScan(ctx context.Context, started time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO scans (started) VALUES (?)`, started.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) AddScanPoint(ctx context.Context, scanID int64, p ScanPoint) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO scan_points (scan_id, rf_channel, freq_hz, standard, signal_dbm, snr_db)
		VALUES (?, ?, ?, ?, ?, ?)`, scanID, p.RFChannel, p.FreqHz, p.Standard, p.SignalDBm, p.SNRdB)
	return err
}

func (s *Store) FinishScan(ctx context.Context, scanID int64, finished time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE scans SET finished = ? WHERE id = ?`, finished.Unix(), scanID)
	return err
}

// LatestScan returns the most recent scan, or nil when none has run.
func (s *Store) LatestScan(ctx context.Context) (*Scan, error) {
	var sc Scan
	var started int64
	var finished sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT id, started, finished FROM scans ORDER BY id DESC LIMIT 1`).
		Scan(&sc.ID, &started, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sc.Started = time.Unix(started, 0)
	if finished.Valid {
		f := time.Unix(finished.Int64, 0)
		sc.Finished = &f
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT rf_channel, freq_hz, standard, signal_dbm, snr_db
		FROM scan_points WHERE scan_id = ? ORDER BY rf_channel`, sc.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sc.Points = []ScanPoint{}
	for rows.Next() {
		var p ScanPoint
		var std sql.NullString
		if err := rows.Scan(&p.RFChannel, &p.FreqHz, &std, &p.SignalDBm, &p.SNRdB); err != nil {
			return nil, err
		}
		if std.Valid {
			v := hdhr.Standard(std.String)
			p.Standard = &v
		}
		sc.Points = append(sc.Points, p)
	}
	return &sc, rows.Err()
}
