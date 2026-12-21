import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';

// Server Data: what each server reports for an account, one flat section per server.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('the Server Data dialog lists each server flat, without a format notice', () => {
  const dialog = source('components/users/ServerDataDialog.tsx');
  assert.match(dialog, /<ResponsiveDialog size="lg"[\s\S]*?icon=\{faServer\}\s*title="Server Data"/);
  assert.doesNotMatch(dialog, /Data Format|Raw User Data|User Debug Information|console\./);
  // A server's heading sits straight above its JSON, not inside a nested card.
  assert.match(dialog, /<section key=\{service\.server_id\} className="space-y-2">\s*<h4[^>]*>\s*<ServiceIcon serviceType=\{service\.service_type\}[^>]*\/>\s*\{service\.server_name\}\s*<\/h4>\s*<pre /);
  for (const path of ['components/users/UserCard.tsx', 'components/users/UsersTable.tsx']) {
    const file = source(path);
    assert.match(file, /title="Show Server Data"/, path);
    assert.match(file, /<ServerDataDialog/, path);
    assert.doesNotMatch(file, /UserDebugModal|Raw User Data/, path);
  }
});
