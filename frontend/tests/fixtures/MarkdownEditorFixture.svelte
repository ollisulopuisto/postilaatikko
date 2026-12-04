<script lang="ts">
  import MarkdownEditor from '../../src/lib/composer/markdownEditor/MarkdownEditor.svelte'
  let value = $state('')
  let mode = $state<'live' | 'source'>('live')
</script>
<div class="flex h-screen flex-col bg-background text-foreground">
  <button type="button" onclick={() => (mode = mode === 'live' ? 'source' : 'live')}>Toggle source</button>
  <output data-value>{value}</output>
  <div class="min-h-0 flex-1"><MarkdownEditor bind:value {mode} placeholder="Kirjoita viesti" /></div>
</div>
