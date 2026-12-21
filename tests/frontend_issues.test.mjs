import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/issues';");

const issue = (extra = {}) => ({
  id: 4, subject: 'No sound', kind: 'audio', visibility: 'public', anonymous: false,
  media_type: 'tv', tmdb_id: 1399, title: 'Thrones', year: 2011, poster_url: '/api/discover/images?ref=x',
  season: 2, episode: 5, server_id: 3, server: 'Plex Home', service_type: 'plex', server_color: null, status: 'open', progress: 'backlog', duplicate_of: null, reporter: 'member', mine: true, can_post: true, conversation_locked: false,
  followers: 0, following: false, can_follow: false, posts: 3, last_post_at: '2026-12-10T10:00:00.000000000Z', revision: 2, created_at: '2026-12-09T10:00:00.000000000Z', updated_at: '2026-12-10T10:00:00.000000000Z', ...extra,
});
const general = (extra = {}) => issue({subject: 'Can’t connect', kind: 'connection', media_type: null, tmdb_id: null, title: null, year: null, poster_url: null, season: null, episode: null, ...extra});
const post = (extra = {}) => ({id: 1, kind: 'message', body: 'No sound', duplicate_of: null, author: 'member', owner: false, role: null, reporter: true, actor_run: 1, mine: true, created_at: '2026-12-09T10:00:00.000000000Z', ...extra});

