// Right-click → Lykkää… → the dialog's own Lykkää button snoozes. Synthetic
// conversation; never touches a mailbox.
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
test('snooze opened from the context menu confirms with its Lykkää button and with a preset, and Peruuta closes it',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'snoozeMenu'),plugins:[{name:'snooze-mount',resolveId(id){if(id==='/snooze-mount.js')return id},load(id){if(id==='/snooze-mount.js')return `export {mount, createRawSnippet} from 'svelte'`}}],server:{host:'127.0.0.1',port:5247,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  let browser
  try{
    await server.listen();const{chromium}=await import(browserModule);browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
    const run=async choose=>{
      const page=await browser.newPage({viewport:{width:1000,height:800}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
      await page.route('**/snooze-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5247/snooze-fixture')
      await page.evaluate(async()=>{
        await import('/src/app.css');await import('/src/lib/iconify-offline.ts')
        window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(t,k)=>t[k]||(()=>Promise.resolve())})
        window.snoozed=[]
        window.go={app:{App:new Proxy({},{get:(_,name)=>async(...args)=>{
          if(name==='SnoozeConversationWithUndo'){window.snoozed.push(args);return{changed:true,operationId:'op1'}}
          return []}})}}
        await(await import('/src/lib/i18n/index.ts')).initI18n('fi')
        const{mount,createRawSnippet}=await import('/snooze-mount.js');const Menu=(await import('/src/lib/components/common/MessageContextMenu.svelte')).default
        mount(Menu,{target:document.querySelector('#fixture'),props:{conversationId:'c1',messages:[{accountId:'a',messageId:'m1'}],accountId:'a',currentFolderId:'inbox',folderType:'inbox',isStarred:false,isRead:true,
          children:createRawSnippet(()=>({render:()=>'<div id="row" style="width:400px;height:60px">Lasku 303</div>'}))}})
      })
      await page.locator('#row').click({button:'right'})
      await page.getByRole('menuitem',{name:'Lykkää…'}).click()
      const dialog=page.getByRole('dialog')
      await dialog.waitFor()
      if(choose==='confirm')await dialog.getByRole('button',{name:'Lykkää',exact:true}).click()
      else if(choose==='cancel')await dialog.getByRole('button',{name:'Peruuta'}).click()
      else await dialog.getByRole('button',{name:/Huomenna aamulla/}).click()
      await page.waitForFunction(()=>window.snoozed.length>0||!document.querySelector('[role=dialog]'),null,{timeout:3000}).catch(()=>{})
      const result={snoozed:await page.evaluate(()=>window.snoozed.length),dialogOpen:await page.getByRole('dialog').count()}
      await page.close();assert.deepEqual(errors,[]);return result
    }
    assert.deepEqual(await run('confirm'),{snoozed:1,dialogOpen:0},'Lykkää button snoozes and closes')
    assert.deepEqual(await run('preset'),{snoozed:1,dialogOpen:0},'a preset snoozes and closes')
    assert.deepEqual(await run('cancel'),{snoozed:0,dialogOpen:0},'Peruuta closes without snoozing')
  }finally{await browser?.close();await server.close()}
})
