<script>
  import { api, bytes, rate, num, pct, stateLabel } from '../lib/api.svelte.js';
  import { nodeState, refreshNodes, watchNodes } from '../lib/nodes.svelte.js';
  let indexRows = $state(null), error = $state(''), lastRefresh = $state(null), page = $state(1);

  const perPage = 9;

  async function loadThroughput() {
    try {
      const throughput = await api('/api/v1/index-throughput');
      indexRows = throughput.indexes ?? [];
      error = '';
      lastRefresh = new Date();
    } catch (e) { if (e.status !== 401) error = e.message; }
  }

  function refreshAll() {
    loadThroughput();
    refreshNodes();
  }

  $effect(() => {
    const unwatch = watchNodes();
    loadThroughput();
    const id = setInterval(loadThroughput, 10000);
    return () => { unwatch(); clearInterval(id); };
  });

  const nodes = $derived(nodeState.items);
  const maxPage = $derived(Math.max(1, Math.ceil((nodes?.length ?? 0) / perPage)));
  const currentPage = $derived(Math.min(page, maxPage));
  const pageNodes = $derived((nodes ?? []).slice((currentPage - 1) * perPage, currentPage * perPage));

  function freeRatio(n) {
    const v = n.status.summary?.min_available_ratio;
    return v == null ? null : Math.max(0, Math.min(100, v));
  }
</script>

