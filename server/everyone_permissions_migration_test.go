package main

import "testing"

// What @everyone already holds, and which of it needs a MUM password, stays
// when @everyone may hold every permission.
func TestEveryoneKeepsItsPermissionsAcrossTheMigration(t *testing.T) {
	s := storeBefore(t, "131", `DELETE FROM everyone_permissions;
INSERT INTO everyone_permissions VALUES('request_movies'),('request_series'),('report_issues');
INSERT INTO everyone_password_grants VALUES('request_series');`)
	var held, password string
	if err := s.reader.QueryRow(`SELECT (SELECT group_concat(permission_id,',') FROM (SELECT permission_id FROM everyone_permissions ORDER BY permission_id)),
	 (SELECT group_concat(permission_id,',') FROM everyone_password_grants)`).Scan(&held, &password); err != nil {
		t.Fatal(err)
	}
	if held != "report_issues,request_movies,request_series" || password != "request_series" {
		t.Fatal(held, password)
	}
	activityExec(t, s, "INSERT INTO everyone_permissions VALUES('admin')")
}
