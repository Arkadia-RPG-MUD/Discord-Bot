// Run with Node.js 18+: node internal/ui/ui_test.cjs
// Reproduce form named-property shadowing (HTMLInputElement name="action")
// without external dependencies or a running server.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const source = fs.readFileSync(process.env.UI_TEST_SCRIPT || path.join(__dirname, 'ui.js'), 'utf8');

class Element {
  constructor(attrs = {}) { this.attrs = attrs; this.textContent = ''; this.isConnected = true; }
  getAttribute(k) { return Object.hasOwn(this.attrs, k) ? this.attrs[k] : null; }
  hasAttribute(k) { return Object.hasOwn(this.attrs, k); }
  setAttribute(k,v) { this.attrs[k] = v; }
  focus() { this.focused = true; }
  remove() { this.isConnected = false; }
}
class HTMLFormElement extends Element {
  constructor(attrs, fields, shadowMethod) {
    super(attrs); this.fields = fields; this.dataset = {}; this.error = null; this.elements=[];
    // Browser named-property access overrides the DOM's form.action getter.
    this.action = {toString: () => '[object HTMLInputElement]'};
    this.method = shadowMethod ? {toString: () => '[object HTMLInputElement]'} : attrs.method;
  }
  querySelector(sel) { return sel === '.form-error' && this.error?.isConnected ? this.error : null; }
  append(node) { this.error = node; }
  closest() { return null; }
  reset() { for(const el of this.elements){el.value=el.defaultValue;el.checked=el.defaultChecked;} }
}

class Control extends Element {
  constructor(form,type,value,checked=false) {
    super();this.form=form;this.type=type;this.value=this.defaultValue=value;this.checked=this.defaultChecked=checked;
    this.name=type;this.dataset={};form.elements.push(this);
  }
  matches(sel){return sel==='input,textarea,select';}
  closest(sel){return sel.startsWith('form')?this.form:null;}
}

async function run({pathname, action = null, submitAction = null, method = 'post', confirm = true, requiresConfirm = false, responseOK = true, expected, command='create', shadowMethod=false, editScenario=null, expectedPrompts=0}) {
  const href = 'https://example.test' + pathname;
  const calls = [], handlers = {}, notice = new Element(), prompts=[];
  const fields = [['action',command],['csrf','test-csrf'],['name','regression-user']];
  const attrs = {method,'data-live':''};
  if(action!==null) attrs.action=action;
  const form=new HTMLFormElement(attrs,fields,shadowMethod);
  if(requiresConfirm)form.dataset.confirm='Confirm';
  const other=new HTMLFormElement({method:'post','data-live':''},[]);
  const current=new Control(form,'text','');
  const text=new Control(other,'text','original'),password=new Control(other,'password',''),checkbox=new Control(other,'checkbox','on',false);
  const controls=[current,text,password,checkbox];
  const next = {querySelectorAll: () => [], querySelector: s => s === '[data-notice]' ? notice : null};
  let replaced = false;
  const document = {
    baseURI:href, title:'Test', documentElement:{classList:{add(){}}},
    addEventListener:(name,fn)=>{handlers[name]=fn;},
    activeElement:null,querySelectorAll:s=>s.startsWith('form[data-live]')?controls:[], querySelector:s=>s==='main'?{replaceWith(n){assert.equal(n,next);replaced=true;}}:null,
    createElement:()=>new Element(), importNode: n=>n
  };
  const context = {
    Element, HTMLFormElement, URL, URLSearchParams,
    FormData: class { constructor(f){return f.fields;} }, document,
    location:{href, origin:'https://example.test', assign(){}},
    window:{scrollY:0,scrollTo(){}}, history:{replaceState(){}},
    confirm:message=>{prompts.push(message);return confirm;},
    DOMParser: class { parseFromString(){return {title:'Test',body:{textContent:'Walidacja'},querySelector:s=>s==='main'?next:null};} },
    fetch: async (url, opts)=>{calls.push({url:String(url),opts});return {ok:responseOK,status:responseOK?200:400,url:String(url),redirected:false,text:async()=>'<main>test</main>'};}
  };
  vm.runInNewContext(source,context);
  const change=(el,value,{focus=true,trusted=true,event='input'}={})=>{
    document.activeElement=focus?el:current;
    if(focus)handlers.focusin?.({target:el,isTrusted:trusted});
    if(el.type==='checkbox')el.checked=value;else el.value=value;
    handlers[event]({target:el,isTrusted:trusted});
  };
  if(editScenario==='autofill')change(password,'autofill-secret',{focus:false});
  if(editScenario==='synthetic')change(text,'changed',{trusted:false});
  if(editScenario==='unchanged')change(text,'original');
  if(editScenario==='same-form')change(current,'new account');
  if(editScenario==='other-form')change(text,'changed');
  if(editScenario==='reverted'){change(text,'changed');change(text,'original');}
  if(editScenario==='checkbox')change(checkbox,true,{event:'change'});
  if(editScenario==='cancel'){
    change(text,'changed');
    const cancel=new Element();cancel.closest=sel=>sel==='[data-cancel]'?cancel:sel==='form'?other:null;
    await handlers.click({target:cancel});
  }
  const button = new Element(submitAction===null?{}:{formaction:submitAction});button.textContent='Zapisz';
  let prevented=false;
  await handlers.submit({target:form,submitter:button,preventDefault(){prevented=true;}});
  assert.equal(prompts.length,expectedPrompts);
  if(expected===null){assert.equal(calls.length,0);return {prevented,form};}
  assert.equal(prevented,true);
  assert.equal(calls.length,1);
  assert.equal(calls[0].url,expected);
  assert.equal(calls[0].opts.method,'POST');
  assert.equal(calls[0].opts.credentials,'same-origin');
  assert.equal(calls[0].opts.body.get('action'),command);
  assert.equal(calls[0].opts.body.get('csrf'),'test-csrf');
  assert.equal(button.disabled,false);
  assert.equal(button.textContent,'Zapisz');
  assert.equal(replaced,responseOK);
  if(responseOK) assert.equal(notice.textContent,'Zapisano zmiany.');
  else assert.equal(form.error.textContent,'Walidacja');
  return {prevented,form};
}

