import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// While a row says what was done to it, the eyes are on it: the highlight and
// the reader stay with that mail until the row starts to leave. A key or a
// click does not wait for that.
test('the reader stays with the mail acted on until its row leaves, and quick keys do not wait',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'holdWhileLeaving'),server:{host:'127.0.0.1',port:5347,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const context=await browser.newContext({viewport:{width:1280,height:800},...(process.env.POSTI_HOLD_VIDEO?{recordVideo:{dir:process.env.POSTI_HOLD_VIDEO,size:{width:1280,height:800}}}:{})})
    const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.addInitScript(()=>{
      if(window!==window.top)return
      window.listeners=new Map();window.gone=new Set();window.acts=[];window.refuse=false
      window.emit=(name,data)=>{for(const fn of window.listeners.get(name)||[])fn(data)}
      window.runtime=new Proxy({},{get:(_,key)=>key==='EventsOnMultiple'?(name,fn)=>{const list=window.listeners.get(name)||[];list.push(fn);window.listeners.set(name,list);return()=>window.listeners.set(name,window.listeners.get(name).filter(cb=>cb!==fn))}:()=>Promise.resolve()})
      const date=n=>new Date(Date.now()-n*60000).toISOString(),names=['Boat trip','Library books','Choir practice','Garden plan','Bus tickets','Paint colours','Soup recipe']
      const row=i=>({threadId:'t'+i,accountId:'demo',folderId:'inbox',subject:names[i],snippet:'About '+names[i].toLowerCase(),latestDate:date(i),messageCount:1,unreadCount:0,participants:[{name:'Sender '+i,email:`s${i}@example.test`}],messageIds:['m'+i]})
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
      // What the eyes meet at this moment: the lit row and the mail in the reader.
      window.look=()=>({row:[...document.querySelectorAll('[data-conversation-row][data-active=true]')].map(el=>JSON.parse(el.dataset.mailRowKey)[1]).join(),reader:names.findIndex(name=>document.body.innerText.includes(`This is about ${name.toLowerCase()}.`))})
      window.film=ms=>new Promise(done=>{const from=performance.now(),seen=[];const step=()=>{const at=Math.round(performance.now()-from),now=window.look(),key=`${now.row}/${now.reader}`;if(seen.at(-1)?.key!==key)seen.push({key,at});if(at<ms)requestAnimationFrame(step);else done(seen)};step()})
    })
    await page.goto('http://127.0.0.1:5347',{waitUntil:'domcontentloaded'})
    const row=i=>page.locator(`[data-mail-row-key*='"t${i}"']`).first();await row(0).waitFor({timeout:30000})
    const look=()=>page.evaluate(()=>window.look()),settle=async want=>{await page.waitForFunction(want=>{const now=window.look();return now.row===want.row&&now.reader===want.reader},want,{timeout:4000}).catch(()=>{});assert.deepEqual(await look(),want)}
    const acts=()=>page.evaluate(()=>window.acts)
    await row(0).click();await settle({row:'t0',reader:0})
    if(process.env.POSTI_HOLD_VIDEO){await page.waitForTimeout(900);for(let i=0;i<3;i++){await page.keyboard.press('e');await page.waitForTimeout(2200)}await context.close();return}
    // Refused or undone, the mail is still the one being read.
    await page.evaluate(()=>{window.refuse=true});await page.keyboard.press('e');await page.waitForTimeout(1300);assert.deepEqual(await look(),{row:'t0',reader:0},'refused')
    await page.evaluate(()=>{window.refuse=false});await page.keyboard.press('e');await page.waitForTimeout(200);await page.keyboard.press('z')
    await page.waitForTimeout(1300);assert.equal(await page.evaluate(()=>window.undone),1);assert.deepEqual(await look(),{row:'t0',reader:0},'undone')
    await page.evaluate(()=>{window.acts=[]})
    for(const pane of ['list','reader']){
      const from=pane==='list'?0:1
      if(pane==='reader'){await page.keyboard.press('F6');await page.waitForTimeout(100)}
      const film=page.evaluate(()=>window.film(1300));await page.waitForTimeout(30);await page.keyboard.press('e');const seen=await film
      assert.deepEqual(seen.map(s=>s.key),[`t${from}/${from}`,`t${from+1}/${from+1}`],`${pane}: one move, both at once, never an empty reader: ${JSON.stringify(seen)}`)
      assert.ok(seen[1].at>=500&&seen[1].at<900,`${pane}: held until the row leaves, ${seen[1].at} ms`)
    }
    assert.deepEqual(await acts(),['m0','m1'])
    // Three quick presses take three mails.
    for(let i=0;i<3;i++){await page.keyboard.press('e');await page.waitForTimeout(120)}
    await settle({row:'t5',reader:5});assert.deepEqual(await acts(),['m0','m1','m2','m3','m4'])
    // A click elsewhere is followed at once.
    await page.keyboard.press('e');await page.waitForTimeout(120);assert.deepEqual(await look(),{row:'t5',reader:5})
    await row(6).click();await page.waitForTimeout(120);assert.deepEqual(await look(),{row:'t6',reader:6})
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
