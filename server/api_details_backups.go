package main

import "slices"

const (
	apiExampleBackupID = "mum-2026-12-28-040000-scheduled.mumbackup"
	apiExampleBackup   = `"made_at": "2026-12-28T04:00:00Z", "reason": "scheduled", "version": "2026.12.28", "size_bytes": 41943040, "protected": true, "pictures": false`
	apiExampleBackups  = `{"backups": [{"id": "` + apiExampleBackupID + `", ` + apiExampleBackup + `}], "making": false, "next_run_at": "2026-12-29T04:00:00Z", "last_failure": {"at": "2026-12-27T04:00:00Z", "reason": "scheduled", "problem": "disk_full"}, "last_downloaded_at": "2026-12-01T10:00:00Z",
 "file": {"id": "file", ` + apiExampleBackup + `}, "restore": {"state": "ready", "problem": null, "made_at": "2026-12-28T04:00:00Z", "version": "2026.12.28"},
 "location": {"folder": "/data/backups", "default": true, "docker": true, "same_disk": true, "problem": null},
 "settings": {"automatic": true, "frequency": "day", "time": "04:00", "keep": 7, "pictures": false, "protected": true, "revision": 3}}`
)

var (
	apiOwnerOnly      = apiError{403, "FORBIDDEN", "Only the owner can do this."}
	apiNoBackup       = apiError{404, "BACKUP_NOT_FOUND", "There is no such backup any more."}
	apiBackupPath     = []apiField{{Name: "backup", Type: "string", Required: true, About: "The backup's `id` from **List backups**."}}
	apiAnyBackupPath  = []apiField{{Name: "backup", Type: "string", Required: true, About: "The backup's `id` from **List backups**, or `file` for the one you sent."}}
	apiYourPassword   = apiField{Name: "current_password", Type: "string", Required: true, About: "Your own MUM password."}
	apiRestoreBusy    = apiError{409, "RESTORE_BUSY", "A backup is already being restored or waits for a restart. Cancel that first."}
	apiPasswordErrors = []apiError{apiBadBody, apiOwnerOnly, apiWrongPassword, apiNoBackup, apiNotJSON, apiTooManyPass, apiPassBusy}
)

var apiBackupDetails = map[string]apiDetail{
	"GET /api/settings/backups": {Answer: apiExampleBackups},
	"POST /api/settings/backups": {
		Status: 202, Answer: apiExampleBackups, Errors: []apiError{{409, "BACKUP_RUNNING", "MUM is already making one."}, apiShuttingDown},
	},
	"PUT /api/settings/backups": {
		Body: []apiField{{Name: "automatic", Type: "boolean", Required: true, About: "Whether MUM makes backups by itself."},
			{Name: "frequency", Type: "string", Required: true, About: "Every day, or every Monday.", Values: []string{"day", "week"}},
			{Name: "time", Type: "string", Required: true, About: "When, as hours and minutes such as `04:00`, in the time zone of the computer MUM runs on."},
			{Name: "keep", Type: "integer", Required: true, About: "How many scheduled backups stay: 3, 7, 14 or 30. Older ones are deleted."},
			{Name: "folder", Type: "string", About: "The full path of the folder backups go to. It has to exist. Empty for `backups` in MUM's data folder. In Docker it is chosen in the compose file. Leave it out to change nothing."},
			{Name: "pictures", Type: "boolean", Required: true, About: "Whether backups also have the pictures MUM saved."},
			{Name: "protected", Type: "boolean", Required: true, About: "Whether new backups need a password to be opened. Earlier ones stay as they are."},
			{Name: "password", Type: "string", About: "A new backup password of at least 12 characters. Needed when protection is turned on. Leave it out to keep the one there is."}, apiSavedRev},
		Example: `{"automatic": true, "frequency": "day", "time": "04:00", "keep": 7, "pictures": false, "protected": true, "password": "a long backup password", "revision": 3}`, Answer: apiExampleBackups,
		Errors: []apiError{apiBadBody, {400, "INVALID_SETTINGS", "Something is missing or isn't one of the possible values."}, {400, "INVALID_BACKUP_PASSWORD", "The backup password is missing or too short."},
			{400, "BACKUP_FOLDER_MISSING", "There is no such folder, or it isn't a full path."}, {400, "BACKUP_FOLDER_NOT_WRITABLE", "MUM can't save files in the folder."}, apiOwnerOnly,
			{409, "FOLDER_FIXED", "In Docker the folder is chosen in the compose file."}, {409, "CONFLICT", "The settings changed since they were read. Read them again."}, apiNotJSON, apiTooManyPass, apiPassBusy,
			{503, "BACKUP_KEY_MISSING", "`backup.key` is missing from the data folder, or was changed."}},
	},
	"DELETE /api/settings/backups/{backup}": {
		Path: apiAnyBackupPath, Answer: apiExampleBackups, Errors: []apiError{apiOwnerOnly, apiNoBackup, {500, "BACKUP_NOT_DELETED", "MUM can't delete files in the folder."}},
	},
	"POST /api/settings/backups/{backup}/download": {
		Path: apiBackupPath, Body: []apiField{apiYourPassword}, Example: `{"current_password": "a long password"}`,
		Answer: `{"download_url": "/api/settings/backups/download/3f9c…"}`, Errors: apiPasswordErrors,
	},
	"GET /api/settings/backups/download/{ticket}": {
		Path: []apiField{{Name: "ticket", Type: "string", Required: true, About: "The end of `download_url` from **Get a link to download a backup**."}}, File: "application/octet-stream",
		Errors: []apiError{{404, "DOWNLOAD_ENDED", "The link was used, is older than a minute, or its owner signed out."}, apiNoBackup},
	},
	"POST /api/settings/backups/file": {
		Status: 201, Answer: apiExampleBackups,
		Errors: []apiError{{400, "NOT_A_BACKUP", "It isn't a backup made by MUM."}, {400, "UPLOAD_FAILED", "The file didn't arrive."}, apiOwnerOnly, apiRestoreBusy, {413, "FILE_TOO_LARGE", "The file is larger than 32 GiB."},
			{415, "FILE_REQUIRED", "The body isn't sent as `application/octet-stream`."}, apiShuttingDown, {507, "DISK_FULL", "There isn't enough space in the data folder."}},
	},
	"POST /api/settings/backups/{backup}/restore": {
		Path: apiAnyBackupPath, Body: []apiField{apiYourPassword, {Name: "backup_password", Type: "string", About: "The backup's password, if it is `protected`."}},
		Example: `{"current_password": "a long password", "backup_password": "a long backup password"}`, Status: 202, Answer: apiExampleBackups,
		Errors: append(slices.Clone(apiPasswordErrors), apiError{403, "BACKUP_PASSWORD_INVALID", "The backup's password is wrong."}, apiError{409, "BACKUP_DAMAGED", "The backup is damaged."}, apiRestoreBusy, apiShuttingDown),
	},
	"DELETE /api/settings/backups/restore": {Answer: apiExampleBackups, Errors: []apiError{apiOwnerOnly}},
}
