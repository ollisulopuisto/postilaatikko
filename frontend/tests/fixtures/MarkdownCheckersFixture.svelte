<script lang="ts">
  import MarkdownEditor from '../../src/lib/composer/markdownEditor/MarkdownEditor.svelte'
  import SpellSuggestionMenu from '../../src/lib/spellcheck/SpellSuggestionMenu.svelte'
  let value = $state('Tämä on **virhe virhe**.\n\nKirjotin tämän eilen.')
</script>
<div class="flex h-screen flex-col bg-background text-foreground">
  <output data-value>{value}</output>
  <div class="min-h-0 flex-1"><MarkdownEditor bind:value placeholder="Kirjoita viesti" /></div>
  <SpellSuggestionMenu />
</div>
