import test from 'node:test';
import assert from 'node:assert/strict';
import {loadFrontend} from './frontendLoader.mjs';
test('shared breadcrumbs retain admin episode links and root pages',async()=>{
 const {generateBreadcrumbs:b}=await loadFrontend("export * from './src/components/layout/breadcrumbs';");
 assert.deepEqual(b('/home'),[{label:'Home',href:'/home'}]);
 assert.deepEqual(b('/account'),[{label:'Account Settings',href:'/account'}]);
 assert.deepEqual(b('/profile'),[{label:'Profile',href:'/profile'}]);
 assert.deepEqual(b('/profile/11111111-1111-4111-8111-111111111111'),[{label:'Profile',href:'/profile'}]);
 assert.deepEqual(b('/admin/settings/general'),[{label:'Settings',href:'/admin/settings'},{label:'General',href:'/admin/settings/general'}]);
 assert.deepEqual(b('/admin/servers/plex/3')[0],{label:'Media Servers',href:'/admin/servers'});
 assert.deepEqual(b('/admin/servers/plex/3/libraries/9/1/episodes/2')[6],{label:'Episodes',href:'/admin/servers/plex/3/libraries/9/1',search:{tab:'episodes'}});
 const user=b('/admin/servers/plex/plex++/users/11111111-1111-4111-8111-111111111111');
 assert.equal(user[1].href,'/admin/servers');
 assert.deepEqual(user[3],{label:'Users',href:'/admin/servers/plex/plex++/users'});
 assert.equal(b('/admin/settings/badges/plex/home_user')[3].label,'Home User');
 assert.deepEqual(b('/discover'),[{label:'Discover',href:'/discover'}]);
 assert.deepEqual(b('/discover/movie/603'),[{label:'Discover',href:'/discover'},{label:'Movie',href:'/discover/movie/603'}]);
 assert.deepEqual(b('/discover/tv/1399/cast').map(c=>c.label),['Discover','Show','Full Cast']);
 assert.deepEqual(b('/discover/collection/2344').map(c=>c.label),['Discover','Collection']);
 assert.deepEqual(b('/issues/1'),[{label:'Issues',href:'/issues'},{label:'Issue #1',href:'/issues/1'}]);
 assert.deepEqual(b('/issues/new'),[{label:'Issues',href:'/issues'},{label:'New issue',href:'/issues/new'}]);
 assert.deepEqual(b('/discover/movies'),[{label:'Discover',href:'/discover'},{label:'Movies',href:'/discover/movies'}]);
 assert.deepEqual(b('/discover/music').map(c=>c.label),['Discover','Music']);
 assert.deepEqual(b('/discover/music/0da340a0-6ad7-4fc2-a272-6f94393a7831').map(c=>c.label),['Discover','Album']);
 assert.deepEqual(b('/discover/tv').map(c=>c.label),['Discover','TV Shows']);
 assert.deepEqual(b('/discover/list/popular-tv'),[{label:'Discover',href:'/discover'},{label:'Popular TV shows',href:'/discover/list/popular-tv'}]);
});
test('breadcrumbs name people, libraries, titles, roles and servers instead of showing their IDs',async()=>{
 const {generateBreadcrumbs:b}=await loadFrontend("export * from './src/components/layout/breadcrumbs';");
 const labels=(path,names)=>b(path,names).map(c=>c.label);
 const person='/admin/users/11111111-1111-4111-8111-111111111111';
 assert.deepEqual(labels(person,{user:'jelly_plex'}),['People','jelly_plex']);
 assert.deepEqual(labels(person),['People','User'],'no ID while the name loads');
 assert.equal(b(person)[0].href,'/admin/settings/people');
 assert.deepEqual(labels('/admin/settings/people'),['Settings','People']);
 assert.deepEqual(b('/discover/tv/genre/35',{title:'Comedy'}).slice(1),[{label:'TV Shows',href:'/discover/tv'},{label:'Comedy',href:'/discover/tv/genre/35'}]);
 assert.deepEqual(b('/discover/music/genre/rock',{title:'Rock'}).slice(1).map(c=>c.label),['Music','Rock']);
 assert.deepEqual(labels('/discover/movies/genre/35'),['Discover','Movies','Genre']);
 assert.deepEqual(b('/admin/settings/users/general').slice(1),[{label:'Users & Access',href:'/admin/settings/users/general'},{label:'General',href:'/admin/settings/users/general'}]);
 assert.equal(labels('/admin/servers/plex/home/users/jelly%20fan')[4],'jelly fan','the address already holds the username');
 assert.equal(labels('/admin/servers/plex/home/users/100%')[4],'100%','an address that cannot be decoded is shown as it is');
 const episode='/admin/servers/plex/home/libraries/9/12/episodes/40';
 assert.deepEqual(labels(episode,{library:'TV Shows',media:'Severance',episode:'Good News About Hell'}).slice(4),['TV Shows','Severance','Episodes','Good News About Hell']);
 assert.deepEqual(labels(episode).slice(4),['Library','Title','Episodes','Episode']);
 assert.deepEqual(b('/admin/settings/roles/5/edit',{role:'Moderators'}).slice(1),[{label:'Roles',href:'/admin/settings/roles'},{label:'Moderators',href:'/admin/settings/roles/5/edit'}]);
 assert.deepEqual(labels('/admin/settings/roles/5/edit'),['Settings','Roles','Role']);
 assert.deepEqual(labels('/admin/settings/roles/new'),['Settings','Roles','New']);
 assert.deepEqual(b('/admin/settings/media-servers/plex/servers/3/edit',{server:'Plex++'}).slice(2),[{label:'Plex',href:'/admin/settings/media-servers/plex'},{label:'Plex++',href:'/admin/settings/media-servers/plex/servers/3/edit'}]);
 assert.deepEqual(labels('/admin/settings/media-servers/plex/servers/add').slice(2),['Plex','Add Server']);
});

