import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/issues';");

const issue = (extra = {}) => ({
  id: 4, subject: 'No sound', kind: 'audio', visibility: 'public', anonymous: false,
  media_type: 'tv', tmdb_id: 1399, album_id: null, artist: null, title: 'Thrones', year: 2011, poster_url: '/api/discover/images?ref=x',
  season: 2, episode: 5, disc: null, track: null, server_id: 3, server: 'Plex Home', service_type: 'plex', server_color: null, status: 'open', progress: 'backlog', duplicate_of: null, reporter: 'member', mine: true, can_post: true, conversation_locked: false,
  followers: 0, following: false, can_follow: false, posts: 3, last_post_at: '2026-12-10T10:00:00.000000000Z', revision: 2, created_at: '2026-12-09T10:00:00.000000000Z', updated_at: '2026-12-10T10:00:00.000000000Z', ...extra,
});
const general = (extra = {}) => issue({subject: 'Can’t connect', kind: 'connection', media_type: null, tmdb_id: null, title: null, year: null, poster_url: null, season: null, episode: null, ...extra});
const ALBUM = '0da340a0-6ad7-4fc2-a272-6f94393a7831';
const albumIssue = (extra = {}) => issue({media_type: 'album', tmdb_id: null, album_id: ALBUM, artist: 'Frank Ocean', title: 'Blonde', year: 2016, season: null, episode: null, ...extra});
const can = (extra = {}) => ({statuses: [], edit: false, change_visibility: false, close_as_duplicate: false, change_progress: false, lock: false, delete: false, see_anonymous_reporter: false, ...extra});
const threadIssue = (extra = {}) => ({...issue(), can: can(), ...extra});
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

  await t.test('an issue can be about an album', () => {
    assert.deepEqual(a.parseIssue(albumIssue()), albumIssue());
    for (const bad of [albumIssue({kind: 'video'}), albumIssue({album_id: '603'}), albumIssue({tmdb_id: 603}), albumIssue({season: 1}), issue({album_id: ALBUM}), general({album_id: ALBUM}), general({artist: 'x'})])
      assert.throws(() => a.parseIssue(bad), JSON.stringify(bad));
    assert.equal(a.issueWhere(albumIssue()), null);
    assert.deepEqual(a.parseIssue(albumIssue({disc: 1, track: 3})), albumIssue({disc: 1, track: 3}));
    for (const bad of [albumIssue({track: 3}), albumIssue({disc: 1}), albumIssue({disc: 1, track: 0}), issue({disc: 1, track: 3}), general({disc: 1, track: 3})])
      assert.throws(() => a.parseIssue(bad), JSON.stringify(bad));
    assert.equal(a.issueWhere(albumIssue({disc: 1, track: 3})), 'Track 3');
    assert.equal(a.issueWhere(albumIssue({disc: 2, track: 1})), 'Disc 2 · Track 1');
    assert.deepEqual(a.issueTitle(albumIssue()), {media_type: 'album', album_id: ALBUM});
    assert.deepEqual(a.issueTitle(issue()), {media_type: 'tv', tmdb_id: 1399});
    assert.equal(a.issueTitle(general()), null);
    assert.deepEqual(a.issueKinds('album'), ['audio', 'other']);
    assert.deepEqual(a.issueKinds('movie'), ['video', 'audio', 'subtitles', 'other']);
    const report = {subject: 'Skips', kind: 'audio', visibility: 'public', anonymous: false, media_type: 'album', album_id: ALBUM, message: 'x'};
    assert.equal(a.issueInputProblem(report), null);
    assert.equal(a.issueInputProblem({...report, kind: 'subtitles'}), 'Choose what’s wrong with the title.');
    assert.equal(a.issuesPath({media_type: 'album', album_id: ALBUM, status: 'open'}), `/api/issues?status=open&media_type=album&album_id=${ALBUM}`);
    assert.equal(a.similarIssuesPath('', {media_type: 'album', album_id: ALBUM}), `/api/issues/similar?subject=&media_type=album&album_id=${ALBUM}`);
  });

  await t.test('threads keep posts in order and check each post', () => {
    const thread = a.parseIssueThread({issue: threadIssue(), participants: [{name:'member'}], posts: [post(), post({id: 2, kind: 'fixed', body: null, author: 'admin', role: {name: 'Moderators', color: '#ff0000', icon: null, badge_style: 'fill'}, mine: false})]});
    assert.deepEqual(thread.posts.map(p => p.kind), ['message', 'fixed']);
    // A post shows its author's highest role, drawn like every other role badge.
    assert.deepEqual(thread.posts[1].role, {name: 'Moderators', color: '#ff0000', icon: null, badge_style: 'fill'});
    assert.equal(thread.posts[0].role, null);
    assert.equal(a.parseIssueThread({issue: threadIssue(), participants: [{name:'member'}], posts: [post({owner: true})]}).posts[0].owner, true);
    assert.throws(() => a.parseIssueThread({issue: threadIssue(), participants: [{name:'member'}], posts: [post({owner: 'yes'})]}));
    assert.throws(() => a.parseIssueThread({issue: threadIssue(), participants: [{name:'member'}], posts: [post({role: {color: '#fff'}})]}));
    assert.equal(thread.posts[1].author, 'admin');
    assert.deepEqual(thread.participants, [{name:'member'}]);
    const withFollowers = {...thread, issue: threadIssue({followers: 2}), follower_names: ['Public follower'], anonymous_followers: 1};
    assert.equal(a.parseIssueThread(withFollowers).anonymous_followers, 1);
    assert.throws(() => a.parseIssueThread({...withFollowers, anonymous_followers: 2}));

    assert.throws(() => a.parseIssueThread({issue: threadIssue(), participants: [5], posts: []}));
    assert.equal(a.parseIssueThread({issue: threadIssue(), participants: [{name:'member'}], posts: [post({kind: 'duplicate', body: null, duplicate_of: 3})]}).posts[0].duplicate_of, 3);
    for (const bad of [post({kind: 'deleted'}), post({body: null}), post({kind: 'progress', body: 'unknown'}), post({body: 'x'.repeat(2001)}), post({author: 5}), post({actor_run: 0}), post({actor_run: 'same'}), post({duplicate_of: 3}), post({kind: 'duplicate', body: null, duplicate_of: 0})])
      assert.throws(() => a.parseIssueThread({issue: threadIssue(), participants: [{name:'member'}], posts: [bad]}), JSON.stringify(bad));
    assert.equal(a.parseIssueThread({issue: threadIssue(), participants: [{name:'member'}], posts: [post({author: null})]}).posts[0].author, null);
  });

  await t.test('issue references keep redacted status and discard extra source fields', () => {
    const reference = {id: 39, visibility: 'private', subject: null, status: 'open', progress: 'backlog'};
    for (const [kind, field] of [['marked_duplicate', 'duplicate_source'], ['mentioned', 'mention_source']]) {
      const event = post({kind, body: null, [field]: {...reference, reporter: 'hidden'}});
      const thread = {issue: threadIssue(), participants: [{name:'member'}], posts: [event]};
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
    assert.deepEqual(a.issueKinds('tv'), ['video', 'audio', 'subtitles', 'other']);
    assert.deepEqual(a.issueKinds(null), ['playback', 'connection', 'account', 'requests', 'other']);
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

  await t.test('the thread says what the person may do with the issue', () => {
    const moderator = can({statuses: ['fixed', 'not_planned', 'duplicate'], edit: true, change_visibility: true, close_as_duplicate: true, change_progress: true, lock: true, delete: true, see_anonymous_reporter: true});
    const thread = a.parseIssueThread({issue: threadIssue({can: {...moderator, secret: true}}), participants: [], posts: []});
    assert.deepEqual(thread.issue.can, moderator);
    assert.deepEqual(a.parseIssueThread({issue: threadIssue({can: can({statuses: ['open']})}), participants: [], posts: []}).issue.can.statuses, ['open']);
    // A list of issues carries no flags; only the thread does.
    assert.equal('can' in a.parseIssue(threadIssue()), false);
    for (const bad of [undefined, can({statuses: ['closed']}), can({statuses: ['open', 'open']}), can({statuses: 'open'}), can({lock: 'yes'}), {...can(), delete: undefined}])
      assert.throws(() => a.parseIssueThread({issue: threadIssue({can: bad}), participants: [], posts: []}), JSON.stringify(bad));
    assert.equal(a.issueNumber('#12'), 12);
    assert.equal(a.issueNumber(' 7 '), 7);
    for (const bad of ['', '#', 'x', '0', '1.5', '-3', '99999999999999999999']) assert.equal(a.issueNumber(bad), null, bad);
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