(async()=>{
  // Admin create, existing account edit, API token, Discord config, timer, mob.
  for(const [pathname,command] of [['/admin','create'],['/admin','access'],['/account','token'],['/admin/discord','save'],['/timer?view=keys','edit'],['/admin/mobs','rule']]){
    await run({pathname,command,expected:'https://example.test'+pathname});
  }
  await run({pathname:'/timer',action:'/timer?view=keys',expected:'https://example.test/timer?view=keys'});
  await run({pathname:'/admin',action:'',expected:'https://example.test/admin'});
  await run({pathname:'/admin',shadowMethod:true,expected:'https://example.test/admin'});
  await run({pathname:'/timer',action:'/timer',submitAction:'/timer?view=keys',expected:'https://example.test/timer?view=keys'});
  await run({pathname:'/admin',expected:'https://example.test/admin',responseOK:false});
  const unsafe=await run({pathname:'/admin',action:'https://other.example.test/admin',expected:null});
  assert.equal(unsafe.prevented,true);assert.match(unsafe.form.error.textContent,/adres/);
  const cancelled=await run({pathname:'/admin',requiresConfirm:true,confirm:false,expected:null,expectedPrompts:1});
  assert.equal(cancelled.prevented,true);
  const get=await run({pathname:'/admin',method:'get',expected:null});assert.equal(get.prevented,false);
  for(const editScenario of ['autofill','synthetic','unchanged','same-form','reverted','cancel']){
    await run({pathname:'/admin',editScenario,expected:'https://example.test/admin',expectedPrompts:0});
  }
  for(const editScenario of ['other-form','checkbox']){
    await run({pathname:'/admin',editScenario,confirm:false,expected:null,expectedPrompts:1});
    await run({pathname:'/admin',editScenario,expected:'https://example.test/admin',expectedPrompts:1});
  }
  console.log('WWW: named action/method, create/edit, explicit/implicit URLs, CSRF, error/success, confirmation, same-origin, actual edits vs autofill/revert/cancel PASS');
})().catch(err=>{console.error(err);process.exitCode=1;});
