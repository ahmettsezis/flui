import { test } from 'node:test';
import assert from 'node:assert/strict';
import { aggregatePlugins, pluginRows, filterAndSortPlugins } from './metrics.js';

test('aggregates sparse plugin timelines by timestamp and preserves unavailable values', () => {
  const result = aggregatePlugins([
    { ts: [10, 30], buffer_total_queued_size: [4, null], buffer_available_ratio: [90, null], emit_records_rate: [null, 3] },
    { ts: [20, 30], buffer_total_queued_size: [8, null], buffer_available_ratio: [70, 60], emit_records_rate: [2, 4] },
    { ts: [10, 30], buffer_total_queued_size: [5, null], buffer_available_ratio: [80, 95], emit_records_rate: [null, null] },
  ]);
  assert.deepEqual(result.ts, [10, 20, 30]);
  assert.deepEqual(result.buffer_total_queued_size, [9, 8, null]);
  assert.deepEqual(result.buffer_available_ratio, [80, 70, 60]);
  assert.deepEqual(result.emit_records_rate, [null, 2, 7]);
  assert.deepEqual(result.retry_rate, [null, null, null]);
  assert.deepEqual(aggregatePlugins([]).ts, []);
});

test('plugin rows use the latest bucket, keep missing values null and sort nulls last', () => {
  const rows = pluginRows([
    { plugin_id: 'out_access', type: 'opensearch', ts: [10, 20], retry_count: [100, 100], retry_rate: [null, 0] },
    { plugin_id: 'out_access_2', type: 'opensearch', ts: [20], emit_records_rate: [5] },
    { plugin_id: 'object:old', type: 'opensearch', ts: [10], retry_rate: [2] },
    { plugin_id: 'unknown', type: 'http', ts: [10, 20], buffer_total_queued_size: [123, null] },
    { plugin_id: 'empty', type: 'file', ts: [] },
  ]);
  assert.equal(rows.length, 4);
  assert.notEqual(rows[0].key, rows[1].key);
  assert.equal(rows[3].buffer_total_queued_size, null);
  assert.equal(rows[0].retry_count, 100);
  assert.equal(filterAndSortPlugins(rows, 'OPENSearch', 'plugin_id', false).length, 3);
  for (const descending of [true, false]) {
    assert.equal(filterAndSortPlugins(rows, '', 'retry_count', descending)[0].plugin_id, 'out_access');
    assert.equal(filterAndSortPlugins(rows, '', 'retry_count', descending).at(-1).retry_count, null);
  }
  assert.deepEqual(filterAndSortPlugins(rows, '', 'plugin_id', false).map(p => p.plugin_id),
    ['object:old', 'out_access', 'out_access_2', 'unknown']);
});
