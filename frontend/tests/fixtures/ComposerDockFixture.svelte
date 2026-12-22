<script lang="ts">
  import Composer from '../../src/lib/components/composer/Composer.svelte'
  import ComposerDock from '../../src/lib/components/composer/ComposerDock.svelte'
  let { api, initialMessage, onClose }: { api: any; initialMessage: any; onClose: () => void } = $props()
  let collapsed = $state(false)
</script>

<div class="relative h-screen w-screen overflow-hidden bg-background text-foreground">
  <div class="p-6" data-mail>
    <h1 class="text-xl font-semibold">Retkisuunnitelma</h1>
    {#each Array.from({ length: 14 }, (_, i) => i) as i (i)}<p class="my-3">Rivi {i + 1}: tähän viestiin olen vastaamassa, ja haluan lukea sen kirjoittaessani.</p>{/each}
  </div>
  <ComposerDock {collapsed} leftClearance="16px">
    <Composer accountId="fixture" {api} {initialMessage} {onClose} variant="compact" {collapsed} onCollapsedChange={value => { collapsed = value }} />
  </ComposerDock>
</div>
