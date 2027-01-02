<script lang="ts">
  // Shown in place of the app until the backend has named the person.
  import { page } from "$app/state";
  import { session } from "$lib/stores/session.svelte";

  const signInUrl = $derived(
    `/auth/login?return_to=${encodeURIComponent(page.url.pathname + page.url.search)}`,
  );

  // The control that had focus is gone with the page it was on.
  function takeFocus(node: HTMLElement) {
    node.focus();
  }
</script>

<main class="sign-in" data-testid="sign-in-screen" data-phase={session.phase}>
  <h1>SemTeams</h1>
  {#if session.phase === "checking"}
    <p role="status" aria-busy="true">Checking who is signed in&hellip;</p>
  {:else if session.phase === "unavailable"}
    <p role="alert">SemTeams does not answer, so it cannot tell who is signed in.</p>
    <button type="button" class="action" data-testid="session-retry" onclick={() => session.check()} {@attach takeFocus}>
      Try again
    </button>
  {:else}
    <p role="status">You are not signed in.</p>
    <!-- The backend serves this address, so the browser must load it itself. -->
    <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
    <a class="action" href={signInUrl} data-sveltekit-reload data-testid="sign-in" {@attach takeFocus}>Sign in</a>
  {/if}
</main>

<style>
  .sign-in {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 1rem;
    padding: 2rem;
    color: var(--ui-text-primary, #111827);
  }

  h1 {
    margin: 0;
    font-size: 1.5rem;
  }

  p {
    margin: 0;
    color: var(--ui-text-secondary, #6b7280);
  }

  .action {
    padding: 0.5rem 1.25rem;
    border: 0;
    border-radius: 6px;
    background: var(--ui-interactive-primary, #3b82f6);
    color: var(--ui-text-on-primary, #fff);
    font: inherit;
    font-weight: 600;
    text-decoration: none;
    cursor: pointer;
  }

  .action:focus-visible {
    outline: 2px solid var(--ui-text-primary, #111827);
    outline-offset: 2px;
  }
</style>
