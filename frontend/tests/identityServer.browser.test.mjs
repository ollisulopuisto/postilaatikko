// Mounts the identity tab with synthetic fixtures; never touches a mailbox.
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captures=process.env.POSTI_IDENTITY_SERVER_CAPTURES
test('identity list shows each address\'s server; the editor saves, tests and clears an own server',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));if(captures)mkdirSync(captures,{recursive:true})
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'identityServer'),plugins:[{name:'identity-mount',resolveId(id){if(id==='/identity-mount.js')return id},load(id){if(id==='/identity-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5244,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  let browser
  try{
    await server.listen();const{chromium}=await import(browserModule);browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
    const page=await browser.newPage({viewport:{width:900,height:1100}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/identity-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture" style="padding:20px;max-width:640px"></div></body></html>'}));await page.goto('http://127.0.0.1:5244/identity-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css');await import('/src/lib/iconify-offline.ts')
      const own={host:'smtp.example.test',port:587,security:'starttls',username:'alias'}
      window.identities=[
        {id:'i1',accountId:'acc',email:'person@gmail.com',name:'Fixture Person',isDefault:true},
        {id:'i2',accountId:'acc',email:'alias@example.test',name:'Fixture Person',isDefault:false,smtp:own},
        {id:'i3',accountId:'acc',email:'other@example.org',name:'Fixture Person',isDefault:false},
      ]
      window.calls=[]
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(t,k)=>t[k]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:(_,name)=>async(...args)=>{
        if(name==='GetIdentities')return structuredClone(window.identities)
        if(name==='UpdateIdentity'||name==='TestSMTPConnection'){window.calls.push([name,JSON.parse(JSON.stringify(args))]);return name==='UpdateIdentity'?window.identities.find(i=>i.id===args[0]):null}
        return []
      }})}}
      await(await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const{mount}=await import('/identity-mount.js');const Component=(await import('/src/lib/components/settings/account/AccountIdentityTab.svelte')).default
      mount(Component,{target:document.querySelector('#fixture'),props:{accountId:'acc',editAccount:{id:'acc',email:'person@gmail.com',name:'Fixture Person',authType:'oauth2',imapHost:'imap.gmail.com',smtpHost:'smtp.gmail.com'}}})
    })
    const lines=page.locator('[data-identity-server-line]');await lines.first().waitFor()
    assert.deepEqual((await lines.allTextContents()).map(t=>t.replace(/\s+/g,' ').trim()),[
      'Tilin palvelin','smtp.example.test:587','Tilin palvelin'],'each address shows where it sends from')
    if(captures)await page.screenshot({path:`${captures}/identity-list.png`,fullPage:true})

    // Give other@example.org its own server, test it, save.
    const row=email=>page.locator('div.group',{hasText:email})
    await row('other@example.org').hover();await row('other@example.org').getByRole('button',{name:'Muokkaa'}).click()
    const dialog=page.getByRole('dialog');await dialog.waitFor()
    // Google took back its plan to end "Send as" for other addresses in 2027.
    assert.equal(await dialog.getByLabel('Oma palvelin').isChecked(),false)
    assert.doesNotMatch(await dialog.locator('[data-identity-server]').innerText(),/2027|Gmail lopettaa/)
    if(captures)await page.screenshot({path:`${captures}/identity-editor-account.png`,fullPage:true})
    await dialog.getByLabel('Oma palvelin').check()
    await dialog.getByLabel('Palvelin',{exact:true}).fill('smtp.example.org')
    await dialog.getByLabel('Käyttäjätunnus').fill('other')
    await dialog.getByLabel('Salasana').fill('fixture-secret')
    await dialog.getByRole('button',{name:'Testaa yhteys'}).click()
    await dialog.locator('[data-smtp-test="ok"]').waitFor()
    if(captures)await page.screenshot({path:`${captures}/identity-editor-own.png`,fullPage:true})
    await dialog.getByRole('button',{name:/Tallenna/}).click()
    await dialog.waitFor({state:'detached'})
    let calls=await page.evaluate(()=>window.calls)
    assert.deepEqual(calls[0],['TestSMTPConnection',['smtp.example.org',587,'starttls','other','fixture-secret','']])
    assert.equal(calls[1][0],'UpdateIdentity');assert.equal(calls[1][1][0],'i3')
    assert.deepEqual(calls[1][1][1].smtp,{host:'smtp.example.org',port:587,security:'starttls',username:'other'})
    assert.equal(calls[1][1][1].smtpPassword,'fixture-secret')

    // Switch alias@example.test back to the account server: the server is cleared, no password sent.
    await page.evaluate(()=>{window.calls=[]})
    await row('alias@example.test').hover();await row('alias@example.test').getByRole('button',{name:'Muokkaa'}).click()
    await dialog.waitFor()
    assert.equal(await dialog.getByLabel('Palvelin',{exact:true}).inputValue(),'smtp.example.test')
    assert.equal(await dialog.getByLabel('Salasana').inputValue(),'','a saved password is never shown')
    await dialog.getByLabel(/Tilin palvelin/).check()
    await dialog.getByRole('button',{name:/Tallenna/}).click()
    await dialog.waitFor({state:'detached'})
    calls=await page.evaluate(()=>window.calls)
    assert.deepEqual(calls.map(c=>c[0]),['UpdateIdentity'])
    assert.equal(calls[0][1][1].smtp.host,'');assert.equal(calls[0][1][1].smtpPassword,undefined)
    assert.deepEqual(errors,[])
  }finally{await browser?.close();await server.close()}
})
