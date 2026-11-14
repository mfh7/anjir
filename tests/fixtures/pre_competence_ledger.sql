CREATE TABLE IF NOT EXISTS projects(
  project_id TEXT PRIMARY KEY, file TEXT, seen_at REAL NOT NULL, origin TEXT);
CREATE TABLE IF NOT EXISTS occupancies(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, project_id TEXT NOT NULL, actor TEXT,
  harness TEXT NOT NULL, native_id TEXT NOT NULL, model TEXT,
  state TEXT NOT NULL DEFAULT 'active', started_at REAL NOT NULL, started_by TEXT NOT NULL,
  ended_at REAL, ended_reason TEXT, config_hash TEXT);
CREATE INDEX IF NOT EXISTS occupancies_seat ON occupancies(seat, project_id, state);
CREATE INDEX IF NOT EXISTS occupancies_runtime ON occupancies(harness, native_id, state);

CREATE TABLE IF NOT EXISTS sessions(
  name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, socket TEXT, cwd TEXT,
  project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT, last_seen REAL,
  UNIQUE(harness, native_id));
CREATE TABLE IF NOT EXISTS conversations(
  id TEXT PRIMARY KEY, project_id TEXT, cross_project INTEGER NOT NULL DEFAULT 0,
  max_hops INTEGER NOT NULL DEFAULT 6, peer_extensions INTEGER NOT NULL DEFAULT 1,
  hops_used INTEGER NOT NULL DEFAULT 0, batches_granted INTEGER NOT NULL DEFAULT 1,
  peer_extensions_used INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'open', created_at REAL, hops_auto INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS messages(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, conv_id TEXT NOT NULL, sender TEXT NOT NULL,
  sender_model TEXT, sender_tier TEXT, reply_to TEXT, body TEXT NOT NULL, status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0, error TEXT, answered_by TEXT, hop INTEGER, created_at REAL, updated_at REAL, resend_of TEXT, expects_reply INTEGER NOT NULL DEFAULT 1,
  deadline_at REAL, late INTEGER NOT NULL DEFAULT 0, recipient_log_offset INTEGER, kind TEXT NOT NULL DEFAULT 'message',
  asks_verdict INTEGER NOT NULL DEFAULT 0, verdict TEXT, verdict_superseded_by TEXT, verdict_waived INTEGER NOT NULL DEFAULT 0, verdict_adopted_by TEXT,
  sender_occupancy TEXT,
  PRIMARY KEY(msg_id, recipient));
CREATE TABLE IF NOT EXISTS events(
  id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT, msg_id TEXT, project_id TEXT, detail TEXT);
CREATE TABLE IF NOT EXISTS notices(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, condition TEXT NOT NULL, notice_msg_id TEXT, sent_at REAL,
  PRIMARY KEY(msg_id, recipient, condition));
CREATE TABLE IF NOT EXISTS handovers(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, from_name TEXT NOT NULL, from_harness TEXT NOT NULL,
  from_native TEXT NOT NULL, file TEXT NOT NULL, model TEXT, permission_mode TEXT NOT NULL DEFAULT 'auto',
  to_name TEXT, backup TEXT, state TEXT NOT NULL DEFAULT 'open', reason TEXT, accepted_by TEXT,
  created_at REAL NOT NULL, updated_at REAL NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS handovers_open_seat ON handovers(seat) WHERE state='open';
CREATE TABLE IF NOT EXISTS handover_notices(
  offer_id TEXT NOT NULL, condition TEXT NOT NULL, recipient TEXT, state TEXT NOT NULL, claimed_at REAL NOT NULL,
  PRIMARY KEY(offer_id, condition));
CREATE TABLE IF NOT EXISTS handoffs(
  id TEXT PRIMARY KEY, key TEXT, project_id TEXT, cwd TEXT,
  author_harness TEXT, author_native TEXT, author_name TEXT,
  title TEXT NOT NULL, body TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'open',
  claimed_by TEXT, claimed_harness TEXT, claimed_native TEXT, created_at REAL NOT NULL, updated_at REAL NOT NULL,
  author_occupancy TEXT);
CREATE UNIQUE INDEX IF NOT EXISTS handoffs_open_key ON handoffs(key) WHERE state='open' AND key IS NOT NULL;
CREATE TABLE IF NOT EXISTS lineages(
  key TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, transcript TEXT, updated_at REAL NOT NULL);
CREATE TABLE IF NOT EXISTS seat_runs(
  id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT NOT NULL, model TEXT NOT NULL,
  project_id TEXT, command TEXT NOT NULL, cwd TEXT NOT NULL, log TEXT NOT NULL,
  started_at REAL NOT NULL, ended_at REAL, exit_code INTEGER, verdict TEXT, verdict_line TEXT, override_reason TEXT,
  actor TEXT, seat_address TEXT, harness_ref TEXT,
  kind TEXT, sandbox_backend TEXT, write_list_hash TEXT, write_list_json TEXT, self_test TEXT,
  self_test_detail TEXT, recorder_marker TEXT, recorder_peak_rate INTEGER, pi_session_dir TEXT,
  run_area TEXT, refusal_reason TEXT, host_platform TEXT, runner_pid INTEGER, leader_pid INTEGER,
  process_group INTEGER, leader_started_at REAL,
  pf_json TEXT, containment TEXT, containment_checked_at REAL,
  containment_detail TEXT);
CREATE INDEX IF NOT EXISTS seat_runs_slice ON seat_runs(slice, started_at);
CREATE TABLE IF NOT EXISTS seat_write_reports(
  id INTEGER PRIMARY KEY, run_id TEXT NOT NULL, project_id TEXT,
  class TEXT NOT NULL CHECK(class IN ('denied','expected-denied','allowed-shared','unresolved')),
  process TEXT, pid INTEGER, operation TEXT NOT NULL, path TEXT, at REAL NOT NULL,
  late INTEGER NOT NULL DEFAULT 0, count INTEGER NOT NULL DEFAULT 1, detail TEXT,
  source_key TEXT NOT NULL UNIQUE);
CREATE INDEX IF NOT EXISTS seat_write_reports_project ON seat_write_reports(project_id, run_id, at, id);
CREATE TABLE IF NOT EXISTS seat_recorder_cursors(
  source TEXT PRIMARY KEY, device INTEGER, inode INTEGER, generation TEXT NOT NULL,
  byte_offset INTEGER NOT NULL, updated_at REAL NOT NULL);
CREATE TABLE IF NOT EXISTS pf_metadata(
  singleton INTEGER PRIMARY KEY CHECK(singleton=1), p4_active_since REAL NOT NULL);
