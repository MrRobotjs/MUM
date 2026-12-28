package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

// The list of a server's play history imports, newest first, for the
// import dialog's history. A run's row is written when it starts and
// completed from history_import_runs when it ends; the plays it added are
// those stored since it started (one run per server at a time).

// historyImportListLimit bounds the list to the most recent runs.
const historyImportListLimit = 50

// closeHistoryImportLogSQL completes the running log rows whose run has
// ended. The finish narrows it to one server; the restart closes them all.
const closeHistoryImportLogSQL = `UPDATE history_import_log SET state=r.state,finished_at=r.finished_at,error_code=r.error_code,
 total=r.total,read_count=r.read_count,added=r.added,updated=r.updated,already_stored=r.already_stored,already_recorded=r.already_recorded,unknown_accounts=r.unknown_accounts,
 accounts=(SELECT count(DISTINCT h.account_id) FROM history_imports h WHERE h.server_id=history_import_log.server_id AND h.imported_at>=history_import_log.started_at),
 media=(SELECT coalesce(json_group_object(kind,n),'{}') FROM (SELECT coalesce(h.media_type,'other') AS kind,count(*) AS n FROM history_imports h
  WHERE h.server_id=history_import_log.server_id AND h.imported_at>=history_import_log.started_at GROUP BY 1)),
 oldest_play=(SELECT min(h.viewed_at) FROM history_imports h WHERE h.server_id=history_import_log.server_id AND h.imported_at>=history_import_log.started_at),
 newest_play=(SELECT max(h.viewed_at) FROM history_imports h WHERE h.server_id=history_import_log.server_id AND h.imported_at>=history_import_log.started_at)
 FROM history_import_runs r WHERE r.server_id=history_import_log.server_id AND r.state<>'running' AND history_import_log.state='running'`

func (a *App) playHistoryImports(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "import_history")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := requirePermission(r.Context(), tx, actor.UUID, "import_history"); err != nil {
		domainError(w, err)
		return
	}
	var exists bool
	if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM media_servers WHERE id=?)", id).Scan(&exists); err != nil {
		domainError(w, err)
		return
	}
	if !exists {
		domainError(w, ErrNotFound)
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT l.id,l.source,l.state,l.started_at,l.finished_at,l.total,l.read_count,l.added,l.updated,l.already_stored,l.already_recorded,l.unknown_accounts,
	 l.accounts,l.media,l.oldest_play,l.newest_play,l.error_code,coalesce(u.uuid,''),coalesce(`+humanNameSQL("u")+`,'')
	 FROM history_import_log l LEFT JOIN user_accounts u ON u.uuid=l.started_by WHERE l.server_id=? ORDER BY l.id DESC LIMIT ?`, id, historyImportListLimit)
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	imports := []map[string]any{}
	for rows.Next() {
		var run int64
		var source, state, started, media, by, name string
		var finished, oldest, newest, code sql.NullString
		var total, read, added, updated, stored, recorded, unknown, accounts int
		if err := rows.Scan(&run, &source, &state, &started, &finished, &total, &read, &added, &updated, &stored, &recorded, &unknown, &accounts, &media, &oldest, &newest, &code, &by, &name); err != nil {
			domainError(w, err)
			return
		}
		kinds := map[string]int{}
		if err := json.Unmarshal([]byte(media), &kinds); err != nil {
			domainError(w, errors.New("stored import media is not valid"))
			return
		}
		var starter any
		if by != "" {
			starter = map[string]string{"uuid": by, "name": name}
		}
		imports = append(imports, map[string]any{"id": run, "source": source, "state": state, "started_at": started, "finished_at": nullableString(finished),
			"started_by": starter, "total": total, "read": read, "added": added, "updated": updated, "already_stored": stored, "already_recorded": recorded, "unknown_accounts": unknown,
			"accounts": accounts, "media": kinds, "oldest_play": nullableString(oldest), "newest_play": nullableString(newest), "error_code": nullableString(code)})
	}
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"server_id": id, "imports": imports})
}
