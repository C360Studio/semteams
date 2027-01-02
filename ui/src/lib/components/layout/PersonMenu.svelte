<script lang="ts">
  // The end of the top bar: who is signed in, or that sign-in is off.
  import { session } from "$lib/stores/session.svelte";

  let signingOut = $state(false);

  async function signOut() {
    if (signingOut) return;
    signingOut = true;
    await session.signOut();
    signingOut = false;
  }
</script>

{#if session.signInOff}
  <p class="sign-in-off" data-testid="sign-in-off">
    Sign-in is off: everyone here is {session.person?.name}, with full access
  </p>
{:else if session.person}
  <div class="person">
    <span data-testid="person-name">{session.person.name}</span>
    <button type="button" data-testid="sign-out" aria-disabled={signingOut} onclick={signOut}>Sign out</button>
    {#if session.signOutFailed}
      <span role="alert" class="failed" data-testid="sign-out-failed">You may still be signed in. Try again.</span>
    {/if}
  </div>
{/if}

<style>
  .person {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-size: 0.75rem;
    color: var(--ui-text-primary, #111827);
  }

  button {
    padding: 0.1875rem 0.5rem;
    border: 1px solid var(--ui-border-strong, #9ca3af);
    border-radius: 4px;
    background: transparent;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }

  button:focus-visible {
    outline: 2px solid var(--ui-interactive-primary, #3b82f6);
    outline-offset: 2px;
  }

  .failed {
    color: var(--status-error, #b91c1c);
  }

  .sign-in-off {
    margin: 0;
    padding: 0.1875rem 0.5rem;
    border-radius: 4px;
    font-size: 0.75rem;
    color: var(--ui-text-on-warning, #161616);
    background: var(--status-warning, #f1c21b);
  }
</style>