test('Issue adapters', async t => {
  const a = await load();

  await t.test('issues are strict and copy only known fields', () => {
    assert.deepEqual(a.parseIssue({...issue(), secret: 'x'}), issue());
    assert.equal(a.parseIssue(issue({server_color: '#123456'})).server_color, '#123456');
    assert.deepEqual(a.parseIssue(general()), general());
    assert.deepEqual(a.parseIssue(general({server_id: null, server: null, service_type: null})).server, null);
    for (const bad of [issue({kind: 'smell'}), issue({kind: 'connection'}), general({kind: 'audio'}), issue({status: 'closed'}), issue({poster_url: 'https://elsewhere/x.jpg'}),
      issue({media_type: 'movie'}), issue({episode: 0}), issue({reporter: ''}), issue({posts: -1}), issue({subject: ''}), issue({subject: 'x'.repeat(121)}),
      issue({visibility: 'everyone'}), general({kind: 'account'}), general({title: 'Thrones'}), issue({server_id: 3, server: null}), issue({server_color: 'not-a-color'}), issue({server_id: null, server: null, service_type: null, server_color: '#123456'}), issue({can_post: 'yes'}),
      issue({duplicate_of: 3}), issue({status: 'duplicate', duplicate_of: 4}), issue({followers: -1}), issue({following: 'yes'}), issue({can_follow: 1})])
      assert.throws(() => a.parseIssue(bad), JSON.stringify(bad));
    assert.deepEqual(a.parseIssue(issue({media_type: 'movie', season: null, episode: null})).season, null);
    assert.equal(a.parseIssue(general({kind: 'account', visibility: 'private'})).visibility, 'private');
    assert.equal(a.parseIssue(issue({status: 'duplicate', duplicate_of: 3})).duplicate_of, 3);
    // The original may be gone.
    assert.equal(a.parseIssue(issue({status: 'duplicate'})).duplicate_of, null);
    assert.equal(a.parseIssue(issue({followers: 2, following: true})).followers, 2);
    const page = a.parseIssuePage({issues: [issue()], next_before: 4});
    assert.equal(page.issues.length, 1);
    assert.throws(() => a.parseIssuePage({issues: Array(26).fill(issue()), next_before: null}));
  });

  await t.test('threads keep posts in order and check each post', () => {
    const thread = a.parseIssueThread({issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [post(), post({id: 2, kind: 'fixed', body: null, author: 'admin', role: {name: 'Moderators', color: '#ff0000', icon: null, badge_style: 'fill'}, mine: false})]});
    assert.deepEqual(thread.posts.map(p => p.kind), ['message', 'fixed']);
    // A post shows its author's highest role, drawn like every other role badge.
    assert.deepEqual(thread.posts[1].role, {name: 'Moderators', color: '#ff0000', icon: null, badge_style: 'fill'});
    assert.equal(thread.posts[0].role, null);
    assert.equal(a.parseIssueThread({issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [post({owner: true})]}).posts[0].owner, true);
    assert.throws(() => a.parseIssueThread({issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [post({owner: 'yes'})]}));
    assert.throws(() => a.parseIssueThread({issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [post({role: {color: '#fff'}})]}));
    assert.equal(thread.posts[1].author, 'admin');
    assert.deepEqual(thread.participants, [{name:'member'}]);
    const withFollowers = {...thread, issue: issue({followers: 2}), follower_names: ['Public follower'], anonymous_followers: 1};
    assert.equal(a.parseIssueThread(withFollowers).anonymous_followers, 1);
    assert.throws(() => a.parseIssueThread({...withFollowers, anonymous_followers: 2}));

    assert.throws(() => a.parseIssueThread({issue: issue(), can_reopen: false, participants: [5], posts: []}));
    assert.equal(a.parseIssueThread({issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [post({kind: 'duplicate', body: null, duplicate_of: 3})]}).posts[0].duplicate_of, 3);
    for (const bad of [post({kind: 'deleted'}), post({body: null}), post({kind: 'progress', body: 'unknown'}), post({body: 'x'.repeat(2001)}), post({author: 5}), post({actor_run: 0}), post({actor_run: 'same'}), post({duplicate_of: 3}), post({kind: 'duplicate', body: null, duplicate_of: 0})])
      assert.throws(() => a.parseIssueThread({issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [bad]}), JSON.stringify(bad));
    assert.equal(a.parseIssueThread({issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [post({author: null})]}).posts[0].author, null);
  });

  await t.test('issue references keep redacted status and discard extra source fields', () => {
    const reference = {id: 39, visibility: 'private', subject: null, status: 'open', progress: 'backlog'};
    for (const [kind, field] of [['marked_duplicate', 'duplicate_source'], ['mentioned', 'mention_source']]) {
      const event = post({kind, body: null, [field]: {...reference, reporter: 'hidden'}});
      const thread = {issue: issue(), can_reopen: false, participants: [{name:'member'}], posts: [event]};
      assert.deepEqual(a.parseIssueThread(thread).posts[0][field], reference);
      for (const source of [undefined, {...reference, id: 0}, {...reference, visibility: 'unknown'}, {...reference, status: null}])
        assert.throws(() => a.parseIssueThread({...thread, posts: [{...event, [field]: source}]}));
    }
  });

  await t.test('issues read as sentences', () => {
    assert.equal(a.issueWhere(issue()), 'Season 2 · Episode 5');
    assert.equal(a.issueWhere(issue({episode: null})), 'Season 2');
    assert.equal(a.issueWhere(issue({season: 0, episode: null})), 'Specials');
    assert.equal(a.issueWhere(issue({season: null, episode: null})), 'Whole show');
    assert.equal(a.issueWhere(issue({media_type: 'movie', season: null, episode: null})), null);
    assert.equal(a.issueWhere(general()), null);
    assert.equal(a.ISSUE_KINDS.subtitles, 'Subtitles');
    assert.equal(a.ISSUE_KINDS.connection, 'Can’t connect');
    assert.deepEqual(a.issueKinds(true), ['video', 'audio', 'subtitles', 'other']);
    assert.deepEqual(a.issueKinds(false), ['playback', 'connection', 'account', 'requests', 'other']);
    assert.equal(a.ISSUE_STATUS.not_planned, 'Not planned');
    assert.equal(a.postLine(post({kind: 'fixed', author: 'admin', mine: false})), 'admin closed this as completed');
    assert.equal(a.postLine(post({kind: 'fixed', author: 'admin', mine: true})), 'You closed this as completed');
    assert.equal(a.postLine(post({kind: 'reopened', author: null, mine: false})), 'Someone reopened this');
    assert.equal(a.ISSUE_STATUS.duplicate, 'Duplicate');
    assert.equal(a.postLine(post({kind: 'duplicate', body: null, duplicate_of: 3, author: 'admin', mine: false})), 'admin closed this as a duplicate of #3');
    assert.equal(a.postLine(post({kind: 'duplicate', body: null, author: 'admin', mine: false})), 'admin closed this as a duplicate');
    assert.equal(a.meTooLine(0), null);
    assert.equal(a.meTooLine(1), '1 person has this too');
    assert.equal(a.meTooLine(3), '3 people have this too');
  });

  await t.test('what each person may do with an issue', () => {
    const open = a.parseIssue(issue());
    assert.deepEqual(a.statusActions(open, false), ['fixed']);
    assert.deepEqual(a.statusActions(open, true), ['fixed', 'not_planned']);
    assert.deepEqual(a.statusActions(a.parseIssue(issue({status: 'fixed'})), false), []);
    assert.deepEqual(a.statusActions(a.parseIssue(issue({status: 'fixed'})), false, true), ['open']);
    assert.deepEqual(a.statusActions(a.parseIssue(issue({status: 'not_planned'})), true), ['open']);
    assert.deepEqual(a.statusActions(a.parseIssue(issue({status: 'duplicate', duplicate_of: 3})), true), ['open']);
    // A follower may reply but not change the issue.
    const followed = a.parseIssue(issue({mine: false, following: true}));
    assert.deepEqual(a.statusActions(followed, false), []);
    assert.equal(a.canChangeVisibility(followed), false);
    assert.equal(a.canCloseAsDuplicate(open, true), true);
    assert.equal(a.canCloseAsDuplicate(open, false), false);
    assert.equal(a.canCloseAsDuplicate(a.parseIssue(issue({status: 'fixed'})), true), false);
    assert.equal(a.issueNumber('#12'), 12);
    assert.equal(a.issueNumber(' 7 '), 7);
    for (const bad of ['', '#', 'x', '0', '1.5', '-3', '99999999999999999999']) assert.equal(a.issueNumber(bad), null, bad);
    // A reader of someone else's public issue can't change it.
    assert.deepEqual(a.statusActions(a.parseIssue(issue({mine: false, can_post: false})), false), []);
    assert.equal(a.canChangeVisibility(a.parseIssue(issue())), true);
    assert.equal(a.canChangeVisibility(a.parseIssue(general({kind: 'account', visibility: 'private'}))), false);
    assert.equal(a.canChangeVisibility(a.parseIssue(issue({can_post: false, mine: false}))), false);
  });

  await t.test('reports are checked before sending', () => {
    const base = {subject: 'No sound', kind: 'audio', visibility: 'public', anonymous: false, media_type: 'movie', tmdb_id: 603, message: 'x'};
    assert.equal(a.issueInputProblem({...base, message: ' '}), 'Describe the problem.');
    assert.equal(a.issueInputProblem({...base, subject: ' '}), 'Give it a subject.');
    assert.equal(a.issueInputProblem({...base, subject: 'x'.repeat(121)}), 'Keep the subject to 120 characters.');
    assert.equal(a.issueInputProblem({...base, media_type: 'tv', tmdb_id: 1399, episode: 3}), 'Choose the season of that episode.');
    assert.equal(a.issueInputProblem({...base, message: 'x'.repeat(2001)}), 'Keep it to 2,000 characters.');
    assert.equal(a.issueInputProblem({...base, kind: 'connection'}), 'Choose what’s wrong with the title.');
    assert.equal(a.issueInputProblem({subject: 'Offline', kind: 'audio', visibility: 'public', anonymous: false, message: 'x'}), 'Choose what the issue is about.');
    assert.equal(a.issueInputProblem({...base, message: 'Blocky picture'}), null);
    assert.equal(a.issueInputProblem({subject: 'Offline', kind: 'connection', visibility: 'private', anonymous: true, server_id: 3, message: 'x'}), null);
    assert.equal(a.issuesPath({scope: 'mine', status: 'open'}), '/api/issues?scope=mine&status=open');
    assert.equal(a.issuesPath({media_type: 'movie', tmdb_id: 603}), '/api/issues?media_type=movie&tmdb_id=603');
  });

  await t.test('issues like the one being reported come from the server, checked', () => {
    assert.equal(a.similarIssuesPath(' Buffering on TV ', null), '/api/issues/similar?subject=Buffering+on+TV');
    assert.equal(a.similarIssuesPath('', {media_type: 'movie', tmdb_id: 603}), '/api/issues/similar?subject=&media_type=movie&tmdb_id=603');
    assert.equal(a.similarIssuesPath(' ', null), null);
    assert.equal(a.parseSimilarIssues({issues: [issue()]}).length, 1);
    assert.throws(() => a.parseSimilarIssues({issues: Array(6).fill(issue())}));
    assert.throws(() => a.parseSimilarIssues({issues: null}));
  });

  await t.test('servers to name come from the server, checked', () => {
    assert.deepEqual(a.parseIssueServers({servers: [{id: 3, name: 'Plex Home', service_type: 'plex', extra: 1}]}), [{id: 3, name: 'Plex Home', service_type: 'plex'}]);
    assert.throws(() => a.parseIssueServers({servers: [{id: 0, name: 'x', service_type: 'plex'}]}));
    assert.throws(() => a.parseIssueServers({servers: null}));
  });
});
