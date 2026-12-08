<script>
  import { session, refreshSession, logout, navigate, stateLabel } from './lib/api.svelte.js';
  import { nodeState, resetNodes, watchNodes } from './lib/nodes.svelte.js';
  import Login from './pages/Login.svelte';
  import PasswordChange from './pages/PasswordChange.svelte';
  import NodeList from './pages/NodeList.svelte';
  import NodeForm from './pages/NodeForm.svelte';
  import NodeDetail from './pages/NodeDetail.svelte';

  let route = $state(location.hash.slice(1) || '/');

  function onHash() { route = location.hash.slice(1) || '/'; }

  $effect(() => { refreshSession(); });

  $effect(() => {
    if (!session.ready || !session.user || session.user.must_change_password) {
      resetNodes();
      return;
    }
    return watchNodes();
  });

  $effect(() => {
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  });

  $effect(() => {
    if (!session.ready) return;
    if (!session.user && route !== '/login') navigate('/login');
    else if (session.user?.must_change_password && route !== '/password') navigate('/password');
    else if (session.user && !session.user.must_change_password && (route === '/login' || route === '/password')) navigate('/');
  });

  const nodeMatch = $derived(route.match(/^\/nodes\/(\d+)$/));
</script>

{#if !session.ready}
  <div class="center">…</div>
{:else if !session.user}
  <Login />
{:else if session.user.must_change_password}
  <PasswordChange />
{:else}
  <div class="shell">
    <aside class="sidebar">
      <a class="brand" href="#/">flui</a>
      <nav>
        <a href="#/" class:active={route === '/' || route === '/nodes/new'}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></svg>
          Dashboard
        </a>
        <div class="node-links" role="group" aria-label="Nodes">
          {#if nodeState.items === null}
            <span class="side-note" class:error={nodeState.error} title={nodeState.error}>{nodeState.error ? 'Node list unavailable' : 'Loading nodes…'}</span>
          {:else}
            {#if nodeState.error}<span class="side-note error" title={nodeState.error}>Node list outdated</span>{/if}
            {#if nodeState.items.length === 0}
              <a class="node-link" href="#/nodes/new">+ Add node</a>
            {:else}
              {#each nodeState.items as n (n.id)}
                <a class="node-link" class:active={nodeMatch && Number(nodeMatch[1]) === n.id} href="#/nodes/{n.id}"
                  title="{n.name} — {stateLabel[n.status.state] ?? n.status.state}">
                  <span class="node-dot {n.status.state}" aria-hidden="true"></span>
                  <span class="node-name">{n.name}</span>
                </a>
              {/each}
            {/if}
          {/if}
        </div>
      </nav>
      <div class="sidebottom">
        <div class="user">
          <span class="uname">{session.user.username}</span>
          <em>{session.user.role}</em>
        </div>
        <button class="signout" onclick={logout}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" y1="12" x2="9" y2="12"/></svg>
          Sign out
        </button>
      </div>
    </aside>
    <main>
      {#if route === '/'}
        <NodeList />
      {:else if route === '/nodes/new'}
        <NodeForm />
      {:else if nodeMatch}
        <NodeDetail id={Number(nodeMatch[1])} />
      {:else}
        <div class="card"><h2>Not found</h2><p><a href="#/">Back to nodes</a></p></div>
      {/if}
    </main>
  </div>
{/if}

<style>
  .shell { display: flex; min-height: 100vh; }
  .sidebar {
    width: 220px; flex-shrink: 0;
    display: flex; flex-direction: column;
    background: var(--card); border-right: 1px solid var(--border);
    padding: 1.25rem 0.9rem;
    position: sticky; top: 0; height: 100vh;
    box-sizing: border-box;
  }
  .brand {
    font-weight: 700; font-size: 1.2rem; color: var(--fg); text-decoration: none;
    padding: 0 0.6rem; margin-bottom: 1.6rem; display: block;
  }
  nav {
    display: flex; flex-direction: column; gap: 0.25rem;
    flex: 1; min-height: 0; overflow: hidden;
  }
  nav a {
    display: flex; align-items: center; gap: 0.6rem;
    color: var(--muted); text-decoration: none;
    padding: 0.55rem 0.7rem; border-radius: 10px;
    font-size: 0.92rem; font-weight: 500;
    transition: background 0.15s ease, color 0.15s ease;
  }
  nav a svg { width: 17px; height: 17px; flex-shrink: 0; }
  nav a:hover { background: var(--bg); color: var(--fg); }
  nav a.active {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
    color: var(--accent);
  }
  .node-links {
    display: flex; flex-direction: column; gap: 0.12rem;
    flex: 1; min-height: 0; overflow-y: auto; scrollbar-width: thin;
    margin-top: 0.25rem; padding-top: 0.4rem;
    border-top: 1px solid var(--border);
  }
  nav a.node-link {
    min-width: 0;
    padding: 0.42rem 0.6rem 0.42rem 1.35rem;
    font-size: 0.85rem;
  }
  .node-dot {
    width: 0.45rem; height: 0.45rem; border-radius: 50%;
    background: var(--muted); flex-shrink: 0;
  }
  .node-dot.up { background: var(--ok); }
  .node-dot.down { background: var(--bad); }
  .node-dot.stale { background: var(--warn); }
  .node-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .side-note {
    padding: 0.35rem 0.6rem 0.35rem 1.35rem;
    color: var(--muted); font-size: 0.78rem;
  }
  .side-note.error { color: var(--bad); }
  .sidebottom { margin-top: auto; display: flex; flex-direction: column; gap: 0.7rem; }
  .user {
    display: flex; align-items: center; justify-content: space-between; gap: 0.5rem;
    background: var(--bg); border: 1px solid var(--border);
    border-radius: 10px; padding: 0.55rem 0.7rem;
  }
  .uname {
    font-size: 0.88rem; font-weight: 600;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .user em {
    font-style: normal; font-size: 0.72rem; color: var(--muted);
    border: 1px solid var(--border); border-radius: 999px;
    padding: 0.1rem 0.5rem; flex-shrink: 0;
  }
  .signout {
    display: flex; align-items: center; justify-content: center; gap: 0.5rem;
    width: 100%; padding: 0.55rem;
    background: transparent; color: var(--muted);
    border: 1px solid var(--border); border-radius: 10px;
    font-size: 0.88rem;
    transition: color 0.15s ease, border-color 0.15s ease, background 0.15s ease;
  }
  .signout svg { width: 15px; height: 15px; }
  .signout:hover {
    color: var(--bad); border-color: color-mix(in srgb, var(--bad) 40%, transparent);
    background: color-mix(in srgb, var(--bad) 8%, transparent);
  }
  main { flex: 1; max-width: 1080px; margin: 1.5rem auto; padding: 0 1.5rem; box-sizing: border-box; }

  @media (max-width: 720px) {
    .shell { flex-direction: column; }
    .sidebar {
      width: auto; height: auto; position: static;
      flex-direction: row; align-items: center; flex-wrap: wrap;
      gap: 0.5rem 0.8rem;
      border-right: none; border-bottom: 1px solid var(--border);
      padding: 0.7rem 1rem;
    }
    .brand { margin-bottom: 0; padding: 0; }
    nav { flex-direction: row; align-items: center; flex: 0 1 auto; overflow-x: auto; overflow-y: hidden; max-width: 100%; }
    .node-links {
      flex-direction: row; flex: none; min-height: auto; overflow: visible;
      margin-top: 0; padding-top: 0; padding-left: 0.35rem;
      border-top: none; border-left: 1px solid var(--border);
    }
    nav a.node-link { padding: 0.45rem 0.65rem; }
    .side-note { padding: 0.35rem 0.6rem; }
    .sidebottom { margin-top: 0; margin-left: auto; flex-direction: row; align-items: center; }
    .user { padding: 0.35rem 0.6rem; }
    .signout { width: auto; padding: 0.35rem 0.7rem; }
  }
</style>
