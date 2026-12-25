import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {plainTextToHtml} from '../src/lib/components/composer/composerUtils.ts'
import {pendingReminder} from '../src/lib/composer/replyReminder.ts'
const source=readFileSync(new URL('../src/lib/components/composer/Composer.svelte',import.meta.url),'utf8')
const fn=source.match(/ {2}function initializeFromMessage\(\) \{[\s\S]*?\n {2}}/)[0]
const js=ts.transpileModule(fn,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
function seed(message,plain=false,draftId=null){
  const state={html:'',draftId}
  new Function('initialMessage','plainTextToHtml','state','isPlainTextMode','pendingReminder',`
 let toRecipients,ccRecipients,bccRecipients,showCc=false,showBcc=false,subject,inReplyTo,references,gmailThreadId,remindAt,initialRichBody,plainTextContent,composerImagesBlocked,signMessage,encryptMessage,pgpSignMessage,pgpEncryptMessage;
 const draftId=state.draftId??null;const htmlToMarkdown=x=>'MD:'+x; const toSmtpAddress=x=>x; const editor={commands:{setContent:x=>state.html=x,focus:()=>{}}};const stripParagraphStyles=x=>x;const getAlwaysLoadImages=()=>false;const isImageAllowedSync=()=>false;
 ${js};initializeFromMessage();Object.assign(state,{toRecipients,ccRecipients,bccRecipients,subject,plainTextContent,initialRichBody,showBcc});
 `)(message,plainTextToHtml,state,plain,pendingReminder)
  return state
}
test('text-only mailto seeds rich editor safely and preserves cc/bcc',()=>{
  const body='Sent from Postilaatikko via a mailto link\n<img src="https://evil.example" onerror="alert(1)"><script>evil()</script>'
  const message={to:[{address:'to@example.com'}],cc:[{address:'cc@example.com'}],bcc:[{address:'bcc@example.com'}],subject:'test',text_body:body,html_body:''}
  const rich=seed(message);assert.equal(rich.html,plainTextToHtml(body));assert.ok(!rich.html.includes('<img'));assert.ok(!rich.html.includes('<script'));assert.deepEqual(rich.ccRecipients,message.cc);assert.deepEqual(rich.bccRecipients,message.bcc);assert.equal(rich.showBcc,true)
  assert.equal(seed(message,true).plainTextContent,body)
})
test('existing rich body stays authoritative',()=>{assert.equal(seed({html_body:'<p>rich</p>',text_body:'plain'}).html,'<p>rich</p>')})

// Markdown composer (owner 2026-12-05): a reply quotes the original converted
// from its HTML; a draft reopens with its saved Markdown text.
test('Markdown mode quotes a reply from its HTML and reopens a draft from its text',()=>{
  const reply={subject:'Re: x',html_body:'<blockquote><p>vanha</p></blockquote>',text_body:'> vanha'}
  assert.equal(seed(reply,true).plainTextContent,'MD:<blockquote><p>vanha</p></blockquote>')
  assert.equal(seed({subject:'luonnos',html_body:'<p>x</p>',text_body:'**luonnos**'},true,'draft-1').plainTextContent,'**luonnos**')
})
