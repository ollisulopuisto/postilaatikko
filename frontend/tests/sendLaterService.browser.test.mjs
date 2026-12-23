import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
for (const viaMailboxService of [true, false]) test(`send later dialog ${viaMailboxService ? 'hides' : 'shows'} the Studio connection (viaMailboxService=${viaMailboxService})`,{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({cacheDir:fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/sendLaterService${viaMailboxService}`,import.meta.url)),root,plugins:[{name:'mount-helper',resolveId(id){if(id==='/rescue-mount.js')return id},load(id){if(id==='/rescue-mount.js')return `export {mount,unmount} from 'svelte'`}}],server:{host:'127.0.0.1',port:0,strictPort:false,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const addr=server.httpServer?.address();const port=typeof addr==='object'&&addr?addr.port:5511;const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:process.env.POSTI_CHROMIUM_PATH,headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:940,height:800}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/rescue-fixture',route=>route.fulfill({contentType:'text/html',body:'<html data-theme="light"><body><div id="fixture"></div></body></html>'}));await page.goto(`http://127.0.0.1:${port}/rescue-fixture`)
    await page.evaluate(async(viaMailboxService)=>{
      await import('/src/app.css');await import('/src/lib/iconify-offline.ts')
      await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const api={getSendLaterSetup:async()=>({config:{accountId:'a',endpoint:'',helperKey:'',helperAccountId:''},clientKey:'',keyAvailable:false,viaMailboxService}),listScheduledMessages:async()=>[]}
      const{mount}=await import('/rescue-mount.js');const Component=(await import('/src/lib/components/composer/SendLaterDialog.svelte')).default
      mount(Component,{target:document.querySelector('#fixture'),props:{open:true,accountId:'a',api,canSchedule:true,sending:false,onSchedule:async()=>{}}})
    },viaMailboxService)
    const dialog=page.getByRole('alertdialog');await dialog.waitFor();await page.waitForTimeout(200)
    assert.equal(await dialog.getByText('Studio connection',{exact:true}).count(),viaMailboxService?0:1)
    assert.equal(await dialog.getByText('Sent by your mailbox service at the chosen time.').count(),viaMailboxService?1:0)
    if(viaMailboxService) assert.equal(await dialog.getByRole('button',{name:'Schedule message',exact:true}).isEnabled(),true)
    await page.evaluate(async()=>{await(await import('/src/lib/i18n/index.ts')).initI18n('fi')});await page.waitForTimeout(100)
    if(viaMailboxService) assert.equal(await dialog.getByText('Postipalvelusi lähettää viestin valittuna ajankohtana.').count(),1)
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})

// #427: a device paired before scheduling existed is told to pair again.
test('send later dialog says when the pairing is too old',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({cacheDir:fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/sendLaterPairing`,import.meta.url)),root,plugins:[{name:'mount-helper',resolveId(id){if(id==='/rescue-mount.js')return id},load(id){if(id==='/rescue-mount.js')return `export {mount,unmount} from 'svelte'`}}],server:{host:'127.0.0.1',port:0,strictPort:false,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const port=server.httpServer.address().port;const{chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:process.env.POSTI_CHROMIUM_PATH,headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:940,height:800}})
    await page.route('**/rescue-fixture',route=>route.fulfill({contentType:'text/html',body:'<html data-theme="light"><body><div id="fixture"></div></body></html>'}));await page.goto(`http://127.0.0.1:${port}/rescue-fixture`)
    await page.evaluate(async()=>{
      await import('/src/app.css');await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const api={getSendLaterSetup:async()=>({config:{accountId:'a',endpoint:'',helperKey:'',helperAccountId:''},clientKey:'',keyAvailable:false,viaMailboxService:false,needsPairing:true}),listScheduledMessages:async()=>[]}
      const{mount}=await import('/rescue-mount.js');const Component=(await import('/src/lib/components/composer/SendLaterDialog.svelte')).default
      mount(Component,{target:document.querySelector('#fixture'),props:{open:true,accountId:'a',api,canSchedule:true,sending:false,onSchedule:async()=>{}}})
    })
    const dialog=page.getByRole('alertdialog');await dialog.waitFor();await page.waitForTimeout(200)
    assert.equal(await dialog.getByText('This device was paired before scheduling was available.').count(),1)
    assert.equal(await dialog.getByText('Studio connection',{exact:true}).count(),0)
    assert.equal(await dialog.getByRole('button',{name:'Schedule message',exact:true}).isEnabled(),false)
  }finally{await browser.close();await server.close()}
})
