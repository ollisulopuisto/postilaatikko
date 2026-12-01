import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync} from 'node:fs'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captureDir=process.env.POSTI_BROWSER_CAPTURE_DIR||'/tmp/posti-list-load-error-captures'
mkdirSync(captureDir,{recursive:true})
// Regression: a folder load that fails (backend error or load timeout) showed
// only the generic "Failed to load messages." — the real cause was swallowed
// by the catch, so a wedged backend was indistinguishable from a bad query.
// Since #392 the banner shows friendly text (no raw internal chain); the
// underlying error goes to the console and the helper log.
test('a failing folder load shows friendly text, not the raw internal error',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({cacheDir:fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/listLoadError`,import.meta.url)),root,plugins:[{name:'list-load-error-fixture',resolveId(id){if(id==='/list-mount.js')return id},load(id){if(id==='/list-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5199,strictPort:true},logLevel:'error'})
  await server.listen()
  const {chromium}=await import(browserModule)
  const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}})
    const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/list-load-error-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture"></div></body></html>'}))
    await page.goto('http://127.0.0.1:5199/list-load-error-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css')
      window.calls=[]
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(target,key)=>target[key]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:(_,name)=>(...args)=>{
        window.calls.push({name,args,at:performance.now()})
        if(name==='GetConversations')return Promise.reject(new Error('local mailbox service unavailable for conversation list: fixture backend wedged'))
        if(name==='GetFTSIndexStatus')return Promise.resolve({complete:true,totalMessages:0,indexedMessages:0})
        if(name==='IsFTSIndexing')return Promise.resolve(false)
        if(/Count/.test(name))return Promise.resolve(0)
        return Promise.resolve([])
      }})}}
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {accountStore}=await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts=['a','b'].map(id=>({account:{id,name:`Account ${id}`,email:`${id}@example.test`,enabled:true,authType:'oauth2',imapHost:'imap.gmail.com'},folders:[],loading:false,syncing:false,error:null,lastSync:null}))
      const {mount}=await import('/list-mount.js')
      const {default:Component}=await import('/tests/fixtures/SearchWorkspace.svelte')
      window.component=mount(Component,{target:document.querySelector('#fixture')})
    })
    // The banner names the underlying failure instead of the generic text.
    const banner=page.locator('p.text-destructive').first()
    await banner.waitFor()
    const bannerText=await banner.textContent()
    // #392: no raw internal error chain in the banner; friendly text instead.
    assert.ok(!bannerText.includes('fixture backend wedged'),`raw backend error leaked into the banner: ${bannerText}`)
    assert.ok(!/internal_error|mailbox service/i.test(bannerText),`raw internal text in the banner: ${bannerText}`)
    assert.ok(bannerText.includes("Couldn't load messages right now"),`expected the friendly text, got: ${bannerText}`)
    // A retry re-issues the load (and surfaces the same detailed error).
    const prior=await page.evaluate(()=>window.calls.filter(c=>c.name==='GetConversations').length)
    await page.getByRole('button',{name:'Try again',exact:true}).click()
    await page.waitForTimeout(500)
    const after=await page.evaluate(()=>window.calls.filter(c=>c.name==='GetConversations').length)
    assert.ok(after>prior,'retry must re-issue the folder load')
    await page.getByText("Couldn't load messages right now",{exact:false}).waitFor()
    await page.screenshot({path:`${captureDir}/list-load-error.png`})
    assert.deepEqual(errors,[],'no unhandled page errors')
  }finally{
    await browser.close()
    await server.close()
  }
})

test('a transient helper internal_error is retried quietly and never shows a banner',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({cacheDir:fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/listTransient`,import.meta.url)),root,plugins:[{name:'list-transient-fixture',resolveId(id){if(id==='/list-transient-mount.js')return id},load(id){if(id==='/list-transient-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5391,strictPort:true},logLevel:'error'})
  await server.listen()
  const {chromium}=await import(browserModule)
  const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}})
    const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/list-transient-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture"></div></body></html>'}))
    await page.goto('http://127.0.0.1:5391/list-transient-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css')
      window.calls=[]
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(target,key)=>target[key]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:(_,name)=>(...args)=>{
        window.calls.push({name,args,at:performance.now()})
        if(name==='GetConversations'){window.convAttempts=(window.convAttempts||0)+1;if(window.convAttempts<=2)return Promise.reject(new Error('failed to list conversations through local mailbox service: api error (internal_error): Failed to load conversations'));return Promise.resolve([])}
        if(name==='GetFTSIndexStatus')return Promise.resolve({complete:true,totalMessages:0,indexedMessages:0})
        if(name==='IsFTSIndexing')return Promise.resolve(false)
        if(/Count/.test(name))return Promise.resolve(0)
        return Promise.resolve([])
      }})}}
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {accountStore}=await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts=['a','b'].map(id=>({account:{id,name:`Account ${id}`,email:`${id}@example.test`,enabled:true,authType:'oauth2',imapHost:'imap.gmail.com'},folders:[],loading:false,syncing:false,error:null,lastSync:null}))
      const {mount}=await import('/list-transient-mount.js')
      const {default:Component}=await import('/tests/fixtures/SearchWorkspace.svelte')
      window.component=mount(Component,{target:document.querySelector('#fixture')})
    })
    // Two internal_error failures, then success: the user must never see a banner.
    await page.waitForFunction(()=>window.convAttempts>=3,null,{timeout:15000})
    await page.waitForTimeout(500)
    assert.equal(await page.locator('p.text-destructive').count(),0,'a transient failure that recovers must not show a banner')
    assert.ok(!(await page.content()).includes('internal_error'),'raw internal_error must never be rendered')
    await page.screenshot({path:`${captureDir}/list-transient-recovered.png`})
    assert.deepEqual(errors,[],'no unhandled page errors')
  }finally{
    await browser.close()
    await server.close()
  }
})