test('breadcrumbs leave out Admin pages the account cannot open',async()=>{
 const {generateBreadcrumbs:b,openBreadcrumbs}=await loadFrontend("export * from './src/components/layout/breadcrumbs';");
 const shown=(path,...held)=>openBreadcrumbs(b(path,{role:'Mods'}),p=>held.includes(p)).map(c=>c.label);
 assert.deepEqual(shown('/admin/settings/roles/mods/edit','view_roles'),['Roles','Mods']);
 assert.deepEqual(shown('/admin/settings/roles/mods/edit','view_roles','general_settings'),['Settings','Roles','Mods']);
 assert.deepEqual(shown('/issues/new'),b('/issues/new').map(c=>c.label));
});

test('the browser tab names the open page, then this MUM',async()=>{
 const {pageTitle}=await loadFrontend("export * from './src/lib/pageTitle';");
 const title=(path,names={})=>pageTitle(path,names,'Movie Club');
 for(const [path,expected] of [
  ['/home','Home'],['/login','Sign in'],['/invite/abc','Invitation'],['/setup/account','Setup'],['/account','Account Settings'],
  ['/admin/settings/people','People'],['/admin/settings/backups','Backups'],['/admin/settings/backups/','Backups'],['/admin/settings/api-debug','API Debug'],['/admin/api-docs','API Docs'],
  ['/discover','Discover'],['/admin/settings/discover','Discover settings'],['/admin/settings/subscriptions','Subscription settings'],
  ['/admin/settings/general','General settings'],['/admin/settings/users/general','User settings'],['/issues/12','Issue #12'],
  ['/admin/servers/plex/attic','Attic'],['/admin/servers/plex/attic/graphs','Graphs - Attic'],
  ['/admin/arr-apps/radarr','Radarr'],['/admin/arr-apps/radarr/keep-searching','Keep searching - Radarr'],['/admin/settings/arr-apps/radarr','Radarr settings'],
 ]) assert.equal(title(path),`${expected} - Movie Club`,path);
 assert.equal(title('/'),'Movie Club');
 assert.equal(title('/admin/users/11111111-1111-4111-8111-111111111111',{user:'june'}),'june - Movie Club');
 assert.equal(title('/profile/11111111-1111-4111-8111-111111111111',{user:'June'}),'June - Movie Club');
 assert.equal(title('/discover/movie/603'),'Movie - Movie Club','until the title has loaded');
 assert.equal(title('/discover/movie/603',{title:'The Matrix'}),'The Matrix - Movie Club');
 assert.equal(title('/discover/tv/1399/cast',{title:'Severance'}),'Full Cast - Severance - Movie Club');
 assert.equal(title('/admin/settings/media-servers/plex/servers/3/edit',{server:'Attic'}),'Attic settings - Movie Club');
});
