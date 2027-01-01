import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// Moving is not reading: unread mail that is ticked and moved stays unread, also
// the one that is open, whenever the settings mark open mail as read.
test('unread mail stays unread when it is moved, also the open one',{skip:!browserModule,timeout:120000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'unreadStaysOnMove'),server:{host:'127.0.0.1',port:5614,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    // [when to mark as read, how long the move takes, does the backend tell of it before it answers, dragged to the folder]
    await Promise.all([[-2,2500,true],[-2,50,false],[-1,50,true],[8000,9000,true],[8000,9000,true,true],[-2,2500,true,true]].map(async([delay,slow,tells,drag])=>{
      const name=`mark as read ${delay}, move takes ${slow} ms, ${tells?'told':'not told'}${drag?', dragged':''}`
      const page=await browser.newPage({viewport:{width:1280,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
      await page.addInitScript(([delay,slow,tells])=>{
        if(window!==window.top)return // not in a message's sandboxed frame
        window.listeners=new Map()
        window.runtime=new Proxy({},{get:(_,key)=>key==='EventsOnMultiple'?(name,fn)=>{window.listeners.set(name,[...(window.listeners.get(name)||[]),fn]);return()=>{}}:()=>Promise.resolve()})
        window.read=[];window.moved=[]
        const ids=['m1','m2','m3'],folders=[['inbox','Inbox','inbox'],['work','Projects','folder']].map(([id,name,type])=>({folder:{id,accountId:'demo',name,path:name,type,unreadCount:0,totalCount:1},children:[]}))
        const data={GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetWindowDecorationStatus:{effective_mode:'native'},IsReady:true,GetThemeMode:'dark',GetLanguage:'en',GetMessageListDensity:'standard',GetUnifiedFolderCount:3,GetMarkAsReadDelay:delay,GetFolderTree:folders,GetFolders:folders.map(t=>t.folder),
          GetAccounts:[{id:'demo',name:'Demo',email:'demo@example.test',type:'imap',enabled:true}],
          GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'}}
        const date=id=>new Date(Date.UTC(2026,10,20,12-ids.indexOf(id))).toISOString()
        const move=async ids=>{window.readBefore=window.read.length;await new Promise(done=>setTimeout(done,slow));window.moved.push(...ids);if(tells)for(const fn of window.listeners.get('messages:moved')||[])fn({messageIds:ids,destFolderId:'work'});return {operationId:'op'}}
        const own={
          GetUnifiedFolderConversations:()=>ids.filter(id=>!window.moved.includes(id)).map(id=>({threadId:`t-${id}`,accountId:'demo',folderId:'inbox',subject:`Subject ${id}`,snippet:'Fixture',latestDate:date(id),messageCount:1,unreadCount:1,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:[id]})),
          GetConversation:(...args)=>{const thread=args.find(a=>/^t-/.test(a)),id=thread.slice(2);return {threadId:thread,subject:`Subject ${id}`,messages:[{id,accountId:'demo',folderId:'inbox',threadId:thread,subject:`Subject ${id}`,fromName:'Fixture sender',fromEmail:'fixture@example.test',toList:'[]',ccList:'[]',date:date(id),bodyHtml:'<p>Body</p>',bodyText:'Body',isRead:false,bodyFetched:true}]}},
          ResolveMailActionTarget:target=>target.messages.map(ref=>ref.messageId),
          MarkAsRead:ids=>{window.read.push(...ids)},MoveToFolderWithUndo:move,MoveFromFolderWithUndo:move,
        }
        const backend=new Proxy({},{get:(_,key)=>async(...args)=>key in own?own[key](...args):key in data?data[key]:/^(Get|List)/.test(key)?[]:null})
        window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(operation,args)=>backend[operation](...args)}}}
      },[delay,slow,tells])
      await page.goto('http://127.0.0.1:5614',{waitUntil:'domcontentloaded'})
      const rows=page.locator('[data-conversation-row]');await rows.nth(2).waitFor({timeout:30000})
      await rows.nth(0).click();await page.locator('[data-conversation-row][data-open=true]').waitFor();await page.getByRole('heading',{name:'Subject m1'}).first().waitFor()
      if(delay===-2)await page.waitForTimeout(2200) // open long enough to count as read when it is left
      for(const i of [0,1]){await rows.nth(i).getByRole('checkbox').focus();await page.keyboard.press('Space')}
      assert.equal(await page.locator('[data-conversation-row][data-bulk-checked=true]').count(),2)
      if(drag){
        // The folders can cover the list, so the events of a drag are made here.
        const dragged=await rows.nth(1).evaluateHandle(row=>{const dataTransfer=new DataTransfer();row.dispatchEvent(new DragEvent('dragstart',{bubbles:true,dataTransfer}));return dataTransfer})
        const folder=page.locator('[data-sidebar-item=folder][data-folder-id="work"]')
        if(!await folder.count())await page.evaluate(()=>{const mac=/Mac/.test(navigator.platform);window.dispatchEvent(new KeyboardEvent('keydown',{key:'§',ctrlKey:!mac,metaKey:mac,bubbles:true,cancelable:true}))})
        await folder.waitFor({state:'attached',timeout:5000})
        await folder.evaluate((folder,dataTransfer)=>folder.dispatchEvent(new DragEvent('drop',{bubbles:true,cancelable:true,dataTransfer})),dragged)
      }else{
        await rows.nth(1).click({button:'right'});await page.getByRole('menuitem').filter({hasText:/^\s*Move to folder/i}).click()
        await page.locator('[role=dialog] [data-folder-id="work"] [role=option]').click()
      }
      await page.waitForFunction(()=>window.moved.length===2,null,{timeout:15000});await page.waitForTimeout(1500)
      assert.equal(await page.evaluate(()=>window.readBefore),0,`${name}: still unread when the move began`)
      assert.deepEqual(await page.evaluate(()=>window.read.filter(id=>window.moved.includes(id))),[],`${name}: moved mail was marked as read`)
      assert.deepEqual(errors,[]);await page.close()
    }))
  }finally{await browser.close();await server.close()}
})
