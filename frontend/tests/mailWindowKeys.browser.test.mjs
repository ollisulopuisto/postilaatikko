import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// A mail window has no main window behind it: its own keys have to answer where
// there is no Mac menu. Its list tells a screen reader what it shows.
test('a mail window answers the reply chords, and its list says when it loads and is empty',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'mailWindowKeys'),server:{host:'127.0.0.1',port:5346,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error',plugins:[{name:'mail-window-mount',resolveId:id=>id==='/mail-window-mount.js'?id:null,load:id=>id==='/mail-window-mount.js'?"export { mount } from 'svelte'":null}]})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1100,height:800}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/mail-window-fixture',route=>route.fulfill({contentType:'text/html',body:'<div id="fixture" style="height:100vh"></div>'}))
    await page.goto('http://127.0.0.1:5346/mail-window-fixture')
    await page.evaluate(async()=>{
      window.opened=[];window.rows=null
      window.runtime=new Proxy({},{get:(_,key)=>key==='EventsOnMultiple'?()=>()=>{}:()=>Promise.resolve()})
      const message={id:'m1',accountId:'demo',folderId:'inbox',threadId:'thread1',subject:'Fixture subject',fromName:'Fixture sender',fromEmail:'fixture@example.test',toList:'[]',ccList:'[]',date:new Date().toISOString(),bodyText:'Fixture body',isRead:true,bodyFetched:true}
      const answers={
        GetConversations:()=>new Promise(done=>{window.answer=rows=>done(rows)}),
        GetConversation:()=>({threadId:'thread1',subject:'Fixture subject',messages:[message]}),GetMessage:()=>message,
        GetAccounts:()=>[{id:'demo',name:'Demo',email:'demo@example.test',type:'imap',enabled:true}],
        OpenComposerWindow:(...args)=>{window.opened.push(args)},
      }
      const backend=new Proxy({},{get:(_,key)=>async(...args)=>key in answers?answers[key](...args):/Count/.test(key)?1:/^(Get|List)/.test(key)?[]:null})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:backend}}
      await import('/src/app.css');await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {mount}=await import('/mail-window-mount.js');const {default:Window}=await import('/src/MailWindowApp.svelte')
      window.row={threadId:'thread1',accountId:'demo',folderId:'inbox',subject:'Fixture subject',snippet:'Fixture',latestDate:message.date,messageCount:1,unreadCount:0,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:['m1']}
      mount(Window,{target:document.querySelector('#fixture'),props:{config:{accountId:'demo',folderId:'inbox',folderName:'Inbox',folderType:'inbox'}}})
    })
    const said=()=>page.locator('[data-list-status]').evaluateAll(all=>all.map(el=>[el.getAttribute('role'),el.textContent.trim()]))
    await page.waitForFunction(()=>window.answer,null,{timeout:15000})
    assert.deepEqual(await said(),[['status','Loading...']])
    await page.evaluate(()=>window.answer([]));await page.getByText('No messages').first().waitFor()
    assert.deepEqual(await said(),[['status','No messages in this folder']])
    await page.evaluate(()=>{window.answer=null;window.dispatchEvent(new Event('focus'))});await page.waitForFunction(()=>window.answer,null,{timeout:10000})
    await page.evaluate(()=>window.answer([window.row]))
    const row=page.locator('[data-conversation-row]').first();await row.waitFor()
    assert.deepEqual(await said(),[['status','']],'mail in the list speaks for itself')
    // Without an open message the chords have nothing to answer.
    await page.keyboard.press('Control+r');await page.waitForTimeout(200);assert.deepEqual(await page.evaluate(()=>window.opened),[])
    // In this reading mode a reply opens in a window, so each key can be told apart.
    await page.evaluate(async()=>(await import('/src/lib/stores/uiState.svelte.ts')).setReaderMode('traditional'))
    await row.click();await page.getByText('Fixture body').first().waitFor({timeout:15000})
    for(const [key,mode] of [['Control+r','reply'],['Control+Shift+R','reply-all'],['Control+l','forward'],['Meta+r','reply']]){
      await page.evaluate(()=>{window.opened=[]});await page.keyboard.press(key)
      await page.waitForFunction(()=>window.opened.length,null,{timeout:3000}).catch(()=>{});await page.waitForTimeout(150)
      assert.deepEqual(await page.evaluate(()=>window.opened.map(args=>args.slice(0,3))),[['demo',mode,'m1']],`${key} opens one ${mode}`)
    }
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
