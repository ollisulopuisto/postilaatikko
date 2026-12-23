import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const source=readFileSync(new URL('../src/lib/utils/emailDarkMode.ts',import.meta.url),'utf8')
const js=ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText
const module={exports:{}};new Function('exports','module',js)(module.exports,module)
const {adaptEmailDarkMode}=module.exports

test('authored dark media rules follow selected app mode, images never filtered',()=>{
  const media={conditionText:'(prefers-color-scheme: dark)',media:{mediaText:''}}
  const doc={querySelectorAll:()=>[{textContent:'@media (prefers-color-scheme: dark){body{color:white}}'}],documentElement:{style:{}},styleSheets:[{cssRules:[media]}]}
  assert.equal(adaptEmailDarkMode(doc),'authored')
  assert.equal(media.media.mediaText,'(min-width: 0px)')
  assert.equal(doc.documentElement.style.filter,undefined)
})

test('fallback changes painted light surfaces and dark text but not image data',()=>{
  const writes=[]
  const node=(tag,color,bg,image='none')=>({tagName:tag,closest:()=>false,style:{setProperty:(...args)=>writes.push([tag,...args])},computed:{color,backgroundColor:bg,backgroundImage:image}})
  const text=node('P','rgb(0, 0, 0)','rgb(255, 255, 255)')
  const link=node('A','rgb(0, 20, 80)','rgba(0, 0, 0, 0)')
  const art=node('DIV','rgb(0, 0, 0)','rgb(255, 255, 255)','url(image)')
  const style={setProperty:()=>{}}
  const doc={querySelectorAll:selector=>selector==='style'?[]:[text,link,art],defaultView:{getComputedStyle:n=>n.computed},documentElement:{style},body:{style}}
  assert.equal(adaptEmailDarkMode(doc),'adapted')
  assert.ok(writes.some(row=>row[0]==='P'&&row[1]==='background-color'))
  assert.ok(writes.some(row=>row[0]==='A'&&row[2]==='#90bcff'))
  assert.ok(writes.filter(row=>row[0]==='DIV').every(row=>row[1]==='color'))
  assert.ok(writes.every(row=>row[1]!=='filter'))
})

test('dark text over a CSS background image or gradient keeps its color',()=>{
  const writes=[]
  const node=(tag,color,bg,image='none',parentElement=null)=>({tagName:tag,parentElement,closest:()=>false,style:{setProperty:(...args)=>writes.push([tag,...args])},computed:{color,backgroundColor:bg,backgroundImage:image}})
  const hero=node('DIV','rgb(0, 0, 0)','rgba(0, 0, 0, 0)','url(hero)')
  const text=node('P','rgb(17, 17, 17)','rgba(0, 0, 0, 0)','none',hero)
  const style={setProperty:()=>{}}
  const doc={querySelectorAll:selector=>selector==='style'?[]:[hero,text],defaultView:{getComputedStyle:n=>n.computed},documentElement:{style},body:{style}}
  assert.equal(adaptEmailDarkMode(doc),'adapted')
  assert.deepEqual(writes.find(row=>row[0]==='P'), ['P','color','rgb(17, 17, 17)','important'])
})

test('authored dark CSS without a painted surface gets the app dark surface',()=>{
  const media={conditionText:'(prefers-color-scheme: dark)',media:{mediaText:''}}
  const writes=[]
  const style=()=>({setProperty:(...args)=>writes.push(args)})
  const doc={
    querySelectorAll:()=>[{textContent:'@media (prefers-color-scheme: dark){.t{color:#e8eaed}}'}],
    documentElement:{style:style()},
    body:{style:style()},
    styleSheets:[{cssRules:[media]}],
    defaultView:{getComputedStyle:()=>({backgroundColor:'rgba(0, 0, 0, 0)'})},
  }
  assert.equal(adaptEmailDarkMode(doc),'authored')
  assert.equal(writes.filter(row=>row[0]==='background-color'&&row[1]==='#20242b').length,2)
})

test('authored dark CSS with a painted surface keeps the sender background',()=>{
  const media={conditionText:'(prefers-color-scheme: dark)',media:{mediaText:''}}
  const writes=[]
  const style=()=>({setProperty:(...args)=>writes.push(args)})
  const doc={
    querySelectorAll:()=>[{textContent:'@media (prefers-color-scheme: dark){body{background:#111;color:#eee}}'}],
    documentElement:{style:style()},
    body:{style:style()},
    styleSheets:[{cssRules:[media]}],
    defaultView:{getComputedStyle:()=>({backgroundColor:'rgb(17, 17, 17)'})},
  }
  assert.equal(adaptEmailDarkMode(doc),'authored')
  assert.equal(writes.length,0)
})

// Owner 2026-12-12: a darkened mail must be the colour of the bubble it sits
// in. Bubbles are tinted per sender, so the surface is passed in rather than
// one fixed grey, which left a visible box inside every bubble.
test('repainted light surfaces and the page take the given surface colour', () => {
  const writes = []
  const node = (tag, color, bg) => ({ tagName: tag, closest: () => false, style: { setProperty: (...args) => writes.push([tag, ...args]) }, computed: { color, backgroundColor: bg, backgroundImage: 'none' } })
  const card = node('TD', 'rgb(0, 0, 0)', 'rgb(250, 250, 250)')
  const root = (tag) => ({ setProperty: (...args) => writes.push([tag, ...args]) })
  const doc = { querySelectorAll: s => s === 'style' ? [] : [card], defaultView: { getComputedStyle: n => n.computed }, documentElement: { style: root('HTML') }, body: { style: root('BODY') } }
  adaptEmailDarkMode(doc, 'rgb(46, 30, 36)')
  for (const tag of ['TD', 'HTML', 'BODY']) {
    assert.ok(writes.some(r => r[0] === tag && r[1] === 'background-color' && r[2] === 'var(--reader-page, rgb(46, 30, 36))'), `${tag} uses the bubble colour`)
  }
  assert.ok(!writes.some(r => r[2] === '#20242b'), 'no fixed grey left')
})

test('a translucent bubble tint is composited over what lies beneath it', () => {
  const { compositeSurface } = module.exports
  assert.equal(compositeSurface(['rgba(255, 0, 0, 0.5)', 'rgb(0, 0, 255)']), 'rgb(128, 0, 128)')
  assert.equal(compositeSurface(['rgba(0, 0, 0, 0)', 'rgb(27, 29, 34)']), 'rgb(27, 29, 34)')
  assert.equal(compositeSurface(['rgba(0, 0, 0, 0)']), null)
  // A color-mix() tint computes to color(srgb …): skipping it gave the mail,
  // and then its bubble, the colour of the pane behind (owner 2026-12-22).
  assert.equal(compositeSurface(['color(srgb 0.2 0.4 0.6)', 'rgb(0, 0, 0)']), 'rgb(51, 102, 153)')
  assert.equal(compositeSurface(['color(srgb 1 0 0 / 0.5)', 'rgb(0, 0, 255)']), 'rgb(128, 0, 128)')
})
