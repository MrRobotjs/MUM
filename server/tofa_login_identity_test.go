package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestTofaVerifiedAccountsRejectDifferentOwners(t *testing.T) {
	f := newServiceLoginFixture(t)
	if _, err := f.s.writer.Exec("UPDATE provider_settings SET enabled=1 WHERE provider_id='tofa'"); err != nil {
		t.Fatal(err)
	}
	var servers []int64
	for _, name := range []string{"Tofa one", "Tofa two"} {
		r, err := f.s.writer.Exec("INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES(?,'tofa','http://tofa.invalid','key')", name)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		servers = append(servers, id)
	}
	accounts := []tofaVerifiedAccount{{server: servers[0], id: "01234567-89ab-4cde-8fab-0123456789ab"}, {server: servers[1], id: "11234567-89ab-4cde-8fab-0123456789ab"}}
	for _, account := range accounts {
		seedExternalService(t, f.s, account.server, account.id)
	}
	for _, account := range accounts {
		if err := f.s.write(t.Context(), func(tx *sql.Tx) error {
			_, _, err := resolveServiceAccount(t.Context(), tx, account.server, account.id, true)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	err := f.s.write(t.Context(), func(tx *sql.Tx) error {
		_, _, err := resolveTofaAccounts(context.Background(), tx, accounts)
		return err
	})
	if !errors.Is(err, errServiceAccountClaimed) {
		t.Fatalf("conflicting owners: %v", err)
	}
}

func TestTofaVerifiedAccountsLinkAndRejectIncomplete(t *testing.T) {
	f := newServiceLoginFixture(t)
	if _, err := f.s.writer.Exec("UPDATE provider_settings SET enabled=1 WHERE provider_id='tofa'"); err != nil {
		t.Fatal(err)
	}
	var accounts []tofaVerifiedAccount
	for i, name := range []string{"Tofa one", "Tofa two"} {
		r, err := f.s.writer.Exec("INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES(?,'tofa','http://tofa.invalid','key')", name)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		account := tofaVerifiedAccount{server: id, id: []string{"01234567-89ab-4cde-8fab-0123456789ab", "11234567-89ab-4cde-8fab-0123456789ab"}[i]}
		accounts = append(accounts, account)
		if i == 0 {
			seedExternalService(t, f.s, id, account.id)
		}
	}
	err := f.s.write(t.Context(), func(tx *sql.Tx) error { _, _, err := resolveTofaAccounts(t.Context(), tx, accounts); return err })
	if !errors.Is(err, errServiceAccountUnknown) {
		t.Fatal("missing account was accepted", err)
	}
	if n := countRows(t, f.s, "SELECT count(*) FROM service_links"); n != 0 {
		t.Fatal("partial links created", n)
	}
	seedExternalService(t, f.s, accounts[1].server, accounts[1].id)
	var owner string
	err = f.s.write(t.Context(), func(tx *sql.Tx) error {
		var err error
		owner, _, err = resolveTofaAccounts(t.Context(), tx, accounts)
		return err
	})
	if err != nil || owner == "" {
		t.Fatal("accounts not resolved", err)
	}
	if n := countRows(t, f.s, "SELECT count(*) FROM service_links WHERE user_uuid=? AND link_kind='owner'", owner); n != 2 {
		t.Fatal("accounts not linked to one profile", n)
	}
}
