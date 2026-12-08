import { api } from './api.svelte.js';

export const nodeState = $state({ items: null, error: '', lastRefresh: null });

let watchers = 0;
let timer = null;
let inflight = null;

export async function refreshNodes() {
  if (inflight) return inflight;
  inflight = (async () => {
    try {
      nodeState.items = await api('/api/v1/nodes');
      nodeState.error = '';
      nodeState.lastRefresh = new Date();
    } catch (e) {
      if (e.status !== 401) nodeState.error = e.message;
    }
  })();
  try {
    await inflight;
  } finally {
    inflight = null;
  }
}

export function watchNodes() {
  watchers++;
  if (!timer) {
    refreshNodes();
    timer = setInterval(refreshNodes, 10000);
  }
  return () => {
    watchers = Math.max(0, watchers - 1);
    if (watchers === 0 && timer) {
      clearInterval(timer);
      timer = null;
    }
  };
}

export function resetNodes() {
  nodeState.items = null;
  nodeState.error = '';
  nodeState.lastRefresh = null;
}
