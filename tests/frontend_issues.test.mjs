import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/issues';");

const issue = (extra = {}) => ({
  id: 4, media_type: 'tv', tmdb_id: 1399, title: 'Thrones', year: 2011, poster_url: '/api/discover/images?ref=x', kind: 'audio',
  season: 2, episode: 5, status: 'open', reporter: 'member', mine: true, posts: 3, last_post_at: '2026-12-10T10:00:00.000000000Z',
  revision: 2, created_at: '2026-12-09T10:00:00.000000000Z', updated_at: '2026-12-10T10:00:00.000000000Z', ...extra,
});
const post = (extra = {}) => ({id: 1, kind: 'message', body: 'No sound', author: 'member', staff: false, mine: true, created_at: '2026-12-09T10:00:00.000000000Z', ...extra});

test('Issue adapters', async t => {
  const a = await load();

  await t.test('issues are strict and copy only known fields', () => {
    assert.deepEqual(a.parseIssue({...issue(), secret: 'x'}), issue());
    for (const bad of [issue({kind: 'smell'}), issue({status: 'closed'}), issue({poster_url: 'https://elsewhere/x.jpg'}), issue({media_type: 'movie'}),
      issue({episode: 0}), issue({reporter: ''}), issue({posts: -1})])
      assert.throws(() => a.parseIssue(bad), JSON.stringify(bad));
    assert.deepEqual(a.parseIssue(issue({media_type: 'movie', season: null, episode: null})).season, null);
    const page = a.parseIssuePage({issues: [issue()], next_before: 4});
    assert.equal(page.issues.length, 1);
    assert.throws(() => a.parseIssuePage({issues: Array(26).fill(issue()), next_before: null}));
  });

  await t.test('threads keep posts in order and check each post', () => {
    const thread = a.parseIssueThread({issue: issue(), posts: [post(), post({id: 2, kind: 'fixed', body: null, author: 'admin', staff: true, mine: false})]});
    assert.deepEqual(thread.posts.map(p => p.kind), ['message', 'fixed']);
    assert.equal(thread.posts[1].author, 'admin');
    for (const bad of [post({kind: 'deleted'}), post({body: null}), post({body: 'x'.repeat(2001)}), post({author: 5})])
      assert.throws(() => a.parseIssueThread({issue: issue(), posts: [bad]}), JSON.stringify(bad));
    assert.equal(a.parseIssueThread({issue: issue(), posts: [post({author: null})]}).posts[0].author, null);
  });

  await t.test('issues read as sentences', () => {
    assert.equal(a.issueWhere(issue()), 'Season 2 · Episode 5');
    assert.equal(a.issueWhere(issue({episode: null})), 'Season 2');
    assert.equal(a.issueWhere(issue({season: 0, episode: null})), 'Specials');
    assert.equal(a.issueWhere(issue({season: null, episode: null})), 'Whole show');
    assert.equal(a.issueWhere(issue({media_type: 'movie', season: null, episode: null})), null);
    assert.equal(a.ISSUE_KINDS.subtitles, 'Subtitles');
    assert.equal(a.ISSUE_STATUS.wont_fix, 'Won’t fix');
    assert.equal(a.postLine(post({kind: 'fixed', author: 'admin', mine: false})), 'admin marked this fixed');
    assert.equal(a.postLine(post({kind: 'fixed', author: 'admin', mine: true})), 'You marked this fixed');
    assert.equal(a.postLine(post({kind: 'reopened', author: null, mine: false})), 'Someone reopened this');
  });

  await t.test('what each person may do with an issue', () => {
    const open = a.parseIssue(issue());
    assert.deepEqual(a.statusActions(open, false), ['fixed']);
    assert.deepEqual(a.statusActions(open, true), ['fixed', 'wont_fix']);
    assert.deepEqual(a.statusActions(a.parseIssue(issue({status: 'fixed'})), false), ['open']);
    assert.deepEqual(a.statusActions(a.parseIssue(issue({status: 'wont_fix'})), true), ['open']);
    assert.deepEqual(a.statusActions(a.parseIssue(issue({mine: false})), false), []);
  });

  await t.test('reports are checked before sending', () => {
    assert.equal(a.issueInputProblem({media_type: 'movie', tmdb_id: 603, kind: 'audio', message: ' '}), 'Describe the problem.');
    assert.equal(a.issueInputProblem({media_type: 'tv', tmdb_id: 1399, kind: 'audio', episode: 3, message: 'x'}), 'Choose the season of that episode.');
    assert.equal(a.issueInputProblem({media_type: 'movie', tmdb_id: 603, kind: 'audio', message: 'x'.repeat(2001)}), 'Keep it to 2,000 characters.');
    assert.equal(a.issueInputProblem({media_type: 'movie', tmdb_id: 603, kind: 'video', message: 'Blocky picture'}), null);
    assert.equal(a.issuesPath({scope: 'all', status: 'open'}), '/api/issues?scope=all&status=open');
    assert.equal(a.issuesPath({media_type: 'movie', tmdb_id: 603}), '/api/issues?media_type=movie&tmdb_id=603');
    assert.equal(a.existingIssue({status: 409, payload: {error: {code: 'ISSUE_ALREADY_OPEN', details: {issue_id: 4}}}}), 4);
    assert.equal(a.existingIssue({status: 409, payload: {error: {code: 'ISSUE_ALREADY_OPEN', details: {issue_id: null}}}}), null);
    assert.equal(a.existingIssue(new Error('offline')), null);
  });
});
