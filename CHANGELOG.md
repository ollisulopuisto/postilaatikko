# CHANGELOG

## [Unreleased]

- New guide, "Getting started": one page on going through mail with the keyboard. It tells how T picks a mail so that you can archive or move it without opening it.
- "Move to folder": the folder that Enter moves to has the accent colour and an outline, so it is plain to see. The row under the mouse is only grey.
- "Move to folder": after a search, Enter moves to the first folder that matches. Before, it could move to that folder's parent, which is listed only to show where the match is.
- "Move to folder" and "Copy to folder": ⌘D (Ctrl+D) goes through the accounts, and ⌘⇧D goes back.
- Windows, dialogs and menus are easier to read: links, warnings, hint texts in search fields, close buttons and arrows reach Selkeä's contrast limits in every theme. In menus, drop-down lists and the command palette, the row that Enter acts on has the accent colour and an outline.
- With a dark theme and a light writing area, the text you write is dark again. It was as light as the paper.

## Postilaatikko 2027.01.01.1

- The keys for archive, delete, star, move and the rest act on the open mail only, or on the mail you have ticked. Before, they could act on the row the mouse happened to be over. To act on that row without opening it, tick it first with T (target), or Space; T also works while you are in the reading pane. T takes the place of X, which no longer does anything.
- Later (L) acts on ticked mail when there is any, as the other keys do.
- "Mark as read when leaving" has a lower limit: mail you only glance at stays unread. Choose 2, 5 or 10 seconds in Settings, Inbox. The time in that setting also holds in the Unread view, where mail is marked when you leave it.
- The Unread view follows "Manually only": leaving a mail there no longer marks it as read.

## Postilaatikko 2026.12.31.1

- Unread mail keeps its dot while you select: it stands before the date, as the checkbox has its usual place.
- Unread mail stays unread when you move it (also by dragging it to a folder), archive or delete it, also when it is the open one and the server is slow to answer. With "mark as read when leaving", or a delay that ran out during the move, it was marked as read.
- About Postilaatikko: the long build number stays inside the window, and the rest is in the middle again.

## Postilaatikko 2026.12.30.1

- Mails next to each other that you archive, delete or move together stay one block while they say what was done, as they are when selected. The arrow of the open mail takes the same colour.
- The open mail is the one that stands out in the list: it has the accent colour, arrow included. The row under the mouse, or the one the arrow keys are on, is only a faint grey; with the arrow keys it also has an outline.
- Mails selected in two accounts can be moved together. When a helper on another computer handles the mail, the move was refused and the mails came back to the list. The same went for the other actions in the right-click menu: copy, archive, delete, spam, star and mark as read.

## Postilaatikko 2026.12.29.1

- The Undo Send bar is one small line: a ring that empties, who the mail goes to, and Undo. Point at it, or reach it with the keyboard, for Edit recipients and Send now, and for the whole list when there are several recipients. Undo stays where it is.
- Your own Google or Microsoft client (Settings → Accounts → OAuth credentials) also works when a helper on another computer handles the mail: the helper gets it with the sign-in. The helper has to be updated first. Accounts that are already signed in keep the client they have until you sign in again; before, they stopped working when the client was changed.
- ⌘Enter sends the mail as you wrote it. When writing in Markdown or plain text, it first added a blank line at the cursor, and that line was sent too.
- Mail you schedule is dated when it is sent, not when you scheduled it, so it no longer lands below newer mail in the recipient's inbox. This covers changed times, repeats, and mail scheduled from a phone. The change is in the helper, so mail already waiting there gets it too.
- Tests: the check that ⌘Enter in Settings never sends the letter behind it now uses a letter with a recipient, and no longer fails now and then on the sender suggestion.

## Postilaatikko 2026.12.28.5

- Settings is a window beside your mail, not a dialog over it. Drag it by its title row, see a change in the list at once, and go on using the mail while it is open. It opens where you left it.
- While Settings has the focus, its keys are its own: Delete or ⌘Enter there never touches a mail or a letter behind it. F6 goes to the mail, ⌘, comes back to Settings, and Esc or ⌘W closes it.

## Postilaatikko 2026.12.28.4

- Settings: filters, exceptions and accounts are at the top of their pane, say how many there are, and never show half a row. Choices of two are radio buttons, and the help texts say what changes for you.
- Settings → Appearance has Animation: full, less or none. If your computer asks for less motion, that always applies.
- Settings fits a narrow window: the pane buttons wrap to a second line and the search field takes the whole width.
- A screen reader reads each mail in the list as one sentence: unread, who, what, when, and how many messages, attachment, star or bookmark. The list is a list, and the buttons on a row are beside it instead of inside another button.
- The arrow keys take the keyboard focus to the mail they go to, so it is read out, and the row has a clearer outline. After you archive or delete with the keyboard, the focus is on the next current mail, or on the list when that was the last one.
- The number of selected mails is said aloud. The star and the bookmark keep one name, and say whether they are on.

## Postilaatikko 2026.12.28.3

- Add a phone: Settings → Accounts → Phones shows a QR code that gives the Open Mailbox app on your phone access to Send Later. The phone can schedule, list and cancel messages, but not read your mail. Phones are listed there, and each can be removed. This needs a helper on another computer with a trusted HTTPS address.
- The helper lets such a client send messages with attachments (up to 10 MB in all; before, 1 MB with everything) and see which addresses it can send from.

## Postilaatikko 2026.12.28.2

- Selected mails next to each other are one highlighted block, with one outline, instead of a box around each.
- Mail that is not selected is no longer dimmed or grey while you select. It looks as it did before, so you can still tell read from unread. In selected mail, too, the sender of unread mail now stands out more than that of read mail; it was the other way round.

## Postilaatikko 2026.12.28.1

- After you archive, delete, move or snooze mail, the highlight and the reading pane stay with it while its row says what was done, about half a second. Then both go on to the next mail together. A key or a click goes on at once, so quick key presses still take one mail each. If you undo or the server says no, you stay where you were.
- An account or an identity needs a real mail address. The settings form already checked accounts; the helper, the command line and identities took anything.
- On a Mac without the helper, undoing a send lets the system rest the app again. It used to stay awake until it quit, which cost battery.
- Mail opened while it is still being downloaded in the background shows its attachments. They could be missing until the mail was opened again.
- On Windows and Linux, Ctrl+R, Ctrl+Shift+R and Ctrl+L reply, reply to all and forward in a mail window of its own too. On a Mac the same keys now also work there while the list has the focus.
- A screen reader hears when a mail list is loading and when it is empty.
- A password that is deleted while the app is copying it from the keychain item of an earlier version can no longer come back.

## Postilaatikko 2026.12.27.5

- The star and the bookmark are sharp while they leap. They were drawn small and stretched, which made them blurry at their largest.

## Postilaatikko 2026.12.27.4

- Selecting mail no longer moves the list. The checkbox appears where the row's buttons were, so the text stays where it is and the rows keep their height.
- The star can be set in the list. The row you point at shows an outline of the star and the bookmark; the icon you point at grows and fills, and a click marks the mail at once.
- The buttons for done, read and delete on a row answer the pointer clearly, each in its own colour.
- While selecting, the arrow of the open mail has the colour of its row.
- The setting "Always show checkboxes" is gone. It only kept an empty column for them, which nothing needs any more.

## Postilaatikko 2026.12.27.3

- Whatever you do to mail, its row says at once what was done. Mail that leaves the list gets a coloured strip with an icon and words that stand still to be read. The strip then draws in to the left when the mail is done with (archived, moved, deleted) and to the right when it comes back (snoozed); spam shuts like a curtain. With a fast answer from the server the row used to vanish without a sign.
- A star or a bookmark for later leaps up large on the row, falls to its own size and stays there until you take it off. It is there as soon as you click, without waiting for the server, and is taken back if the server says no. The unread dot pops in and shrinks away.
- In the Later list, mail whose bookmark you take off says so and leaves the list, instead of vanishing after a while.
- Mail deleted for good gets a solid red strip that stands longer. It used to leave without any sign on the row.
- The next mail is active at once, without waiting for the row to leave, so quick key presses in a row each take the next mail.

## Postilaatikko 2026.12.27.2

- While you select mail, the selected messages have a clearly stronger colour and the others turn grey and dim. The message under the pointer is grey instead of blue, so it no longer looks selected.
- On a Mac, "Check for Updates…" and "Settings…" (⌘,) are now in the Postilaatikko menu, right after "About Postilaatikko", as in other Mac apps. They were in the Help and Mailbox menus.

## Postilaatikko 2026.12.27.1

- While you select mail, the empty checkboxes are fainter, so the selected mail stands out. A box is clear again when you point at its row or reach it with the keyboard, and always when the system asks for more contrast.
- The list no longer shows HTML code as the preview of a newsletter that has code in its plain-text part. Mail that already shows code keeps it until its content is fetched again.

## Postilaatikko 2026.12.26.3

- While you select mail in the list, the blue unread dots are hidden. Beside the checkboxes they looked like marks of selection. Unread mail is still in bold.

## Postilaatikko 2026.12.26.2

- In Gmail, a folder's list has all of its mail again when a background service keeps each mail only once. A mail with several labels was in the list of one of them only. Filtered lists, search and the numbers were right.
- A mail marked for encryption or a signature goes out with it or not at all. If the key or certificate was missing or had expired, the mail was sent without the protection, and nothing said so. A key that belongs to one sender address only was treated as missing too; it is now used. This concerns mail that this computer sends itself; with a remote helper, such mail was already refused.
- When the mail is on another computer, searching inside a folder of a Gmail account works. Such a search asks Gmail, and it never ended. "Search on the server" works there for the other accounts too. The service on the other computer needs this version. When no account's inbox could be searched, the app says so; it used to say that nothing was found.
- With a background service: new mail in the inbox opens at once. The service downloads its text when the mail arrives, up to 5 MB. It used to wait until you opened it.
- When the mail is on another computer, Refresh gets new mail from the mail server at once, every time you press it. It showed again what the other computer already had, and new mail waited for the next regular sync. The service on the other computer needs this version too.
- When the mail is on another computer, a mail you delete from a conversation goes from the open conversation too. It stayed there until now.
- In Gmail, mail in the trash or spam no longer shows in the lists of its other labels, as in Gmail itself. Taken out again, it is back in all of them.
- Every sync of a Gmail account is some seconds shorter in a large mailbox, and Done or Delete no longer waits for that part.
- The unread number beside a saved view counts mail that is in one of its Gmail folders and also somewhere else, such as the inbox.
- Programs that read a folder's mail through the service get all mail of a Gmail label too.
- When the mail is on another computer, the numbers beside the folders follow what you do: reading, moving and archiving mail, Undo, and new mail. They stayed as they were when the window opened. The service on the other computer needs this version too.
- When the mail is on another computer, pointing at a mail in the list has its text fetched before you click. This worked only with the mail on the same computer. The folder menu's choice of whether to download texts ahead now works there too; it did nothing before.
- When the mail is on another computer, Undo, Redo and the earlier versions of a draft work while you write. They did nothing there, and a reopened draft could be left without its sender. The versions are kept on the computer you write on.
- When the mail is on another computer, you can sign in to an account again, or add a Google or Microsoft account, from the app. It never got as far as the browser.
- When the mail is on another computer, syncing an account or all of them comes to an end, as does refreshing a saved view. The progress sign stayed on.
- When the mail is on another computer, these work now: swiping a mail away, dragging mail to a folder, Delete on one mail of an open conversation, moving ticked mail to the inbox, and in a separate mail window archiving, deleting, stars, marking as read and answering. So do making a rule from a mail, and opening a mail that stays in the list after it no longer belongs there. They ended in an error. The service on the other computer needs this version too.
- When the mail is on another computer, the list of all folders can show only the folders that have mail in Later. It was empty. The service on the other computer needs this version too.
- In Gmail, the list of folders with mail in Later has every folder of a mail with several labels. It had only one of them.
- When the mail is on another computer, "Force Re-sync" in the menu of the message list works. The service on the other computer needs this version too.
- "Force Re-sync" keeps the previews in the message list. Gmail mail lost them until each mail was opened. In Gmail it now also covers mail that has other labels besides the open folder's.
- When the mail is on another computer, copying mail to a folder works, also to a folder of another account. The service on the other computer needs this version too. A copy that fails is told there; with the mail on the same computer it is still only in the log.
- When the mail is on another computer, emptying the trash and deleting mail for good work, for one account or all of them. The service on the other computer needs this version too. When one account fails, the others are still emptied.
- When the mail is on another computer, marking a whole folder as read or unread works. The service on the other computer needs this version too. In a Gmail account with a background service, it now also covers mail that is in the inbox as well as in the folder.
- What the app cannot do yet when the mail is on another computer now gives a message instead of nothing: read receipts.
- The earlier versions of a draft are deleted when it is sent or discarded, as meant. The deletion failed, so the text stayed on the computer.
- With a background service, Done, marking as read, stars, opening mail and files, and Undo are faster in Gmail. They waited behind the service's own work; now they go first. Done takes one call to Gmail in place of two, and Undo asks only for what changed. The service on the other computer needs this version too.
- With a background service, Undo of an archived mail no longer fails on a mail server that does not tell the mail's new number. The mail came back, but the app said that Undo had failed.
- With a background service, rows of deleted Gmail mail that were still in the lists go away a minute after the service has updated. They were to go by themselves, but that could take weeks.
- Filter rules now run on new mail of a Gmail account when the regular sync finds it. They ran only if you opened or refreshed the folder first. Mail that was there before is left alone.
- Filter rules run only on mail that has just arrived. They also ran on older mail that was downloaded late: when a folder was opened or synced for the first time, when the sync period was made longer, or when the mail server had made a folder again. A rule that archives or deletes could so move old mail. In Gmail they also ran on spam and on your own sent mail when you opened those folders.
- Contacts synced from Google, Microsoft or a CardDAV server stay when a full sync cannot be stored. The address book was emptied first, and stayed empty if writing failed.
- A full contact sync no longer forgets how often you have written to someone, so the address suggestions keep their order.
- With "Always encrypt by default" or "Always sign by default", you can turn it off for one mail, and its draft keeps the choice. The switch moved, but the mail was encrypted or signed all the same. With PGP chosen for one mail in an account that always uses S/MIME, the mail was protected with both; now only with the one you chose.
- Messages that were in English in every language are now in Finnish too: undoing, searching the mail server, saving a search as a folder, and the settings for Google and Microsoft credentials.
- The calendar and the contacts call the app Postilaatikko in every language. They still used the name of the app it is based on.
- An empty file can be attached, and is still there when the draft is opened again. It was left out without a word.
- When a file cannot be read, the app says so and attaches the others. One unreadable file used to stop the rest.
- Attachments of a reopened draft show their real size. It was a third too large.
- A search result that could not be fetched from the mail server gives a message instead of nothing.
- A mail server's warning about a search goes away when the search is closed.
- When you pick another sender in a reply or a forward, the signature changes with it. The old sender's signature stayed in the mail.
- You can start writing at once. The cursor stays where it is when the signature arrives; it used to jump, so that the rest of a word could land before its beginning or in the To field.
- A Markdown reply without a signature has an empty line to write on above the quoted mail.
- Undo works the same way everywhere. After snoozing, Later or "back to inbox" it says when it is done, and the mail comes back to the list at once. Pressing Undo twice, or in the notification and in the undo history at once, no longer gives a false "Undo failed".
- A separate mail window tells when mail is marked as spam, with an Undo button, and offers Undo only when there is something to undo.
- Pressing Send on a draft that is already being sent, may already have gone, or is scheduled says so in your language.
- A signature that you removed no longer comes back when the draft is opened again, after Undo Send, or in a window of its own. A draft written in the Markdown editor gets no second signature when it is opened in the other one.
- Without the background service: when a mail was sent but its copy could not be saved in Sent, the app says so and keeps the draft. Before, the draft was deleted and nothing was said.
- Every mail now goes out through the main window, after the time to undo. An older way to send, which nothing used, is removed, and separate mail windows can no longer ask for it.
- 57 internal functions that nothing used can no longer be called from the app's window, among them older ways to move, snooze and mark mail as spam.
- About 80 more functions that nothing reached are removed from the code, among them an older download of mail text in the background. Nothing changes in use.
- A mail stays in the list when the connection breaks while it is being opened, on accounts that use IMAP. It could vanish from the list, or be kept cut short, and a search result from the server could be saved without its text. The app now tries once more over a new connection, and otherwise the mail loads the next time you open it.
- A mail larger than 50 MB is no longer copied or moved to another account cut short. The app refuses, and the original stays.
- Gmail: mail that was deleted elsewhere while the app was off for more than about a week no longer stays in the lists.
- Gmail: after many changes at once, more than about a hundred, the rest arrives within minutes instead of one part for each sync interval.
- Deleting mail for good no longer removes other mail in the folder that another mail program has marked as deleted. This happened on older mail servers that can only remove everything that is marked. Gmail is not one of them.
- Settings no longer warn that Gmail stops sending from other addresses in January 2027. Google has taken that back, and those addresses keep working. An own outgoing server for an address is still possible.
- An older version cannot open the mail database once this one has.

## Postilaatikko 2026.12.26.1

