import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captures=process.env.POSTI_BROWSER_CAPTURE_DIR||'/tmp/posti-settings-captures'
const PANES=['Yleiset','Ulkoasu','Saapuneet','Kirjoittaminen','Ilmoitukset','Yksityisyys','Tilit']

test('Settings: seven panes that save at once, remember their place and can be searched',{skip:!browserModule,timeout:120000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'settingsWindow'),plugins:[{name:'settings-mount',resolveId(id){if(id==='/settings-mount.js')return id},load(id){if(id==='/settings-mount.js')return `export {mount,unmount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5587,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const{chromium}=await import(browserModule)
  const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:process.env.POSTI_CHROMIUM_PATH,headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1100,height:800}});page.setDefaultTimeout(12000)
    const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/settings-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="light"><body style="margin:0"><div id="fixture"></div></body></html>'}))
    await page.goto('http://127.0.0.1:5587/settings-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css');await import('/src/lib/iconify-offline.ts')
      const saved={Language:'fi',ThemeMode:'light',MessageListDensity:'standard',ShowTitleBar:true,ComposerMode:'inline',MailtoMode:'inline',ComposerFormat:'markdown',ReadReceiptResponsePolicy:'ask',MarkAsReadDelay:1000,SpellcheckEnabled:true,SpellcheckLanguages:['fi','en'],StripTrackingParams:true,ShowMessageListCircles:true,ShowViewerCircles:true,StartHidden:false,RunBackground:false,Autostart:false,AlwaysLoadImages:false}
      const account=(id,name,color)=>({account:{id,name,email:`${id}@example.test`,color,enabled:true},folders:[]})
      const answers={
        GetProofreaderStatus:{installed:true,enabled:true,error:'',path:'',appVersion:'1.2.0'},GetWindowDecorationStatus:{effective_mode:'custom'},
        ListExtensions:[{id:'contacts',name:'Contacts',enabled:true,capabilities:[]},{id:'calendar',name:'Calendar',enabled:true,capabilities:[]}],ListEnabledExtensions:['contacts','calendar'],
        ListFilterRules:[],GetSmartNotificationSettings:{enabled:true,rules:[{id:'r',action:'mute',scope:'domain',match:'example.test'}]},
        GetAppInfo:{name:'Postilaatikko',version:'2026.12.25.1',build:'abc',website:'https://example.test'},GetAccounts:[account('tyo','Työ','#2563eb').account,account('koti','Koti','#16a34a').account],
      }
      window.saves=[];window.failSave=''
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(t,k)=>t[k]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:(_,name)=>async(...args)=>{
        if(name in answers)return structuredClone(answers[name])
        if(name.startsWith('Get')&&name.slice(3) in saved)return saved[name.slice(3)]
        if(name.startsWith('Set')&&name.slice(3) in saved){
          if(window.failSave===name.slice(3))throw Error('private detail')
          saved[name.slice(3)]=args[0];window.saves.push([name.slice(3),args[0]]);return
        }
        return /^(List|Get.*s$)/.test(name)?[]:null
      }})}}
      await(await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const{accountStore}=await import('/src/lib/stores/accounts.svelte.ts');accountStore.accounts=[account('tyo','Työ','#2563eb'),account('koti','Koti','#16a34a')]
      const{mount,unmount}=await import('/settings-mount.js');const Component=(await import('/src/lib/components/settings/SettingsDialog.svelte')).default
      let shown;window.show=async()=>{if(shown)await unmount(shown);shown=mount(Component,{target:document.querySelector('#fixture'),props:{open:true}})}
      await window.show()
    })
    const dialog=page.locator('.settings-window'),title=dialog.getByRole('heading').first(),saves=()=>page.evaluate(()=>window.saves.splice(0))
    const is=name=>page.waitForFunction(text=>document.querySelector('.settings-title [role=heading]')?.textContent.trim()===text,name)
    const row=id=>dialog.locator(`[data-setting="${id}"]`)
    await row('language').waitFor({timeout:60000})

    // Seven panes, the pane's name as the title, nothing to save or cancel.
    assert.deepEqual((await dialog.getByRole('tab').allInnerTexts()).map(t=>t.trim()),PANES)
    assert.equal(await title.innerText(),'Yleiset')
    assert.equal(await dialog.getByRole('button',{name:/^(Tallenna|Peruuta)/}).count(),0)

    // ⌘1 to ⌘7, the same top for every pane, and no pane that scrolls.
    let top
    for(const [i,name] of PANES.entries()){
      await page.keyboard.press(`Meta+${i+1}`);await is(name);await page.waitForTimeout(150)
      const box=await dialog.boundingBox();top??=box.y;assert.equal(box.y,top,`${name} does not move the toolbar`)
      assert.ok(box.width>=640&&box.width<=680,`${name}: ${box.width} px wide`)
      const pane=await dialog.locator('.settings-pane').evaluate(e=>[e.scrollHeight,e.clientHeight,e.scrollWidth,e.clientWidth])
      console.log(name,Math.round(box.height),pane.join(' '))
      assert.ok(pane[0]<=pane[1]+1&&pane[2]<=pane[3]+1,`${name} fits without scrolling`);assert.ok(box.height<=600,`${name}: ${box.height} px high`)
      for(const theme of ['light','dark']){
        await page.evaluate(theme=>{document.documentElement.dataset.theme=theme;document.documentElement.classList.toggle('dark',theme==='dark')},theme)
        await dialog.screenshot({path:join(captures,`settings-${i+1}-${theme}.png`)})
      }
      await page.evaluate(()=>{document.documentElement.dataset.theme='light';document.documentElement.classList.remove('dark')})
    }
    assert.deepEqual(await saves(),[],'looking at the panes changes nothing')

    // Arrows move between the panes, and the last one is there next time.
    await page.keyboard.press('Meta+3');await is('Saapuneet')
    await dialog.getByRole('tab',{name:'Saapuneet'}).focus();await page.keyboard.press('ArrowRight');await is('Kirjoittaminen')
    await page.evaluate(()=>window.show());await is('Kirjoittaminen')

    // A change is saved at once, and one that belongs to it with it.
    await row('window').getByText('Erillinen ikkuna').click();await page.waitForFunction(()=>window.saves.length>=2)
    assert.deepEqual(await saves(),[['ComposerMode','detached'],['MailtoMode','detached']])
    await page.keyboard.press('Meta+1');await is('Yleiset')
    await row('startup').getByText('Käynnistä ikkuna piilotettuna').click();await page.waitForFunction(()=>window.saves.length>=2)
    assert.deepEqual(await saves(),[['RunBackground',true],['StartHidden',true]])
    await row('startup').getByText('Pidä käynnissä, kun ikkuna suljetaan').click();await page.waitForFunction(()=>window.saves.length>=2)
    assert.deepEqual((await saves()).sort(),[['RunBackground',false],['StartHidden',false]])

    // A change that cannot be saved goes back.
    await page.evaluate(()=>{window.failSave='MessageListDensity'});await page.keyboard.press('Meta+2');await is('Ulkoasu')
    const density=dialog.locator('#settings-density');await density.selectOption('compact')
    await page.waitForFunction(()=>document.querySelector('#settings-density').value==='standard');assert.deepEqual(await saves(),[])

    // Always loading images needs a yes; a no leaves the box empty.
    await page.keyboard.press('Meta+6');await is('Yksityisyys')
    const images=row('images').getByRole('checkbox');await images.click();await page.getByRole('alertdialog').or(page.getByRole('dialog').last()).getByRole('button',{name:'Peruuta'}).click()
    await page.waitForTimeout(300);assert.equal(await images.isChecked(),false);assert.deepEqual(await saves(),[])

    // Search opens the first pane with a match, marks the rows and steps on.
    const search=dialog.getByRole('searchbox');await search.fill('ympyrät');await is('Ulkoasu')
    assert.deepEqual(await dialog.locator('.settings-row-found').evaluateAll(rows=>rows.map(r=>r.dataset.setting)),['listDetails','conversation'])
    await search.fill('ilmoitus');await is('Ilmoitukset');await search.fill('lähettäjä')
    const first=await title.innerText();await search.press('ArrowDown');assert.notEqual(await title.innerText(),first)
    await search.fill('xyzzy');await dialog.getByText('Yksikään asetus ei vastaa hakua ”xyzzy”.').waitFor()
    await search.press('Escape');assert.equal(await search.inputValue(),'');assert.equal(await dialog.count(),1,'the first Esc clears the search')

    // On a narrow window the labels go above their fields.
    await page.setViewportSize({width:500,height:800});await page.keyboard.press('Meta+1');await is('Yleiset')
    const [label,field]=[await row('language').locator('.settings-label').boundingBox(),await row('language').locator('select').boundingBox()]
    assert.ok(label.y+label.height<=field.y,'label above its field');assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
    await page.screenshot({path:join(captures,'settings-narrow.png')})
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
