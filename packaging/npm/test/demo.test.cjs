// Run with node --test test/demo.test.cjs
const assert = require('node:assert/strict');
const test = require('node:test');
const vm = require('node:vm');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const cp = require('node:child_process');
const { fileURLToPath } = require('node:url');
const { webcrypto } = require('node:crypto');
const { mode } = require('../lib/demo');

const page = fs.readFileSync(path.join(__dirname, '../lib/demo.html'), 'utf8');
const cli = path.join(__dirname, '../bin/garuda.js');
const scratch = t => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'garuda demo test '));
  t.after(() => fs.rmSync(dir, {recursive:true, force:true}));
  return dir;
};

test('keeps native, CI, help, JSON and MCP paths intact', () => {
  for (const flags of [['--json'],['--terminal'],['--help'],['--dir','dir'],['--keep'],['--unknown']])
    assert.equal(mode('garuda',['demo',...flags],true),null);
  assert.throws(() => mode('garuda',['demo','--offline','--json'],true),/terminal flags/);
  assert.equal(mode('garuda-mcp',['demo'],true),null);
  assert.equal(mode('garuda',['demo'],false),null);
  assert.equal(mode('garuda',['other'],true),null);
  assert.deepEqual(mode('garuda',['demo'],true),{offline:false,open:true});
  assert.deepEqual(mode('garuda',['demo','--web'],false),{offline:false,open:false});
  assert.deepEqual(mode('garuda',['demo','--offline','--no-open'],true),{offline:true,open:false});
});

test('offline launcher needs no archive, browser, server or database', t => {
  const tmp=scratch(t);
  const out=cp.execFileSync(process.execPath,[cli,'demo','--offline','--no-open'],{
    env:{...process.env,HOME:tmp,TMPDIR:tmp,TMP:tmp,TEMP:tmp},encoding:'utf8'
  });
  const file=fileURLToPath(out.match(/file:\/\/[^\r\n]+/)[0]);
  assert.equal(path.dirname(path.dirname(file)),tmp);
  assert.equal(fs.readFileSync(file,'utf8'),page.replace('/* local measurements */ null','null'));
  assert.match(out,/sample only/);
});

test('launcher forwards native flags and only embeds measured numbers', {skip:process.platform==='win32'}, t=>{
  const tmp=scratch(t);
  const version='v'+require('../package.json').version;
  const name=require('../lib/run').archiveName();
  if (!name) return t.skip('no release for test host');
  const bin=path.join(tmp,'.garuda','npm',version,name.replace(/\.tar\.gz$/,''),'bin');
  fs.mkdirSync(bin,{recursive:true});
  fs.writeFileSync(path.join(bin,'go'),'#!/bin/sh\nexit 0\n',{mode:0o755});
  fs.writeFileSync(path.join(bin,'garuda'),`#!/usr/bin/env node
const args=process.argv.slice(2);
if(args.includes('--dir')){
  if (args[3]!==require('node:path').join(process.cwd(),'sample')) process.exit(2);
  console.log(process.env.REPORT);
} else console.log(JSON.stringify(args));`, {mode:0o755});
  const run=(args,report)=>cp.execFileSync(process.execPath,[cli,...args],{
    encoding:'utf8',stdio:['ignore','pipe','pipe'],env:{...process.env,HOME:tmp,TMPDIR:tmp,PATH:bin+path.delimiter+process.env.PATH,REPORT:report}
  });
  for(const args of [['demo','--json'],['demo'],['--help'],['demo','--keep']])
    assert.deepEqual(JSON.parse(run(args)),args);
  assert.deepEqual(JSON.parse(run(['demo','--terminal'])),['demo']);
  const report={analysis_ran:true,ast_entities:23,ast_edges:0,analysis_ms:17,note:'EXCLUDED'};
  for(const [data,ok] of [[report,true],[{...report,analysis_ran:false},false],
    [{...report,ast_edges:'EXCLUDED'},false],[{...report,analysis_ms:-1},false],[null,false]]){
    const out=run(['demo','--no-open'],JSON.stringify(data));
    const html=fs.readFileSync(fileURLToPath(out.match(/file:\/\/[^\r\n]+/)[0]),'utf8');
    assert.equal(html.includes('"ast_entities":23'),ok);
    assert.equal(html.includes('EXCLUDED'),false);
  }
});

