import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// A glance is not reading: mail that is left before the time in the settings has
// passed stays unread, also in the Unread view, where nothing is marked before
// the mail is left. "Manually only" holds there too.
test('mail left before the time in the settings stays unread, in every view',{skip:!browserModule,timeout:120000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'readLimit'),server:{host:'127.0.0.1',port:5615,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    // [setting, view, how long the mail is open, is it read after it is left]
    const failures=(await Promise.allSettled([
      [-60,'All',0,false],[-2,'All',2300,true],[-5,'All',2300,false],[1000,'All',1500,true],
      [-60,'Unread',0,false],[-2,'Unread',2300,true],[5000,'Unread',0,false],[1000,'Unread',1500,true],[0,'Unread',0,true],[-1,'Unread',2300,false],
    ].map(async([delay,view,open,read])=>{
      const name=`setting ${delay}, view ${view}, open for ${open} ms`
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
      },[delay,50,false])
      await page.goto('http://127.0.0.1:5615',{waitUntil:'domcontentloaded'})
      const rows=page.locator('[data-conversation-row]');await rows.nth(2).waitFor({timeout:30000})
      if(view==='Unread'){await page.getByRole('button',{name:/^Unread/}).or(page.getByRole('tab',{name:/^Unread/})).first().click();await page.waitForTimeout(300);await rows.nth(2).waitFor()}
      await rows.nth(0).click();await page.locator('[data-conversation-row][data-open=true]').waitFor();await page.getByRole('heading',{name:'Subject m1'}).first().waitFor()
      await page.waitForTimeout(open)
      const early=view==='All'&&delay>=0
      assert.deepEqual(await page.evaluate(()=>window.read),early?['m1']:[],`${name}: while it is open`)
      await rows.nth(1).click();await page.getByRole('heading',{name:'Subject m2'}).first().waitFor()
      await page.waitForTimeout(100)
      assert.deepEqual(await page.evaluate(()=>window.read.filter(id=>id==='m1')),read?['m1']:[],`${name}: after it was left`)
      assert.deepEqual(errors,[]);await page.close()
    }))).flatMap(result=>result.status==='rejected'?[result.reason.message]:[])
    assert.deepEqual(failures,[])
  }finally{await browser.close();await server.close()}
})
