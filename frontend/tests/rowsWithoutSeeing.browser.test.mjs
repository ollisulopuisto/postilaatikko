import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// Selkeä, Legible without seeing: the mail rows by name, role, state and focus
// alone, as a screen reader or an agent meets them. No class names, places or
// test ids in what these tests look for.
test('the mail rows can be read and used by name, role and keyboard alone',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'rowsWithoutSeeing'),server:{host:'127.0.0.1',port:5603,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const context=await browser.newContext({viewport:{width:1280,height:800}})
    const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message))
    // The mails are minutes old. Just after midnight the oldest were in yesterday's list.
    await page.clock.setFixedTime(new Date(new Date().setHours(12,0,0,0)))
    await page.addInitScript(()=>{
      if(window!==window.top)return
      window.listeners=new Map();window.gone=new Set();window.acts=[];window.refuse=false
      window.emit=(name,data)=>{for(const fn of window.listeners.get(name)||[])fn(data)}
      window.runtime=new Proxy({},{get:(_,key)=>key==='EventsOnMultiple'?(name,fn)=>{const list=window.listeners.get(name)||[];list.push(fn);window.listeners.set(name,list);return()=>window.listeners.set(name,window.listeners.get(name).filter(cb=>cb!==fn))}:()=>Promise.resolve()})
      const date=n=>new Date(Date.now()-n*60000).toISOString(),names=['Boat trip','Library books','Choir practice','Garden plan','Bus tickets','Paint colours','Soup recipe']
      const row=i=>({threadId:'t'+i,accountId:'demo',folderId:'inbox',subject:names[i],snippet:'About '+names[i].toLowerCase(),latestDate:date(i),messageCount:i===2?3:1,unreadCount:i===2||i===4?1:0,isStarred:i===1,hasAttachments:i===2,participants:[{name:'Sender '+i,email:`s${i}@example.test`}],messageIds:['m'+i]})
      const mail=i=>({id:'m'+i,accountId:'demo',folderId:'inbox',threadId:'t'+i,subject:names[i],fromName:'Sender '+i,fromEmail:`s${i}@example.test`,toList:'[]',ccList:'[]',date:date(i),bodyText:`Hello! This is about ${names[i].toLowerCase()}.`,isRead:true,bodyFetched:true})
      const rows=()=>names.map((_,i)=>i).filter(i=>!window.gone.has('m'+i)).map(row)
      const data={GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetWindowDecorationStatus:{effective_mode:'native'},IsReady:true,GetThemeMode:'dark',GetLanguage:'en',GetAccounts:[{id:'demo',name:'Demo',email:'demo@example.test',type:'imap',enabled:true}],GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'},GetFTSIndexStatus:{isComplete:true}}
      const answer=async(key,args)=>{
        if(key==='GetUnifiedFolderConversations')return rows()
        if(key==='GetUnifiedFolderCount')return rows().length
        if(key==='GetConversation'){const i=+args[0].slice(1);await new Promise(done=>setTimeout(done,15));return {threadId:args[0],subject:names[i],messages:window.gone.has('m'+i)?[]:[mail(i)]}}
        if(key==='ResolveMailActionTarget')return args[0].messages.map(m=>m.messageId)
        if(/^Undo/.test(key)){window.undone=(window.undone||0)+1;window.gone.clear();window.emit('undo:completed','');return {operationId:window.last,description:''}}
        if(/^(Archive|Trash)/.test(key)){
          const ids=args.flat(3).filter(id=>/^m\d$/.test(id));window.acts.push(ids.join());await new Promise(done=>setTimeout(done,20))
          if(window.refuse)throw new Error('no')
          for(const id of ids)window.gone.add(id);window.emit('messages:moved',{messageIds:ids,destFolderId:'archive'})
          window.last='op'+ids.join();return {operationId:window.last,movedToTrash:true,atomic:true}
        }
        return key in data?data[key]:/^(Get|List)/.test(key)?[]:null
      }
      const backend=new Proxy({},{get:(_,key)=>(...args)=>answer(key,args)})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:backend}}
    })
    await page.goto('http://127.0.0.1:5603',{waitUntil:'domcontentloaded'})
    const list=page.getByRole('list').filter({has:page.getByRole('button',{name:/Boat trip/})})
    await page.getByText('Boat trip').first().waitFor({timeout:30000});assert.equal(await list.count(),1,'the mails are a list')

    // Each row is one item, with one button that says it all in a sentence.
    assert.equal(await list.getByRole('listitem').count(),7)
    const name=async text=>(await list.getByRole('button',{name:new RegExp('Sender .*'+text)}).getAttribute('aria-label'))
    assert.equal(await name('Boat trip'),'Sender 0: Boat trip. just now.')
    assert.equal(await name('Library books'),'Sender 1: Library books. 1 minute ago. Starred.')
    assert.equal(await name('Choir practice'),'Unread. Sender 2: Choir practice. 2 minutes ago. 3 messages, attachment.')
    // The rest of the item: what can be done, with its state, and the preview.
    const item=list.getByRole('listitem').filter({has:page.getByRole('button',{name:/Library books/})})
    assert.equal(await item.getByRole('button',{name:'Star',exact:true}).getAttribute('aria-pressed'),'true','a name that stays, and a state')
    assert.equal(await item.getByRole('checkbox').getAttribute('aria-checked'),'false')
    assert.match(await item.ariaSnapshot(),/About library books/)
    // Nothing pressable inside something pressable.
    const pressable='button,a[href],input,[role=button],[role=checkbox],[role=link]'
    assert.deepEqual(await list.evaluate((el,pressable)=>[...el.querySelectorAll(pressable)].filter(e=>e.parentElement.closest(pressable)).map(e=>e.outerHTML.slice(0,90)),pressable),[])

    // The arrows take the keyboard's focus along, so the row is read out.
    const focused=()=>page.evaluate(()=>document.activeElement?.getAttribute('aria-label')||document.activeElement?.tagName)
    const until=async pattern=>{for(let i=0;i<9;i++){if(pattern.test(await focused()))return;await page.keyboard.press('ArrowDown');await page.waitForTimeout(40)}assert.fail(`never reached ${pattern}: ${await focused()}`)}
    await until(/^Unread\. Sender 2:/)
    if(process.env.POSTI_ROWS_CAPTURE)await page.screenshot({path:process.env.POSTI_ROWS_CAPTURE})
    // The row's keys still work on it: Space ticks, Enter opens.
    await page.keyboard.press('Space');await list.getByRole('button',{name:/^Selected\. Unread\. Sender 2:/}).waitFor()
    await page.waitForFunction(()=>[...document.querySelectorAll('[role=status]')].some(e=>e.textContent.trim()==='1 selected'))
    await page.keyboard.press('x');await list.getByRole('button',{name:/^Unread\. Sender 2:/}).waitFor()
    assert.equal(await page.locator('[aria-current=true]').filter({hasText:''}).count(),0,'ticking opens nothing')
    await page.keyboard.press('Enter');await page.waitForFunction(()=>document.querySelector('[role=listitem] [aria-current=true]')?.getAttribute('aria-label').includes('Choir practice'))
    assert.match(await focused(),/Sender 2:/,'opening keeps the place in the list')

    // The task: archive the unread mail from Sender 4, which is not the open one: X ticks it first. The next row has the focus.
    await until(/^Unread\. Sender 4:/);await page.keyboard.press('x'); await page.keyboard.press('e')
    await list.getByRole('button',{name:/Sender 4:/}).waitFor({state:'detached'})
    assert.deepEqual(await page.evaluate(()=>window.acts),['m4']);await page.waitForTimeout(150)
    assert.match(await focused(),/^(Unread\. )?Sender [25]:/,'the focus is on a mail, not lost')
    assert.equal(await page.evaluate(()=>document.activeElement.closest('[role=listitem]')?.querySelector('[data-active]')?.dataset.active??document.activeElement.closest('[data-active]')?.dataset.active),'true','the one that is current for the eye')
    // F6 away and back lands on the current row.
    const at=await focused();await page.keyboard.press('F6');assert.notEqual(await focused(),at)
    await page.keyboard.press('Shift+F6');assert.equal(await focused(),at)
    // Undone after its row has left: the place in the list stays, as it does for
    // the eye, and what happened is said.
    const before=await focused();await page.keyboard.press('x'); await page.keyboard.press('e');await page.waitForTimeout(1500);const next=await focused();assert.notEqual(next,before)
    await page.keyboard.press('z');await list.getByRole('button',{name:before,exact:true}).waitFor();await page.waitForTimeout(400);assert.equal(await focused(),next)
    const said=await page.locator('[role=status],[role=alert]').allInnerTexts();assert.ok(said.some(t=>/undone/i.test(t)),`undo is said: ${JSON.stringify(said)}`)
    // The screen reader's voice follows the app's language.
    const lang=()=>page.evaluate(()=>document.documentElement.lang);assert.equal(await lang(),'en')
    await page.evaluate(async()=>(await import('/src/lib/i18n/index.ts')).setLocale('fi'));await list.getByRole('button',{name:/minuuttia sitten/}).first().waitFor();assert.equal(await lang(),'fi')
    await page.evaluate(async()=>(await import('/src/lib/i18n/index.ts')).setLocale('en'));await list.getByRole('button',{name:/minutes ago/}).first().waitFor()
    // The last one gone: the focus is on the list, which says that it is empty.
    for(let i=0;i<12&&await page.getByRole('listitem').getByRole('button',{name:/Sender \d:/}).count();i++){await page.keyboard.press('x'); await page.keyboard.press('e');await page.waitForTimeout(1100)}
    assert.equal(await page.getByRole('button',{name:/Sender \d:/}).count(),0);await page.waitForTimeout(300)
    assert.deepEqual(await page.evaluate(()=>{const e=document.activeElement;return [e===document.body,!!e.getAttribute('aria-label')]}),[false,true],'empty: the focus is on the named list')
    assert.ok((await page.getByRole('status').allInnerTexts()).some(t=>/no (messages|mail)/i.test(t)),'and that it is empty is said')
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