// Exercise the page's actual script and event handlers with a minimal DOM.
function tour() {
  const elements = {};
  function element(id) {
    return elements[id] ||= {id,dataset:{},focus(){},scrollIntoView(){},
      addEventListener(event,handler){this[event]=handler;}};
  }
  const document=element('document');
  document.getElementById=element;
  const context=vm.createContext({document,crypto:webcrypto,TextEncoder});
  const exec=code=>vm.runInContext(code,context);
  exec(page.split('<script>')[1].split('</script>')[0]);
  return {exec,element,async act(...actions){
    for (const name of actions) {
      await exec('act('+JSON.stringify(name)+')');
      exec('render()');
      assert.doesNotMatch(element('stage').innerHTML,/undefined/);
    }
  }};
}
test('explore, block, repair, detect altered history, restore and resume',async()=>{
  const {exec,act,element}=tour();
  await act('step-5');
  assert.equal(exec('state.page'),0);
  await act('next','approved');
  assert.match(element('stage').innerHTML,/approved route/);
  await act('next','next');
  assert.equal(exec('state.page'),2);
  await act('check','next','next');
  assert.equal(exec('state.page'),3);
  await act('repair','next','next');
  assert.equal(exec('state.page'),4);
  await act('verify','next','save','resume');
  assert.equal(exec('state.resumed'),true);
  const saved=exec('JSON.stringify(state.saved)');
  await act('back','alter','step-5');
  assert.equal(exec('state.page'),4);
  assert.equal(exec('state.saved'),null);
  assert.match(element('stage').innerHTML,/Mismatch detected/);
  await act('alter','next','save');
  assert.equal(exec('JSON.stringify(state.saved)'),saved);
  await act('reset');
  assert.equal(exec('state.reached'),0);
  const other=tour();
  const parsed=JSON.parse(saved);
  for(const bad of [saved.replace('BLOCK','PASS'),saved.replace('duplicate','second'),
    saved.replace(parsed.records.head,'000'),'{']){
    await assert.rejects(async()=>other.exec('verifyCheckpoint(JSON.parse('+JSON.stringify(bad)+'))'));
  }
  await other.exec('verifyCheckpoint(JSON.parse('+JSON.stringify(saved)+'))');
});

test('DOM event routes handle clicks, reset and checkpoint imports',async()=>{
  const {element,exec}=tour();
  async function settle() { while (exec('busy')) await new Promise(resolve=>setImmediate(resolve)); }
  const click=async id=>{
    element('document').click({target:{closest:()=>({id,dataset:{}})}});
    await settle();
  };
  await click('next');
  assert.equal(exec('state.page'),1);
  await click('reset');
  const json=JSON.stringify(await exec('checkpoint()'));
  for(const data of ['bad','x'.repeat(17000),json]){
    element('file').change({target:{files:[{size:data.length,text:async()=>data}]}});
    await settle();
    assert.equal(exec('state.resumed'),data===json);
    assert.equal(!!element('message').textContent,data!==json);
  }
});

test('the evidence digest stays in a text node and never enters the stage markup', async () => {
  const {exec, act, element} = tour();
  await act('next', 'next', 'check', 'next', 'repair', 'next');
  assert.match(element('chain-head').textContent, /^[a-f0-9]{64}$/);
  exec("state.records.head = '<b>plain text</b>'; render()");
  assert.equal(element('chain-head').textContent, '<b>plain text</b>');
  assert.ok(!element('stage').innerHTML.includes('<b>plain text</b>'));
  await act('verify');
  assert.equal(exec('state.verified'), false);
});
