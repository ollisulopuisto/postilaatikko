import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))

test('message list header action buttons have accessible names (aria-label)', () => {
  const filePath = path.resolve(__dirname, '../src/lib/components/list/MessageList.svelte')
  const content = fs.readFileSync(filePath, 'utf-8')

  // cancelFolderSync button has aria-label
  assert.ok(
    content.includes('aria-label={syncProgress ? `${$_(\'sidebar.syncing\')} ${syncProgress.phase}: ${syncProgress.percentage}% - ${$_(\'sidebar.clickToCancel\')}` : `${$_(\'sidebar.syncing\')} ${$_(\'sidebar.clickToCancel\')}`}'),
    'cancelFolderSync button should have descriptive aria-label'
  )

  // sync options dropdown trigger has aria-label and title
  assert.ok(
    content.includes('aria-label={$_(\'shortcuts.action.syncFolder\')}'),
    'sync options dropdown trigger should have aria-label'
  )

  // #448 header: the view bar is a labelled group of pressed-state buttons,
  // the grouping link and the icon menus have names.
  assert.ok(content.includes('role="group" aria-label={withShortcut($_(\'listHeader.show\'), \'list.triageCycle\')}'), 'view bar is a labelled group')
  assert.ok(content.includes('aria-pressed={segment.active}'), 'segments expose their pressed state')
  assert.ok(content.includes("aria-label={`${$_('listHeader.grouping')}: ${inboxDisplayLabel}`}"), 'grouping link has a name with its state')
  assert.ok(content.includes("aria-label={$_('listHeader.moreFilters')}"), 'filter menu has a name')
  assert.ok(content.includes("aria-label={$_('listHeader.help')}"), 'help card has a name')

  // toggleSortOrder button has aria-label
  assert.ok(
    content.includes('aria-label={getMessageListSortOrder() === \'newest\' ? $_(\'messageList.showingNewest\') : $_(\'messageList.showingOldest\')}'),
    'toggleSortOrder button should have dynamic aria-label'
  )
})
