import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const root=fileURLToPath(new URL('..',import.meta.url))
// The history (owner 2027-01-01): what was done to mail, each with its own Undo,
// and what cannot be undone with the reason.
test('the history shows what was done to mail and undoes one of them',{skip:!browserModule,timeout:120000},async()=>{
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'undoHistory'),server:{host:'127.0.0.1',port:5643,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  const shots=process.env.POSTI_HISTORY_SCREENSHOT_DIR
  try{
    const page=await browser.newPage({viewport:{width:1500,height:860},deviceScaleFactor:shots?2:1,timezoneId:'Europe/Helsinki'});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.clock.setFixedTime(new Date('2027-01-02T20:40:00+02:00'))
    await page.addInitScript(language=>{
      if(window!==window.top)return // not in a message's sandboxed frame
      window.runtime=new Proxy({},{get:(_,key)=>key==='EventsOnMultiple'?()=>()=>{}:()=>Promise.resolve()})
      window.undone=[]
      const folders=[{folder:{id:'inbox',accountId:'demo',name:'Inbox',path:'inbox',type:'inbox',unreadCount:1,totalCount:2},children:[]}]
      const op=(operationId,action,createdAt,mail,more={})=>({operationId,action,description:action,createdAt:createdAt+'+02:00',expiresAt:'2027-01-03T18:00:00+02:00',messageCount:1,state:'sent',undoState:'available',undoAvailable:true,blocked:'',destination:'',mails:mail?[{from:mail[0],subject:mail[1]}]:null,...more})
      window.history_=[
        op('o1','archive_read','2027-01-02T20:31:00',['Aino Example','Kokouksen muistio']),
        op('o2','move','2027-01-02T20:12:00',['Verkkokauppa','Tilausvahvistus 1042'],{destination:'Kuitit',messageCount:3}),
        op('o3','mark_read','2027-01-02T19:58:00',['Uutiskirje','Viikon luetuimmat']),
        op('o4','mark_read','2027-01-02T19:57:00',['Taloyhtiö','Lumityöt tammikuussa']),
        op('o5','mark_read','2027-01-02T19:55:00',['Kirjasto','Lainasi erääntyy']),
        op('o6','star','2027-01-02T18:20:00',['Verkkokauppa','Tilausvahvistus 1042'],{undoAvailable:false,blocked:'changed'}),
        op('o7','trash','2027-01-02T09:05:00',['Mainos','Ale alkaa nyt'],{undoState:'undone',undoAvailable:false}),
        op('o8','read_later_add','2027-01-01T22:10:00',['Mikko Example','Ehdotus kevään aikataulusta']),
        op('o9','archive','2027-01-01T16:45:00',['Pankki','Tiliote'],{undoState:'expired',undoAvailable:false}),
        op('o10','move_to_spam','2027-01-01T11:30:00',null,{undoState:'outcome_unknown',undoAvailable:false}),
      ]
      const data={GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetWindowDecorationStatus:{effective_mode:'native'},IsReady:true,GetTermsAccepted:true,GetThemeMode:'dark',GetLanguage:language,GetMessageListDensity:'standard',GetUnifiedFolderCount:1,GetMarkAsReadDelay:-1,GetFolderTree:folders,GetFolders:folders.map(t=>t.folder),
        GetAccounts:[{id:'demo',name:'Demo',email:'demo@example.test',type:'imap',enabled:true}],
        GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'}}
      const own={
        GetUnifiedFolderConversations:()=>['Kevään koulutus','Remontin tarjous','Lounas torstaina'].map((subject,n)=>({threadId:'t'+n,accountId:'demo',folderId:'inbox',subject,snippet:'Hei, tässä luvattu viesti.',latestDate:`2027-01-02T1${n}:00:00Z`,messageCount:1,unreadCount:n?0:1,participants:[{name:'Esimerkki Lähettäjä',email:'fixture@example.test'}],messageIds:['m'+n]})),
        GetUndoHistory:()=>{if(window.failHistory)throw new Error('the service is away');return structuredClone(window.history_)},
        UndoOperation:id=>{window.undone.push(id);Object.assign(window.history_.find(e=>e.operationId===id),{undoState:'undone',undoAvailable:false});if(id==='o2')Object.assign(window.history_.find(e=>e.operationId==='o6'),{blocked:'',undoAvailable:true});return 'move'},
      }
      const backend=new Proxy({},{get:(_,key)=>async(...args)=>key in own?own[key](...args):key in data?data[key]:/^(Get|List)/.test(key)?[]:null})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(operation,args)=>backend[operation](...args)}}}
    },process.env.POSTI_HISTORY_LANGUAGE||'en')
    await page.goto('http://127.0.0.1:5643',{waitUntil:'domcontentloaded'})
    await page.locator('[data-conversation-row]').first().waitFor({timeout:30000})
    const shoot=async name=>{if(shots){await page.waitForTimeout(400);await page.screenshot({path:join(shots,name+'.png')})}}
    await shoot('button')
    await page.locator('[data-history-button]').click()
    const panel=page.getByRole('dialog');const row=id=>panel.locator(`[data-history-entry="${id}"]`)
    await row('o1').waitFor()
    await shoot('history')
    const button=id=>row(id).getByRole('button')

    assert.equal(await panel.locator('h3').count(),2,'two days')
    assert.match(await row('o1').innerText(),/Aino Example · Kokouksen muistio/)
    assert.match(await row('o2').innerText(),/Kuitit/,'where it was moved')
    assert.match(await row('o2').innerText(),/2 /,'how many more mails there were')
    const statuses=await panel.locator('[data-history-entry]').evaluateAll(all=>all.map(e=>[e.dataset.historyEntry,e.dataset.status,!!e.querySelector('button')]))
    assert.deepEqual(statuses,[['o1','undoable',true],['o2','undoable',true],['o6','changed',false],['o7','undone',false],['o8','undoable',true],['o9','expired',false],['o10','unknown',false]],'only what can be undone has a button')

    await panel.locator('button[aria-expanded=false]').click()
    await row('o4').waitFor();assert.equal(await button('o4').count(),1,'one in the middle of a run can be undone alone')
    await shoot('run')

    await button('o2').click()
    await panel.locator('[data-history-entry="o2"][data-status=undone]').waitFor()
    assert.deepEqual(await page.evaluate(()=>window.undone),['o2'],'that one only')
    assert.equal(await row('o6').getAttribute('data-status'),'undoable','the older one on the same mail can be undone now')

    await panel.locator('button[aria-pressed=false]').click()
    await row('o9').waitFor({state:'detached'})
    assert.equal(await panel.locator('[data-history-entry]:not([data-status=undoable])').count(),0,'the filter leaves what can be undone')
    await shoot('undoable')

    await page.keyboard.press('Escape');await panel.waitFor({state:'detached'})
    await page.evaluate(()=>{window.failHistory=true});await page.locator('[data-history-button]').click()
    await panel.locator('.text-destructive').waitFor();assert.equal(await panel.locator('[data-history-entry]').count(),0,'a history that did not load does not show the old one')
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
