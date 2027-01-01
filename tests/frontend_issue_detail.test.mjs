import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

test('issue detail shows the opening report in a separate card and artwork only when available', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; delete globalThis.issueFixture; delete globalThis.memberIssueView; for (const channel of channels) { channel.port1.close(); channel.port2.close(); } });
  const app = await loadFrontend(`import React from 'react'; import {renderToStaticMarkup} from 'react-dom/server'; import {IssuePage} from './src/pages/IssuePage'; export const render=()=>renderToStaticMarkup(React.createElement(IssuePage));`, { mock: {
    filter: s => s === '@tanstack/react-router' || /contexts\/(AuthContext|AlertContext)$|hooks\/(useIssues|useAccountDisplay)$|(components\/issues|^\.)\/IssueCard$/.test(s),
    module: s => s === '@tanstack/react-router' ? `import React from 'react'; export const Link=p=>React.createElement('a',{href:'#'},p.children); export const useParams=()=>({issueId:'4'}); export const useLocation=o=>o.select({pathname:'/issues/4',state:{}}); export const useRouter=()=>({history:{back(){}}}); export const useNavigate=()=>()=>{};`
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({isAdministrator:!globalThis.memberIssueView,hasPermission:p=>p==="review_issues"&&!globalThis.memberIssueView});'
      : /AlertContext$/.test(s) ? 'export const useAlerts=()=>({success(){},error(){}});'
      : /useAccountDisplay$/.test(s) ? "export const useAccountDisplay=()=>({timeZone:'America/Denver'});"
      : /useIssues$/.test(s) ? 'export const useIssueThread=()=>({data:globalThis.issueFixture,isLoading:false});export const useRefreshIssues=()=>()=>{};export const useIssueList=()=>({issues:[]});export const useIssuePostEdits=()=>({edits:[]});export const useIssuePostRevision=()=>({});export const useIssueDetailsEdits=()=>({edits:[]});'
      : `import React from 'react';export const IssuePicture=()=>React.createElement('span',{'data-picture':true},'artwork');export const IssueAbout=()=>null;export const IssueServerBadge=()=>null;export const IssueStatusPill=()=>null;export const MeTooButton=()=>null;export const PrivateMark=()=>null;`,
  }});
  const none = {statuses:[],edit:false,change_visibility:false,close_as_duplicate:false,change_progress:false,lock:false,delete:false,see_anonymous_reporter:false};
  const moderatorCan = {statuses:['fixed','not_planned','duplicate'],edit:true,change_visibility:true,close_as_duplicate:true,change_progress:true,lock:true,delete:true,see_anonymous_reporter:true};
  const reporterCan = {...none,statuses:['fixed'],edit:true,change_visibility:true,see_anonymous_reporter:true};
  const issue = {can:moderatorCan,id:4,subject:'Report title',status:'open',visibility:'public',created_at:'2026-01-01',mine:true,anonymous:false,reporter:'admin',followers:0,can_follow:false,following:false,can_post:true,media_type:null,tmdb_id:null,title:null};
  const post = (id, body) => ({id,kind:'message',body,author:'admin',mine:true,owner:false,role:null,reporter:true,actor_run:1,created_at:'2026-12-14T05:46:00Z'});
  globalThis.issueFixture = {follower_names:['Follower','Another follower'],participants:[{name:'Report author'},{name:'Reply author'}],issue:{...issue,followers:2},posts:[{...post(1,'Opening description'),role:{name:'Moderators',color:'#ff0000',icon:null,badge_style:'fill'}},{...post(2,'Later reply'),owner:true}]};
  let html = app.render();
  assert.doesNotMatch(html, /data-picture/);
  assert.equal((html.match(/Opening description/g) ?? []).length, 1);
  assert.match(html, /data-opening-report/);
  assert.match(html, /admin/);
  assert.ok(html.indexOf('Opening description') < html.indexOf('<ul'));
  assert.match(html, /Later reply/);
  assert.doesNotMatch(html, /Mentioned in/);
  assert.match(html, />Close issue</);
  const sidebar = html.indexOf('<aside')
  assert.ok(sidebar > html.indexOf('Send reply'));
  assert.match(html.slice(sidebar), />Me too<span data-slot="badge"[^>]*>2<\/span><\/h2>/);
  assert.match(html.slice(sidebar), />Participants<span data-slot="badge"[^>]*>2<\/span><\/h2>/);
  assert.doesNotMatch(html.slice(sidebar), /person has this too|Followers<\/summary>/);
  assert.match(html.slice(sidebar), /Report author/);
  assert.match(html.slice(sidebar), /Reply author/);
  assert.match(html.slice(sidebar), /<li[^>]*title="Follower"><span class="account-avatar"/);
  assert.match(html.slice(sidebar), /<li[^>]*title="Another follower"><span class="account-avatar"/);
  assert.doesNotMatch(html.slice(sidebar), /Anonymous/);
  assert.match(html.slice(sidebar), /<li[^>]*title="Report author"><span class="account-avatar"/);
  assert.match(html.slice(sidebar), /Lock conversation/);
  assert.match(html.slice(sidebar), /Delete issue/);

  assert.match(html, /aria-label="Choose closure reason"/);
  assert.match(html, />Comments</);
  assert.match(html, /aria-label="Sort comments"/);
  assert.equal((html.match(/<article/g) ?? []).length, 2);
  assert.equal((html.match(/>Author</g) ?? []).length, 2);
  for (const article of html.match(/<article[^>]*>/g) ?? []) {
    assert.match(article, /border-primary\/30/);
  }
  // The author's highest role shows as its own badge; nobody gets a permission badge.
  assert.equal((html.match(/>Moderators</g) ?? []).length, 1);
  assert.doesNotMatch(html, />Admin</);
  // The owner of MUM is marked as such, like on the Users page.
  assert.equal((html.match(/>Owner</g) ?? []).length, 1);
  assert.match(html, /<span[^>]*title="You reported this issue\."[^>]*>Author<\/span>/);
  assert.doesNotMatch(html, /data-slot="tooltip-trigger"/);
  assert.equal((html.match(/<time [^>]*title="Dec 13, 2026, 10:46 PM MST"/g) ?? []).length, 2);

  assert.match(html, /aria-label="More issue actions"/);
  assert.doesNotMatch(html, /View issue edit history/);
  assert.doesNotMatch(html, /Opening post actions|Comment actions|Last edited by/);
  assert.ok(html.indexOf('More issue actions') < html.indexOf('data-opening-report'));
  globalThis.issueFixture = {follower_names:[],participants:[{name:'admin'}],issue:{...issue,media_type:'movie',tmdb_id:123,title:'Film',poster_url:'/poster',has_details_edits:true},posts:[post(1,'Opening description')]};
  html = app.render();
  assert.match(html, /data-picture/);
  assert.match(html, /data-icon="clock-rotate-left"/);
  assert.ok(html.indexOf('View issue edit history') < html.indexOf('More issue actions'));
  assert.equal((html.match(/Opening description/g) ?? []).length, 1);
  assert.doesNotMatch(html, />Comments</);
  assert.match(html, />Me too<span data-slot="badge"[^>]*>0<\/span><\/h2>/);
  globalThis.issueFixture = {follower_names:[],participants:[{name:'admin'}],issue,posts:[{...post(1,null),kind:'fixed',duplicate_of:null},post(2,'Later reply')]};
  html = app.render();
  assert.match(html, /closed this as completed/);
  assert.match(html, /data-issue-event/);
  assert.match(html, /data-issue-event[\s\S]*?<time [^>]*title="Dec 13, 2026, 10:46 PM MST"/);
  assert.match(html, /data-icon="circle-check"/);
  assert.ok(html.indexOf('Later reply') > html.indexOf('<ul'));
  globalThis.issueFixture = {follower_names:[],participants:[{name:'admin'}],issue:{...issue,status:'fixed',can:{...moderatorCan,statuses:['open','not_planned','duplicate']}},posts:[post(1,'Opening description')]};
  html = app.render();
  assert.match(html, /Reopen issue/);
  assert.match(html, /aria-label="Choose reopen status"/);
  globalThis.issueFixture = {follower_names:[],participants:[{name:'admin'}],issue,posts:[post(1,'Opening description'),{...post(2,null),kind:'duplicate',duplicate_of:2,duplicate_subject:'Original report',duplicate_status:'fixed',duplicate_progress:'backlog'}]};
  html = app.render();
  assert.match(html, /Original report #2/);
  assert.match(html, /data-icon="circle-check"/);
  const events = Array.from({length:7}, (_, i) => ({...post(i + 2, null), kind: i % 2 ? 'reopened' : 'fixed'}));
  globalThis.issueFixture = {follower_names:[],participants:[{name:'admin'}],issue,posts:[post(1,'Opening description'),...events]};
  html = app.render();
  assert.match(html, /3 earlier status changes by/);
  assert.equal((html.match(/data-issue-event/g) ?? []).length, 4);
  globalThis.memberIssueView = true;
  globalThis.issueFixture = {follower_names:[],participants:[{name:'reporter'},{name:'member'}],issue:{...issue,mine:false,can:none},posts:[
    {...post(1,'Someone else’s report'),author:'reporter',mine:false,role:null,revision:2,last_editor:'Anonymous'},
    {...post(2,'My reply'),author:'member',role:null,reporter:false,revision:1,can_edit:true},
    {...post(3,'Someone else’s reply'),author:'guest',mine:false,role:null,reporter:false},
  ]};
  html = app.render();
  assert.doesNotMatch(html, /aria-label="Opening post actions"/);
  assert.equal((html.match(/aria-label="Comment actions"/g) ?? []).length, 1);
  assert.equal((html.match(/title="Last edited by Anonymous"/g) ?? []).length, 1);
  const [report, reply, otherReply] = html.match(/<article[^>]*>/g);
  assert.doesNotMatch(report, /border-primary\/30/);
  assert.match(reply, /border-primary\/30/);
  assert.doesNotMatch(otherReply, /border-primary\/30/);

  globalThis.issueFixture = {follower_names:['Public follower'],anonymous_followers:5,participants:[{name:'admin'}],issue:{...issue,followers:6,can:reporterCan},posts:[post(1,'Opening description')]};
  html = app.render();
  assert.match(html, />Me too<span data-slot="badge"[^>]*>6<\/span><\/h2>/);
  const people = html.slice(html.indexOf('<aside'), html.indexOf('</section>', html.indexOf('<aside')));
  assert.match(people, /Public follower/);
  assert.match(people, /class="account-avatar [^"]*" aria-hidden="true">5<\/span>/);
  assert.equal((people.match(/>Anonymous</g) ?? []).length, 1);
  assert.equal((people.match(/<li\b/g) ?? []).length, 2);
  assert.ok(people.indexOf('Public follower') < people.indexOf('Anonymous'));
  const close = html.match(/<button[^>]*data-slot="button"[^>]*>(?:(?!<button)[\s\S])*?>Close issue<\/button>/)?.[0];
  assert.ok(close);
  assert.doesNotMatch(close, /rounded-r-none/);
  assert.doesNotMatch(html, /Choose closure reason/);
  globalThis.issueFixture = {...globalThis.issueFixture,issue:{...issue,status:'fixed',can:{...reporterCan,statuses:['open']}}};
  html = app.render();
  assert.match(html, />Reopen issue<\/button>/);
  assert.doesNotMatch(html, /Choose reopen status/);

  globalThis.issueFixture = {follower_names:[],participants:[{name:'admin'}],issue:{...issue,status:'fixed',can:{...reporterCan,statuses:[]}},posts:[post(1,'Opening description'),
    {...post(2,null),kind:'duplicate',duplicate_of:9,duplicate_private:true,duplicate_status:'open',duplicate_progress:'backlog'}]};
  html = app.render();
  assert.match(html, /duplicate of <svg[^>]*data-icon="circle-dot"[\s\S]*?<\/svg> <span>Private Issue #9<\/span>/);
  assert.match(html, /Send reply/);
  assert.doesNotMatch(html, /Reopen issue/);
  assert.doesNotMatch(html, /Lock conversation/);
  assert.doesNotMatch(html, /Delete issue/);
  globalThis.issueFixture.issue = {...globalThis.issueFixture.issue,conversation_locked:true,can_post:false};
  html = app.render();
  assert.match(html, /Conversation locked/);
  assert.doesNotMatch(html, /Send reply/);
  globalThis.issueFixture = {follower_names:[],participants:[{name:'admin'}],issue:{...issue,can:reporterCan},posts:[post(1,'Opening description'),{
    ...post(2,null),kind:'marked_duplicate',duplicate_of:null,duplicate_source:{id:39,visibility:'private',subject:null,status:'open',progress:'backlog'},
  }]};
  html = app.render();
  assert.match(html, /marked <svg[^>]*data-icon="circle-dot"[\s\S]*?<\/svg> <span>Private Issue #39<\/span> as a duplicate of this issue/);
  const visibleSource = {id:39,visibility:'private',subject:'Private report title',status:'open',progress:'backlog'};
  globalThis.issueFixture.posts[1].duplicate_source = visibleSource;
  html = app.render();
  assert.match(html, /marked <svg[^>]*data-icon="circle-dot"[\s\S]*?<\/svg> <a[^>]*>Private report title #39<\/a> as a duplicate of this issue/);
  globalThis.issueFixture.posts.push(
    {...post(3,'See #39, #40, other#39 and #39xyz'),mentioned_issues:[39]},
    {...post(4,null),kind:'mentioned',mention_source:{id:39,visibility:'public',subject:'Referenced from here',status:'open',progress:'backlog'}},
    {...post(5,null),kind:'unmarked_duplicate',duplicate_source:visibleSource},
    {...post(6,null),kind:'unmarked_duplicate',duplicate_source:{id:40,visibility:'private',subject:null,status:'open',progress:'backlog'}},
  );
  html = app.render();
  assert.match(html, /See <a[^>]*>#39<\/a>, #40, other#39 and #39xyz/);
  assert.match(html, /mentioned this in <svg[\s\S]*?<\/svg> <a[^>]*>Referenced from here #39<\/a> · /);
  assert.match(html, /aria-expanded="false"[^>]*>[\s\S]*?Mentioned in<span[^>]*>1<\/span>/);
  assert.ok(html.indexOf('Mentioned in') > html.indexOf('Opening description'));
  assert.ok(html.indexOf('Mentioned in') < html.indexOf('>Comments<'));
  assert.doesNotMatch(html, /Load more mentions/);
  assert.match(html, /unmarked <svg[^>]*data-icon="circle-dot"[\s\S]*?<\/svg> <a[^>]*>Private report title #39<\/a> as a duplicate of this issue/);
  assert.match(html, /unmarked <svg[^>]*data-icon="circle-dot"[\s\S]*?<\/svg> <span>Private Issue #40<\/span> as a duplicate of this issue/);
  assert.match(html, /class="[^"]*flex-row[^"]*justify-end[^"]*">(?:(?!<\/div>)[\s\S])*?Send reply/);
  globalThis.issueFixture.posts.push(...Array.from({length: 11}, (_, index) => ({
    ...post(7 + index, null),kind:'mentioned',mention_source:{id:39 + index,visibility:'public',subject:`Mention source ${index}`,status:'open',progress:'backlog'},
  })));
  html = app.render();
  assert.match(html, /Mentioned in<span[^>]*>10\+<\/span>/);
  globalThis.issueFixture.posts = [post(1,'Opening description'), {
    ...post(2,null),kind:'mentioned',mention_source:{id:10,visibility:'private',subject:null,status:'open',progress:'backlog'},
  }];
  html = app.render();
  assert.match(html, /Mentioned in<span[^>]*>1<\/span>/);
  assert.match(html, /mentioned this in <svg[^>]*data-icon="circle-dot"[\s\S]*?<\/svg> <span>Private Issue #10<\/span>/);
  const reporterAvatar = '/api/service-avatars/12?s=fixture';
  const reporterPost = {author:'Reporter',mine:true,role:null,reporter:true,author_avatar_url:reporterAvatar};
  globalThis.issueFixture = {follower_names:[],participants:[{name:'Reporter',avatar_url:reporterAvatar},{name:'admin'}],
    issue:{...issue,anonymous:true,mine:true,can:reporterCan},posts:[{...post(1,'Opening description'),...reporterPost},{...post(2,'Reporter reply'),...reporterPost},{...post(3,'Admin reply'),mine:false,reporter:false}]};
  html = app.render();
  assert.equal((html.match(/name hidden from members/g) ?? []).length, 2);
  // MUM accounts show their own avatar, never a picture from a linked server account.
  assert.doesNotMatch(html, /\/api\/service-avatars\//);
  const memberPosts = globalThis.issueFixture.posts.map(entry => entry.reporter ? {...entry,author:'Anonymous',author_avatar_url:undefined,mine:false} : entry);
  globalThis.issueFixture = {...globalThis.issueFixture, issue:{...issue,anonymous:true,mine:false,can:none}, participants:[{name:'Anonymous'},{name:'admin'}], posts:memberPosts};
  html = app.render();
  assert.doesNotMatch(html, /name hidden from members|service-avatars/);
});
