INSERT INTO admin_permissions(id,name,description) VALUES
 ('delete_issues','delete_issues','Can delete issues they can read.'),
 ('reveal_anonymous_reporters','reveal_anonymous_reporters','Can see hidden reporter and follower names on issues they can read.'),
 ('review_issues','review_issues','Can read private issues, edit issues and replies, change status and progress, lock conversations and receive issue notifications.');
UPDATE admin_permissions SET description='Can report, review and delete all issues and see hidden reporter and follower names.' WHERE id='manage_issues';
