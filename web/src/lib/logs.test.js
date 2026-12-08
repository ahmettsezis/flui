import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mergeLogs, filterLogs, countLevels } from './logs.js';

const line = (id, level = 'warn', message = `line ${id}`) => ({ id, level, message, ts: '2026-12-08T12:00:00Z' });

test('merges only newer lines and keeps the newest max lines', () => {
  const existing = [line(1), line(2)];
  assert.equal(mergeLogs(existing, []), existing);
  assert.equal(mergeLogs(existing, [line(2)]), existing);
  assert.deepEqual(mergeLogs(existing, [line(2), line(3), line(4)], 3).map(l => l.id), [2, 3, 4]);
  assert.deepEqual(mergeLogs([], [line(5)]).map(l => l.id), [5]);
});

test('filters by level and case-insensitive text, and counts levels', () => {
  const logs = [line(1, 'warn', '[out_es] Failed to flush'), line(2, 'error', 'boom'), line(3, 'fatal', 'down'), line(4, 'info', 'x')];
  assert.deepEqual(filterLogs(logs, ['warn', 'error', 'fatal'], '').map(l => l.id), [1, 2, 3]);
  assert.deepEqual(filterLogs(logs, ['error', 'fatal'], '').map(l => l.id), [2, 3]);
  assert.deepEqual(filterLogs(logs, ['warn', 'error'], 'FLUSH ').map(l => l.id), [1]);
  assert.deepEqual(countLevels(logs), { warn: 1, error: 1, fatal: 1 });
});
