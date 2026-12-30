package main

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// savedBackup is a backup in the backup folder. The folder is the list: a file
// that was copied there counts, and one that was deleted by hand is gone.
type savedBackup struct {
	Name   string
	Size   int64
	Header backupHeader
}

// readBackupFile reads what a file says about itself.
func readBackupFile(path string) (savedBackup, error) {
	file, err := os.Open(path)
	if err != nil {
		return savedBackup{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return savedBackup{}, err
	}
	header, _, err := readBackupHeader(bufio.NewReader(file))
	return savedBackup{Name: filepath.Base(path), Size: info.Size(), Header: header}, err
}

// listBackups lists the backups of a folder, newest first. Other files are
// ignored.
func listBackups(folder string) ([]savedBackup, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	backups := []savedBackup{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), backupExtension) {
			continue
		}
		if b, err := readBackupFile(filepath.Join(folder, entry.Name())); err == nil {
			backups = append(backups, b)
		}
	}
	slices.SortStableFunc(backups, func(a, b savedBackup) int {
		first, _ := time.Parse(time.RFC3339Nano, a.Header.MadeAt)
		second, _ := time.Parse(time.RFC3339Nano, b.Header.MadeAt)
		if order := second.Compare(first); order != 0 {
			return order
		}
		return strings.Compare(b.Name, a.Name)
	})
	return backups, nil
}

// findBackup looks a backup up by its file name, only among those listed, so
// no other file can be reached.
func findBackup(folder, name string) (savedBackup, bool) {
	backups, err := listBackups(folder)
	if err != nil {
		return savedBackup{}, false
	}
	i := slices.IndexFunc(backups, func(b savedBackup) bool { return b.Name == name })
	if i < 0 {
		return savedBackup{}, false
	}
	return backups[i], true
}

// removeOldBackups deletes what is more than what is kept of this MUM's own
// backups, and what a stopped MUM left half written. Backups made by hand stay.
func removeOldBackups(folder string, settings backupSettings, now time.Time) error {
	backups, err := listBackups(folder)
	if err != nil {
		return err
	}
	keep := map[string]int{backupScheduled: settings.Keep, backupBeforeUpdate: backupsKeptBefore, backupBeforeRestore: backupsKeptBefore}
	for _, b := range backups {
		left, limited := keep[b.Header.Reason]
		if !limited || b.Header.Instance != settings.Instance {
			continue
		}
		if left > 0 {
			keep[b.Header.Reason]--
			continue
		}
		if err := os.Remove(filepath.Join(folder, b.Name)); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "mum-") || !strings.HasSuffix(entry.Name(), backupExtension+".part") {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
	return nil
}
