// A settings row with long help text must not squeeze its switch (owner
// 2026-12-16: "Poista seurantaparametrit linkeistä" drew a narrower toggle).
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {realpathSync} from 'node:fs'
import {fileURLToPath} from 'node:url'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
test('switch keeps its size beside long text',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,plugins:[{name:'mount',resolveId:id=>id==='/switch-mount.js'?id:null,load:id=>id==='/switch-mount.js'?`export {mount} from 'svelte'`:null}],server:{host:'127.0.0.1',port:5243,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen()
  const {chromium}=await import(browserModule)
  const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:900,height:400}})
    await page.route('**/switch-fixture',r=>r.fulfill({contentType:'text/html',body:'<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="short" style="width:600px"></div><div id="long" style="width:600px"></div></body></html>'}))
    await page.goto('http://127.0.0.1:5243/switch-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css')
      const {mount}=await import('/switch-mount.js');const Switch=(await import('/src/lib/components/ui/switch/Switch.svelte')).default
      for(const [id,text] of [['short','Short'],['long','A very long help text '.repeat(12)]]){
        const host=document.getElementById(id);host.className='flex items-center justify-between'
        const label=document.createElement('div');label.textContent=text;host.append(label)
        const slot=document.createElement('span');host.append(slot);mount(Switch,{target:host,anchor:slot,props:{checked:true}})
      }
    })
    const widths=await page.locator('button[role="switch"]').evaluateAll(nodes=>nodes.map(n=>Math.round(n.getBoundingClientRect().width)))
    assert.equal(widths.length,2)
    assert.equal(widths[1],widths[0],`switch widths ${widths}`)
  }finally{await browser.close();await server.close()}
})
