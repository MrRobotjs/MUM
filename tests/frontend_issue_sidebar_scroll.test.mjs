import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

test('the issue sidebar follows both viewport edges without jumping on reversal', async () => {
  const { issueSidebarOffset } = await loadFrontend("export { issueSidebarOffset } from './src/hooks/useStickyIssueSidebar';");
  const geometry = (trackTop, sidebarHeight, trackHeight = 1300) => ({
    trackTop, sidebarHeight, trackHeight, viewportHeight: 600,
  });
  assert.equal(issueSidebarOffset(0, geometry(120, 300)), 0);
  assert.equal(issueSidebarOffset(0, geometry(-100, 300)), 124);
  assert.equal(issueSidebarOffset(0, geometry(-100, 800)), 0);
  assert.equal(issueSidebarOffset(0, geometry(-300, 800)), 76);
  assert.equal(issueSidebarOffset(76, geometry(-500, 800)), 276);
  assert.equal(issueSidebarOffset(276, geometry(-450, 800)), 276);
  assert.equal(issueSidebarOffset(276, geometry(-230, 800)), 254);
  assert.equal(issueSidebarOffset(254, geometry(-260, 800)), 254);
  assert.equal(issueSidebarOffset(254, geometry(-1000, 800)), 500);
  assert.equal(issueSidebarOffset(500, geometry(120, 800)), 0);
  assert.equal(issueSidebarOffset(100, geometry(-500, 800, 800)), 0);
});