- **Get a reminder when nobody replies.** A bell beside Send later: choose tomorrow, in 3 days, in a week or your own time. If nobody has replied by then, your sent mail comes back to the inbox as unread, also on your phone, with a note such as "No reply in 3 days". A reply cancels the reminder. It works while your computer is off, and needs an updated helper. Ideas from Velo and monday.
- **Settings in seven panes, without a Save button.** General, Appearance, Inbox, Writing, Notifications, Privacy and Accounts, in a row at the top; ⌘1 to ⌘7 or the arrow keys choose one, and the window opens where you left it. A change takes effect at once; if it cannot be saved, it goes back and you are told. A search field finds a setting by its words. Contact sources, Google and Microsoft credentials and where the mail comes from are under Accounts, and turning the calendar and contacts on or off is under General.
- **Unsubscribe from a mailing list.** Mail from a list that says how to leave it has an Unsubscribe link beside the sender. One click sends the request, or a mail if the list wants one; if the list only has a web page, it opens. Nothing is sent before you click. Afterwards you can archive the sender's mail in the inbox, with Undo. Not offered in Spam or Trash. If it sends a mail, point at the link to see the address. With a helper, it needs an updated helper. Idea from Petrel.
- About is a window of its own: Postilaatikko menu > About Postilaatikko on a Mac, or the command palette. Its privacy and terms links now open this app's own pages.
- Moving an account up or down in Settings moved the wrong one if you have a shared mailbox.
- The Cancel button of some questions, such as deleting for good, was in English in every language.
- When a sender's name contains someone else's address, the real address comes first, in the list, the conversation, all-mail search and notifications: `evil@x.test (support@bank.test)`. Mailing lists that put the writer's address in the name look like this too.
- Snooze shows its times in the app's language.
- A notification with a long button shows its whole text; the button is on its own line.
- Undo of a deleted virtual folder now also brings back its star, badge and place in the sidebar if you changed other favourites in between. Before, the star was lost.
- A draft marked for encryption is no longer saved readable if encryption fails, for example because the key is missing. You get an error, and the text stays in the window. Found through Aerion v0.3.7.
- Mac: the app in the ZIP download keeps its signature when you unpack it. Before, macOS could refuse to open it. The DMG and automatic updates were not affected.
- Read receipts: the sender of a mail can no longer add their own headers or recipients to the receipt you send. An account with a separate login for its sending server now uses it for receipts too. From Aerion v0.3.7.
- Signing in to an account: a request that does not belong to the sign-in no longer interrupts it. Idea from Aerion v0.3.7.
- Built with Go 1.26.12, which fixes five known weaknesses in how Go handles network traffic.
- The Contacts extension now says that Google contacts are read-only. They have been since September; its description claimed that you can edit them.
- Work taken from other projects is now listed in docs/CREDITS.md.
- For whoever runs the edge channel: a new helper build no longer waits for a free Mac at GitHub, which could take hours. The Mac menu tests run on their own: when the menu or the Go modules change, every night and before a draft DMG.
- Mac: the download is about half the size (31 MB is now about 17 MB on Apple silicon), so updates arrive faster too. The app now contains the helper instead of a second copy of the same code. A helper that is already installed keeps working. If you use a copy of `postilaatikko-helper` taken out of the app, use the one inside the app instead.
- Read receipts and unsubscribe mails go to one address only, also when the address in the mail is written in an unusual way.
- Answering or forwarding a mail does not load pictures from the internet that its tables or colours point to, and the quoted mail cannot be drawn over the rest of the window.
- A saved answer or forward no longer loads the quoted mail's pictures from the internet when you open it again. It asks first, as a new answer does. Pictures in your own signatures show as before.
- Printing a conversation where you load images for only some of the senders no longer loads pictures from the others when their address is written in an unusual way. The offer to load images now appears for such mail too.
- The app's windows run only the app's own scripts and send no forms. If a piece of mail ever got past the cleaning into a window, it could not use the app's commands.
- The name of an attachment is shown and saved the way it really reads. Hidden characters in a name could make a program look like a PDF. The same characters are removed from senders' names in new mail.
- Calendar: an event with an unreasonable repeat rule can no longer freeze or close the app, or keep the other events from showing.
- Linux: when the app is opened a second time, it only talks to a running app of the same user. This matters on a computer with several users.
- With a remote helper, commands no longer ask the helper what this computer may do before their own request: one answer serves for up to a minute. Each command is one trip over the network shorter. The helper still checks every request, and the answer is dropped when the connection breaks, the helper restarts or refuses something.
- With a remote helper, a mail that the helper has not downloaded yet opens two trips over the network sooner. Its signature and attachment marks are now those of the downloaded mail. Needs the updated helper for both; with an older one it is one trip sooner.
- With a remote helper, archiving, deleting, marking and moving mail takes one trip to the helper instead of two; the helper still checks the messages before it changes anything.
- With a remote helper and several accounts, opening a draft for editing asks about all accounts at once instead of one after another.
- Contacts work again with a helper paired by code over its own certificate. They used a connection that did not trust it.
- The Later list opens at once in a large mailbox. With 620,000 mails, finding seven marked conversations took 4 seconds; it now takes about a millisecond.
- The Snoozed folder shows your snoozed mail again. It gave an error with a remote helper, and in many cases without one. With a helper, it needs the updated helper too.
- A deleted Gmail message with several labels no longer stays behind in the lists of the other labels. Rows left there earlier go away by themselves within a few days.
- Answering a mail from another of your Gmail accounts works. Gmail refused such replies, and the app said it was not certain whether they had been sent. They had not.
- When a message was certainly not sent, the app says so, and the draft can be sent again.
- When it is not certain whether a message was sent, the helper looks for it in Sent and the app tells you what happened. If Gmail does not have it, the draft can be sent again. Before, such a draft stayed locked for good. This needs the helper of this version.
- Address suggestions come faster in a large mailbox. A common word, such as your own name, no longer reads all mail that has it (in a test with 200,000 mails 0.16 s instead of 0.58 s, other names 0.01 s instead of 0.06 s).
- Searching all mail is much faster with Gmail. The app asked Gmail for every conversation it found, and Gmail allows about two a second, so a page took over ten seconds. It now uses the synced mail and asks only for what has changed since the last sync.
- Mail sent from an address with its own outgoing server gets its copy in Gmail's Sent again. The mail went out, but the copy was never saved. If saving a copy fails, the draft is now kept, and the message about it is written in plain words.
- Closing a mail tab where you had searched all mail no longer stops the main list, the sidebar and the other tabs from updating by themselves. Before, new mail appeared only after a restart or a manual refresh.
- A mail you have read stays read when you change the grouping, fold a card or start another action. Before, the unread mark could come back until the next sync, and in the Unread view the list could say that it had changed only because you had read something.
- Search no longer gets stuck on "Searching…" when you leave a folder, or choose a filter, while the mail server is still searching. Archiving or moving another mail no longer makes a running server search end with no results. Undoing while the results are being refreshed brings the mail back at once. Emptying the search box ends the search, and no longer leaves a "Load more" button that does nothing.
- The app opens faster. It now reads only what the mail list and the reader need before it shows them; the composer, the settings, the calendar and the contacts come right after, in the background.
- The folder that was open when you closed the app opens again also when your mail is on another computer that answers slowly. Before, All folders could open instead.
- Moving through a long mail list with the arrow keys is smoother on a Mac.
- A newsletter opens faster on a Mac, by about a third of the time the app itself takes.
- A mail opens at its full height at once. Before, it was cut to a low box for a moment on a Mac and then jumped.
- In the dark theme, a mail is dark as soon as it opens. Before, it was white until its last picture had come.
- With the HTML composer, an answer you had started could lose its text when a signature was added to it: when the list of senders arrived late, or when you changed to a sender who has a signature. The text now stays.
- A draft you open again, or move to its own window, no longer gets a second signature. A signature you edited is not joined by a new one when you add recipients, and one you removed stays away while the composer is open.
- Undo in the composer no longer drops the files you had attached. A draft opened again no longer shows the same file twice, or says that files could not be restored when they are there.
- When the list of senders was slow to load, closing a mail could leave two drafts of it, and a mail you had discarded could come back as a draft.
- A draft that was saved, sent or moved to its own window in the first moments after it was opened could lose its files, its text and its encryption, when the helper was slow to answer. The composer now waits until the whole mail and its encryption settings are there. The same goes for a mail saved right after a change of sender.
- A draft you open again shows its text at once, also when the helper is slow. What you write or change before the composer has finished opening now stays; it was overwritten before.
- Undo pressed right after typing in the composer takes back one edit, not two.
- When you changed the sender of a mail twice in quick succession, it could end up signed or encrypted by the rules of the first one. The last choice now counts.
- The arrow keys answer faster still in a long mail list on a Mac. Swiping a mail sideways with two fingers works as before.

## Postilaatikko 2026.12.24.3

- Mac: the Apple silicon app is now built on GitHub's Intel machines, because Apple silicon ones were not available. A new check stops a release whose app is built for the wrong processor or lacks its native macOS code. The app itself is unchanged.

## Postilaatikko 2026.12.24.2

- Opening a mail no longer fetches small icons for its links from Google. While images are blocked, showing a mail contacts no outside server.
- Only the app's own script can run in the frame that shows a mail, as a second barrier behind the cleaning of its HTML.
- The app cleans the HTML of mail, replies, drafts and signatures again when it gets them from a helper, instead of trusting that the helper did. In a test this took about 3 ms for a 100 kB mail.
- Gmail: the HTML of a mail is cleaned before it is stored, as it already was for other accounts. Mail stored earlier is cleaned when the app gets it from a helper.
- Numbered lists keep their starting number and style.
- Helper: automatic updates from `main` (the edge channel) are published only after all tests pass for that version, and only when the helper itself changed.
- Mac: attachments you open or save are marked as downloaded, as in a browser, so macOS checks a program inside one before it runs for the first time.
- Helper on Linux: it now locks itself to its own files when it starts. It cannot open the rest of its account, start other programs or reach other programs on the computer. An installed helper gets this with its next update.
- Helper on Linux: mail is taken apart and cleaned in a process of its own that has no files, network or passwords. A mail that crashes it is kept as plain text, and other mail is not affected.
- Network library updated (golang.org/x/net 0.64.0), which fixes a known flaw where a crafted server name could use a lot of processor time.

## Postilaatikko 2026.12.24.1

- **Mail opens much faster over the network.** The app used to ask the helper nine or more questions in a row for each mail; now it asks one. In a test with a helper 70 ms away, a mail opened in 126 ms instead of 675, and in 70 ms if you point at it first. Needs both this app and an updated helper.
- **Undo instead of a question.** Deleting a virtual folder or a filter rule happens at once, with Undo beside it. Undo puts it back in the same place with the same settings.
- **F6 moves to the next pane,** Shift+F6 to the previous one: folders, list, message. It works from a search field and from inside a message too. On a laptop, press fn+F6 unless your F keys are set as standard function keys. Alt with the arrow keys works as before.
- Archiving no longer gets as slow in a long list: with 200 rows loaded a row was gone in 318 ms instead of 426 in a test. The app also does less work on every change of the window.
- Under the hood: every automatic test of the app's windows now runs before a change is accepted (half of them did not), and tests that checked a copy of the code now check the app. Nothing looks or works differently.
- An open mail is no longer drawn a second time when the helper confirms that nothing changed.
- Under the hood: a tool that measures how long opening and archiving a mail take.

## Postilaatikko 2026.12.23.5

- **Menu bar in the app's language.** On the Mac, the Window menu and the menu with About, Hide and Quit now follow the language chosen in the app; they were always in English. In Finnish, the second menu called "Postilaatikko" is now "Kansio".
- Mac: the update window and the system's own dialogs are in the Mac's language, Finnish included, instead of always in English.
- The update window shows only what is new since your version, instead of the whole GitHub page. The first update to show it is the one after this change.
- Checking for updates no longer fails while a new release is being built; the new version is offered when all its files are ready.
- Attachments in a message have one header instead of two.
- Done is now archive and mark as read, with one button and the key E, both in the reader and on a message row. Archiving without marking as read is in the ⋯ menu.
- A starred message has a star in the list and beside its subject.
- Reading toolbar: nine buttons on one row, on a shade of its own beside the message list. Archive, Spam, the reading mode, Focus thread and Print are in the new ⋯ menu, with their keys. In a narrow window more buttons move into the menu instead of wrapping onto a second row.
- Message list: a row shows the folder icon only when the list has mail from more than one folder, and the names All, Unread and Later are no longer cut off.
- A message in a conversation shows its date once, beside the picture; the full date is in the tooltip of its heading and in its details.
- The light theme and the other themes have the same rounded message rows and header as the dark one.

## Postilaatikko 2026.12.23.4

- Virtual folders, search results, the mail of one person and the right-click menu now remove mail the way the inbox does: the row leaves and the next message opens at once, a failure or an undo puts it back in its place, and nothing claims new mail afterwards.
- Virtual folders: a refresh no longer reports a changed list, or drops older mail you had loaded, just because it fetched the first page only.
- Search results below an archived one are no longer drawn again.

## Postilaatikko 2026.12.23.3

- Archiving, deleting, moving and marking as spam no longer wait for the server: the row leaves and the next message opens at once, and you can go on to the next one straight away. With the mailbox on another computer this used to take 0.6 to 2 seconds. If the action fails, the message comes back to its place.
- Message list: after an archive only the archived row leaves; the rest stay where they are and are not drawn again. The list no longer claims new mail after an archive or after reading a message. The bar above the list now counts new mail only; when something else has changed, it says so without a number.
- Undo puts the message back in its place in the list.
- The unread counts of virtual folders are up to several hundred times faster to compute (2 to 4 seconds before on a mailbox of 600,000 messages), which leaves the helper free for everything else.

## Postilaatikko 2026.12.23.2

- Mail with one person: click a sender's picture or name (or ⌘⌥P, or the message's menu) and the message list shows everything between the two of you, sent and received, from every account. The cross or Esc brings the list back as it was. People are matched by address, never by name. Mail in the bin and in spam is left out.
- Attachments by person: the same view has an Attachments tab. Click a file to open its message. File names in mail that is not downloaded are asked from Gmail when you open the tab; the files themselves are not downloaded. For other mail servers it says how many messages are not known. With the mailbox on another computer, the helper there must be updated first.
- App framework: Wails 2.17.4. On Linux, content embedded in a mail can no longer reach the app's internal commands (GHSA-r5j2-ghh9-2jqw).

## Postilaatikko 2026.12.23.1

