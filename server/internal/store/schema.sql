-- migration 1
CREATE TABLE meta (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE members (
  key BLOB PRIMARY KEY, token TEXT NOT NULL, joined_at INTEGER NOT NULL, owner INTEGER NOT NULL DEFAULT 0,
  timeout_until INTEGER NOT NULL DEFAULT 0, profile_json TEXT, profile_sig BLOB, profile_updated INTEGER NOT NULL DEFAULT 0);
CREATE TABLE roles (id INTEGER PRIMARY KEY, name TEXT NOT NULL, color TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL DEFAULT 0, perms INTEGER NOT NULL DEFAULT 0);
CREATE TABLE member_roles (key BLOB NOT NULL REFERENCES members(key) ON DELETE CASCADE, role_id INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE, PRIMARY KEY(key, role_id));
CREATE TABLE channels (id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK (kind IN ('text','category')), name TEXT NOT NULL,
  topic TEXT NOT NULL DEFAULT '', parent_id INTEGER, position INTEGER NOT NULL DEFAULT 0, slowmode_sec INTEGER NOT NULL DEFAULT 0);
CREATE TABLE channel_overrides (channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE, role_id INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  allow INTEGER NOT NULL DEFAULT 0, deny INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(channel_id, role_id));
CREATE TABLE messages (id INTEGER PRIMARY KEY, channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE, author_key BLOB NOT NULL,
  body TEXT NOT NULL, reply_to INTEGER, created_at INTEGER NOT NULL, edited_at INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0);
CREATE INDEX messages_channel ON messages(channel_id, id);
CREATE TABLE attachments (message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE, hash TEXT NOT NULL, name TEXT NOT NULL, mime TEXT NOT NULL, size INTEGER NOT NULL);
CREATE TABLE reactions (message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE, author_key BLOB NOT NULL, emoji TEXT NOT NULL, PRIMARY KEY(message_id, author_key, emoji));
CREATE TABLE files (hash TEXT PRIMARY KEY, size INTEGER NOT NULL, mime TEXT NOT NULL, uploader_key BLOB NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE invites (code TEXT PRIMARY KEY, created_by BLOB NOT NULL, uses INTEGER NOT NULL DEFAULT 0, max_uses INTEGER NOT NULL DEFAULT 0, expires_at INTEGER NOT NULL DEFAULT 0, role_id INTEGER);
CREATE TABLE bans (key BLOB PRIMARY KEY, reason TEXT NOT NULL DEFAULT '', by_key BLOB NOT NULL, at INTEGER NOT NULL);
CREATE TABLE audit (id INTEGER PRIMARY KEY, at INTEGER NOT NULL, actor_key BLOB NOT NULL, action TEXT NOT NULL, target TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '');
CREATE TABLE emoji (name TEXT PRIMARY KEY, hash TEXT NOT NULL, created_by BLOB NOT NULL, created_at INTEGER NOT NULL);
INSERT INTO roles (id, name, position, perms) VALUES (0, '@everyone', 0, 15);
-- migration 2
CREATE TABLE file_uploaders (hash TEXT NOT NULL, key BLOB NOT NULL, at INTEGER NOT NULL, size INTEGER NOT NULL);
CREATE INDEX file_uploaders_key ON file_uploaders(key, at);
CREATE INDEX file_uploaders_hash ON file_uploaders(hash);
INSERT INTO file_uploaders(hash, key, at, size) SELECT hash, uploader_key, created_at, size FROM files;
-- migration 3
CREATE TABLE channels_new (id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK (kind IN ('text','category','voice')), name TEXT NOT NULL,
  topic TEXT NOT NULL DEFAULT '', parent_id INTEGER, position INTEGER NOT NULL DEFAULT 0, slowmode_sec INTEGER NOT NULL DEFAULT 0,
  user_limit INTEGER NOT NULL DEFAULT 0, bitrate_kbps INTEGER NOT NULL DEFAULT 0);
INSERT INTO channels_new(id, kind, name, topic, parent_id, position, slowmode_sec) SELECT id, kind, name, topic, parent_id, position, slowmode_sec FROM channels;
DROP TABLE channels;
ALTER TABLE channels_new RENAME TO channels;
UPDATE roles SET perms = perms | 12288 WHERE id = 0;
UPDATE roles SET perms = perms | 114688 WHERE id != 0 AND (perms & 32) != 0;
-- migration 4
CREATE VIRTUAL TABLE messages_fts USING fts5(body, content='messages', content_rowid='id', tokenize='unicode61 remove_diacritics 2');
INSERT INTO messages_fts(messages_fts) VALUES('rebuild');
CREATE TRIGGER messages_fts_ai AFTER INSERT ON messages BEGIN
  INSERT INTO messages_fts(rowid, body) VALUES (new.id, new.body);
END;
CREATE TRIGGER messages_fts_ad AFTER DELETE ON messages BEGIN
  INSERT INTO messages_fts(messages_fts, rowid, body) VALUES ('delete', old.id, old.body);
END;
CREATE TRIGGER messages_fts_au AFTER UPDATE OF body ON messages BEGIN
  INSERT INTO messages_fts(messages_fts, rowid, body) VALUES ('delete', old.id, old.body);
  INSERT INTO messages_fts(rowid, body) VALUES (new.id, new.body);
END;
CREATE TABLE pins (message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE, channel_id INTEGER NOT NULL, by_key BLOB NOT NULL, at INTEGER NOT NULL);
CREATE INDEX pins_channel ON pins(channel_id, at);
-- migration 5
CREATE TABLE mailboxes (id TEXT PRIMARY KEY, owner_key BLOB NOT NULL REFERENCES members(key) ON DELETE CASCADE, token_hash BLOB NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('friend','request','self')), created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL DEFAULT 0, uses_left INTEGER NOT NULL DEFAULT -1);
CREATE INDEX mailboxes_owner ON mailboxes(owner_key);
CREATE TABLE envelopes (id INTEGER PRIMARY KEY, mailbox_id TEXT NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE, msg_id TEXT NOT NULL,
  body BLOB NOT NULL, size INTEGER NOT NULL, received_at INTEGER NOT NULL, UNIQUE(mailbox_id, msg_id));
CREATE INDEX envelopes_mailbox ON envelopes(mailbox_id, id);
CREATE TABLE prekeys (id INTEGER PRIMARY KEY, owner_key BLOB NOT NULL REFERENCES members(key) ON DELETE CASCADE, device TEXT NOT NULL,
  key_id TEXT NOT NULL, key BLOB NOT NULL, fallback INTEGER NOT NULL DEFAULT 0, UNIQUE(owner_key, device, key_id));
-- migration 6
CREATE TABLE dm_cards (owner_key BLOB PRIMARY KEY REFERENCES members(key) ON DELETE CASCADE, card BLOB NOT NULL, updated_at INTEGER NOT NULL);
-- migration 7
CREATE TABLE message_edits (id INTEGER PRIMARY KEY, message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE, body TEXT NOT NULL, at INTEGER NOT NULL);
CREATE INDEX message_edits_msg ON message_edits(message_id, id);
-- migration 8
CREATE TABLE dm_blobs (id TEXT PRIMARY KEY, mailbox_id TEXT NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE, size INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX dm_blobs_mailbox ON dm_blobs(mailbox_id);
-- migration 9
CREATE TABLE polls (message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE, question TEXT NOT NULL, options TEXT NOT NULL,
  multi INTEGER NOT NULL DEFAULT 0, closes_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE poll_votes (message_id INTEGER NOT NULL REFERENCES polls(message_id) ON DELETE CASCADE, voter_key BLOB NOT NULL, option INTEGER NOT NULL,
  PRIMARY KEY(message_id, voter_key, option));
-- migration 10
CREATE TABLE events (id INTEGER PRIMARY KEY, title TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', starts_at INTEGER NOT NULL, ends_at INTEGER NOT NULL DEFAULT 0,
  channel_id INTEGER, creator_key BLOB NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX events_starts ON events(starts_at);
CREATE TABLE event_rsvps (event_id INTEGER NOT NULL REFERENCES events(id) ON DELETE CASCADE, member_key BLOB NOT NULL, PRIMARY KEY(event_id, member_key));
UPDATE roles SET perms = perms | 131072 WHERE id = 0;
-- migration 11
UPDATE roles SET perms = perms | 262144 WHERE id = 0;
-- migration 12
CREATE TABLE webhooks (id TEXT PRIMARY KEY, channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE, name TEXT NOT NULL,
  token_hash BLOB NOT NULL, created_by BLOB NOT NULL, created_at INTEGER NOT NULL, last_used INTEGER NOT NULL DEFAULT 0);
ALTER TABLE messages ADD COLUMN webhook TEXT NOT NULL DEFAULT '';
-- migration 13
CREATE TABLE channels_new (id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK (kind IN ('text','category','voice','app')), name TEXT NOT NULL,
  topic TEXT NOT NULL DEFAULT '', parent_id INTEGER, position INTEGER NOT NULL DEFAULT 0, slowmode_sec INTEGER NOT NULL DEFAULT 0,
  user_limit INTEGER NOT NULL DEFAULT 0, bitrate_kbps INTEGER NOT NULL DEFAULT 0, app TEXT NOT NULL DEFAULT '');
INSERT INTO channels_new(id, kind, name, topic, parent_id, position, slowmode_sec, user_limit, bitrate_kbps)
  SELECT id, kind, name, topic, parent_id, position, slowmode_sec, user_limit, bitrate_kbps FROM channels;
DROP TABLE channels;
ALTER TABLE channels_new RENAME TO channels;
CREATE TABLE app_items (id INTEGER PRIMARY KEY, app TEXT NOT NULL, collection TEXT NOT NULL, author_key BLOB NOT NULL, doc TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX app_items_coll ON app_items(app, collection, id);
-- migration 14
CREATE TABLE mailboxes_new (id TEXT PRIMARY KEY, owner_key BLOB NOT NULL REFERENCES members(key) ON DELETE CASCADE, token_hash BLOB NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('friend','request','self','group')), created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL DEFAULT 0, uses_left INTEGER NOT NULL DEFAULT -1);
INSERT INTO mailboxes_new SELECT id, owner_key, token_hash, kind, created_at, expires_at, uses_left FROM mailboxes;
DROP TABLE mailboxes;
ALTER TABLE mailboxes_new RENAME TO mailboxes;
CREATE INDEX mailboxes_owner ON mailboxes(owner_key);
-- migration 15
ALTER TABLE messages ADD COLUMN thread_id INTEGER;
CREATE INDEX messages_thread ON messages(thread_id, id);
-- migration 16
CREATE TABLE channels_new (id INTEGER PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL,
  topic TEXT NOT NULL DEFAULT '', parent_id INTEGER, position INTEGER NOT NULL DEFAULT 0, slowmode_sec INTEGER NOT NULL DEFAULT 0,
  user_limit INTEGER NOT NULL DEFAULT 0, bitrate_kbps INTEGER NOT NULL DEFAULT 0, app TEXT NOT NULL DEFAULT '');
INSERT INTO channels_new SELECT id, kind, name, topic, parent_id, position, slowmode_sec, user_limit, bitrate_kbps, app FROM channels;
DROP TABLE channels;
ALTER TABLE channels_new RENAME TO channels;
-- migration 17
CREATE TABLE envelope_acks (envelope_id INTEGER NOT NULL REFERENCES envelopes(id) ON DELETE CASCADE, device TEXT NOT NULL, PRIMARY KEY(envelope_id, device));
CREATE TABLE mailbox_devices (owner_key BLOB NOT NULL, device TEXT NOT NULL, last_seen INTEGER NOT NULL, PRIMARY KEY(owner_key, device));
-- migration 18
CREATE TABLE sounds (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, hash TEXT NOT NULL, duration_ms INTEGER NOT NULL, created_by BLOB NOT NULL, created_at INTEGER NOT NULL);
-- migration 19
ALTER TABLE messages ADD COLUMN origin TEXT NOT NULL DEFAULT '';
-- migration 20
CREATE TABLE reports (id INTEGER PRIMARY KEY, message_id INTEGER NOT NULL, channel_id INTEGER NOT NULL, reporter_key BLOB NOT NULL, author_key BLOB NOT NULL,
  author_name TEXT NOT NULL DEFAULT '', body TEXT NOT NULL, reason TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL,
  resolved_at INTEGER NOT NULL DEFAULT 0, resolved_by BLOB, outcome TEXT NOT NULL DEFAULT '', mod_note TEXT NOT NULL DEFAULT '');
CREATE INDEX reports_open ON reports(resolved_at, message_id);
-- migration 21
ALTER TABLE attachments ADD COLUMN kind TEXT NOT NULL DEFAULT '';
-- migration 22
CREATE TABLE scheduled (id INTEGER PRIMARY KEY, channel_id INTEGER NOT NULL, thread_id INTEGER, author BLOB NOT NULL, body TEXT NOT NULL, send_at INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX scheduled_due ON scheduled(send_at);
-- migration 23
CREATE TABLE saved (key BLOB NOT NULL, message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE, created_at INTEGER NOT NULL, PRIMARY KEY(key, message_id));
-- migration 24
CREATE TABLE wiki_pages (id INTEGER PRIMARY KEY, channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE, title TEXT NOT NULL, body TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0, version INTEGER NOT NULL DEFAULT 1, created_by BLOB NOT NULL, updated_by BLOB NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX wiki_pages_ch ON wiki_pages(channel_id, position);
CREATE TABLE wiki_revisions (page_id INTEGER NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE, version INTEGER NOT NULL, title TEXT NOT NULL, body TEXT NOT NULL, edited_by BLOB NOT NULL, edited_at INTEGER NOT NULL, PRIMARY KEY(page_id, version));
-- migration 25
ALTER TABLE channels ADD COLUMN stage INTEGER NOT NULL DEFAULT 0;
-- migration 26
CREATE TABLE app_state (instance TEXT PRIMARY KEY, doc TEXT NOT NULL, rev INTEGER NOT NULL, updated_at INTEGER NOT NULL);
UPDATE roles SET perms = perms | 1048576 WHERE id = 0;
-- migration 27
CREATE TABLE msg_buttons (message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE, doc TEXT NOT NULL);
-- migration 28
CREATE TABLE app_log (id INTEGER PRIMARY KEY, instance TEXT NOT NULL, author BLOB NOT NULL, doc TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX app_log_inst ON app_log(instance, id);
-- migration 29
DROP TABLE app_log;
CREATE TABLE app_log (id INTEGER PRIMARY KEY AUTOINCREMENT, instance TEXT NOT NULL, author BLOB NOT NULL, doc TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX app_log_inst ON app_log(instance, id);
-- migration 30
ALTER TABLE bans ADD COLUMN shared INTEGER NOT NULL DEFAULT 0;
CREATE TABLE ban_follows (id INTEGER PRIMARY KEY, address TEXT NOT NULL, fp TEXT NOT NULL UNIQUE, name TEXT NOT NULL DEFAULT '', mode TEXT NOT NULL DEFAULT 'notify', entries TEXT NOT NULL DEFAULT '[]', fetched_at INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE TABLE ban_follow_seen (follow_id INTEGER NOT NULL REFERENCES ban_follows(id) ON DELETE CASCADE, token TEXT NOT NULL, PRIMARY KEY(follow_id, token));
-- migration 31
CREATE TABLE links (id INTEGER PRIMARY KEY, channel_id INTEGER NOT NULL UNIQUE REFERENCES channels(id) ON DELETE CASCADE, peer_base TEXT NOT NULL, peer_fp TEXT NOT NULL, peer_name TEXT NOT NULL, peer_channel TEXT NOT NULL, in_hash BLOB NOT NULL UNIQUE, out_secret TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE link_offers (hash BLOB PRIMARY KEY, channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE, expires_at INTEGER NOT NULL);
CREATE TABLE link_msgs (link_id INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE, ref INTEGER NOT NULL, message_id INTEGER NOT NULL, PRIMARY KEY(link_id, ref));
-- migration 32
CREATE TABLE link_outbox (id INTEGER PRIMARY KEY AUTOINCREMENT, link_id INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE, doc TEXT NOT NULL, first_at INTEGER NOT NULL);
CREATE INDEX link_outbox_link ON link_outbox(link_id, id);
-- migration 33
ALTER TABLE links ADD COLUMN muted INTEGER NOT NULL DEFAULT 0;
-- migration 34
ALTER TABLE messages ADD COLUMN sig TEXT NOT NULL DEFAULT '';
ALTER TABLE scheduled ADD COLUMN sig TEXT NOT NULL DEFAULT '';
