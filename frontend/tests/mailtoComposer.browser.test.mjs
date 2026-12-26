import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync} from 'node:fs'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captures=process.env.POSTI_BROWSER_CAPTURE_DIR||'/tmp/posti-mailto-captures'
test('rich composer displays text-only mailto body literally, without loading HTML',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/test-mount.js'?id:null,load:id=>id==='/test-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5397,strictPort:true},logLevel:'error'})
  await server.listen();const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome',args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1100,height:800}});let remote=false;page.on('request',r=>{if(r.url().includes('evil.example'))remote=true})
    await page.route('**/mailto-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5397/mailto-fixture')
    await page.evaluate(async()=>{
      window.runtime={EventsOnMultiple:()=>()=>{},EventsOff:()=>{}};window.go={app:{App:new Proxy({}, {get:()=>async()=>[]})}};await import('/src/app.css');await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const api=new Proxy({getIdentities:async()=>[],getAllAccountIdentities:async()=>[],getAccount:async()=>({}),draftHistoryTree:async()=>({nodes:[]}),draftHistoryState:async()=>'',draftHistoryCommit:async()=>'',getSendLaterSetup:async()=>({configured:false})},{get:(t,k)=>t[k]|| (async()=>[])})
      ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat('rich');const{mount}=await import('/test-mount.js');const Composer=(await import('/src/lib/components/composer/Composer.svelte')).default
      mount(Composer,{target:document.querySelector('#fixture'),props:{accountId:'fixture',api,initialMessage:{to:[{address:'to@example.test'}],cc:[{address:'cc@example.test'}],bcc:[{address:'bcc@example.test'}],subject:'Postilaatikko mailto test',text_body:'Sent from Postilaatikko via a mailto link\n<img src="https://evil.example/image"><script>evil()</script>',html_body:'',attachments:[]}}})
    })
    const editor=page.locator('.composer-editor');await editor.waitFor();await page.waitForTimeout(500);assert.ok((await editor.innerText()).includes('Sent from Postilaatikko via a mailto link'));assert.ok((await editor.innerText()).includes('<img src='));assert.equal(await editor.locator('img,script').count(),0);assert.equal(remote,false);assert.ok(await page.getByText('bcc@example.test').first().isVisible(),'prefilled Bcc must be visible');await page.screenshot({path:captures+'/mailto-rich-body.png'})
  }finally{await browser.close();await server.close()}
})
// A reply prepared by the helper must show its recipients, subject and quote
// at once, even while the composer's own startup calls (draft history,
// identities, account settings) are slow or stalled. Reported with a blank
// Aihe/recipients composer after "reply" in a thread.
for(const [name,stalled] of [['draft history','draftHistoryTree'],['identities','getAllAccountIdentities'],['account settings','getAccount'],['nothing (control)','somethingUnused']]){
  test(`reply composer is prefilled while ${name} calls are stalled`,{skip:!browserModule,timeout:60000},async()=>{
    const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
    const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/test-mount.js'?id:null,load:id=>id==='/test-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5397,strictPort:true},logLevel:'error'})
    await server.listen();const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome',args:['--no-sandbox']})
    try{
      const page=await browser.newPage({viewport:{width:1100,height:800}})
      await page.route('**/reply-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5397/reply-fixture')
      await page.evaluate(async(stalled)=>{
        window.runtime={EventsOnMultiple:()=>()=>{},EventsOff:()=>{}};window.go={app:{App:new Proxy({}, {get:()=>async()=>[]})}};await import('/src/app.css');await(await import('/src/lib/i18n/index.ts')).initI18n('en')
        const base={getIdentities:async()=>[],getAllAccountIdentities:async()=>[],getAccount:async()=>({}),draftHistoryTree:async()=>({nodes:[]}),draftHistoryState:async()=>'',draftHistoryCommit:async()=>'',getSendLaterSetup:async()=>({configured:false})}
        base[stalled]=()=>new Promise(()=>{})
        const api=new Proxy(base,{get:(t,k)=>t[k]||(async()=>[])})
        const{mount}=await import('/test-mount.js');const Composer=(await import('/src/lib/components/composer/Composer.svelte')).default
        mount(Composer,{target:document.querySelector('#fixture'),props:{accountId:'fixture',api,messageId:'m1',variant:'compact',initialMessage:{reply_mode:'reply',from:{address:'me@example.test'},to:[{address:'niilo@example.test'}],cc:[],subject:'Re: FR8 x Herrasmieshakkerit',in_reply_to:'<m1@example.test>',text_body:'\n\nOn Mon, Niilo wrote:\n> hello',html_body:'<p></p><p>On Mon, Niilo wrote:</p><blockquote>hello</blockquote>',attachments:[]}}})
      },stalled)
      await page.getByText('niilo@example.test').first().waitFor({timeout:3000})
      const values=await page.locator('input,textarea').evaluateAll(els=>els.map(e=>e.value))
      assert.ok(values.includes('Re: FR8 x Herrasmieshakkerit'),'subject is prefilled, inputs: '+JSON.stringify(values))
      assert.ok((await page.locator('.composer-editor').innerText()).includes('Niilo wrote'),'quoted original is in the body')
      await page.screenshot({path:`${captures}/reply-prefill-${stalled}.png`})
    }finally{await browser.close();await server.close()}
  })
}
// The sender (From) must not wait for draft history: with a slow or stalled
// helper the alias list arrived late or never (owner 2026-12-16).
test('sender identity shows while draft history is stalled',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/test-mount.js'?id:null,load:id=>id==='/test-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5397,strictPort:true},logLevel:'error'})
  await server.listen();const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome',args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1100,height:800}})
    await page.route('**/sender-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5397/sender-fixture')
    await page.evaluate(async()=>{
      window.runtime={EventsOnMultiple:()=>()=>{},EventsOff:()=>{}};window.go={app:{App:new Proxy({}, {get:()=>async()=>[]})}};await import('/src/app.css');await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const identity={id:'i1',accountId:'fixture',email:'alias@example.test',name:'Fixture Alias',isDefault:true}
      const base={getIdentities:async()=>[identity],getAllAccountIdentities:async()=>[{account:{id:'fixture',name:'Fixture',email:'me@example.test'},identities:[identity]}],getAccount:async()=>({}),draftHistoryTree:()=>new Promise(()=>{}),draftHistoryState:async()=>'',draftHistoryCommit:async()=>'',getSendLaterSetup:async()=>({configured:false})}
      const api=new Proxy(base,{get:(t,k)=>t[k]||(async()=>[])})
      const{mount}=await import('/test-mount.js');const Composer=(await import('/src/lib/components/composer/Composer.svelte')).default
      mount(Composer,{target:document.querySelector('#fixture'),props:{accountId:'fixture',api,variant:'compact',initialMessage:{to:[],subject:'',text_body:'',html_body:'',attachments:[]}}})
    })
    await page.locator('[data-native-action="composer.identity"]').filter({hasText:/alias@example\.test|Fixture Alias/}).first().waitFor({timeout:3000})
  }finally{await browser.close();await server.close()}
})
// Punakynä in the composer: grammar and spelling underlines from the local
// proofreader, and a right-click menu with its message and replacement.
test('Punakynä underlines Finnish text and its replacement fixes it',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/test-mount.js'?id:null,load:id=>id==='/test-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5397,strictPort:true},logLevel:'error'})
  await server.listen();const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome',args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1100,height:800}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/proofread-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture"></div><div id="menu"></div></body></html>'}));await page.goto('http://127.0.0.1:5397/proofread-fixture')
    await page.evaluate(async()=>{
      window.checked=[]
      // Fake Punakynä: code point offsets, like the real one.
      const proofread=async text=>{window.checked.push(text);const cp=[...text];const find=w=>{const i=text.indexOf(w);return i<0?-1:[...text.slice(0,i)].length}
        const out=[];const d=find('virhe virhe');if(d>=0)out.push({rule:'DOUBLE_WORD',category:'grammar',severity:'error',start:d+6,end:d+11,message:'Sana "virhe" toistuu peräkkäin.',replacements:[]})
        const s=find('Kirjotin');if(s>=0)out.push({rule:'SPELL_UNKNOWN',category:'spelling',severity:'error',start:s,end:s+8,message:'Tuntematon sana "Kirjotin".',replacements:['Kirjoitin']});void cp;return out}
      const app={GetProofreaderStatus:async()=>({enabled:true,installed:true,running:false,path:'/fake',error:''}),Proofread:proofread}
      window.runtime={EventsOnMultiple:()=>()=>{},EventsOff:()=>{}};window.go={app:{App:new Proxy(app,{get:(t,k)=>t[k]||(async()=>[])})}};await import('/src/app.css');await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const api=new Proxy({getIdentities:async()=>[],getAllAccountIdentities:async()=>[],getAccount:async()=>({}),draftHistoryTree:async()=>({nodes:[]}),draftHistoryState:async()=>'',draftHistoryCommit:async()=>'',getSendLaterSetup:async()=>({configured:false})},{get:(t,k)=>t[k]||(async()=>[])})
      ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat('rich');const{mount}=await import('/test-mount.js');const Composer=(await import('/src/lib/components/composer/Composer.svelte')).default
      const Menu=(await import('/src/lib/spellcheck/SpellSuggestionMenu.svelte')).default
      mount(Menu,{target:document.querySelector('#menu')})
      mount(Composer,{target:document.querySelector('#fixture'),props:{accountId:'fixture',api,initialMessage:{to:[],subject:'Oikoluku',text_body:'Tämä on virhe virhe.\nKirjotin tämän eilen.',html_body:'',attachments:[]}}})
    })
    const editor=page.locator('.composer-editor');await editor.waitFor()
    const grammar=editor.locator('.proofread-grammar');await grammar.waitFor({timeout:10000})
    assert.equal(await grammar.innerText(),'virhe')
    assert.equal(await editor.locator('.proofread-spelling').innerText(),'Kirjotin')
    await page.screenshot({path:captures+'/proofread-underlines.png'})
    // Spelling: the menu shows Punakynä's message and its replacement.
    await editor.locator('.proofread-spelling').click({button:'right'})
    await page.getByText('Tuntematon sana "Kirjotin".',{exact:true}).waitFor()
    await page.getByRole('button',{name:'Kirjoitin',exact:true}).click()
    await page.waitForFunction(()=>document.querySelector('.composer-editor')?.innerText.includes('Kirjoitin tämän eilen.'))
    // Grammar: no "Add to dictionary"; the message explains the hit.
    await grammar.click({button:'right'})
    await page.getByText('Sana "virhe" toistuu peräkkäin.',{exact:true}).waitFor()
    assert.equal(await page.getByRole('button',{name:'Add to dictionary',exact:true}).count(),0)
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
// Markdown (owner 2026-12-05): written as plain text; the sent message's text
// part is the Markdown and its HTML part is rendered from it.
test('Markdown format: live editor and source toggle, and the sent message carries source and HTML',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/test-mount.js'?id:null,load:id=>id==='/test-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5397,strictPort:true},logLevel:'error'})
  await server.listen();const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome',args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1100,height:800}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/markdown-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5397/markdown-fixture')
    await page.evaluate(async()=>{
      window.sent=[]
      window.runtime={EventsOnMultiple:()=>()=>{},EventsOff:()=>{}};window.go={app:{App:new Proxy({}, {get:()=>async()=>[]})}};await import('/src/app.css');await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const identity={id:'i1',accountId:'fixture',email:'me@example.test',name:'Me',isDefault:true}
      const api=new Proxy({getIdentities:async()=>[identity],getAllAccountIdentities:async()=>[{account:{id:'fixture',email:'me@example.test',name:'Me'},identities:[identity]}],getAccount:async()=>({id:'fixture',email:'me@example.test'}),draftHistoryTree:async()=>({nodes:[]}),draftHistoryState:async()=>'',draftHistoryCommit:async()=>'',getSendLaterSetup:async()=>({configured:false}),saveDraft:async()=>({id:'d1',syncStatus:'pending'}),queuePendingSend:async(account,draft,payload)=>{window.sent.push(JSON.parse(payload));return 'q1'}},{get:(t,k)=>t[k]||(async()=>[])})
      const{mount}=await import('/test-mount.js');const Composer=(await import('/src/lib/components/composer/Composer.svelte')).default
      mount(Composer,{target:document.querySelector('#fixture'),props:{accountId:'fixture',api,initialMessage:{to:[{address:'to@example.test'}],subject:'Markdown',text_body:'# Otsikko\n\n**lihava** ja [linkki](https://example.test)',html_body:'',attachments:[]}}})
    })
    // Markdown is the default composer (owner 2026-12-05).
    await page.locator('[data-markdown-editor]').waitFor()
    // The composer's Markdown editor renders live; Source shows the Markdown.
    const editor=page.locator('[data-markdown-editor] .cm-content')
    await editor.locator('.cm-md-h1',{hasText:'Otsikko'}).waitFor()
    assert.equal(await editor.locator('.cm-md-strong').first().innerText(),'lihava')
    await page.getByRole('button',{name:'Source',exact:true}).click()
    await page.waitForFunction(()=>document.querySelector('[data-markdown-editor]')?.getAttribute('data-mode')==='source')
    await page.screenshot({path:captures+'/markdown-preview.png'})
    await page.getByRole('button',{name:'Send',exact:true}).click()
    await page.waitForFunction(()=>window.sent.length===1,null,{timeout:10000})
    const message=await page.evaluate(()=>window.sent[0])
    assert.match(message.text_body,/^# Otsikko/,'the text part is the Markdown as written')
    assert.match(message.html_body,/<h1[^>]*>Otsikko<\/h1>/,'the HTML part is rendered')
    assert.match(message.html_body,/<a href="https:\/\/example.test">linkki<\/a>/)
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
// Markdown composer live preview (owner 2026-12-05): markers hide away from
// the cursor and come back in source mode; the value stays plain Markdown.
test('Markdown editor: live preview hides markers away from the cursor; source shows them',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/test-mount.js'?id:null,load:id=>id==='/test-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5397,strictPort:true},logLevel:'error'})
  await server.listen();const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome',args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:900,height:600}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/md-editor-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5397/md-editor-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css')
      const{mount}=await import('/test-mount.js');const Fixture=(await import('/tests/fixtures/MarkdownEditorFixture.svelte')).default
      mount(Fixture,{target:document.querySelector('#fixture')})
    })
    const content=page.locator('[data-markdown-editor] .cm-content')
    await content.click()
    await page.keyboard.type('# Otsikko')
    await page.keyboard.press('Enter')
    await page.keyboard.type('Tämä on **lihava** sana.')
    await page.keyboard.press('Enter')
    await page.keyboard.type('loppu')
    assert.equal(await page.locator('[data-value]').textContent(),'# Otsikko\nTämä on **lihava** sana.\nloppu','the value is plain Markdown')
    // ⌘B wraps the selection in ** (Ctrl in this headless Chromium), and again removes it.
    await page.keyboard.press('Shift+Home')
    await page.keyboard.press('ControlOrMeta+b')
    assert.equal(await page.locator('[data-value]').textContent(),'# Otsikko\nTämä on **lihava** sana.\n**loppu**')
    await page.keyboard.press('ControlOrMeta+b')
    assert.equal(await page.locator('[data-value]').textContent(),'# Otsikko\nTämä on **lihava** sana.\nloppu')
    await page.keyboard.press('End')
    // Cursor on the last line: the bold and heading markers are hidden.
    const visible=await content.innerText()
    assert.ok(!visible.includes('**'),`markers hidden: ${JSON.stringify(visible)}`)
    assert.ok(!visible.includes('# '),'heading marker hidden')
    assert.equal(await content.locator('.cm-md-strong').innerText(),'lihava')
    assert.equal(await content.locator('.cm-md-h1').count(),1)
    await page.screenshot({path:captures+'/markdown-live.png'})
    // Source mode shows the Markdown as written.
    await page.getByRole('button',{name:'Toggle source'}).click()
    await page.waitForFunction(()=>document.querySelector('[data-markdown-editor] .cm-content')?.innerText.includes('**lihava**'))
    assert.ok((await content.innerText()).includes('# Otsikko'))
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
// Phase 2: Punakynä underlines in the Markdown composer, with Markdown syntax
// masked before checking and the shared suggestion menu.
test('Markdown editor: Punakynä underlines the right words and its fix applies',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/test-mount.js'?id:null,load:id=>id==='/test-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5397,strictPort:true},logLevel:'error'})
  await server.listen();const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome',args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:900,height:600}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/md-check-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5397/md-check-fixture')
    await page.evaluate(async()=>{
      window.checked=[]
      // Fake Punakynä: code point offsets, like the real one.
      const proofread=async text=>{window.checked.push(text);const at=w=>{const i=text.indexOf(w);return i<0?-1:[...text.slice(0,i)].length};const out=[]
        const d=at('virhe virhe');if(d>=0)out.push({rule:'DOUBLE_WORD',category:'grammar',severity:'error',start:d+6,end:d+11,message:'Sana "virhe" toistuu peräkkäin.',replacements:[]})
        const s=at('Kirjotin');if(s>=0)out.push({rule:'SPELL_UNKNOWN',category:'spelling',severity:'error',start:s,end:s+8,message:'Tuntematon sana "Kirjotin".',replacements:['Kirjoitin']});return out}
      window.runtime={EventsOnMultiple:()=>()=>{},EventsOff:()=>{}}
      window.go={app:{App:new Proxy({GetProofreaderStatus:async()=>({enabled:true,installed:true,running:false,path:'/fake',error:''}),Proofread:proofread},{get:(t,k)=>t[k]||(async()=>[])})}}
      await import('/src/app.css');await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const{mount}=await import('/test-mount.js');const Fixture=(await import('/tests/fixtures/MarkdownCheckersFixture.svelte')).default
      mount(Fixture,{target:document.querySelector('#fixture')})
    })
    const content=page.locator('[data-markdown-editor] .cm-content')
    const grammar=content.locator('.proofread-grammar');await grammar.waitFor({timeout:10000})
    assert.equal(await grammar.innerText(),'virhe')
    assert.equal(await content.locator('.proofread-spelling').innerText(),'Kirjotin')
    // Punakynä never sees the ** markers.
    assert.ok(await page.evaluate(()=>window.checked.every(t=>!t.includes('**'))),'markers are masked before checking')
    await page.screenshot({path:captures+'/markdown-proofread.png'})
    await content.locator('.proofread-spelling').click({button:'right'})
    await page.getByText('Tuntematon sana "Kirjotin".',{exact:true}).waitFor()
    await page.getByRole('button',{name:'Kirjoitin',exact:true}).click()
    await page.waitForFunction(()=>document.querySelector('[data-value]')?.textContent.includes('Kirjoitin tämän eilen.'))
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
