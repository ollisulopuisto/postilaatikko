<script lang="ts">
  // The client credentials the mail accounts sign in with. An extension's own
  // ones (google-contacts and so on) are in that extension's settings.
  import { _ } from '$lib/i18n'
  import OAuthCredsSlotEditor from '$lib/components/kit/OAuthCredsSlotEditor.svelte'
</script>

<p class="text-sm text-muted-foreground">{$_('oauthCreds.overrideHelp')}</p>
<OAuthCredsSlotEditor configID="google-mail" label={$_('oauthCreds.googleMail')} secretRequired={true} />
<OAuthCredsSlotEditor configID="microsoft-mail" label={$_('oauthCreds.microsoftMail')} secretRequired={false} />
