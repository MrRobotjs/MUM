import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const now = new Date(2026, 6, 15, 23, 30);

test('release dates', async t => {
  const m = await loadFrontend("export * from './src/lib/releaseDates';export * from './src/lib/genrePicks';");
  const decades = m.releaseDecades(2026);
  const at = label => decades.findIndex(d => d.label === label);
  const pick = (dates, label) => m.pickDecade(dates, decades, at(label));

  await t.test('decades run from this one to the 1950s and everything before', () => {
    assert.deepEqual(decades.map(d => d.label), ['2020s', '2010s', '2000s', '1990s', '1980s', '1970s', '1960s', '1950s', 'Older']);
    assert.equal(m.releaseDecades(2031)[0].label, '2030s');
  });

  await t.test('a second decade covers everything between, and one of several is kept alone', () => {
    const one = pick({}, '1990s');
    assert.deepEqual([one.from, one.to], ['1990-01-01', '1999-12-31']);
    const span = pick(one, '2010s');
    assert.deepEqual([span.from, span.to], ['1990-01-01', '2019-12-31']);
    assert.deepEqual(m.decadesOn(span, decades).map((on, i) => on && decades[i].label).filter(Boolean), ['2010s', '2000s', '1990s']);
    const middle = pick(span, '2000s');
    assert.deepEqual([middle.from, middle.to], ['2000-01-01', '2009-12-31']);
    const none = pick(middle, '2000s');
    assert.deepEqual([none.from, none.to], [undefined, undefined]);
    const older = pick(pick({}, 'Older'), '1950s');
    assert.deepEqual([older.from, older.to], [undefined, '1959-12-31']);
  });

  await t.test('exact dates mark only the decades they cover whole', () => {
    assert.deepEqual(m.decadesOn({from: '1995-06-01', to: '2012-01-01'}, decades).flatMap((on, i) => on ? [decades[i].label] : []), ['2000s']);
    assert.ok(m.decadesOn({}, decades).every(on => !on));
  });

  await t.test('Out now ends today and Upcoming starts tomorrow, by the viewer’s own calendar', () => {
    assert.deepEqual(m.releaseSpan({release: 'out'}, now), {from: undefined, to: '2026-07-15'});
    assert.deepEqual(m.releaseSpan({release: 'upcoming'}, now), {from: '2026-07-16', to: undefined});
    assert.deepEqual(m.releaseSpan({release: 'out', from: '2020-01-01', to: '2029-12-31'}, now), {from: '2020-01-01', to: '2026-07-15'});
    assert.deepEqual(m.releaseSpan({release: 'upcoming', from: '2020-01-01', to: '2029-12-31'}, now), {from: '2026-07-16', to: '2029-12-31'});
    assert.deepEqual(m.releaseSpan({from: '2020-01-01'}, now), {from: '2020-01-01', to: undefined});
  });

  await t.test('a status and dates never leave nothing to show', () => {
    assert.deepEqual(m.pickRelease({from: '1990-01-01', to: '1999-12-31'}, 'upcoming', now), {release: 'upcoming'});
    assert.equal(m.pickRelease({from: '2020-01-01', to: '2029-12-31'}, 'upcoming', now).to, '2029-12-31');
    assert.deepEqual(m.pickRelease({from: '2028-01-01'}, 'out', now), {release: 'out'});
    assert.equal(pick({release: 'upcoming'}, '1980s').release, undefined);
    assert.equal(pick({release: 'out'}, '1980s').release, 'out');
  });

  await t.test('dates are described by their years', () => {
    assert.deepEqual([{from: '2010-01-01', to: '2029-12-31'}, {from: '2010-01-01', to: '2010-06-01'}, {from: '2010-01-01'}, {to: '1949-12-31'}, {}].map(m.describeDates), ['2010–2029', '2010', 'From 2010', 'Up to 1949', '']);
  });

  await t.test('a genre goes from shown to hidden to neither, and a full list is skipped', () => {
    let picks = {shown: [], hidden: []};
    picks = m.cycleGenre(picks, 1, 2);
    assert.deepEqual(picks, {shown: [1], hidden: []});
    picks = m.cycleGenre(picks, 1, 2);
    assert.deepEqual(picks, {shown: [], hidden: [1]});
    assert.deepEqual(m.cycleGenre(picks, 1, 2), {shown: [], hidden: []});
    assert.deepEqual(m.cycleGenre({shown: [1, 2], hidden: []}, 3, 2), {shown: [1, 2], hidden: [3]});
    assert.deepEqual(m.cycleGenre({shown: [1, 2], hidden: [3, 4]}, 5, 2), {shown: [1, 2], hidden: [3, 4]});
    assert.equal(m.describeGenres({shown: [1, 2], hidden: [3]}), '2 shown, 1 hidden');
  });
});