<div class="head">
  <h1>Nodes</h1>
  <div class="row">
    {#if lastRefresh}<span class="muted">Updated {lastRefresh.toLocaleTimeString()}</span>{/if}
    <button class="secondary" onclick={refreshAll}>Refresh</button>
    <a class="btn" href="#/nodes/new">+ Add node</a>
  </div>
</div>

{#if error || nodeState.error}<p class="error">{error || nodeState.error}</p>{/if}
{#if nodes === null}
  <p class="muted">{nodeState.error ? 'Could not load nodes.' : 'Loading…'}</p>
{:else if nodes.length === 0}
  <div class="card empty">
    <h2>No nodes yet</h2>
    <p>Add a Fluentd instance to start monitoring its buffers, retries and throughput.</p>
    <a class="btn" href="#/nodes/new">Add your first node</a>
  </div>
{:else}
  <section class="card index-monitor" aria-labelledby="index-throughput-title">
    <div class="monitor-head">
      <div>
        <h2 id="index-throughput-title">Index throughput</h2>
        <p class="muted">Total records/s across nodes currently Up, grouped by output plugin ID.
          Missing rates are excluded, not treated as zero.</p>
      </div>
      <span class="muted count">{indexRows?.length ?? 0} indexes</span>
    </div>
    {#if indexRows === null}
      <p class="muted">Loading index throughput…</p>
    {:else if indexRows.length === 0}
      <p class="muted empty-table">No index throughput yet. Values appear after two successful collections.</p>
    {:else}
      <div class="tablewrap">
        <table>
          <thead>
            <tr>
              <th scope="col">Index / ID</th>
              <th scope="col">Type</th>
              <th scope="col" class="numeric">Nodes</th>
              <th scope="col" class="numeric">Total records/s</th>
            </tr>
          </thead>
          <tbody>
            {#each indexRows as row (row.plugin_id)}
              <tr>
                <td class="index-name mono">{row.plugin_id}</td>
                <td>{row.type || '–'}</td>
                <td class="numeric" title="Nodes with a current rate / Up nodes reporting this ID">{row.rate_nodes}/{row.nodes}</td>
                <td class="numeric throughput">{rate(row.emit_records_rate, ' rec/s')}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>

  <div class="grid">
    {#each pageNodes as n, i (n.id)}
      {@const ratio = freeRatio(n)}
      <article class="node-card" style="--i:{i}" onclick={() => location.hash = `#/nodes/${n.id}`}>
        <header>
          <h2>{n.name}</h2>
          <span class="pill {n.status.state}">
            <span class="dot {n.status.state}"></span>{stateLabel[n.status.state] ?? n.status.state}
          </span>
        </header>
        <p class="url mono">{n.monitor_url}{#if n.status.summary?.plugins != null}<span class="plugins"> · {n.status.summary.plugins} plugins</span>{/if}</p>
        <div class="stats">
          <div class="stat">
            <span class="label">Buffered</span>
            <span class="value">{bytes(n.status.summary?.buffer_bytes)}</span>
          </div>
          <div class="stat">
            <span class="label">Records/s</span>
            <span class="value">{rate(n.status.summary?.emit_records_rate)}</span>
          </div>
          <div class="stat">
            <span class="label">Queue</span>
            <span class="value">{num(n.status.summary?.queue_length)}</span>
          </div>
          <div class="stat">
            <span class="label">Retries</span>
            <span class="value" class:warn={n.status.summary?.retry_count > 0}>{num(n.status.summary?.retry_count)}</span>
          </div>
        </div>
        <footer>
          <div class="meter-label">
            <span class="label">Free space</span>
            <span class="value-sm">{pct(n.status.summary?.min_available_ratio)}</span>
          </div>
          <div class="meter"><span style="width:{ratio ?? 0}%" class:low={ratio != null && ratio < 20}></span></div>
        </footer>
      </article>
    {/each}
  </div>

  {#if maxPage > 1}
    <nav class="pager">
      <button class="secondary" disabled={currentPage <= 1} onclick={() => page = currentPage - 1}>‹ Prev</button>
      <span class="muted">{currentPage} / {maxPage}</span>
      <button class="secondary" disabled={currentPage >= maxPage} onclick={() => page = currentPage + 1}>Next ›</button>
    </nav>
  {/if}
{/if}

<style>
  .head { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 0.5rem 0.8rem; margin-bottom: 1rem; }
  .row { display: flex; gap: 0.6rem; align-items: center; flex-wrap: wrap; }
  .muted { font-size: 0.85rem; }
  h1 { margin: 0; font-size: 1.3rem; }
  .empty { text-align: center; padding: 2.5rem; }
  .empty h2 { margin-top: 0; font-size: 1.1rem; }
  .empty p { color: var(--muted); }

  .index-monitor { margin-bottom: 1rem; padding: 1rem 1.15rem; }
  .monitor-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 1rem; margin-bottom: 0.85rem; }
  .monitor-head h2 { margin: 0 0 0.3rem; font-size: 1rem; }
  .monitor-head p { margin: 0; max-width: 760px; font-size: 0.82rem; line-height: 1.45; }
  .count { flex-shrink: 0; font-size: 0.78rem; padding-top: 0.15rem; }
  .tablewrap { max-height: 360px; overflow: auto; border-top: 1px solid var(--border); }
  table { width: 100%; border-collapse: separate; border-spacing: 0; font-size: 0.85rem; }
  th, td { padding: 0.65rem; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
  th { position: sticky; top: 0; z-index: 1; background: var(--card); color: var(--muted); font-size: 0.7rem; text-transform: uppercase; letter-spacing: 0.05em; }
  tbody tr:hover { background: var(--bg); }
  .numeric { text-align: right; font-variant-numeric: tabular-nums; }
  .index-name { min-width: 190px; max-width: 420px; white-space: normal; overflow-wrap: anywhere; font-weight: 600; }
  .throughput { font-weight: 700; }
  .empty-table { margin: 0.5rem 0 0.2rem; font-size: 0.85rem; }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
    gap: 1rem;
  }

  .node-card {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    background: var(--card);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 1.05rem 1.15rem;
    cursor: pointer;
    box-shadow: 0 1px 2px rgb(15 23 42 / 0.05);
    transition: transform 0.15s ease, box-shadow 0.15s ease, border-color 0.15s ease;
    animation: rise 0.3s ease both;
    animation-delay: calc(var(--i) * 35ms);
  }
  .node-card:hover {
    transform: translateY(-2px);
    border-color: var(--accent);
    box-shadow: 0 10px 26px rgb(15 23 42 / 0.12);
  }
  @keyframes rise {
    from { opacity: 0; transform: translateY(6px); }
    to { opacity: 1; transform: translateY(0); }
  }

  header { display: flex; justify-content: space-between; align-items: center; gap: 0.6rem; }
  h2 { margin: 0; font-size: 1.02rem; font-weight: 650; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .pill {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.72rem;
    font-weight: 600;
    padding: 0.2rem 0.6rem;
    border-radius: 999px;
    flex-shrink: 0;
  }
  .pill.up { color: var(--ok); background: rgb(22 163 74 / 0.13); }
  .pill.down { color: var(--bad); background: rgb(220 38 38 / 0.13); }
  .pill.stale { color: var(--warn); background: rgb(217 119 6 / 0.15); }

  .dot { width: 0.45rem; height: 0.45rem; border-radius: 50%; background: var(--muted); }
  .dot.up { background: var(--ok); }
  .dot.down { background: var(--bad); }
  .dot.stale { background: var(--warn); }

  .url {
    margin: -0.45rem 0 0;
    font-size: 0.78rem;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mono { font-family: ui-monospace, monospace; }
  .plugins { font-family: inherit; margin-left: 0.15rem; }

  .stats {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 0.65rem 0.5rem;
    padding: 0.75rem 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
  }
  .stat { display: flex; flex-direction: column; gap: 0.1rem; }
  .label { font-size: 0.66rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.05em; color: var(--muted); }
  .value { font-size: 1.05rem; font-weight: 650; font-variant-numeric: tabular-nums; }
  .value-sm { font-size: 0.8rem; font-weight: 600; font-variant-numeric: tabular-nums; }
  .warn { color: var(--bad); }

  footer { display: flex; flex-direction: column; gap: 0.35rem; }
  .meter-label { display: flex; justify-content: space-between; align-items: baseline; }
  .meter { height: 6px; border-radius: 999px; background: rgb(128 128 128 / 0.18); overflow: hidden; }
  .meter span {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: linear-gradient(90deg, #22c55e, var(--ok));
    transition: width 0.4s ease;
  }
  .meter span.low { background: linear-gradient(90deg, #f59e0b, var(--bad)); }

  .pager { display: flex; justify-content: center; align-items: center; gap: 0.8rem; margin-top: 1.2rem; }
  .pager button { padding: 0.35rem 0.8rem; }

  @media (prefers-color-scheme: dark) {
    .node-card { box-shadow: 0 1px 2px rgb(0 0 0 / 0.3); }
    .node-card:hover { box-shadow: 0 10px 26px rgb(0 0 0 / 0.45); }
  }
</style>