- Reading: messages open faster. A click no longer waits for a possible second click, a thread you point at is read in advance from what is already downloaded, and missing texts are downloaded newest first, three at a time. The last 30 threads open instantly.
- Notifications: new mail in an inbox gives a desktop notification also when the mailbox is on another computer; until now there was none. It names the sender and the subject, clicking it opens the message, and the sender and domain rules in Settings > Inbox apply. macOS asks for permission the first time.
- Reading: "View Source" shows a message as it was received, with buttons to copy it or save it as an .eml file. It is in the message's menu, the Message menu and the command palette (⌘⌥U), in both reading modes, and now also works when the mailbox is on another computer (the helper there must be updated too).
- Esc in a dialog closes only the dialog, not the conversation behind it as well, and the close cross of every dialog is in the dialog's own corner instead of the window's.
- Reading, dark mode: when one dark block fills most of a mail, the bubble and the parts of the mail that were white take its colour. Before, the mail sat in a frame of another colour. A small coloured banner no longer colours the whole bubble.
- Appearance: every icon now comes from one outline set (Lucide, as Selkeä asks); company logos stay. Starred, pinned and unread are the same icon filled in, and the star in the reading toolbar is now really filled when a conversation is starred.
- Look: up to date with the Selkeä design system. Text on buttons in the accent colour is black or white, whichever is easier to read (black on the Mac's blue). Accent-coloured text and outlines are lighter in dark mode and darker in light mode. The app uses the system font instead of Inter.

- Look: message bubbles and list rows have tighter corners, the same as in the Selkeä design system (bubbles 10 px, every list row 6 px).
- Passwords and sign-ins: the Keychain now lists them under "postilaatikko" instead of "aerion". Nothing has to be entered again: existing items are copied when first used and kept up to date, so an earlier version still works.
- Data folder: on the Mac and Linux the app's folder is now called Postilaatikko instead of Aerion, and the mail database postilaatikko.db. The app renames them once at start-up, when nothing else has the mailbox open; no mail is copied or downloaded again, and links under the old names keep earlier versions working. A helper on another computer renames its database only when asked (a file named `storage-rename.request` in its data folder). Windows keeps the old names.
- Helper, Gmail: mail you have moved to Trash no longer comes back in All Mail as unread. Messages already filed in both places are corrected at the next syncs.
- Send later: cancelling a scheduled message keeps it in Drafts. Before, the text was gone for good. If it can't be saved, the message stays scheduled and you choose whether to cancel anyway. Needs this version of the app; the helper is fine as it is from 2026.12.22.4.

## Postilaatikko 2026.12.22.4

- Compose: a file dropped on the text of a Markdown message is attached. Before, it was ignored without a word, or a text file's contents were pasted into the message. Markdown is the default format.
- Compose: a name dragged between To, Cc and Bcc can be dropped anywhere on the field's row, and the row lights up. Before, it had to land exactly on another name or the text box. Cc and Bcc appear while you drag, and a name dropped elsewhere stays where it was.
- Send later: the Scheduled view and the thread update as soon as a scheduled message is added, moved, cancelled or sent, also from another window or device. Needs the new helper.
- Send later: a device paired with the helper before scheduling existed is told to pair again, instead of being shown the old Studio setup.
- Shortcut list and menus: "Kohdista ketjuun" has the same target icon as its button.
- Threads: a reply you have scheduled shows at the end of its thread as a dashed bubble with its text and sending time. You can change the time there, or edit the message: it is saved as a draft first and only then taken off the schedule. Needs this version of both the app and the mailbox helper.
- Release build (macOS): packaging waits when the system still holds the disk image, instead of failing the whole build. This stopped the Intel build of 2026.12.22.3.

## Postilaatikko 2026.12.22.3

- Compose panel: collapse it to a small bar with the arrow in its title bar, or move it by dragging the title bar (or with the arrow keys on the grip), so you can read the message you are answering. A collapsed message keeps its text. Starting a new message or reply brings it back instead of replacing it.
- Find in message: a small box in the corner of the message replaces the full-width bar, so the message stays in place. It shows how many matches the whole thread has, and Enter, Shift+Enter or the arrows step through them.

## Postilaatikko 2026.12.22.2

- Helper: if the mail worker stops with an error while the helper shuts down, the error is now in the log. Before, it was dropped.
- Compose in its own window: the window opens without waiting for a slow helper, and a message popped out of the main window brings its text along instead of being fetched again.
- Compose, open in its own window: the compose panel stays, locked, until the new window has the message. If the window can't open or load it within 45 seconds, it is closed and you go on writing in the panel. Before, the panel closed at once. Pressing the button during an autosave no longer creates a second draft.
- Compose: text you type while the composer is still starting up is autosaved. Before, it was taken as already saved until you typed more.
- Compose in its own window: if the draft can't be loaded, the window says so and offers a retry. Before, it opened as an empty message still tied to the draft, and saving or discarding there could destroy the draft.

## Postilaatikko 2026.12.22.1

- Find in message: the "All mail" button is gone from the find bar. Pressing the find shortcut again still searches all mail with the same text.
- Reading pane, dark mode: the background behind the messages is one fixed dark colour, and every message bubble stands out from it. Before, a dark-mode HTML mail made its bubble exactly the colour of the pane.
- Search: with a remote helper, searching in All inboxes or in a single folder works. Before, every such search failed with "Viestejä ei voitu ladata juuri nyt"; only All mail worked. Both the app and the helper need this version.

## Postilaatikko 2026.12.21.1

- Snooze: the Snooze dialog opened from the message context menu closes after you confirm or pick a preset. Before, it stayed open as if nothing had happened, although the conversation was snoozed.

## Postilaatikko 2026.12.20.1

- Updates: in builds with Sparkle, "Check now" pressed right after opening Settings → About no longer falls back to the GitHub release check, and the automatic-update help text no longer mentions GitHub Releases.

## Postilaatikko 2026.12.18.2

- Updates: macOS builds now include Sparkle when the signing key is set, so published releases install themselves. The first release with Sparkle has to be installed by hand.

- Rail: only one item is highlighted. When the view you're in is a favourite, the favourite gets the highlight and Mail doesn't.
- Updates (groundwork): macOS release builds can install updates with Sparkle, and Ohje gets "Tarkista päivitykset…". Not active yet: the release build does not include Sparkle until the build workflow is changed. Until then the existing check against GitHub releases stays.

## Postilaatikko 2026.12.18.1

- Rail: the favourite you are viewing is highlighted, like the Mail icon. Right-clicking a virtual folder favourite now offers "Muokkaa virtuaalikansiota" to change its contents, not just its icon.

## Postilaatikko 2026.12.17.2

- Message list: after E (or another action) removes the active row, the active row returns to the message last open in that folder or view, even if the reading pane was closed. Only when that message is gone does the next row down become active.
- Settings: each sender address can now send through its own outgoing server (Settings → account → Sähköpostiosoitteet → Muokkaa → Lähtevä posti → Oma palvelin). Enter the server, port, security (STARTTLS or TLS), username and password, and check them with "Testaa yhteys". The list shows which server each address uses and warns about addresses Gmail stops sending in January 2027. The password is stored encrypted and never shown again.

## Postilaatikko 2026.12.17.1

- Quitting: if the app is asked to stop (Ctrl-C, `kill`, system shutdown) and the clean quit hangs, a second request now ends it at once. Before, every later request was ignored until a forced kill.

## Postilaatikko 2026.12.16.1

- Dialogs: Tab moves between fields again in dialogs opened while a message is open (for example "Add email address" in settings). The reader's own Tab navigation no longer takes the key.
- Composer: the sender (From) list starts loading as soon as the composer opens, alongside draft history, instead of after it. A slow or stalled history call no longer leaves the sender empty.
- Settings: toggles keep their full size next to long help text ("Poista seurantaparametrit linkeistä" was drawn squeezed).
- Sending (groundwork, no settings yet): a sender identity can have its own outgoing server. Mail from such an address goes through that server, in Send and Send Later, never through Gmail, and a Sent copy is always kept. The settings to configure it come in a following release.
- Sending (groundwork, no settings yet): an identity's own outgoing server can be saved with its password. The helper keeps the password and never sends it back; removing the server or the identity removes the password too.
- A kept row whose lookup fails for a passing reason (busy database, backend error) now stays in the list with "Could not check this message. Try again." Only a message the backend reports as missing leaves the list.
- Look: corners and shadows follow the shared Selkeä scales. Large corners (dialogs, the command palette, popovers) are now 10 px, and raised surfaces use Selkeä's shadow; smaller corners are unchanged. New hard-coded corner sizes and shadows are blocked by a test.

- Message list: a row whose message was already moved or deleted elsewhere (kept in place until you re-sort) now leaves the list when you click it, with a short note, instead of showing "re-sort the list" on every click.
- Message list: when the open row is partly scrolled under the list header, its chevron is cut off at the list edge too, instead of being drawn over the tabs and filter row.

## Postilaatikko 2026.12.14.4

- Message list: when the open message scrolls out of view, its chevron stays at the top or bottom edge of the list, half height and dimmed, with an arrow pointing toward it. Clicking it scrolls back to the message.
- Message list: an open message that is not the active row no longer shows a hollow notch. Its row's right end fades into a lifted reading-pane colour that carries on into the chevron, with a border only on the point.

## Postilaatikko 2026.12.14.3

- Repo: a local `frontend/node_modules` symlink slipped into #585; it is removed and `.gitignore` now ignores the path whether it is a folder or a symlink.

- Message list: the open-message chevron now covers the scrollbar lane at the open row, so it no longer looks fused to the scrollbar.
- Reading pane: archiving or acting on another row no longer redraws the message you are reading. It used to drop the downloaded body, show "Ladataan viestin sisältöä…" and lose your place; now only the read/star flags update.
- Message list: when the open message is also the active row, the row's highlight runs on into the chevron as one arrow shape.
- Reading-pane toolbar: every icon is now from one outline set (Lucide), the Done check sits centred in its fill, and the chat/list switch shows its "on" half as a raised button instead of a dark hole.
- Roadmap: storage-rename step 1 marked merged.

## Postilaatikko 2026.12.14.2

- Settings → Accounts → OAuth: the built-in client's badge says "Sisäänrakennettu" (Built in) instead of "Aerion", and the help text no longer names Eterno Mail. A test keeps upstream names out of on-screen text and translations.
- Internal: the data folder and the database file name are decided in one place for the app, the helper and the tools, as the first step of renaming them from Aerion to Postilaatikko. No change for users.
- Roadmap: statuses brought up to date (Selkeä step 1b, Gmail one-row migration, sender follows recipients, Markdown by default, active row vs open message and Gmail-folded quotes are merged).
## Postilaatikko 2026.12.14.1

- Message list: the active row (what E, archive and other list keys act on) and the open message (what the reading pane shows) are now separate and look different. Moving the mouse over a row or pressing the arrow keys makes it active, with the accent highlight, without opening it; Enter or a click opens it. The open message has no highlight of its own: the edge of the list bulges into a chevron at its row, pointing at the reading pane. After an archive or delete of the active row, the next row down becomes active and the reading pane keeps the message it was showing. Before, the list keys could act on a different row than the one that looked selected, and archiving another row could close the open message. Hovered rows no longer have a look of their own, and the three quick-action icons show only on the active row.
- Replies: the quoted history in sent mail now carries Gmail's quote markup, so Gmail folds it behind "•••" instead of showing the whole history under the new text. Only the blockquote after the "On …, … wrote:" line is marked; a quotation typed in your own text stays visible.
- Message list header (dark themes): one band instead of stacked panels. The title row is as tall as the reading pane's toolbar, so the line under both runs straight across. Title, view tabs, grouping and day headings start at the same left edge, and the icons end at the same right edge. The view tabs lose their darker box and the chosen tab is a quiet raised segment instead of a bright accent fill. The grouping button ("Päivän mukaan") shows ▾ instead of ⇅, so it no longer looks like a second sort button.

- Cmd-P (Ctrl-P on Linux) prints the open conversation, like File > Print…, which now shows the shortcut. The command palette opens with Cmd-K only; Cmd-P and Shift-Cmd-P no longer open it.
- Conversation view: an HTML email's bubble takes the email's own background colour at its edge, so the email and its frame read as one surface instead of a box inside a box (white in light themes, the converted dark colour in dark themes). A gradient or image background keeps the usual tinted bubble; plain-text mail is unchanged. The sender line turns dark on a light bubble.
- The reading pane no longer shows a horizontal scrollbar under every message in dark themes. The pinned subject header stuck out 4 px on the right because it assumed wider padding than dark themes use.
- Message list previews no longer show Markdown syntax from senders whose plain-text part is Markdown: "[Shop](https://…) # Hello" now reads "Shop Hello". Applies to mail already in the list, without a resync.

## Postilaatikko 2026.12.13.2

- Message list: cards have room between them (6 px, 4 px in compact density) and more space above and below the text (10 px; 6 px in compact density). The values now come from the Selkeä design system's card-list rule. Selected and hovered rows in dark themes take the theme's colours and the accent colour instead of fixed blues.
- Message list dates follow the app language: "9.12." and Finnish weekday names instead of "Dec 9" and "Wednesday".

## Postilaatikko 2026.12.13.1

- The default light and dark themes now use the Selkeä design system's colours: grey window chrome, clearly visible borders, darker secondary text in light and lighter in dark (all text now passes WCAG AA). Buttons, selection and focus follow the accent colour chosen in macOS System Settings, with teal where the system does not provide one. Mail bubbles are tinted from the light card colour. The other theme families are unchanged.

- The Intel Mac test build works again: the bundled mailbox service, cross-compiled for Intel without cgo, failed to build since 2026-12-04. In that build the service skips the App Nap opt-out.

- Built with Wails 2.16 (library and build tool), the version Aerion adopted to fix a launch crash with WebKitGTK 2.54 on Linux.
- Colours now come from the Selkeä design system's names (surface, text, accent, danger …). Every theme looks the same as before; the old colour names remain as aliases while the code moves over. A test checks text contrast in every theme and keeps the 24 existing weak pairs from getting worse.

## Postilaatikko 2026.12.12.2

- One row per Gmail message (preparation, no visible change yet): search in a folder will also find messages that are there by Gmail label once copies are collapsed. Until then search works as before.
- One row per Gmail message (preparation, no visible change yet): once copies are collapsed, Gmail sync, label changes, moves and deletes add or remove a label on the one message instead of creating or deleting copies. A message leaves the app only when it has no label left.
- One row per Gmail message (preparation): moving or archiving now tells the mailbox service which folder you are looking at, so once copies are collapsed it takes that folder's Gmail label off and leaves the message's other labels alone.
- One row per Gmail message: the mailbox service can now collapse Gmail label copies into one message per Gmail id. It runs only when asked (a request file in its data folder), backs the database up to `aerion.db.pre-onerow` first, and is all-or-nothing. On the owner's helper it takes about 25 minutes and roughly halves the database.

## Postilaatikko 2026.12.12.1

- Conversation view: while a long message scrolls, the sender's avatar and the time now travel down its edge instead of a sender bar pinned across the bubble. Message dates read "9.12.2026 klo 08.00" in Finnish instead of "at".
- The menu bar's Message / Event / Contact menu no longer switches back to English ("Message") when the view changes.
- Dark mail content no longer shows a darker box inside the message bubble: a darkened mail now takes the exact colour of its bubble, including the per-sender tint.
- Settings → General now opens with a card that says where your mail comes from: a server on another computer (named, e.g. "budjettirajoite") or the service on this computer, and whether it is connected.

## Postilaatikko 2026.12.11.4

- The macOS menu bar follows the app language and uses the same names as the rest of the app (Arkisto, Muokkaa, Näytä, Viesti…; "Uusi viesti", "Merkitse myöhemmäksi"). It changes along with the language setting. The system Window and app menus are still provided by macOS/Wails.

- Every command now has one name, taken from the command list: buttons, menus and toasts no longer keep their own copies. Names that had drifted now agree ("Uusi viesti", "Kursivointi", "Lataa etäkuvat", "Siirrä kansioon…", "Kopioi kansioon…", "Sulje välilehti", "Synkronoi kansio"). Extra detail such as "uudelleen peruuttaa" shows only in the command palette and shortcut help. Translations in other languages were kept.

- Text that was written straight into the app now comes from the translations: the left rail ("Posti", search, new virtual folder), account and identity settings, OAuth credential settings, search and list helpers. Two screen-reader labels in the inbox settings were in Portuguese. A test keeps new hard-coded text out.
- One name for the "deal with it later" list: **Myöhemmin** (English: Later). The tab, the view and messages formerly said "Vaatii minua" or "Käsittele myöhemmin"; the L key is now "Merkitse myöhemmäksi" in every menu. The unread-or-Later folder filter, formerly "Odottaa minua", is now "Lukemattomat + Myöhemmin". A test keeps these names in step with the command registry.

## Postilaatikko 2026.12.11.3

- Opening a message being written in its own window ("Avaa uudessa ikkunassa") could hide it for minutes while the window waited on the helper; the window now appears at once and fills in the draft when it has loaded. It can also be closed while it is still loading; before, the close button did nothing until the draft arrived.

## Postilaatikko 2026.12.11.2

- A new message's sender follows its recipients: the address you last wrote to them from, or else the account where their mail is. A note next to "Lähettäjä" says why; picking a sender by hand always wins. Replies, forwards and saved drafts keep their sender. Database update 91 builds the address history once (about 11 s on a large helper).
- Groundwork for storing each Gmail message once: the thread view decides which messages belong to the open folder from all of a message's labels once the migration has run (no visible change before it).

- Groundwork for storing each Gmail message once: virtual folders are ready to read label memberships once the migration has run (no visible change before it).

- Groundwork for storing each Gmail message once: folder summaries now also count a message that a Gmail label reference places in the folder (no visible change yet; every reference still matches its own copy). Database update 90 adds the matching change-tracking triggers.

## Postilaatikko 2026.12.11.1

- A message whose content had to be downloaded could stay on "Ladataan viestin sisältöä…" until you opened another message and came back; the downloaded content now replaces the spinner straight away.

- Planning only: the one-row-per-Gmail-message plan reuses the existing Gmail reference table instead of adding a new one. No behaviour change.

- Planning only: measured the one-row-per-Gmail-message migration on a copy of the helper database (under 5 minutes, about half the size, no folder totals changed); script in `scripts/onerow/`. No behaviour change.

- Planning only: design for storing each Gmail message once instead of once per label (roadmap "One row per Gmail message"); no behaviour change.

## Postilaatikko 2026.12.10.2

- "Muokkaa luonnosta" opens drafts written in Gmail without a remote helper too: the All Mail copy a thread shows is traced to the Drafts copy, a failing Gmail API lookup no longer blocks opening, and a draft only the connected helper knows is fetched from it.

## Postilaatikko 2026.12.10.1

- "Muokkaa luonnosta" works in helper mode for drafts written elsewhere (Gmail web, another device): the helper now finds the draft from the thread message, including when the thread shows the All Mail copy, and adopts it so saving replaces that draft instead of duplicating it. Needs the helper updated too.
- "Luonnoksen lataaminen epäonnistui" now says why the draft could not be opened, so the failure can be traced.
- The left rail's favourite folders can now have their own icon: right-click → "Muokkaa kuvaketta…" to set up to two letters or an emoji and pick a colour; "Palauta oletus" brings back the automatic initials.

## Postilaatikko 2026.12.09.2

- The reading-mode toggle is now a compact segmented control: a muted track with a raised thumb under the current mode and its icon in the accent colour. The 2026.12.09.1 version drew each half as an oversized rounded blob in solid blue.
- In bubble mode, designed HTML mails (invoices, newsletters) get an inner margin on their white card, so text no longer touches the card's edges.

## Postilaatikko 2026.12.09.1

- Bubble mode no longer runs a message's lines together. Mails written as plain lines separated by line breaks, with no paragraphs (parcel notices, many receipts), lost every line break and showed as one paragraph. Stored splits are recomputed once so already-opened mail is fixed too.
- The reading-mode toggle now shows the current mode clearly: that half is filled with the accent colour (and the bubble icon turns solid), the other half is dimmed.

- A message the list marks with a paperclip now shows its attachments when opened. Gmail keeps a copy in Inbox and in All Mail; the list counted both, but the reader kept one copy, and when only the other copy knew about the attachment the reader showed none.

- Virtual folders are findable again. Since the sidebar redesign the wide layout had no place that listed them, so a saved virtual folder seemed to vanish. They now appear at the top of "Kaikki kansiot" (with unread count, a star to put one on the left rail, edit and delete), the folder search filters them too, and a newly saved virtual folder is put on the left rail straight away.

## Postilaatikko 2026.12.08.1

- Bubble reading mode now hides quoted history and signatures again when the app runs against the mail helper. The split was being attempted on the desktop, which holds no mail, so every bubble showed the whole original with all its quotes.
- In bubble mode, mail you sent from an address that isn't the reading account's own (another of your accounts or an alias) now sits on the right instead of the left. With the mail helper, aliases from Settings → Accounts now count as yours too; before, the reader's list of your addresses came back empty in that mode.
- The reading-mode button is now a two-part toggle with both modes always visible (bubbles and list), the current one highlighted. The list icon replaces the envelope that looked like "mark as read".
- Gmail accounts have a "Tuo Gmailista" (Import from Gmail) button under Settings → Tilit → the account → Identiteetti. It reads the addresses set up in Gmail's "Send mail as" list and adds the verified ones that aren't identities yet, with their Gmail display names. Nothing is changed in Gmail. It uses the account's existing Google sign-in and works with the mail helper too.

## Postilaatikko 2026.12.07.13

- A search limited to one account can be saved as a virtual folder. The Tallenna button used to be greyed out whenever the search was limited to an account; now it opens the save dialog with all of that account's folders selected.
- Printing keeps text readable. Backgrounds still don't print, so text that only showed up against one (white text on a coloured button, for example) used to come out pale grey on white paper; it now prints dark. Other text colours stay as the sender set them.

## Postilaatikko 2026.12.07.12

- "Uusi posti-ikkuna" (New Mail Window, ⌘⇧N) is hidden for now: on macOS it kept opening a blank window stuck on "Opening mail… settings". The button, the File menu item and the command are gone; the code stays in place, commented out, for a later fix. Tabs and detaching a conversation into its own reader window still work.

## Postilaatikko 2026.12.07.11

- Printing has a new layout. The toolbar print button prints the whole thread, and each message has its own print button. Nothing in the messages is shortened: every message prints in full, with quotes, signatures, every address, the date and its attachments listed. Only the layout is compact: the subject once at the top, and two header lines per message instead of a table. Blocked remote images stay blocked in print too.

## Postilaatikko 2026.12.07.10

- The print button works on macOS: it opens the standard print dialog with the open conversation. It used to do nothing, because the app's web view ignores web page printing.

## Postilaatikko 2026.12.07.9

- Mail written in Markdown looks cleaner for recipients: a readable 15 px system font with 1.5 line spacing, a blank line's worth of space between paragraphs, and tidy lists, quotes, headings and code. Paragraphs used to run together with no gap.

## Postilaatikko 2026.12.07.8

- Gmail accounts: a file attached without a file name in its header (common from Outlook, for example an Excel sheet) no longer disappears from the message. The list showed a paperclip but the message had no attachment. Messages already opened keep the old result until their content is downloaded again.

## Postilaatikko 2026.12.07.7

- The bar that appears when you select conversations shows "5 valittu" again instead of a sliver, and no longer runs past the list's edges. Its buttons are now icons; hover for the name.

## Postilaatikko 2026.12.07.6

- The "N uutta tai muuttunutta" pill counted each new mail twice: once for itself and once for the old conversation it pushed off the end of the loaded list. Five new mails now show 5.

## Postilaatikko 2026.12.07.5

- Message toolbar buttons no longer lift, grow or cast a shadow on hover; they only show a grey hover background.

## Postilaatikko 2026.12.07.4

- The message toolbar fits on one row again. "Käsittele myöhemmin" and the Keskustelu/Perinteinen switch are now icons; hover for the name. The reading-mode icon shows the current mode, and clicking it switches to the other.

## Postilaatikko 2026.12.07.3

- "Uusi posti-ikkuna" still stalled step by step in 2026.12.07.2 ("ui state", then "theme timed out after 15 s"). The main app answered a window's requests one at a time, so one slow request held up all the rest; it now answers them independently (composer requests stay in order). Any request that takes over 2 s is now written to the window's log in `~/Library/Caches/Aerion/logs/`.

## Postilaatikko 2026.12.07.2

- "Uusi posti-ikkuna" still went blank with "settings timed out after 15 s" in 2026.12.07.1. Settings are now kept in memory once read, so a new window no longer waits for database connections that sync or search are holding. If settings or window state are still slow, the window opens with default preferences instead of staying blank.

## Postilaatikko 2026.12.07.1

- "Uusi posti-ikkuna" no longer stays blank with "settings timed out after 15 s" while mail is syncing. Settings and the image allowlist are now read from the database's read-only connections, which sync cannot tie up.

- Reader: a message no longer stays on "Ladataan viestin sisältöä…" until you switch tabs. If the conversation reloaded (e.g. after a sync or marking it read) while the body was downloading, the finished body was thrown away; it is now kept and shown. Each body is downloaded once and shared by tabs and extra mail windows.

## Postilaatikko 2026.12.06.1

- Search: an empty search (e.g. from the left-column search icon) invites you to type and points at the search operators, instead of saying "Ei tuloksia haulle """. The "0 tulosta" count and the save/sort row appear only once there is a query.

- Settings → Viestinkirjoitus: after "Tarkista päivitykset", Punakynä's version shows once (e.g. "Punakynä 0.1.30 on ajan tasalla.") instead of on two lines, and the dictionary list scrolls with the dialog, so there is one scrollbar instead of two.

## Postilaatikko 2026.12.05.5

- Conversation (bubble) view: only the account you are reading in counts as you. Mail from your other accounts now sits on the other side, so a thread between, say, your Gmail and Peliteoria addresses alternates instead of stacking everything on the right.

- Message list: no more white strip beside a short list, such as the empty All Mail search that the sidebar search icon opens. The scrollbar appears only when the list actually scrolls, and its space stays reserved so rows don't shift.

- Punakynä fixes that add punctuation (", koska") now replace the space before the word too, so accepting one no longer leaves "kanssa , koska" (which Punakynä then flagged as an extra space).

- Account settings → Kansiot: one scrollbar instead of two (the folder list no longer scrolls inside the scrolling dialog); the bulk buttons stay at the bottom while you scroll.
- HTML editor: the spelling checker no longer underlines quoted text in replies (Punakynä and the Markdown editor already skipped it).
- "Asenna Punakynä" before the first Punakynä.app release says there is no release yet, instead of "404 Not Found".

## Postilaatikko 2026.12.05.4

- Accounts on the helper (Cube): adding, editing, removing and defaulting a sender address (e.g. a Gmail "send as" alias) now works. "Lisää sähköpostiosoite" used to hang, because the call went to a local account table that a remote workspace doesn't have. The helper has new routes for this (account.manage grant), and an address can only be changed through the account that owns it.

- Conversation view: plain HTML mail (Markdown sent from Postilaatikko, ordinary Gmail/Apple Mail messages: no colours, tables, images or stylesheets of their own) now reads like a plain-text message in the app's colours and type, dark mode included. It used to sit on a thin white sheet with no margins. Designed mail keeps its white canvas.
- Reply and forward headers give the original's time in your time zone ("12:22:56 PM EET"), not UTC.

## Postilaatikko 2026.12.05.3

- Search: the field no longer shrinks to a sliver in a narrow list: the result count / "Haetaan…" moved to its own line under the field, and the field keeps a minimum width. The searching state is said once (the count is replaced by "Haetaan…" while a search runs, instead of "0 tulosta · Haetaan…"), and the server-search link just reads "Hae ladatusta postista".

- Docked composer: the sender at the bottom shows the address (names repeat across accounts, so the name alone didn't say which account sends), and its list always opens upward instead of off the bottom of the window.
- Recipient suggestions no longer pop up after you've moved on to the message body (a search that finished late reopened the list), and an address already added isn't suggested again.

- "Uusi posti-ikkuna" works on a real account folder or a saved view when the mailbox lives on the helper (Cube): it failed with "mail folders unavailable" because the window looked the folder up in a local table that a remote workspace doesn't have. It now asks the helper.

## Postilaatikko 2026.12.05.2

- The composer is a Markdown composer by default: it renders as you write (Obsidian-style), with Source to show the Markdown. HTML is the second choice, picked in Settings → Composer only; the composer no longer has a format menu, and plain text is folded into Markdown (a saved "plain text" choice opens as Markdown). Replies and forwards quote the original as Markdown (links, emphasis and lists kept, images left out); HTML signatures arrive as Markdown; drafts reopen with their Markdown. ⌘B and ⌘I wrap the selection in ** and *. The native menu item is now "Show Markdown Source".

- CI: pull requests no longer wait for the scarce macOS runner. The native-menu tests run on pushes to main (when relevant), before every draft DMG (a failing run blocks the DMG), nightly at 03:17 Helsinki, and on demand ("macOS tests" workflow).
- Markdown composer: spellcheck and Punakynä work in the live-preview editor. Markdown syntax, link addresses, code and quoted text are left out of checking, so `**`, `#` or a URL never show as errors. Punakynä takes Finnish paragraphs (spelling, grammar, style tips), the built-in checker the rest; right-click shows the suggestions, "Add to dictionary" and "Ignore" as before.

- Markdown composer, live preview: in Markdown mode the composer now renders as you write, like Obsidian: headings, bold, italic, strikethrough, code, links and quotes show formatted, and their markers (**, #, [](), >) appear only where the cursor is. "Source" in the toolbar shows the Markdown as written. Built on CodeMirror 6. Not yet: spellcheck and Punakynä underlines in this editor (next), Markdown as the default and the Settings-only choice.

- Write messages in Markdown: the composer's format menu (and Settings → Composer → default format) has Markdown next to rich and plain text. You write plain text with Markdown; "Preview" shows what the recipient sees. The message goes out with your Markdown as the plain-text part and an HTML part rendered from it (headings, lists, emphasis, links, code, quotes). Raw HTML in the text is shown as text, only http(s) and mailto links are kept, and remote images become their alt text. Switching Markdown → rich text keeps the formatting. Known gap: a saved draft reopens as plain text (its Markdown is intact).

- New mail appears in the list you are looking at without pressing sync: with a paired mailbox service, the app follows its change stream, so the visible folder, the unified views and saved views reload when the service syncs new mail, and the Later queues refresh when they change elsewhere. A dropped connection reconnects and catches up.
- A message can be opened in a new tab from its right-click menu ("Open in new tab"), not only by double-clicking.

## Postilaatikko 2026.12.05.1

- Punakynä without Terminal: Settings → Composer → Spellcheck has "Install Punakynä", which downloads Punakynä.app from its GitHub release and installs it in Applications. It installs only an app signed by our Apple developer team, accepted by Gatekeeper (notarized), matching the release checksum and version. An installed Punakynä.app is updated automatically (checked daily, applied while it is not running), and Settings shows its version with "Check for updates". Postilaatikko prefers Punakynä.app over a `uv tool` install. Needs the first Punakynä.app release (punakyna PRs #63 and #64 and the signing secrets).

## Postilaatikko 2026.12.04.5

- Finnish proofreading with Punakynä in the composer: spelling (red), grammar (blue) and style tips (dotted) underlined as you write; right-click shows Punakynä's explanation and its fixes. Punakynä runs on this computer only, started when you write and stopped five idle minutes later; text never leaves the machine. Paragraphs in other languages keep the built-in checker. Install once: `brew install libvoikko voikko-fi` and `uv tool install git+https://github.com/ollisulopuisto/punakyna`. Settings → Composer → Spellcheck has the switch and shows whether it is installed.

## Postilaatikko 2026.12.04.4

- The view bar shows how much is waiting: Unread and Needs me carry exact counts for the folder or scope (All has none). Sender groups show their unread count ("2+" while more can still load). The title's "N unread" line is gone.
- A new mail window that cannot finish starting now says which step stalled ("Postilaatikko: settings timed out after 15 s") instead of staying blank on "Opening mail…". The status line names each step while it runs.

- Message tabs in the title strip now start at the reading pane's left edge and follow the list divider, instead of starting over the message list (#448).

## Postilaatikko 2026.12.04.3

- List header (#448): one bar says which messages you see (Kaikki / Lukemattomat / Vaatii minua; ⌘D cycles, ⌘⌥1–3 jump), and a quiet link under it says how they are grouped (by day or by sender; ⌘⇧D switches). Grouping now works in every folder and view, on All folders too, and also inside Unread and Needs me. Starred and attachments are in the filter menu; ⓘ lists the keys.
- The inbox chevron and its "Inbox display" dialog are gone, and so is the Priority grouping (a stored Priority choice becomes by day). Settings → Inbox offers by day / by sender.
- Keys: ⌘⇧D now switches grouping; Detach Composer moved to ⌘⇧O (⌘⇧N is New Mail Window); the old ⌘⌥4 alias for Needs me is gone (use ⌘⌥3).

- Favourites in the left rail: right-click removes one. A favourite whose folder no longer exists (for example after the mailbox service re-synced its folders) is dimmed, says so in its tooltip, and asks to be removed instead of opening an empty "couldn't load" list.

## Postilaatikko 2026.12.04.2

- All folders has a scope token (#448): All accounts or one account, and "Without notifications", which leaves out the folders you mark in "Choose notification folders…" (and their subfolders). The choice is remembered, and the Unread / Needs me view stays on when you switch scope.
- Schema 89, helper: folders can be marked as notifications (`GET`/`POST /v1/folders/notification`), and All folders accepts scope presets: one account (`triage@<account>`) and without notification folders (`triage:quiet`). Groundwork for the scope menu (#448); update the helper before desktops.
- UI overhaul, round 1 (#448): window buttons, back/forward, tabs and the column pin share one title strip, so the left rail stays narrow; one view token replaces the four triage buttons, the funnel and the chip row (Cmd+D cycles Kaikki, Lukemattomat, Vaatii minua; Cmd+§ opens the folder tree; favourites are Cmd+1 to Cmd+9); search is one field with the scope as its first token and the server one link away; conversations show the avatar and tail at the top, a pinned thread header with when it started and how many messages it has, and the sender line stays visible while scrolling; Vaatii minua is the Later queue and its action is Käsittele myöhemmin (Deal with later); Kaikki kansiot opens on Kaikki; section headers say Merkitse luetuksi instead of a bare check mark.
- Keyboard shortcuts come from one registry: handlers ask it, tests pin the owner's chosen keys in one place, and the native menu's shortcut labels are generated from it.

- CI: faster PR checks. The browser regressions run in three parallel shards (they were 3.5 of the 5 minutes on the critical path), the Go linter runs beside the Go tests, and the scarce macOS native-menu job runs only when `internal/nativemenu` or the Go toolchain changes. Pushes to main now run the full CI (warming the caches every PR reads), and neither CI nor the macOS build cancels a push run before it saves its cache. Playwright's Chromium is cached per version instead of downloaded by every browser shard.
- "New mail window" works when the desktop uses a remote mailbox helper; it failed with "multi-window service unavailable" (#448).
- The list header's sync button syncs the folder on one click; "Force resync" moved to its right-click menu (#448).
- The "Focus on thread" buttons use a target icon instead of the fullscreen icon (#448).
- The column pin shows its state (filled while the column stays visible) and its tooltip names the icon bar on the left (#448).
- The list header no longer has a second folder-tree toggle; the rail's folder button does that (#448).
- Search shows "Kaikki saapuneet" instead of the English "All Inboxes" in Finnish (#448).

- CI: run the Send later dialog browser test (`sendLaterService.browser.test.mjs`) in the UI browser regressions step (#427).
- CI: added `TestLinuxScheduledSendE2E` to the Linux helper systemd job to verify pairing, scheduling 10 s ahead, and single-message delivery (#427).
- Scheduling a message through the paired mailbox service now removes the draft and its undo history once the helper confirms the job, warning if cleanup fails (#427).
- Retrying a Send later request over the paired mailbox service now reuses the same idempotency key so a lost reply cannot schedule the message twice (#427).
- The Scheduled pane shows a mailbox-service message only under the account it was scheduled for (#427).
- Docs: `schedule.read` also returns account, sender, recipients and subject for pending Send later jobs (#427).

- The mailbox service's Send later list shows account, sender, recipients and subject for messages that are still pending. Nothing readable is kept once a message is sent or cancelled (#427).
- The Scheduled pane and the Send later dialog list messages held by the paired mailbox service together with Studio-channel ones, sorted by due time, with sent and cancelled messages under history (#427).
- Docs: Send later needs no setup on a paired desktop, and the Studio key channel is described as legacy (#427).

- The Send later dialog hides the Studio connection section when your mailbox service sends the message, and says so (#427).

- Send later through the paired mailbox service: cancel, refresh and reschedule now work on messages the service holds. A message that is already being sent says so instead of failing with a raw error (#427).

- Send later through the paired mailbox service: when your desktop is paired and the service supports it, scheduling a message hands it to the service, which sends it at the chosen time. No Studio key or helper setup is needed. Repeat settings are carried; signing and encryption stay a helper setting on this route (#427).

- Send later: the desktop now detects when your paired mailbox service can send scheduled messages (probed once per connection) and reports it to the Send later dialog; no visible change yet (#427).

- A remote request that the app gives up waiting for (for example a slow search across all accounts) now says "the app stopped waiting for the helper", names the route and the waiting limit, and no longer shows the raw helper URL. The helper may still be working on it.
- Helper API: Send later over the paired connection (part of #427). A desktop paired with a one-time code already holds `schedule.read` and `schedule.write`; the helper now serves `POST/GET /v1/scheduled-sends`, `GET /v1/scheduled-sends/{id}` and `POST .../cancel` and `.../reschedule` on the same encrypted queue and worker as before, so no Studio key, second port or helper CLI is needed. Create takes an `Idempotency-Key` UUID (the job ID) and a due time with an explicit zone. The desktop still uses the Studio channel until a follow-up switches it over.
- Linux helper: `postilaatikko-helper auto-update --channel edge` installs every build of `main` within 15 minutes from the rolling `helper-edge` pre-release (published by CI on each push), and any update now rolls back to the previous binary if the service does not come back. Edge builds carry signed build provenance and are installed only when `gh attestation verify` confirms they were built by the repository's workflow from `main`. `auto-update --channel stable` / `--off` switch back or turn it off.
- Moving or archiving Gmail messages while the helper syncs no longer fails with "outcome unknown": your action goes ahead of background sync (account lock and Gmail quota queue), and one that still takes longer than 20 s is answered as queued and finishes in the background; the list updates when it lands. Each Gmail move logs its lock and quota waits. Update the helper; older desktops treat queued as done, archive-and-mark-read needs this desktop.

- CI: macOS jobs (Native menu, draft DMG release, credential transport) run on `macos-latest`; `macos-15` runners never started on 2026-12-01/02, which cancelled those jobs after 15 minutes and failed the Lint gate.

## Postilaatikko 2026.12.02.1

- The helper keeps SQLite's query planner statistics current: a full analysis once at startup when missing (about 13 s on a 500 MB mailbox, before it serves requests), then a cheap refresh daily. On the owner's mailbox this made cold All Mail and Sent lists 2-3x faster with no query slower.
- Slow remote searches (30–90 s, e.g. all accounts) now return their results instead of failing when the helper's API cut the reply off after 30 seconds. (#408)
- A failed message list no longer shows a red error. With messages already on screen it keeps them and shows a slim "couldn't refresh" banner; with nothing loaded it shows a calm state that says whether the mailbox service is slow or unreachable. Either way it keeps retrying on its own (10 s, 30 s, then every minute) and timeouts or dropped connections are first retried quietly.
- A failed search now says whether it ran out of time (try a narrower search) or could not reach the mailbox service, instead of the generic load error. (#408)
- Your own actions (archive, read, move, drafts, send, settings) now go ahead of background sync on the helper: sync pauses its database writes, at most 2 s each, while one of your changes is being saved.
- Schema 88: the helper now keeps a precomputed summary row per conversation per folder, plus folder counts, updated in the background a few seconds behind mail changes. Once built (owner's mailbox: 3 s migration, about 2 minutes in the background), folder lists and counts read it: 0.25-1.6 s lists in large folders now take 1-3 ms, including the unread, Needs me and Later filters and oldest-first. A folder with pending changes is brought up to date before it is shown, so what you look at is never stale. Update the helper before desktops.
- An account's Sent and Drafts folders open and scroll quickly on large mailboxes: they now page like other folders while still showing whom you wrote to (owner's largest Sent: 2.8 s cold first page -> about 0.1 s per page at any depth).
- Scrolling further down a long folder (All Mail, Inbox) loads the next page in milliseconds instead of re-reading the whole folder: "load more" continues from where the last page ended. On the owner's 100k-message All Mail, page 3 went from 727 ms to 13-30 ms.
- Gmail background sync on a large mailbox no longer pins a CPU core and locks the database: per-message lookups used the account index and walked every message (about 29 s per 25-message batch on a 117k-message account, now about 1 ms). This also removes the "database is locked" failures of actions, filters and folder lists while sync ran. (#407)
- The favorite star in the folder list stays in the same column on every row; the unread count now sits to its left instead of pushing it.

- Pair a desktop with a helper on another computer from a one-time code: `postilaatikko-helper setup --address HOST` installs and starts the helper (systemd on Linux, launchd on macOS) with a self-signed certificate and prints the code; paste it in Settings → General → Mailbox service. Paired desktops can add accounts from the GUI. No token copying or `api-client create`. Pending external crypto review before a stable release.
- Helper listeners now require TLS 1.3.
- Linux releases ship a static helper per architecture (`postilaatikko-helper-linux-amd64`/`-arm64`, Windows likewise) plus `SHA256SUMS`; previously one unnamed `postilaatikko-helper` asset was overwritten by whichever architecture uploaded last.
- `postilaatikko-helper update` installs the latest release after checking its checksum and that it runs, then restarts the service; `setup` on Linux adds a daily update timer (`--no-auto-update` to opt out). `postilaatikko-helper version` prints the build.

## Postilaatikko 2026.12.01.4

- A failed conversation list shows a friendly message and retries quietly instead of the raw internal error; the helper retries transient database locks and logs the real cause. (#393)
- Replying or forwarding no longer opens a blank composer when the helper is slow: recipients, subject and quote appear first. (#398)

## Postilaatikko 2026.12.01.3

- Action receipts settle on a detached context and stale processing rows expire. (#395)

## Postilaatikko 2026.12.01.2

- Security: cross-spawn updated to 7.1.2 in the frontend (GHSA-ghv9-86vm-4v8m). (#390)
- CI: release asset upload retries and Go pinned to go.mod. (#387)

## Postilaatikko 2026.12.01.1

- Sending surfaces the real compose error as a toast instead of failing silently; a draft with a missing or foreign sender identity no longer breaks the whole draft list, and creating a remote draft no longer lists every draft first. (#385)
- Manual sync shows a completion or error toast, and the sync action tooltip shows when the mailbox was last synced. (#388)

## Postilaatikko 2026.11.30.4

- Action tooltips now show the shortcuts bound in the keymap. (#381)

## Postilaatikko 2026.11.30.3

- Remote mode: sending a message no longer fails with "RFC822 sender must match the authorized envelope sender" when the sender display name contains a comma or equals the address; names are now quoted per RFC 5322. Recipient headers with such names are fixed the same way. (#372)
- Remote mode: saving edits to an existing draft works again; the update request no longer carries an ID the helper must reject. (#372)
- A retried action (for example archive) now shows the real provider error instead of only "action outcome is ambiguous: outcome_unknown"; the failure text is kept in the stored action receipt. (#374)

## Postilaatikko 2026.11.30.2

- Moving a message to a different account in remote mode works between Gmail accounts again: the helper now copies through the Gmail API, confirms the destination copy, and only then trashes the source. A failed move also shows the real error instead of only a generic toast.

## Postilaatikko 2026.11.30.1

- The Postilaatikko menu on macOS now starts with "About Postilaatikko", showing the app name, icon and version.

## Postilaatikko 2026.11.29.3

- Mail you already archived elsewhere (e-archived) no longer pops back into dynamic unread views while the mailbox reconciles (#364).

## Postilaatikko 2026.11.29.2

- Built helper and apibench binaries are no longer tracked in the repository; they are built on demand instead (#361, #362).

- Searching all accounts in remote mode no longer fails with "context deadline exceeded" after 20 seconds: remote searches now get a 100 second budget, just above the helper's own 90 second cap, so slow searches return results (partial ones if the helper hits its cap).

## Postilaatikko 2026.11.29.1

- A wide window no longer hides the folder and message columns on its own (#353).

- The compose window keeps one sender-identity selection between opening and the retry, so a retried load cannot switch the sender behind your back (#358).

- Checking for updates no longer fails with "Päivityksiä ei voitu tarkistaa": release versions like 2026.11.28.2 have four numbers and the version parser accepted only three.

- If the sender identities fail to load when a compose window opens (for example a slow remote helper), Send and draft save now retry the load instead of failing with "Valitse lähettäjän identiteetti" or "Tallennus epäonnistui", and show the real error if it still fails.

- The Mac app icon now follows Apple's icon grid: the squircle sits at 824 pt inside the 1024 pt canvas with the standard transparent margin, instead of nearly filling it, and is shipped at full 1024 px resolution.

- The Mac app's quick-filter row (All, Waiting for me, Unread, Read later) now shows icons instead of text labels; the names remain as hover tooltips and accessible labels. The grey explanatory paragraph at the top of the All folders list is removed.

- The desktop's local mode now lists and counts conversations with the same code as the mailbox service, so the two cannot drift apart. Local folder and unified lists also get the faster first page, and unified Archive orders same-time conversations the same way in both modes.

- Opening a folder no longer stalls while sync, filter moves or prefetch wait for the database write lock: message lists, counts and conversation reads use their own read-only connection pool, so queued writers can no longer take every connection.

## Postilaatikko 2026.11.28.2

- The compose window creates its editor before waiting on the backend, so the body stays editable if a remote call is slow, and a failed sender-identity load shows its error (#350).

## Postilaatikko 2026.11.28.1

- Message-body link menus and URL tooltips stay inside the window, including near the bottom edge and after resizing (#346).
- Mailto links prefill text bodies in the rich composer, show prefilled Bcc recipients, and reject ambiguous duplicate fields. Only To, Cc, Bcc, Subject and plain-text Body are accepted; attachments and extra headers are ignored (#347).
- Remote mailbox actions use the connected helper endpoint rather than the Mac's local endpoint (#348).

## Postilaatikko 2026.11.26.1

- Dark mail rendering is adaptive: it uses the sender's own dark-mode CSS when present, otherwise adapts text and painted backgrounds, and no longer filters images (#343). Light mail is unchanged and the existing dark-mail preference still applies.
- Syncing is faster: the per-message thread lookup uses one prepared query (#344).

## Postilaatikko 2026.11.25.4

- Keep native Edit > Undo in the focused text field, including when its history is empty, instead of undoing an unrelated mail action. Composer Undo remains separate.

## Postilaatikko 2026.11.25.3

- Fix Mac release validation for Command-only palette shortcuts. Registry checks now exercise Mac and Linux explicitly; app key bindings are unchanged.

## Postilaatikko 2026.11.25.2

- On Mac, the command palette uses Command-K/P rather than physical Control aliases. Text fields keep their Control-K/P editing and Command-Z Undo; mail Undo still works outside text.

## Postilaatikko 2026.11.25.1

- Add an explicit Linux helper encrypted-file identity backend for headless Send Later pairing; default keyring behavior unchanged.

## Postilaatikko 2026.11.24.2

- Add local helper account setup without a GUI: desktop loopback OAuth for Google/Microsoft and hidden terminal password entry for IMAP, using existing credential storage. No real-provider acceptance claim.


- Selected mail rows now own the visible action controls: separate checked runs are outlined, bulk actions stay with the selection, and row quick actions return when selection clears.

- Archiving, deleting or moving conversations no longer closes the reading pane unless the open conversation was among them. Removing the open conversation now advances to the nearest remaining row instead of landing on the empty pane, and a failed list refresh after an action shows an error instead of a silent empty pane.

- Standalone Gmail-filter consent now refuses to overwrite credentials replaced after its final account/grant validation.

- Needs me shows unread conversations or manually marked Later conversations in the selected folder. An All folders destination excludes Spam, Sent, Drafts, Archive, Trash, All Mail and hidden folders across enabled accounts. Reading keeps Later marks; snoozed mail returns when due.
- Add `--perf-log` for an automatic five-minute private local capture, including Go CPU, heap and goroutine profiles, desktop response-header timings, and authenticated local-helper capture/status. No manual environment setup, profiling listener, upload or helper restart is needed. Captures are private and may contain source/stack metadata; see `docs/PERFORMANCE_LOG.md` for locations, limits and cleanup.
- Rename the executable to `postilaatikko` and the Flatpak/desktop identity to `io.github.ollisulopuisto.postilaatikko`. Native data, credentials and Windows browser preferences stay in their existing locations. Enabled legacy login entries migrate without enabling disabled startup. Linux retains an `eterno-mail` command alias; custom macOS/Windows executable paths need updating. Flatpak users must migrate or copy the old sandbox profile before using the new app; see `docs/IDENTITY_RENAME.md` for backups, portal permissions and keyring checks. No remote or installed profile is changed by this source update.

- Settings Extensions now distinguishes a failed catalog load from no installed extensions, offers Retry, and keeps localized toggle errors visible. Extension controls wrap in narrow windows.

- Settings Images now shows retryable allowlist load failures and visible removal errors instead of false empty lists or silent failures. The privacy switch stays usable in narrow windows.

- Contact-source load failures show a retryable warning instead of looking like an empty list. The last good list is retained, and source controls wrap in narrow windows.
- Add an internal standalone Gmail-publication owner adapter and direct-filter drain boundary. Delayed local callbacks respect the durable publication guard. Helper-owned workspaces refuse local publication rather than using the wrong credentials. No UI enables publication yet.

- Add a durable Gmail filter publication recovery core (not connected to the UI yet): one create attempt, restart reconciliation without replay, account-qualified label-only drafts, and guards against local re-enabling or queued jobs while publication is unresolved. Additive migration 85 does not publish any rules.

- Add explicit selected-account Gmail filter consent, isolated from pending mail login. Wrong identity, missing permissions, changed grants and remote workspace credentials are rejected; no filter publication or automatic consent is enabled. Ordinary login scopes remain unchanged.

- Add bounded Gmail-native filter transport and explicit incremental settings-permission primitives. Ambiguous filter writes are not retried. App consent wiring and publishing UI are separate follow-ups; ordinary mail login permissions are unchanged.

- Filter editors show the current Mac/helper workspace, connection and write state. Saves stay bound to that workspace, read the saved configuration back, and never fall back from a remote helper. Cross-machine transfer and Gmail publishing remain unavailable in this slice.

- About offers Retry when app information cannot be loaded, without restarting the update checker.
- The command palette now labels the active view in English and Finnish instead of showing the untranslated common.active key.
- Jump to a folder from the command palette by typing its name or path. Folder matches follow commands, show the account and parent path, and rank exact names before prefixes and other matches. Message search stays last.

- Full email templates are now available in detached compose windows. Templates remain saved on this computer through the parent app; insertion keeps recipients and existing draft content.

- If quitting fails while checking pending mail or closing the app, show a localized error instead of silently leaving the app open. Pending-send and uncertain-delivery safety checks are unchanged.

- Top-tab Unread no longer repeats its active state in a removable filter chip. List-local filters keep their chips.
- Add authenticated mailbox-change event streaming for helper clients, including action, draft, triage, filter and background-update invalidations. Desktop adoption is separate; provider syncs may still invalidate unchanged folders.

- Add an authenticated read-only workspace bootstrap API that combines mailbox catalogs, unread counts and an optional first conversation page. Capability discovery remains separate; desktop adoption follows later.

- Fix a background reconnect storm: when a server accepted the login but refused or dropped IMAP IDLE immediately, the app reconnected with no delay or retry limit, pinning a CPU core and churning memory. Fast-failing cycles now back off like failed connections and give up after the configured retries; long-lived connections that drop still reconnect at once.

- The message list now names the real cause when loading fails (backend error, timeout, bad query) instead of only "Failed to load messages.", so a wedged backend is distinguishable from an empty or failing folder.

- Fix all-mail and saved-view search failing in test DMGs with "undefined is not a constructor": the search request struct moved behind a Go type alias, so release builds generated bindings under a different namespace than the window code constructs. Search now uses the namespace the binding generator emits, the checked-in bindings are regenerated to match Go, and a new drift test plus a browser regression test keep a moved binding from shipping again.

- After you move similar mail to the same folder in two separate actions, Postilaatikko offers to create a filter from the shared sender, recipient or subject words. You review and edit it in the filter dialog first; nothing is created automatically, and dismissing the offer suppresses it. Only the sender, To/Cc and subject of mail you move are kept locally (last 1000 messages), never bodies, and your own addresses are never used as a match. Adds a local database migration (83).


- Notification rules match the sender-provided From header, not authenticated identity. They only control alerts, never hide or move mail; a forged From can match either a notify or mute rule.

- Add local sender/domain notification controls. Unknown or incomplete arrival batches keep alerts; notification clicks follow the displayed message. Existing rule scope is fixed, so remove and re-add a rule to change sender/domain matching.
- Limit saved email templates to 100 entries and bound each name, subject and body so normal edits do not rewrite an unbounded collection.

- Keep subject-only email template insertion in composer undo/redo history without losing the preceding edit.

- Save reusable subject/body email templates for the main-window composer. Insert without replacing an existing subject, sender or recipients; detached composer support is not included yet.
- Undo-send bar now shows whether the message is a Reply or Reply All and lists To, Cc and Bcc, with an Edit recipients button that reopens the draft with focus on To. A draft remembers its reply mode, so a reply-all stays labelled reply-all after recipients are edited.

- Keep message index order and inbox cards stable while reading. Pending arrivals/changes wait behind a re-sort pill; deliberate mail/context actions reconcile the list.

- Combine Read later and Reply later into one Later pile, preserving existing marks and removing them only when explicitly requested.

### Native menu shortcut column
- macOS shortcut hints now use AppKit's aligned right column instead of title tabs. Native hints match the same primary keyboard bindings as the in-app context menus, including v for Move, l/Shift+L for Later, ! for Spam and # for Trash. Existing webview shortcut ownership, context checks and native clipboard actions are preserved.
- Search all mail from the rail, refine results in a temporary message-list workspace, and save explicitly as an existing-format virtual folder. Find inside open messages with Cmd/Ctrl+F; press it again to widen the query to all mail. Cmd/Ctrl+Shift+F opens all-mail search.
- Hide folders locally from the folder menu or Account settings > Folders, with search and bulk hide/show. Hidden folders leave navigation and pickers and pause explicit refresh and body prefetch without deleting cached mail or changing provider subscriptions. Saved views keep cached mail with stale-source warnings; filters to hidden destinations pause until shown. Adds a folder visibility preference to the local database.
- Create local mail filters from the message menu or Settings. Prefill sender, recipients, subject and List-ID; scope rules to all or chosen accounts; move, mark read, archive or move to Trash. Preview stored matches before saving. Applying to existing mail is opt-in, capped at 500 matches, and queued by the helper. List-ID matching on older mail is limited to captured headers until they refresh.

## Postilaatikko 2026.11.24.1

- Version bump for a fresh DMG build (includes O6 visible triage actions, #324).

## Postilaatikko 2026.11.23.1

- Version bump for a fresh DMG build.

## Postilaatikko 2026.11.22.2

- Version bump for a fresh DMG build.

## Postilaatikko 2026.11.22.1

- Version bump for a fresh DMG build.

## Postilaatikko 2026.11.21.1

- Version bump for a fresh DMG build.

## Postilaatikko 2026.11.20.2

- Version bump for a fresh DMG build.

## Postilaatikko 2026.11.20.1

- Version bump for a fresh DMG build.

## Postilaatikko 2026.11.19.1

- Identify the exact DMG build in About and require a fresh version before packaging another DMG.

## Postilaatikko 2026.11.17.1

- Attachment cache repair ignores unnamed inline plain-text and HTML bodies instead of exporting them as files, while preserving inline calendar invitations and vCards. Save All through the Linux file portal gives repeated filenames separate names and rejects duplicate destinations before writing.

- Mac test builds now stop before checkout if GitHub returns a malformed main commit SHA, including on the Bash 3.2 shipped with macOS. This restores the source-validation test on Mac build runners while keeping stale-source and non-arm64 requests blocked.

- Hidden mail readers and inline drafts no longer react to mail or Send shortcuts. Switching extensions finalizes read-on-leave or cancels delayed marking; returning resumes the normal read policy.

- Keep unfinished inline replies mounted when switching mail to Calendar or Contacts, while disabling hidden mail commands. Recent edits remain in the same composer when returning to Mail.

- Expand native menus across mail, composer formatting, attachments, folders, scheduled delivery, Calendar and Contacts. Menu actions reuse UI handlers and confirmations, disable ambiguous or unavailable targets, and reject stale selection requests. Existing keyboard bindings are unchanged. Inline replies block background mail commands; nonmodal event details keep Calendar navigation available. Explicit read-state actions include mixed conversations, and detached composers keep native image/rich-text paste.

- Keep message attachments on one line: show up to three as file chips, or a collapsed attachment count and Save All bar for larger sets. Expand to see every full filename and action. No attachment deduplication or data changes.

- Attachment cache repair leaves attached multipart files untouched rather than losing their named attachment during parsing. Move reconciliation and fallback cleanup protect repaired attachment rows, exact payloads and undo history; conflicts keep both local messages for explicit reconciliation.

- Repair repeated attachment rows on the local mailbox-owning app from a verified complete original IMAP message. Preserve every real MIME part and exact download payload, archive old cache rows and inline bytes transactionally, and provide a reversible local restore command. Unsupported/damaged MIME and remote-only desktops retain the original cache. See docs/attachment-cache-repair.md; native/live mailbox validation remains outstanding.

- Keep the message index visible beside opened mail in desktop windows, including 768-1024px tiled windows and with context auto-hide enabled. Phone drill-down and explicit focus mode are unchanged.

- Send Later can repeat (every N days, weeks or months; never, after N sends or until a date) and has a mailing-list mode that puts you in To and everyone else in one identical Cc or Bcc message. The Studio queues each run only after the previous one was accepted by the provider; a failed or uncertain run stops the series, missed runs are skipped, and every run gets its own Message-ID and Date. No unsubscribe link, per-recipient copies or merge fields. Go tests pass; the desktop app package and native Studio delivery were not compiled or run here.

- Clearly label paused Undo Send recovery with a persistent action-needed message in Finnish and English.

- Keep explicit Send now/Undo controls after a verified pre-claim failure, with the automatic countdown paused; unverifiable outcomes never expose a retry.

- Never restart an Undo Send countdown from a dispatch exception or failed reload; uncertain failures require explicit review rather than automatic resend. Remote desktops now check uncertain helper receipts while idle every minute, without submitting mail, and drain that worker before device storage closes.

- Keep local delivery failures out of the remote Undo Send retry path, preventing automatic resubmission after an uncertain local send.

- Remote Undo Send now releases draft locks after definitive helper rejection and keeps pending mail visible for retry when a device-database claim fails.

- Remote desktops now keep the Undo Send safety window in the device database instead of accessing an unopened mailbox database. Cancel and dispatch arbitrate atomically; the remote helper receives immutable MIME under the queue's stable request ID. Restart never auto-sends, uncertain provider outcomes are not resubmitted, and helper-owned draft cleanup does not delete a later draft edit. Native two-machine delivery remains to be verified.

- Allow an exactly-full remote Calendar window when later recurrence candidates add no occurrences; still reject any additional in-window instance.

- Route remote Calendar occurrence reads through bounded helper snapshots and the context-aware recurrence adapter; retain local-store-free desktop reads.
- Honor the desktop Calendar enabled setting before any remote read, without opening a local Calendar store.

- Preserve Calendar plaintext body rendering in remote mode while discarding helper-supplied HTML and using the shared rich-body policy.

- Prepare remote Calendar typed reads with bounded metadata snapshots and explicit sync worker cancellation/draining before store shutdown. The helper mounts source, calendar, single-event and bounded occurrence reads using the context-aware evaluator; the desktop sanitizes rich event bodies locally. Provider synchronization, source administration and alarms are not enabled by this read-only slice.

- Share extension-scoped Auth and secret-store adapters between desktop and future headless hosts. Headless interactive consent fails explicitly without a host callback; CardDAV host-secret reads reject malformed source identities. This does not enable remote Contacts or Calendar by itself.
- Remote mailbox service mode gains Contacts and CardDAV: a desktop connected to a mailbox helper gets the Contacts tab and can browse, search and page contacts, view photos, add or reauthorize Google/Microsoft contact sources (consent runs on the desktop, tokens are stored on the helper), manage CardDAV sources and sync them on the helper. The device grant must include `contacts.read` and `contacts.write`, plus `contacts.manage` for adding, renaming, removing or reauthorizing sources; grants created before these capabilities existed keep working for mail and need to be recreated to add contacts. Enabling write access on a source still requires local mode, and contact-change event subscriptions and MCP contact tools are not routed remotely yet.
- Avoid a recurrence mask panic for out-of-period ordinal weekdays in bounded Calendar reads, including missing fifth weekdays.

- Add an isolated recurrence evaluator with context/work checks inside generation loops and pre-construction option limits; bounded Calendar store expansion uses it without changing the existing local unbounded API. Remote occurrence routing remains a separate integration step.
- Remote contact mutations keep at most 64 unacknowledged requests awaiting the helper's receipt (keyed by a fixed-size digest, so photos are not retained while a send's outcome is unknown). Once earlier changes are acknowledged the retry key is dropped; while 64 remain unanswered, further contact changes are refused with a clear error instead of risking a duplicated create on retry.
- Apply remote Calendar read budgets only to overlapping non-recurring events and recurring candidates, so unrelated history does not block current reads; allow Calendar read grants to be registered.

- Add a bounded Calendar read API foundation for the remote helper, with a separate Calendar read grant, strict query limits and one shared recurrence-work budget across all selected events. The routes are not yet mounted by the helper or used by the desktop; remote Calendar remains unavailable until lifecycle and routing integration is complete.

## Postilaatikko 2026.11.12.1

- The Send Later helper accepts remote HTTPS deployments: non-loopback `--listen` now requires at least one `--allowed-host` naming the exact Host values the listener serves, and the DNS-rebinding Host guard honors them (port-stripped, case-insensitive, no wildcards); loopback-only validation is unchanged, and the installed launchd agent carries the allowed hosts.
- Add focus-visible styling, high-contrast focus rings, group role, and keyboard glyph disclosure to custom window controls (traffic lights).
- Virtual folders no longer fail with "database is locked (SQLITE_BUSY)" while sync is writing: virtual-folder writes retry transient lock contention, the cached-view endpoint answers with a bounded deadline and a distinct retryable busy code, and the view falls back to reading conversations directly when the cached index cannot refresh or the cache request times out.
- macOS signed releases now carry hardened-runtime resource entitlements matching the app's usage descriptions: the Developer ID signing steps pass `build/darwin/entitlements.plist` (currently the Contacts entitlement, without which the system blocks `CNContactStore` before its permission prompt), and a CI guard dumps the packaged app's signed entitlements and fails when a usage string lacks its entitlement.
- Design document for a zero-knowledge Postilaatikko service (`docs/plans/2026-11-11-zero-knowledge-server.md`): a hosted multi-tenant architecture where the operator cannot read mail content, with an explicit threat model, client-side key hierarchy, hybrid post-quantum transport, encrypted-search options with their leakage, multi-device enrolment and recovery, GDPR/provider-OAuth/abuse/assurance requirements, and a phased implementation plan. Documentation only; no behavior changes.
- Inbox month headings now follow a system time-zone change: the cached month formatter is keyed by the active time zone, so a message near a month boundary no longer keeps the previous zone's month name after travel or a zone change.
- Redirect destinations are cleaned when opened or copied; the link menu also allows resolving the original link via Cloudflare when a redirect requires tracking parameters.
- Correct the CI fallback source-list option so apt actually selects the temporary official Ubuntu mirrors.

- CI can recover from the Azure resolver outage using fresh Cloudflare DNS answers for fixed Ubuntu mirrors inside apt-only mount namespaces; global hosts and resolver files are unchanged.

- CI retries failed Ubuntu package installation against official Ubuntu mirrors with bounded timeouts, keeping all backend checks required.

- Select all in a plain-text message context menu now selects the whole message, while HTML messages keep their iframe selection.
- Cloudflare link checks refuse IPv4-mapped private targets and IPv6 translation/tunnel ranges to prevent requests reaching local services.

- Right-clicking a link offers "Open via Cloudflare DNS": the app resolves the link's host through Cloudflare DNS-over-HTTPS (1.1.1.1), bypassing DNS-level ad blockers, and follows the redirect chain without cookies to show where the link really goes before you open it. The dialog shows every hop with buttons to open or copy the final URL or open the original link. Explicit per-link action only - checking the link contacts the tracking service, same as opening it.

- The macOS disk image opens a dark welcome window with light icon wells and a drag-to-Applications guide.
- Link privacy: opening or copying a link from a message now strips known tracking parameters (utm_*, fbclid, gclid and similar) before the URL leaves the app. The stored message and the displayed link are never changed. On by default; a new General settings toggle turns it off, and the link context menu offers opening or copying the original URL when a link was cleaned, for the rare site that breaks without its parameters.
- Clicking a message in the message list now opens it in the open reader tab: the click retargets the tab, but the tab only watched for folder changes, so it kept showing the old message.
- Shared Postilaatikko/Solmu keyboard layer (approved keymap): search also on Cmd/Ctrl+F, forward on Cmd/Ctrl+L, Read later on Cmd/Ctrl+U, Reply later on Cmd/Ctrl+I, archive and mark read on Cmd/Ctrl+E, next/previous message on Cmd/Ctrl+Shift+]/[, the shortcuts overlay also opens with Cmd/Ctrl+/, previous/next account on Cmd/Ctrl+Alt+Left/Right, and the message-list quick filters on Cmd/Ctrl+Alt+1-4 (all, unread, reply later, read later). Load remote images moves to Cmd/Ctrl+Alt+L (always-load to Cmd/Ctrl+Shift+Alt+L) so Cmd/Ctrl+L can forward, and mark-as-read drops Cmd/Ctrl+U (Shift+I stays) so Cmd/Ctrl+U can queue for later. Every existing Gmail-style bare key keeps working, and Option-mangled keys on macOS now fall back to the physical key, so the new Option chords fire on any keyboard layout.
- Add checkbox semantics, contextual dynamic accessible name, focus-visible styling to conversation row checkbox, and focus-within disclosure plus focus rings to quick action buttons.
- The four quick-filter buttons at the top of the column (all, unread, read later, reply later) now filter the folder list while the Kaikki kansiot panel is open: only folders with matching mail stay, with their parent folders kept dimmed for context. The filter clears when the panel closes. Read later and reply later counts come from the backend, so folders holding queued mail are found even when the queue lives outside the synced folders.
- Switching folders no longer selects the top message: nothing is highlighted and the reading pane stays empty until you pick a conversation. Arrow keys still start at the first message, and returning to a folder you already visited restores the message you had selected.
- A background refresh that removes the selected conversation (snoozed or moved elsewhere) now clears the selection instead of leaving a phantom that Space could turn into a bulk action on nothing.
- Custom title bar: the green zoom button is no longer clipped in half; the quick-access rail now leaves room for all three traffic lights.
- Folder clicks no longer stall: the legacy/native Gmail duplicate-suppression clause now uses the Message-ID index instead of scanning the whole folder once per message. Opening a large folder (for example a Gmail archive) went from hitting the 4 s/8 s store deadlines to roughly a tenth of a second.
- Conversation view no longer flattens designed HTML email: headings, button fills, card backgrounds and link colors render as authored, like Gmail, instead of everything shrinking to plain body text with outline buttons. The bubble background still shows through around the message.

- Send Later helper health and router error responses use the same browser-Origin rejection and security headers as encrypted command responses.
- Pressing / focuses search in Contacts again, without allowing mail shortcuts to act on hidden messages. Calendar has no general search control, so / is left alone there.

- Add high-contrast focus rings and outline styling to sidebar favorite star buttons and conversation row action buttons for accessible keyboard navigation.
- Bare Gmail-style letter shortcuts (d trash, e archive+read, s star, ...) now fire only while the mail rail is active; pressing them in Calendar or Contacts no longer acts on the hidden mail list. Global single keys like `?` (shortcuts help) keep working on every pane.
- Archive and mark read (E, toolbar button, selection bar, secondary window) is now one atomic mailbox action: the helper archives and marks read in a single operation, and Undo reverses both together, moving the messages back and restoring their previous read state. If the read update fails after the move, the helper reverses the move and restores the original unread state itself; the secondary mail window captures the same unread snapshot (asking the backend when a row is mixed or unloaded) and actually restores it on Undo; a partially completed action is reported as a failure instead of a success with an incomplete Undo; and the legacy fallback still offers the archive Undo when only the read step fails. The frontend's unread-snapshot workaround only remains for that fallback.
- Bare mail letter shortcuts preserve the produced case: Caps Lock no longer turns uppercase D/E into Trash/Archive. Modifier chords remain case-insensitive.

- Command palette (Cmd/Ctrl+K, Cmd/Ctrl+P): undo, star, mark read, mark unread and the theme switch keep it open so you can repeat them. It lists the last 8 commands you ran from it first, and now includes Toggle read, Read later, Reply later, Move to and Copy to. The sidebar button still opens it. Ctrl/Cmd+K no longer archives: archive is `e`, which archives and marks as read. The viewer toolbar, selection bar and context menu do the same, and plain Archive (keeping read status) stays in the context menu.
- Keyboard shortcuts: the mail commands bound to Gmail-style keys and Ctrl/Cmd keys (reply, forward, archive, spam, star, read, trash, undo, sync, images and more) are now matched from the shortcut registry by one dispatcher instead of hand-written key cases in App.svelte. No key changes.
- Archive and mark read (E, toolbar button, selection bar) now puts the messages back as unread when you undo it. The palette's Enter-on-no-match search is also remembered in recents. The unread state is kept for as long as the operation can be undone (not by count), and search result rows stay in step with read changes so a search row you already read is not put back as unread.
- Keyboard shortcut audit: a test now fails on any duplicate binding in one context; every cross-group reuse is listed with its reason.
- Stop continuous CPU use while an email is open in the reader: the inline-image loading placeholder is now static (no animated SVG) and iframe height updates are skipped when unchanged.
- Skip meta-charset regex scans on HTML parts without a `<meta` and `charset` token, keeping long-s (`charſet`) spellings on the regex path.
## Postilaatikko 2026.11.10.4

- Add to Calendar now recognises Finnish dates: dotted dates such as 12.11.2026, month names such as 12. marraskuuta 2026, and times written "klo 14", "klo 14.30" or "klo 9:00-10.30". A bare number after a date (for example "June 5, 2026 14 people", or a price after a dotted date) is no longer read as an hour; use "at 3 pm", minutes or am/pm. Dates still need a four-digit year, and slash dates such as 12/05/2026 are still skipped because they are ambiguous. Finnish times may carry a zone (klo 14 UTC, klo 14 +02:00), and English hour ranges such as 2-3 pm are recognised; a time followed by an ambiguous zone name such as PST is skipped.
## Postilaatikko 2026.11.10.3

- Keyboard-focused mail actions and read/star state now follow the account-qualified row in unified lists, even when two accounts share a thread ID. A stale focus does not target another account.

- Snooze: pick when a conversation comes back. Presets (later today, this evening, tomorrow morning, this weekend, next week) or a custom date and time replace the old whole-days box. Press H, use the Snooze button in the reader toolbar or the selection bar, the message menu or the command palette. Works on several selected conversations at once, and Undo takes the whole batch back. A toast tells you when snoozed conversations return. Snoozing stays local: nothing changes on the mail server.

## Postilaatikko 2026.11.10.2

- One bar: the window now has a single top bar. The separate title bar and the back/forward row above the message list are gone, which gives back about 80 pt of height. The close, minimise and zoom buttons sit at the top left in the usual Mac order, above the rail. The back and forward arrows moved into the reading pane's top row, next to the "New window" button. Native title bar mode is unchanged.

## Postilaatikko 2026.11.10.1

- The Kansiot/Viestit switch is now animated: in narrow windows the folder overlay actually slides in and out over the message list (previously it appeared and vanished instantly despite the transition), and in wide windows the shared column slides between folders and messages instead of snapping. The covered message list is removed from the accessibility tree while the overlay is up. All of it is skipped when Reduce Motion is on, and divider drags still track the pointer exactly.

- Preserve the opened search UID when several rows share a conversation. Reader restoration matches the account and folder, and keyboard focus changes do not reapply an older reader selection.

- Keep server row UI identity mailbox-qualified after resolution too. Canonical conversation IDs are separate backend targets, so identical RFC thread IDs across accounts cannot change another row's checked state.

- Give unfetched server rows mailbox-qualified provisional IDs, so same-UID results in different accounts or folders remain independently checked while resolving.

- Carry checked server rows forward when their provisional IDs resolve to canonical conversations. Keyboard opening also pins Inbox card position like clicking.

- Preserve checked rows when opening the focused message with Enter, while using the same server-resolution and stale-request guards as clicking.

- Discard late server-message opens when the selection has changed, including keyboard selection. Keyboard opening uses the same canonical-resolution path as clicking.

- Resolve fetched server results by account and folder identity as well as UID, preventing same-UID rows in different mailboxes from being replaced. Validate the fetched message account before enabling queue actions.

- Use only checked rows from the active search source for queue readiness and targets, so hidden cached results cannot block valid local selections.

- Preserve ordinary mailbox action targets while blocking mixed resolved/unresolved queue selections. Local server results with no thread ID use the stored message ID as their canonical conversation.

- Keep queue actions disabled on unresolved IMAP search IDs until opening the result resolves its indexed conversation. A failed item in a multi-selection queue update no longer skips the remaining items.

- Add Read later and Reply later to the reader toolbar, message-row quick actions, per-message reader context menus, snoozed and multi-selected row menus, and HTML-body copy/link menus. Actions keep account-qualified conversation targets, queue state, shortcut hints and targeted Undo.

## Postilaatikko 2026.11.09.5

- Use Cmd-Left and Cmd-Right to go Back and Forward through visited messages. Search fields, recipient fields and text editors keep their normal line-start/end keys. No bracket shortcuts; mailbox Undo and composer history are unchanged.

## Postilaatikko 2026.11.09.4

- Make Undo Send quieter: show a thin draining bar along the toast edge instead of a numeric countdown. Undo still cancels the pending send and restores its draft; Send now and the existing send delay are unchanged.

## Postilaatikko 2026.11.09.3

- Go Back and Forward through messages you opened, using the new buttons above the shared folder/message column. History remembers the account, folder, search, and email-tab context for this session; opening another message after Back starts a new forward path. Navigation does not undo or redo mailbox actions or composer edits.

## Postilaatikko 2026.11.09.2

- Keep your place in the message list when new mail arrives: the visible row stays at the same screen position while mail sorts above it. An "N new above" button jumps to the newest mail without changing the message open in the reader. No docked message row.

## Postilaatikko 2026.11.09.1

- Press Cmd/Ctrl+D, or click the new Folders button at the bottom of the left rail, to open the full folder tree. In wide windows the tree and the message list share one column: the open one takes the space and the other folds to a thin strip you can click. Picking a folder, Escape, or Cmd/Ctrl+D again returns to the message list. In narrow windows they swap in the same pane. Open the composer in its own window with Cmd/Ctrl+Shift+D; Cmd/Ctrl+D no longer detaches it.
- The open message now moves to its correct chronological spot when the list refreshes, instead of staying pinned above newer mail. It stays selected and in view.

- Deduplicate thread messages sharing the same RFC Message-ID in conversation views, eliminating redundant multi-label copies (e.g. Gmail Inbox vs All Mail). Preserve downloaded bodies, reply targets and reaction chips on the retained copy; fetch only displayed bodies and keep connected-reader counts consistent.
- Show local sender avatars beside collapsed conversation bubble tails when viewer circles are enabled, without external favicon requests; keep HTML message widths readable.

## Postilaatikko 2026.11.08.1

- Give archive, trash, move and spam actions a short exit animation; keep cancelled Trash deletions visible and hold removed rows until refreshed data replaces them.

- Exercise the notarization password prompt and exact quoted-keychain path round-trip in release credential checks.

- Preserve existing macOS keychain search paths while importing the signing identity, and stop signing on security-tool diagnostics even if the process exits successfully.

- Preserve generated identity model instances when changing the default address, keeping keyboard focus without breaking packaged frontend type checks.

- Keep macOS signing and notarization passwords out of process arguments, and make draft DMG checksum files directly verifiable beside the downloaded image.

- Improve accessibility and keyboard navigation in Account Settings identity lists with account-specific native radio groups, focus retained after changing the default address, visible focus indicators, and focus disclosure for row action buttons. Failed default changes restore the selected address.
- Reject mailto URLs with percent-encoded leading dashes (%2D) in URL openers to prevent CLI option injection in system mail handlers.
- Browse and search unified Sent, Drafts, Trash, Spam, Starred, and Archive through a remote helper; the helper resolves account folders and merges Archive with All Mail while excluding Inbox copies.
- Replay bounded helper action and Undo events by authenticated client cursor after disconnects; refresh an affected open view or request one reset when retained history has expired.
- Route Cmd/Ctrl+V through the system clipboard fallback in composer windows and send composer Undo to its local draft history while editing; mailbox Undo remains scoped to durable helper operations.
- Reconcile helper-owned actions and Undo through bounded account/message/folder references, refresh only affected open views, and retain uncertain outcomes in Undo History with explicit status.
- Start a desktop configured for a remote mailbox helper without opening the local mailbox database. Route core navigation, saved-view cache/counts, folder counts, thread reads, and explicit body fetches through the helper.
- Route remote-only inline compose drafts, replies, and sends through helper-owned APIs, retaining draft revisions and send receipt keys across retries without opening local compose/provider stores.
- Load remote attachment metadata through account-scoped helper reads and fetch inline/file attachment bytes only when rendering inline content or opening/saving files.
- Serve virtual-folder sidebar unread counts from the authenticated helper for connected desktops while preserving existing count semantics and local-helper fallback.
- Connect the desktop to a user-operated remote mailbox helper over HTTPS with per-device credentials stored in the OS keychain. Routed service operations fail closed on remote errors; remote-only startup remains follow-up work.
- Keep virtual-folder result caches warm in the independent helper and serve cached conversations with freshness metadata to connected desktop clients.
- Store desktop TLS trust decisions in the device database while retaining legacy certificate rows in the mailbox database.
- Store explicit folder body-prefetch choices in the device database and remove them when the mailbox account is removed.
- Store desktop preferences and trusted remote-image entries in the device database, importing existing values without deleting their mailbox-database copies.
- Keep desktop flag state and events aligned with provider-confirmed partial bulk changes, and allow longer helper-backed mutations to be retried safely after an ambiguous timeout.
- Keep All Inboxes conversation lists and counts aligned by resolving the enabled accounts' selected Inbox folders for both helper-backed reads and local fallback.
- Keep thread actions and automatic read-on-leave limited to messages in the active view, preserve scope during body fetch, and keep service thread reads metadata-only with account-safe stale-reference resolution.
- Persist desktop window and navigation state in a device-owned database, importing existing state without deleting the service-database copy.
- Add helper-owned draft read/write, cached-body reply preparation, and explicit immediate send with revision checks and durable idempotency receipts.
- Hand OAuth callback tokens and per-account custom provider credentials to the authenticated helper, with compensating rollback and Microsoft shared-mailbox propagation.
- Route IMAP and SMTP password changes through authenticated helper account operations with explicit keep/replace/clear actions, credential snapshot compensation, and secret-safe idempotency fingerprints.
- Make the bundled helper the mailbox schema migrator. Desktop startup now requires a versioned helper/API/schema handshake, and active desktop, composer, and helper processes hold shared schema locks so upgrades cannot migrate while they use the database.
- Bundle the headless helper beside the desktop app in supported Linux, Windows, macOS, Flatpak, release, and development packages.
- Add macOS General Settings controls to install, start, and stop the independently supervised background mail service.
- Install the macOS helper agent with bounded mailbox sync and automatic filters enabled by default; use `--no-sync` for a Send Later-only agent. The foreground `serve` command keeps sync opt-in.
- Route physical-folder and All Inboxes conversation pages through the authenticated local mailbox service when available, including triage filters and refresh windows larger than one page; preserve local fallback only when the helper is unreachable.
- Add an authenticated, bounded conversation-list API for real folders and All Inboxes, with stable sorting, triage filters, and header-only summaries.
- Route explicit desktop message-body fetches through the authenticated localhost helper when connected, retaining local fetching only when the helper is unreachable.
- Reuse the existing reader tab when the same conversation is opened again, and share a bounded conversation snapshot across tab mounts so reopening recent threads is fast without retaining unbounded mail bodies.
- Mount idempotent authenticated mail actions in the headless API, including provider-backed flags, archive, trash, and account-qualified safe moves.
- Add optional Gmail Pub/Sub pull notifications and daily watch renewal to the localhost helper while retaining periodic sync recovery.
- Wire provider-aware search, thread reads, and explicit body fetch through the authenticated helper API using the shared desktop search operation.
- Start the authenticated mailbox API with the helper on localhost, persisting grants in the runtime-owned database and shutting its listener down with the service.
- Compose the headless mailbox read API behind the authenticated automation server, requiring explicit token storage.
- Add a bounded, account-qualified message-header API for headless mailbox reads; message bodies remain on demand.
- Allow the authenticated automation API to bind to user-operated remote hosts only with TLS and an explicit Host allowlist; keep the default listener loopback-only.
- When started with `--sync`, the headless helper now applies saved cross-account filter rules to newly synced messages, confirming the destination copy before moving the source to Trash.
- Coordinate desktop and helper background sync with one process lock; the helper continues serving Send Later while it waits for desktop sync to release ownership.
- Automatic filter jobs now persist in the mailbox database. Unstarted jobs resume after restart; interrupted moves are retained as uncertain and are not retried automatically.
- Persist local mailbox API client grants as token digests and add helper commands to create, inspect, and revoke credentials.
- Add capability-checked headless handlers for account, folder, and saved-view API reads, backed by the existing local stores.
- Let the helper use Gmail API access tokens from its local OAuth credential store for provider-aware mailbox operations; OAuth secrets remain local to the helper.
- Route saved-view and automatic filter-rule administration through authenticated helper API operations when the helper is connected.
- Route Reply Later queue reads and membership changes through the helper, preserving Gmail labels and desktop Undo history.
- Route Read Later and Snooze reads and mutations through the helper, preserving Gmail labels and local fallback only while the helper is unavailable.
- Expire due Snoozes in the helper independently of mailbox sync so deadlines are honored while the desktop is closed.
- Expose bounded, read-only inspection of automatic filter moves with uncertain provider outcomes; inspection never retries or changes mail.
- Route folder catalog reads, provider discovery, and subscription changes through the authenticated helper when available.
- Serve the desktop's account configuration reads from the authenticated helper while keeping credentials out of account responses.
- Add separately granted `account.manage` access for the desktop, preserving existing service capabilities when replacing its local grant.
- Route account creation, configuration, deletion, enable/order, and Microsoft shared-mailbox setup through the helper with durable idempotency receipts and recoverable credential cleanup.

## Postilaatikko 2026.11.07.1

- Add an opt-in arm64 draft test-release build that checks current merged main, runs frontend checks, verifies both executable architectures, signs and notarizes the DMG, and uploads directly to a draft GitHub Release without Actions artifacts or cache writes.

- Preserve provider-confirmed partial read/star changes on desktop errors and allow account removal before a custom OAuth fallback was ever saved.

- Fix Move To and Copy To command dispatch so the folder picker follows the currently focused message list or conversation instead of failing.
- Recognize supported unified system-folder scopes consistently with the mailbox service, while rejecting malformed non-string folder types.

- Reuse compiled attachment keyword patterns when checking a draft for forgotten attachments.
- Repair current-focus routing for Move To and Copy To and keep unified-folder scope checks aligned with the mailbox service.

- Make conversation bubbles narrower and align them by sender, with subtle participant colors that remain distinguishable in group threads.

## Postilaatikko 2026.11.06.3

- Improve attachment-action keyboard focus and accessible labels.
- Harden CLI path validation against option injection.
- Make search-query preparation faster with fewer allocations and correct Unicode whitespace handling.

## Postilaatikko 2026.11.06.2

- Keep the conversation currently being read in its original inbox card and row position when delayed mark-as-read updates or list refreshes reorder messages; it returns to normal grouping after you select another conversation.
- Prefetch message bodies for visible and focused conversations, and cache recently opened conversations to make opening and switching between messages feel faster.

## Postilaatikko 2026.11.06.1

- Keep reader toolbar tooltips above the scrolling message pane so they remain fully visible.
- Add Send now beside Cancel during the Undo Send countdown.
- Show Reply, Reply All, and Forward when right-clicking a single conversation row, targeting its latest message.

## Postilaatikko 2026.11.05.1

- Bring folder browsing and its message list into one context column, with All, Unread, Read Later, and Reply Later controls at the top.
- Keep the favorites rail visible while browsing, place open email tabs above the wide reader, and optionally auto-hide the context column until the rail is hovered; folder views no longer open as tabs.
- Store Read Later and Reply Later in Gmail labels for Gmail accounts, with local queues for other providers; snooze conversations locally until their wake time.
- Repair schema-64 databases created by either concurrent migration branch without deleting their queued or move-history data.

## Postilaatikko 2026.11.04
- Avoid integer-overflowing capacity calculations while matching email thread references.
- Decode escaped characters in message-list and global-search snippets as text.
- Load Reply Later conversations directly from the durable queue instead of scanning every mailbox folder.
- Show unread message counts beside sidebar destinations, with total counts when nothing is unread.
- Open double-clicked conversations in reader-only tabs; keep folder browsing in workspace tabs and detach reader tabs into reader windows.
- Cycle between mail workspace tabs with Ctrl+Tab / Ctrl+Shift+Tab, close secondary tabs with Cmd/Ctrl+W, and expand reader-only tabs to the available width.
- Continue editing a draft directly from its message in conversation view.
- Suggest message participants while composing, using indexed headers only; keep explicit address-book authorization separate.
- Skip remote-image sanitization work for messages without remote image URLs, while retaining existing blocking behavior.
- Restore draft-history attachments over the composer bridge as base64 content, and ignore unsupported signature-rule message types when loading identities.

## Postilaatikko 2026.11.03

- Keep Gmail replies in the original conversation by sending with Gmail's provider thread ID, including replies reopened from drafts.
- Preserve complete `In-Reply-To` and `References` headers from the detached reply composer.
- Open replies inline beneath conversation-style threads, keeping the chat history visible while composing.
- Put the message's account first in the move destination picker for faster same-account moves.
- Preserve the current virtual-folder rows and cursor when the background index refresh fails.
- Keep the open unread message pending until navigating away after archiving, so unread-only views and the reader stay aligned.

## Postilaatikko 2026.11.01.2

- Warm a bounded first page of message bodies asynchronously when opening Inbox, Starred, pinned folders, or All Inboxes; headers render immediately, and other folders plus attachments stay on demand.
- Open the move-to-folder / copy-to-folder picker for the open conversation from the focused reader with `v` / Alt+M / Alt+C, so Gmail-style message actions work from both the message list and the reader. Single-key shortcuts stay disabled in editable fields and while composing.
- Fix message-list folder badges showing internal JavaScript source instead of the folder name.
- Open double-clicked conversations in a tab when macOS's Desktop & Dock preference calls for tabs; avoid blocking detached mail-window startup on the primary window's UI state.
- Reorder favorite destinations in the left quick-access rail; Cmd/Ctrl+1…0 follows the displayed order.
- Refresh Gmail labels from the virtual-folder editor, and apply Gmail label scopes correctly to online virtual-folder searches.
- Add ordered contextual signature rules for sender, recipient, and message type, with placement controls and manual-edit preservation.
- Add bulk select/clear controls to virtual-folder setup, wrap long sidebar labels, and make the cross-account move picker a searchable expandable folder tree.
- Restore Cmd+C and the standard Edit menu copy command for selected text in the email reader.

## Postilaatikko 2026.11.01.1

- Integrate the latest main-branch changes for tab-aware double-click opening, favorite ordering and shortcuts, message-list folder labels, and non-blocking detached-window startup.
- Restore copy shortcuts for selected email text and include the Intel macOS build compatibility fix.

## Postilaatikko 2026.10.30

- Add Reply Later controls on conversation rows and context menus, with an undoable sidebar queue and count. Apply unread and Reply Later quick filters to online virtual-folder results.
- Keep Cmd-Z/Ctrl-Z and Edit → Undo on the latest mailbox action; add Edit → Undo History with a compact, privacy-minimal list and per-operation undo.
- Share exact online saved-view count scans across windows, isolate cancellation, and invalidate counts after mail changes or explicit refresh.

## Postilaatikko 2026.10.29.1

- Replace half-second dialog-guard polling in message lists and readers with event-driven refreshes when the last blocking dialog closes.
- Keep the CalVer release check compatible with same-day patch releases.

## Postilaatikko 2026.10.29

- Open independent mail workspaces in tabs, keep folder/search/thread state while switching, and detach a tab into its own native window.
- Prefetch bodies for Inbox, Starred and pinned folders by default, with per-folder overrides; other folders remain header-only unless enabled.
- Clear stale message rows on folder changes while caching a small bounded list per recently visited folder.
- Wrap long sidebar labels across two lines and expose their full names.
- Select multiple conversations and apply read/unread, star, archive, move, spam or delete across their messages. The action bar adapts to Spam and Trash.

## Postilaatikko v0.3.21

- Add opt-in, read-only macOS Contacts browsing and recipient autocomplete; open a selected person in Contacts.app to edit.
- Recognize date/time mentions in messages and offer a reviewable Calendar event.
- Open independent mail windows with their own navigation and layout.
- Show Gmail online virtual-folder counts and continue IMAP searches across folders/pages.
- Fix Send Later to report missing Gmail credentials as an authorization problem before sending. Add regression coverage for recovery, replay, cancellation, and concurrent actions.
- Reduce repeated CI work and add an artifact-only macOS hotfix build path.


- Report missing or unavailable helper-local Gmail OAuth credentials as requiring authorization in Send Later, preserving the encrypted job instead of claiming an unknown delivery outcome before submission.

- Browse macOS Contacts in Settings → Contacts and include authorized addresses in main-window and detached-composer recipient suggestions. Request access only from an explicit action; open a person in Contacts.app for edits. Postilaatikko never writes native contacts. Settings explains denied access and reports lookup/open failures.

- Show fully enumerated Gmail virtual-folder conversation/unread counts with progress and incomplete/error states, including saved-search queries. Reply/date counts reuse header metadata for flags to avoid redundant account scans. Continue non-Gmail searches through older UID pages and additional folders with retryable failures; complete non-Gmail conversation counts remain follow-up.
- Add a New mail window action for parallel mail views, each with its own folder, search, selection, reader mode and list width. Replies reuse the detached composer; all windows share the existing mail services.
- Reduce repeated pull-request CI installs/builds, select affected language checks conservatively, run frontend regression tests, and cancel superseded checks. Keep existing required status names and an explicit artifact-only macOS hotfix build with architecture selection.

## Postilaatikko v0.3.20

- Add branching composer undo, per-keystroke autosave and a 30-second undo-send countdown.
- Fix detached-window bindings and restart-durable attachment history keys.
- Preserve attachment membership when navigating history and clear history at the correct composer lifecycle boundaries.
- Save any search as a virtual folder with an optional stored query (Gmail and IMAP) and a cached ordered index with five-minute background refresh and last-refresh display.
- Prepare fresh desktop packages from the merged changes. Native build and DMG download verification remain release steps.

## Postilaatikko — v0.3.19

- Avoid duplicate legacy/Gmail inbox entries without deleting cached content.
- Correct recurring Finnish character encoding errors in plain-text messages while preserving originals.
- Support Finnish Option/AltGr symbol shortcuts and keep `#` from triggering permanent deletion.

- Settle pending spelling checks and suggestions when spellcheck is disabled or its worker fails, instead of leaving callers waiting indefinitely. Late events from a replaced worker are ignored.
- Bound the reader's inline-image session cache to 128 messages and 32 MiB of accounted string payloads, evicting least-recently-used entries. Images already open remain visible; evicted copies are reloaded from local storage when needed.

- Sidebar cards can be reordered, collapsed and hidden/restored. Move entries between cards by dragging or keyboard controls; add custom groups. All Inboxes lives in Virtual folders. Star up to ten entries for the rail and Cmd/Ctrl+1…0. Contacts/Calendar rail shortcuts default off.
- Add cross-account global server search, available from the sidebar or `/`, with account scopes, native Gmail queries, pagination and visible account errors. All folders and move/copy destinations have account-spanning folder search.
- Gmail OAuth accounts prefer Gmail API for metadata/history, labels, body/source/attachments, flags, move/copy/archive/spam/trash/delete, drafts, sending/read receipts and helper delivery. Preserve Bcc recipients and avoid transport fallback after ambiguous sends/imports.
- Virtual folders query Gmail directly and apply folder unions/exclusions and conversation status/latest-activity criteria. Cached IMAP content is no longer a prerequisite. Normal Gmail bodies and file downloads are separate requests; routine/background sync fetches metadata only.
- Opening folders automatically refreshes headers without clearing the cache or restarting an active manual sync. Background sync visits all folders, with bounded account-wide Gmail backfill/history.
- Cache migration 54 stores provider identifiers separately from local/IMAP identifiers. Live Google and native macOS acceptance checks remain for the test release.


- Preserve the previously tagged Send Later implementation while integrating the new conversation reader.

- The reader has a Conversation / Traditional switch in its toolbar. Traditional shows every message in full, as before; Conversation folds quoted replies and signatures. Your choice is remembered, switching keeps your place in the thread, and each message has Show original.
- The reader shows each message's new text and folds quoted replies and signatures behind a button, so long threads take less room. Text it is not sure about is never folded, and Show full message restores the whole message. Threads open at the first unread message instead of the bottom.
- Fixed: virtual folders with a date window (7 days, 30 days, 90 days or 1 year) showed no conversations and no unread count. Message dates are now read correctly for the window and the sort order.
- Fixed: deleting a virtual folder from the sidebar did nothing on macOS, because the browser's native confirm dialog is not available in the app's webview. Deletion now asks in the app's own dialog. The delete, edit and move buttons on a virtual folder row are also reachable with the keyboard, not only on hover.
- The sidebar and message list default to narrower columns (260px and 320px, from 320px and 360px), so the message has more room. This is applied once on the first launch after the update; widths you set afterwards are kept.
- Added virtual folder search facets and editable criteria (P-006): select Include/Exclude mode for member folders, filter by read/unread, starred/unstarred, replied/unreplied, and date window (7 days, 30 days, 90 days, 1 year, or all time). Removed hardcoded unread-only filtering so virtual folders display all matching conversations consistently across lists and search.
- Default sync period is now All Messages (0 days, P-028): routine sync is lightweight and headers-only, so the default sync window across OAuth, settings dialogs, and new accounts no longer truncates history to 180 days. Added database Migration 52 to upgrade existing accounts with legacy defaults to All Messages, and added visual spinning feedback on manual sync.
- Added pinned folders: right-click any folder (or the unified inbox account row) and choose Pin to sidebar. Pinned folders appear in a Pinned section for one-click access, across accounts, and stay pinned after restart.
- The virtual folder editor has a search field above the folder list, so long lists of accounts and folders can be filtered by typing a few words. Folders stay selected while the list is filtered.
- Pressing `M` toggles the read state of the checked messages, or of the focused message when nothing is checked. If any of them is unread, they are all marked read; otherwise they are all marked unread.
- The sidebar's More button is now labelled All folders, since it opens the full folder browser.
- Sidebar sections can be reordered and hidden from Settings > General > Sidebar sections. Hidden sections can be shown again there, and the layout is kept after restart.

## Postilaatikko — v0.3.15

- Account settings now show whether a Gmail account is using the Gmail API (in use, unavailable, sign in again, or not used), and the log records when it starts working or falls back to IMAP.
- Fixed: the command panel's Archive, Spam, Star, Mark read and Mark unread commands acted on the conversation's thread id instead of the selected messages, so they did nothing. They now use the same target as the keyboard (checked messages, else the focused row) and are hidden when there is nothing to act on.

## Postilaatikko — v0.3.14

- Added a floating Command Palette (`⌘P` / `Ctrl+P`, Alfred-style quick launcher) with instant fuzzy search, arrow navigation, and direct action dispatch for accounts, folders, navigation, settings, and themes.
- Added standard Gmail single-key keyboard shortcuts (`v` for Move to folder, `e` for archive, `c` for compose, `r` for reply, `a` for reply all, `f` for forward, `x` for select/check, `/` for search, `!` for spam, `#` for trash, `z` for undo, `Shift+I` for mark as read, `Shift+U` for mark as unread, `o`/`Enter` for open, `u` for back to list).
- Added a configurable mark-as-read delay setting in Settings > General: immediately on open (0s), after 1s, 2s, 3s, or 5s viewing delay, when navigating away from the conversation, or manually only.
- Stabilized the keyboard shortcuts reference dialog height (`h-[min(640px,85vh)]`) so that live search filtering no longer resizes the window or causes input focus to be lost.
- Fixed sidebar All Folders subfolder tree expanding and one-click folder selection.
- Localized remaining Portuguese interface strings (*"Caixa de entrada"* -> `settings.inbox`, *"selecionadas"* -> `messageList.selectedActions` / `messageList.selectedCount`) across supported locales.

## Postilaatikko — v0.3.13

- Added an in-app keyboard shortcuts overlay: press `?` (outside text fields) or use the new Keyboard shortcuts entry in the Mail sidebar or the Calendar/Contacts sidebar footer. It lists the shortcuts for the current view (or all views), is searchable, and shows `⌘` on macOS. Toolbar tooltips and message context-menu items now show their shortcut too.
- Gmail accounts now search on the server with the Gmail API, so Gmail operators such as `from:`, `has:attachment` and `older_than:` work in folder search; other providers, and Gmail accounts where the API is unavailable, keep using IMAP search.
- Marking Gmail mail as spam (and not spam) now changes the Gmail labels through the Gmail API when it is available, and falls back to the previous IMAP move otherwise. Undo works as before.
- Added composer quick replies: create, edit, delete and insert reusable plain-text replies from the composer footer without touching the draft, recipients or sender. Stored on this computer only.
- Added ICS event handoff: create an ICS event from structured date/time details and open it for review/import in the user's calendar application.
- Icon-only controls in the Contacts list and the shared detail overlay and rich-text editor now have localized accessible names (screen readers).
- Completed audit of keyboard shortcut documentation against current behavior.

## Postilaatikko — v0.3.12

- Routine IMAP sync now fetches headers and flags only; full conversation content loads when opened.
- Added Finnish interface translations, including the Calendar and Contacts extensions.
- Added the macOS `⌘,` Preferences shortcut and double-click title-bar maximize/restore.
- Updated visible window branding and release-note lookup to use Postilaatikko.
- Kept the Edit Account dialog size and action buttons stable when switching tabs.
- Show configured account names under Inbox and in account rows, falling back to the email address.
- Added ICS event handoff: create an ICS event from structured date/time details and open it for review/import in the user's calendar application. No email timestamp detection (that is P-022).
- Recognized date/time mentions in email bodies and offered "Add to Calendar" chips in the conversation viewer; parsing is conservative (explicit year required, fixed zone designators only) and opens the ICS event for review/import rather than adding silently.

## Postilaatikko — v0.3.11

- Added macOS DMG installers with an Applications shortcut for drag-and-drop installation.
- Added local cross-account filters: match incoming messages by sender, recipient, or subject and route them to a folder on another account. Reuses the safe cross-account move path (copy confirmed before source deletion).

## Postilaatikko — v0.3.10

- Added unified virtual folders: save, edit, reorder, and delete sets of folders across accounts; show unread conversations and counts in the sidebar; search within a virtual folder.
- Renamed the product to Postilaatikko while retaining compatibility-sensitive package and desktop application identifiers from the upstream lineage.

## Eterno Mail — v0.3.9

- feat: Added Virtual Folders, allowing a saved set of folders across accounts to be filtered to unread and listed in the sidebar. Unread mail in these folders can be used as a to-do list.

## Eterno Mail — v0.3.6

- Improved expanded and compact sidebar sizing, icon alignment, tooltips and the Compose button for clearer navigation.
- Fixed unstable message-list scrolling and scrollbar behavior on Linux/WebKitGTK.
- Made message moves and Trash actions update the local view promptly, with safer IMAP reconciliation.
- Improved Undo reliability when restoring moved messages.
- Fixed Gmail Trash and Spam actions targeting incorrect destination mailboxes.
- Refined conversation-viewer interactions and action feedback.
- Added release notes for the installed version directly to the What's New dialog, using the project's changelog.
- Fixed HTML and JavaScript injection through OAuth callback error codes and descriptions.
- Fixed concurrent OAuth session access during login and cancellation, and prevented an older callback from clearing a newer session.
- Required SMTP STARTTLS connections now close with an error when the server does not offer encryption, preventing plaintext fallback.
- Hardened attachment saving against unsafe filenames, parent-directory traversal and symlinks escaping the destination; Save All sanitizes filenames before building paths.
- Fixed attachment downloads with empty or short message IDs and prevented simultaneous downloads from overwriting the same default filename.
- Added S/MIME verification against system trust roots and stopped caching certificates classified as unknown signers. Existing self-signed and expired-certificate exceptions now require a valid cryptographic signature.

### Security
- `internal/crypto`: device key now uses a versioned format (v2). Existing
  installations with the legacy format (v1) are automatically migrated on
  first startup: all database credentials are transparently re-encrypted with
  the new key derivation — no user action required.
  Legacy v1 support will be removed in Aerion 0.5.0.

## Eterno Mail — v0.3.5

- Fixed first-launch interaction becoming blocked after dismissing the startup dialogs.
- Fixed Enter and Space activation for focused interface buttons.
- Improved startup dialog sequencing and cleanup to prevent stale modal input locks.
- Improved external-link handling in the Terms and OAuth dialogs.
- Updated the What's New dialog to use the actual runtime version.
- Improved Flatpak development builds inside container environments.

## Eterno Mail — v0.3.4

- Added unified Drafts, Sent, Trash, Starred, Archived, Spam/Blocked and All Mail views across enabled accounts.
- Added account-specific special-folder drill-down and Gmail-compatible virtual Archived views.
- Improved draft safety with canonical draft references, sender identity persistence and attachment-safe Save & Close.
- Improved detached composer persistence so quick closes no longer lose or duplicate pending drafts.
- Added automatic background and manual GitHub release update checks.
- Added Priority, Categories and Chronological inbox display selection.
- Added localized tooltips to conversation viewer actions.
- Improved KDE Wayland/X11 titlebar compatibility.
- Updated public project documentation and interface refinements.


## Eterno Mail — v0.3.3 development

- Introduced Eterno Mail branding, public legal documentation and updated public links.
- Refined sidebar navigation, sizing and icon alignment.
- Improved inbox actions, read-state handling and continuous message loading.
- Hardened IMAP pool concurrency and migration test coverage.


**v0.3.3 - 08-06-2026**
---

- Message list redesign - [#70](https://github.com/hkdb/aerion/issues/70) + [#340](https://github.com/hkdb/aerion/issues/340)
- Added swipe gestures - right select and left delete - [#68](https://github.com/hkdb/aerion/issues/68)
- Added manual config of IMAP/SMTP auth mech
- Added digest auth for contacts and calendars - [#313](https://github.com/hkdb/aerion/issues/313)
- Added Polish translation - PR [#374](https://github.com/hkdb/aerion/pull/374)
- Fixed IMAP/SMTP auto auth mech - [#365](https://github.com/hkdb/aerion/issues/355)
- Fixed glitch when rapid deleting messages
- Refactored to engine-level serialization
- Improved toast notification logic - [#115](https://github.com/hkdb/aerion/issues/115)
- Added states to fix unwanted message list reset - [#348](https://github.com/hkdb/aerion/issues/348)
- Improved CalDAV discovery - [#363](https://github.com/hkdb/aerion/issues/363)
- Basic CarDAV (Mailfence) support - [#366](https://github.com/hkdb/aerion/issues/366)
- Fixed typo in autostart code - [#33](https://github.com/hkdb/aerion/issues/33)
- Updated nb translations - [PR #371](https://github.com/hkdb/aerion/pull/371)
- Added g, G, alt+g, alt+G, alt+c, alt+m shortcuts - [#351](https://github.com/hkdb/aerion/issues/351)
- Backfilled v to contact list
- Fixed .desktop - [#356](https://github.com/hkdb/aerion/issues/356) - [#367](https://github.com/hkdb/aerion/issues/367)
- Fixed attachment leak on reply - [#381](https://github.com/hkdb/aerion/issues/381)


**v0.3.2 - 07-16-2026**
---

- Added Spellcheck for languages using Latin alphabet - [#277](https://github.com/hkdb/aerion/issues/277) 
- Improved profile pic support - [#183](https://github.com/hkdb/issues/183) - Requires force resync of contacts
- Added re-auth button to contact write
- Improved unread count and IDLE sync - [#327](https://github.com/hkdb/aerion/issues/327)
- True fix for duplicate e-mail add error - [#318](https://github.com/hkdb/aerion/issues/318)
- Fixed calendar auth on add - [#337](https://github.com/hkdb/aerion/issues/337)
- Added guard against wails bridge saturation dervied from calendar rapid view switch
- Fixed CarDAV sync profile pic bug - May require a force resync of contacts
- Fixed toast cutoff in mobile layout - [#339](https://github.com/hkdb/aerion/issues/339)
- Updated i18n translation


**v0.3.1 - 07-08-2026**
---

- Added custom oauth for imap, cardav, and caldav (designed for and tested with [Stalwart](https://stalw.art))
- Custom oauth refresh token handling fix
- Use TOFU cert store for DAV certs
- Added Google meet link support - needs force resync
- Timezone config fix
- Multi-day week and day view fix
- Multi-day monthly view fix - [#304](https://github.com/hkdb/aerion/issues/304)
- Composer body config - [#216](https://github.com/hkdb/aerion/issues/216)
- Attachment parsing improvements - [#307](https://github.com/hkdb/aerion/issues/307)
- Fixed replying with correct identity [#325](https://github.com/hkdb/aerion/issues/325)
- Added error message for adding account with same e-mail - [#318](https://github.com/hkdb/aerion/issues/318)
- Made number of events per day in month view dynamics - [#323](https://github.com/hkdb/aerion/issues/323)
- Fixed icon rendering with newer DEs and compositors - [#316](https://github.com/hkdb/aerion/issues/316)
- Fixed diff tz time display in calendar
- Improved calendar about field rendering - needs force resync
- Fixed calendar link handling


**v0.3.0 - 06-23-2026**
---

- Prepared CardDav infra for extensibility
- Added Extension infrastructure
- ALPHA: Added Contacts extension - shipped disabled
- ALPHA: Added Calendar extension - shipped disabled - [#28](https://github.com/hkdb/aerion/issues/28)
- Updated extension translations:
    - Czech
    - French
    - German
    - Italian
    - Vietnamese
    - Chinese - CN, HK, TW
- Added shortcuts: V for View Message and D for Delete Message
- Added runtime config of client id/secret - [#138](https://github.com/hkdb/aerion/issues/138)
- Added force re-sync of contacts
- Added Vietnamese translation - PR [#232](https://github.com/hkdb/aerion/pull/232)
- Added separate smtp credentials option - [#264](https://github.com/hkdb/aerion/issues/264)
- Added no outgoing server option - [#132](https://github.com/hkdb/aerion/issues/132) [(#134)](https://github.com/hkdb/aerion/pull/134)
- Added fallback for Mailfence and other non-quote-compliant providers - [#209](https://github.com/hkdb/aerion/issues/209)
- Added smtp auto-pre-fill of smtp from imap input - [#179](https://github.com/hkdb/aerion/issues/179)
- Added delete account button in settings accounts tab
- Fixed CardDav remove provider code path to not leave orphaned contacts in db
- Fixed Sent/Draft folder message listing - [#227](https://github.com/hkdb/aerion/issues/227)
- Fixed unified inbox actions - [#234](https://github.com/hkdb/aerion/issues/234)
- Fixed Microsoft admin pre-approved oauth - [#29](https://github.com/hkdb/aerion/issues/29)
- Fixed read/star polluting undo - [#243](https://github.com/hkdb/aerion/issues/243)
- Fixed duplicate unified inbox freeze - [#241](https://github.com/hkdb/aerion/issues/241)
- Fixed unparsible body fetch handling - [#240](https://github.com/hkdb/aerion/issues/240)
- Added incremental flag sync - [#240](https://github.com/hkdb/aerion/issues/240)
- Fixed drag-n-drop inline image - [#224](https://github.com/hkdb/aerion/issues/224)
- Fixed duplicate inline image rendering
- Fixed post action blank conversation pane - [#271](https://github.com/hkdb/aerion/issues/271)
- Fixed separate smtp creds persistence - [#270](https://github.com/hkdb/aerion/issues/270)
- Fixed plaintext reply/fwd - [#285](https://github.com/hkdb/aerion/issues/285)
- Fixed print feature - [#280](https://github.com/hkdb/aerion/issues/280)
- Fixed Windows links - [#261](https://github.com/hkdb/aerion/issues/261)
- Hardened Windows URL/attachment opening - Reported by @freemans32
- Fixed mail with no body + attachment - [#293](https://github.com/hkdb/aerion/issues/293)
- Bumped flatpak build to Gnome 50 runtime


**v0.2.5 - 05-27-2026**
---

- Sync progress indication redesign and shifting folder tree fix - [#204](https://github.com/hkdb/aerion/issues/204)
- Added German translation - PR [#194](https://github.com/hkdb/aerion/pull/194)
- Added Italian translation - PR [#208](https://github.com/hkdb/aerion/pull/208)
- Dark content auto bg color and overrides - [#195](https://github.com/hkdb/aerion/issues/195)
- Added guard rails to prevent accidental close of dialogs - [#201](https://github.com/hkdb/aerion/issues/201) - [#198](https://github.com/hkdb/aerion/issues/198)
- Fixed message list on folder switch bug - [#200](https://github.com/hkdb/aerion/issues/200)
- Fixed detached composer draft ops - [#213](https://github.com/hkdb/aerion/issues/213) - [#214](https://github.com/hkdb/aerion/issues/214)
- Fixed send receipt feature
- Fixed dark themes composer lists - [#215](https://github.com/hkdb/aerion/issues/215)
- Fixed setting dialog layout - [#203](https://github.com/hkdb/aerion/issues/203)
- Fixed (workaround) folder subscription for non-compliant providers (Microsoft 365, etc) - [#218](https://github.com/hkdb/aerion/issues/218)
- Code cleanup prior to diving into v0.3.0


**v0.2.4 - 05-20-2026**
---

- Improved oAuth browser open - [#120](https://github.com/hkdb/aerion/issues/120)
- Added copy link for oAuth - [#120](https://github.com/hkdb/aerion/issues/120)
- Added dark mail content option - [#49](https://github.com/hkdb/aerion/issues/49)
- Use desktop portal for email links first and fallback to xdg-open if it fails
- Added -version flag - [#167](https://github.com/hkdb/aerion/issues/167)
- Added setup exe and default app registration for Windows - [#149](https://github.com/hkdb/aerion/issues/149)
- Added Norwegian translation - [#150](https://github.com/hkdb/aerion/issues/150)
- Fixed dark to light core theme switch bug - [#187](https://github.com/hkdb/aerion/issues/187)


**v0.2.3 - 05-14-2026**
---

- Added Czech translation
- Added drag-and-drop to move messages to another folder
- Added cross account copy/move mail - [#108](https://github.com/hkdb/aerion/issues/108)
- Added draggable recipients in composer - [#111](https://github.com/hkdb/aerion/issues/111)
- Added auto-commit recipient on lost focus - [#85](https://github.com/hkdb/aerion/issues/85)
- Added composer del/backspace guard to prevent accidental message delete
- Fixed detached composer system theme detection - [#153](https://github.com/hkdb/aerion/issues/153)
- Fixed launch flow - [#154](https://github.com/hkdb/aerion/issues/154)
- Fixed dark theme rendering - [#155](https://github.com/hkdb/aerion/issues/155)
- Added unread count update after background sync to ensure accuracy


**v0.2.2 - 05-09-2026**
---

- Made contact circles themeable
- Added live theme change preview
- Added Adwaita themes (Light/Dark)
- Added Breeze themes (Light/Dark)
- Added Catppuccin themes (Latte/Frappe/Macchiato/Mocha)
- Added Dracula theme
- Added Github themes (Light/Soft Dark/Dark)
- Added Tokyo Night theme
- Added Nord themes (Light/Dark)
- Added Pop! themes (Light/Dark)
- Added VS Code themes (Light/Dark)
- Added Yaru themes (Light/Dark)


**v0.2.1 - 05-07-2026**
---

- Added thread and message focus mode - [#129](https://github.com/hkdb/aerion/issues/129)
- Added contact circle enable/disable
- Added French translation
- Fixed keyboard expand/collapse of focused messages
- Fixed untranslated drop down menu items
- Fixed iCloud Empty Trash - [#136](https://github.com/hkdb/aerion/issues/136)
- Added ESLint for frontend linting


**v0.2.0 - 04-29-2026**
---

- Refactored N+1 query on folder switch - [#117](https://github.com/hkdb/aerion/issues/117)
- Fixed IMAP server side search regression
- Fixed settings tab icons - [#125](https://github.com/hkdb/aerion/issues/125)
- Fixed plain text links - [#113](https://github.com/hkdb/aerion/issues/113)


**v0.1.39 - 04-27-2026**
---

As of 2026-04-26, Eterno Mail is CASA Tier 2 certified and verified by Google so oAuth2 sign-ins will no longer be blocked.

v0.1.39 is a major milestone that includes some remaining originally planned basic features and a substantial amount of bug fixes/refinements focused on making existing features and functions much more reliable/stable. It will serve as a solid foundation for us to continue the further development of this mail client.

- Added image block logic to composer to avoid leaks
- Added folder subscription for auto sync - [#83](https://github.com/hkdb/aerion/issues/83)
- Added optional accent bar for unread messages - [#92](https://github.com/hkdb/aerion/issues/92)
- Added copy text in viewer context menu - [#77](https://github.com/hkdb/aerion/issues/77)
- Added select all in viewer context menu - [#77](https://github.com/hkdb/aerion/issues/77)
- Enable native context menu in composer - [#77](https://github.com/hkdb/aerion/issues/77)
- Added Shared Mailbox support for Microsoft 365 - [#93](https://github.com/hkdb/aerion/issues/93)
- Improved copy/move to folder selection dialog
- Improved invalid encoding handling
- Fixed another ghost message issue
- Fixed invalid e-mail date hang
- Fixed identity switch on replies and forwards
- Fixed draft save and send race condition
- Added proper smtp connect timeout
- Added proper IMAP STARTTLS connect timeout
- Fixed inefficient serilization for inline images and attachments
- Added inline image and attachment size limit
- Fixed inline images on replies and forwards
- Fixed reply/forward signature placement
- Added AttachConsole to for Windows builds for debug output
- Fixed murena.io CardDav - [#86](https://github.com/hkdb/aerion/issues/86)
- Fixed some HK translations
- Fixed non-UTF filename attachment open and download
- Fixed save to sent folder behavior - [#98](https://github.com/hkdb/aerion/issues/98)
- Improved composer formating
- Fixed unchecked rand.Read() in Cryptographic Code
- Backfilled missing DB error handling
- Added proper panic recovery
- Fixed pasted inline image sending
- Fixed undo delete regression
- Fixed name and subject preview decoding - [#104](https://github.com/hkdb/aerion/issues/104)
- Fixed provider icons consistency - [#102](https://github.com/hkdb/aerion/issues/102)
- Added better pgp and s/mime error feedback
- Added a wider range of PGP keys and S/MIME certs support - [#107](https://github.com/hkdb/aerion/issues/107)

**v0.1.38 - 03-22-2026**
---

- Fixed message list refresh on IDLE sync
- Fixed orphaned deleted messages in message list
- Fixed orphaned sync error messages
- Increased go test coverage
- Bumped to Node 24 (LTS)
- GA: skip manifest commit if test build


**v0.1.37 - 03-18-2026**
---

- Changed copy to and move to folder selection to dialog box instead
- Improved moved message handling
- Fixed copy and delete logic for Gmail
- Fixed threading copies of message across folders together
- Fixed post bulk delete focus - [#81](https://github.com/hkdb/aerion/issues/81)
- Fixed post send conversation refresh
- Fixed default from identity for replies


**v0.1.36 - 03-17-2026**
---

- Fixed username auto-fill in add account dialog
- Fixed attachment warning logic - [#79](https://github.com/hkdb/aerion/issues/79)
- Added u-inbox reload guards for better post sync behavior
- Added additional display render error detection - [#74](https://github.com/hkdb/aerion/issues/74)
- Fixes for [#78](https://github.com/hkdb/aerion/issues/78) and [#76](https://github.com/hkdb/aerion/issues/76):
    - Eliminated duplicate event emission from IDLE body fetch 
    - Eliminated redundant webkit calls
    - Cache image allowlist on frontend
    - Handle messages still downloading better
    - Fixed Timer Leak in scheduleMarkAsRead
    - Increased max concurrent db connections
    - Added stale guards
    - Reload necessary messages only during sync
    - Filter unified inbox reloads to inbox folders only

**Note:** Bumped GA and Flatpak node version to 22


**v0.1.35 - 03-13-2026**
---

- Fixed spinning wheel of death in Image Tab of Settings - [#73](https://github.com/hkdb/aerion/issues/73)
- Bumping Github Actions version


**v0.1.34 - 03-13-2026**
---

- Added Images tab to Settings Dialog to manage Always Load lists
- Security - Remove OAuth debug
- Security - Fix attachment file perms
- Security - Sanitize attachment filename
- Security - Validate paths in OpenFile and OpenFolder
- Security - Fix IPC socket TOCTOU with umask
- Security - Strip CRLF in writeHeader
- Cleanup - Removed dead UnblockRemoteImages function
- Cleanup - image loading logic
- Added CardDAV returning time.RFC1123Z (purelymail) workaround - [#71](https://github.com/hkdb/aerion/issues/71)
- Added CardDAV returning unquoted Etag (mailbox.org) workaround - [#26](https://github.com/hkdb/aerion/issues/26)
- Fixed message list checkboxes not responding to shift click - [#67](https://github.com/hkdb/aerion/issues/67)

**Note:** This release is compiled with a new Client ID from the Microsoft newly verified account. However, as per [#29](https://github.com/hkdb/aerion/issues/29), it still doesn't completely solve the oauth "Admin Approval" problem unless your Microsoft 365 administrator has intentionally switched to approve Microsoft verified apps (not the default) in the org settings.


**v0.1.33 - 03-11-2026**
---

- Added dynamic title to detached composer
- Fixed frontend warning
- Updated npm packages
- Improved flags values guarding
- Fixed show attachment in folder - [#69](https://github.com/hkdb/aerion/issues/69)
- Fixed downloading synthetically named attachments
- Added proper flatpak attachments opening from toast logic
- Improved has_attachment marking


**v0.1.32 - 03-10-2026**
---

- Fix - Use reply-to on replies - [#64](https://github.com/hkdb/aerion/issues/64)
- Fixed shift + click selection regression - [#67](https://github.com/hkdb/aerion/issues/67)
- Fixed detached composer title bar - [#65](https://github.com/hkdb/aerion/issues/65)
- Fixed start hidden busy cursor - [#66](https://github.com/hkdb/aerion/issues/66)


**v0.1.31 - 03-05-2026**
---

- Fixed title bar setting regression - [#57](https://github.com/hkdb/aerion/issues/57)


**v0.1.30 - 03-05-2026**
---

- Extracted theme logic from App.svelte into a dedicated Svelte store
- Added a Dark (Balanced) theme
- Added a Light (Balanced) theme
- Added tables and HTML mode to signature composer
- Added option to use native title bar/decorations - [#53](https://github.com/hkdb/aerion/issues/53)
- Added display of reply-to, cc, and bcc if not empty - [#54](https://github.com/hkdb/aerion/issues/54)
- Added always load image setting - [#40](https://github.com/hkdb/aerion/issues/40)
- Fixed Cosmic Desktop bug - needs testing - [#55](https://github.com/hkdb/aerion/issues/55)
- Added workaround instructions for GPU driver bugs - [#56](https://github.com/hkdb/aerion/issues/56)


**v0.1.29 - 02-26-2026**
---

- Toast message to provide feedback for successful link clicks
- Cross accounts from field
- Handle external mailto calls
- Added composer tab in settings 
- Allow setting detached composer as default
- Choose default or detached composer to handle mailto links
- Allow setting plaintext as default
- Moved read receipt setting to composer tab
- Cross account from field
- Fixed drag and drop inline images and attachments - [#41](https://github.com/hkdb/aerion/issues/41)
- Fixed star buttons and states - [#42](https://github.com/hkdb/aerion/issues/42)
- Fixed links in threads [#48](https://github.com/hkdb/aerion/issues/48)
- Fixed attachment logic and extraction for non-text parts - needs a force resync to apply
- Fixed orphaned drafts - [#47](https://github.com/hkdb/aerion/issues/47)
- Fixed flatpak attachment download - [#51](https://github.com/hkdb/aerion/issues/51)
- Consolidated duplicate code between composer and detached composer
- Close conversation viewer if deleted
- Don't auto-open next message if in vertical mobile layout - [#30](https://github.com/hkdb/aerion/issues/30)
- Fixed empty from field - [#39](https://github.com/hkdb/aerion/issues/39)


**v0.1.28 - 02-24-2026**
---

- Slight visual adjustments to the message list checkboxes
- Always show checkboxes on message list when in vertical mobile layout - [#30](https://github.com/hkdb/aerion/issues/30)
- Added per folder filters for unread, starred, and attachments - [#37](https://github.com/hkdb/aerion/issues/37)
- Refactored MessageList.svelte for better maintainability and performance
- Resuming Flathub submission

**Note** to **Flathub** users: A massive amount of features and fixes were in v0.1.25 - v0.1.27 which were not released to Flathub. Check the [Release Page](https://github.com/hkdb/aerion/releases) to see these changes.


**v0.1.27 - 02-23-2026**
---

- Made IMAP folders with sub-folders collapsible
- Identity aware PGP and S/MIME
- Improved guard rails for PGP and S/MIME import, sign, encrypt, and decrypt
- Added multi-language support for missing dynamic message translations
- Proper flatpak implementation of autostart on login - [#33](https://github.com/hkdb/aerion/issues/33)
- Fixed nested IMAP folders fetching - [#34](https://github.com/hkdb/aerion/issues/34)
- Fixed empty or encrypted body preview in message list


**v0.1.26 - 02-22-2026**
---

- Fixed delete silently failing on proton and other generic providers - [#31](https://github.com/hkdb/aerion/issues/31)


**v0.1.25 - 02-21-2026**
---

- Added run in background - [#15](https://github.com/hkdb/aerion/issues/15)
- Added launch hidden - [#15](https://github.com/hkdb/aerion/issues/15)
- Added launch on startup - [#15](https://github.com/hkdb/aerion/issues/15)
- Added Wake and net detection for Windows and Mac
- Added Clickable notifications for Windows and Mac
- Added Empty Trash button for Trash folders - [#21](https://github.com/hkdb/aerion/issues/21)
- Added multi-language support foundation - [#10](https://github.com/hkdb/aerion/issues/10)
- Added 中文(香港), 中文(台灣), 中文(中国)
- Added IMAP search - [#24](https://github.com/hkdb/aerion/issues/24)
- Added Responsive layout to handle both tiling and mobile - [#8](https://github.com/hkdb/aerion/issues/8)
- Fixed sync race condition when moving message during post move sync
- Fixed Trash folder detection to include Bin
- Cleaned up and reorganized sync engine code to be more maintainable

**Note:** Not submitting this release to Flathub until [this issue](https://github.com/flathub/io.github.hkdb.Eterno Mail/issues/6) is resolved.


**v0.1.24 - 02-18-2026**
---

- GMail app password fix - [#22](https://github.com/hkdb/aerion/issues/22)
- Fixed dialog boxes blurry fonts - [#23](https://github.com/hkdb/aerion/issues/23)
- Added context menu to folder pane - [#21](https://github.com/hkdb/aerion/issues/21)
- Close conversation viewer when a message is marked as unread
- Added right alt for triggering context menu with keyboard 


**v0.1.23 - 02-16-2026**
---

- Fixed race condition on marking message read when notification clicked


**v0.1.22 - 02-16-2026**
---

- Fixed wake from sleep flow - [#17](https://github.com/hkdb/aerion/issues/17)
- Added proper network state monitoring
- Improved wake, scheduled syncs, idle, and status logic with net state
- Added proper logic for offline mode
- Fixed S/MIME algo - [#13](https://github.com/hkdb/aerion/issues/13)


**v0.1.21 - 02-14-2026**
---

- Added PGP support - needs more testing
- Added S/MIME support - needs more testing
- Fixed composer rapid enter lag issue with 0 margin `<p>` instead of `<br>`
- Added auto refresh of draft folder on discard
- Added logic to prevent uneccessary reloads of loaded conversations if there's no change
- Fixed draft synced to server indication regression
- Fixed inserted images and attachments saved in draft folder
- Max window size fix [#4](https://github.com/hkdb/aerion/issues/4)
- Auto-focus to the To: field on launch of new composer and on forwards
- Fixed reliability issues with attach file and insert image
- Fixed deletion while syncing
- Improved dead connections handling which makes wake from sleep more reliable & should fix [#9](https://github.com/hkdb/aerion/issues/9)
- Fixed delete mail from trash [#9](https://github.com/hkdb/aerion/issues/9)
- Added reply, reply-all, and forward of a specific message
- Fixed move mail from trash back to inbox
- Improved Sent Folder detection (Wrong sent folder mapping will break threading)
- Ctrl+A when focused on message list will select all messages [#14](https://github.com/hkdb/aerion/issues/14)
- Ctrl+A when focused on conversation viewer will select all text of the expanded email in viewport
    

**v0.1.20 - 02-11-2026**
---

- Added resolution change detection - [#4](https://github.com/hkdb/aerion/issues/4)
- Added trusted self-signed cert flow and store - [#6](https://github.com/hkdb/aerion/issues/6)
- Improved imap login logic
- Improved image blocking to include CSS loaded images
- Enabled horizontal scroll in conversation viewer
    

**v0.1.19 - 02-09-2026**
---

- Fixed terms acceptance visibility
- Enhanced system theme detection
- Fixed idle.go/server.go
- Implemented a workaround for calling dialog through portal
- Removed redundant desktop-file-edit commands from Flatpak manifest
    

**v0.1.18 - 02-08-2026**
---

- Converted to Flathub build from source


**v0.1.17 - 02-07-2026**
---

- Added refresh conversation viewer if new mail arrives in the thread
- Added auto scroll to the bottom (newest mail) in conversation viewer on long threads
- GA/Flathub submission fix


**v0.1.16 - 02-07-2026**
---

- Removed flatpak perm that's already allowed by default
- Fixed hash calculation for Flatpak build and Flathub submission


**v0.1.15 - 02-05-2026**
---

- Refactored Linux notifications to use org.freedesktop.portal.Desktop
- Kept DBUS direct notifications if launched with --dbus-notify
- Added trigger to refocus to Eterno Mail if notification is clicked
- Added `install.sh` and `uninstall.sh` to Linux binary release
- Distribute binary tarballs with assets instead of just binary for Linux
- Fixed flatpak app ID
- Flathub submission fixes
- New Github Actions worksflow that makes much more sense


**v0.1.14 - 02-05-2026**
---

- Finalized flatpak submission


**v0.1.13 - 02-04-2026**
---

- Fixed links that don't open in browser (ie. Linkedin, etc)
- Added show link on hover
- Added context menu for links so users can choose to copy the link instead of clicking it directly


**v0.1.12 - 02-03-2026**
---

- Removed AppImage build
- Implemented Flatpak build


**v0.1.11 - 02-02-2026**
---

- Fixed detached composer theme
- Fixed message focus on refresh
- Improved transitions for smoother UX


**v0.1.10 - 02-02-2026**
---

- Added other themes:
    - Dark (Gray)
    - Light (Blue)
    - Light (Orange)


**v0.1.9 - 01-29-2026**
---

- Ability to disable window title bar in settings
- Added an AppImage just for Immutable/Atomic distros [#1](https://github.com/hkdb/aerion/issues/1)


**v0.1.8 - 01-29-2026**
---

- Fixed AppImage support for more popular immutable/atomic distros


**v0.1.7 - 01-29-2026**
---

- Fixed AppImage regression for non-atomic distros
- Sticking with 22.04 LTS to build since 20.04 doesn't have webkit2gtk-4.1 and 20.04 is only a few months away from EOS.


**v0.1.6 - 01-28-2026**
---

- Fixed signature insertion on reply
- Fixed replies not being tracked in conversations
- Fixed ghost recipient on reply-All 
- Cleaned up console.log/warn in frontend
- Added ability to delete single message from conversation
- Sync draft folder after saving draft from inline composer
- Reload conversation viewer after saving draft
- Added keyboard driven single message delete (focus on conversation viewer pane --> tab to msg --> delete)


**v0.1.5 - 01-27-2026**
---

- Bundle icons instead of downloading on launch
- Improved AppImage compatibility


**v0.1.4 - 01-26-2026**
---

- Fixed delete flow regression
- Fixed null reference errors


**v0.1.3 - 01-25-2026**
---

- Added "Mark as NOT Spam" to spam folders
- Improved Google contact sync error handling
- Auto-focus on the first message of search results on enter
- Added cancel folder sync
- Added shortcut keys for sync all accounts and folder sync


**v0.1.2 - 01-22-2026**
---

- Looses keyboard control if e-mail content was clicked
- Autofocus on first message when switched to new folder
- Disable focus on conversation viewer when links are clicked


**v0.1.1 - 01-19-2026**
---

- Compile AppImage with Ubuntu 22.04 instead to improve compatibility with older systems


**v0.1.0 - 01-16-2026**
---

- First release - ALPHA

- Double-clicking a message opens its thread in an in-app tab when macOS is set to prefer tabs; the tab keeps the thread's account and folder scope.
- Detached mail and reader windows no longer wait for the primary window's database-backed UI state before first paint; each keeps its UI state local.
