import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createSequencer } from './loader.js';

test('stale response is dropped when requests finish out of order', async () => {
  const seq = createSequencer();
  const pending = new Map();
  const fetchFake = tag => new Promise(resolve => pending.set(tag, resolve));
  const applied = [];

  async function load(tag) {
    const ticket = seq();
    const data = await fetchFake(tag);
    if (!ticket.isLatest()) return;
    applied.push(data);
  }

  const first = load('first');
  const second = load('second');
  // The newer request finishes first, the older one afterwards.
  pending.get('second')('newest-data');
  await second;
  pending.get('first')('stale-data');
  await first;

  assert.deepEqual(applied, ['newest-data']);
});

test('sequential loads both apply their responses', async () => {
  const seq = createSequencer();
  const pending = new Map();
  const fetchFake = tag => new Promise(resolve => pending.set(tag, resolve));
  const applied = [];

  async function load(tag) {
    const ticket = seq();
    const data = await fetchFake(tag);
    if (!ticket.isLatest()) return;
    applied.push(data);
  }

  // Non-overlapping loads: each finishes before the next starts.
  const first = load('first');
  pending.get('first')('data-1');
  await first;
  const second = load('second');
  pending.get('second')('data-2');
  await second;

  assert.deepEqual(applied, ['data-1', 'data-2']);
});
