import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// Ticked mails can be in different accounts. The helper refuses an action that
// names a mail with an account it is not in, and the rows come back. So every
// action of the row menu has to name each mail with its own account.
test('an action on mails ticked in two accounts names each with its own account',{skip:!browserModule,timeout:120000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'twoAccountSelection'),server:{host:'127.0.0.1',port:5611,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.addInitScript(()=>{
      if(window!==window.top)return // not in a message's sandboxed frame
      window.runtime=new Proxy({},{get:(_,key)=>key==='EventsOnMultiple'?()=>()=>{}:()=>Promise.resolve()})
      window.calls=[]
      const owner={m1:'one',m2:'two',m3:'one'},folders=id=>[['inbox','Inbox','inbox'],['work','Projects','folder']].map(([key,name,type])=>({folder:{id:`${id}-${key}`,accountId:id,name,path:name,type,unreadCount:0,totalCount:1},children:[]}))
      const gone=new Set()
      const data={GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetWindowDecorationStatus:{effective_mode:'native'},IsReady:true,GetThemeMode:'dark',GetLanguage:'en',GetMessageListDensity:'standard',GetUnifiedFolderCount:3,
        GetAccounts:['one','two'].map(id=>({id,name:id,email:`${id}@example.test`,type:'imap',enabled:true})),
        GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'}}
      const act=ids=>{for(const id of ids)gone.add(id);return {operationId:`op-${ids}`,movedToTrash:true,movedToSpam:true,atomic:true}}
      const own={
        GetFolderTree:folders,GetFolders:id=>folders(id).map(tree=>tree.folder),
        GetUnifiedFolderConversations:()=>Object.keys(owner).filter(id=>!gone.has(id)).map((id,i)=>({threadId:`t-${id}`,accountId:owner[id],folderId:`${owner[id]}-inbox`,subject:`Subject ${id}`,snippet:'Fixture',latestDate:new Date(Date.UTC(2026,10,20,12-i)).toISOString(),messageCount:1,unreadCount:0,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:[id]})),
        // As in the helper.
        ResolveMailActionTarget:target=>{for(const ref of target.messages)if(owner[ref.messageId]!==ref.accountId)throw new Error(`message "${ref.messageId}" does not belong to account "${ref.accountId}"`);return target.messages.map(ref=>ref.messageId)},
        MoveToFolderWithUndo:act,MoveFromFolderWithUndo:act,ArchiveWithUndo:act,ArchiveFromFolderWithUndo:act,TrashWithUndo:act,MarkAsSpamWithUndo:act,
      }
      window.bringBack=()=>gone.clear()
      const backend=new Proxy({},{get:(_,key)=>async(...args)=>{window.calls.push([key,JSON.parse(JSON.stringify(args))]);return key in own?own[key](...args):key in data?data[key]:/^(Get|List)/.test(key)?[]:null}})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(operation,args)=>backend[operation](...args)}}}
    })
    const rows=page.locator('[data-conversation-row]')
    const start=async()=>{
      await page.goto('http://127.0.0.1:5611',{waitUntil:'domcontentloaded'});await rows.nth(2).waitFor({timeout:30000})
      for(const i of [0,1]){await rows.nth(i).getByRole('checkbox').focus();await page.keyboard.press('Space')}
      assert.equal(await page.locator('[data-conversation-row][data-bulk-checked=true]').count(),2,'two mails are ticked')
      await page.evaluate(()=>{window.calls=[]})
      await rows.nth(1).click({button:'right'})
    }
    const menu=[['Move to folder…',/^Move(To|From)FolderWithUndo$/,true],['Copy to folder…',/^CopyToFolder$/,true],['Archive',/^Archive.*WithUndo$/],['Delete',/^TrashWithUndo$/],['Mark as spam',/^MarkAsSpamWithUndo$/],['Star',/^Star$/],['Mark as unread',/^MarkAsUnread$/]]
    for(const [name,backendCall,picks] of menu){
      await start()
      const item=page.getByRole('menuitem').filter({hasText:new RegExp(`^\\s*${name}`,'i')}).first()
      assert.equal(await item.count(),1,`the menu has "${name}": ${await page.getByRole('menuitem').allInnerTexts()}`)
      await item.click()
      if(picks)await page.locator('[role=dialog] [data-folder-id="two-work"] [role=option]').click()
      await page.waitForFunction(()=>window.calls.some(([key])=>key==='ResolveMailActionTarget'),null,{timeout:5000});await page.waitForTimeout(300)
      const calls=await page.evaluate(()=>window.calls)
      const asked=calls.filter(([key])=>key==='ResolveMailActionTarget').at(-1)[1][0].messages.map(ref=>`${ref.accountId}:${ref.messageId}`).sort()
      assert.deepEqual(asked,['one:m1','two:m2'],`${name}: each mail with its own account`)
      const done=calls.filter(([key])=>backendCall.test(key))
      assert.equal(done.length,1,`${name} reached the backend: ${calls.map(([key])=>key)}`)
      assert.deepEqual([...done[0][1].find(Array.isArray)].sort(),['m1','m2'],name)
    }
    // The move takes both rows away, and they stay away.
    await start();await page.getByRole('menuitem').filter({hasText:/^\s*Move to folder/i}).click()
    await page.locator('[role=dialog] [data-folder-id="two-work"] [role=option]').click();await page.waitForTimeout(1500)
    assert.deepEqual(await rows.evaluateAll(all=>all.map(row=>row.innerText.match(/Subject (m\d)/)?.[1])),['m3'])
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
