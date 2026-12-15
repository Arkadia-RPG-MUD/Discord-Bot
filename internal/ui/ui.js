'use strict';
(() => {
 document.documentElement.classList.add("js");
 let busy=false;
 // Track individual, genuinely edited controls, not every input event.
 const dirty=new Set(), initial=new WeakMap();
 let pointerControl=null;
 const main=()=>document.querySelector('main');
 // A named control (e.g. <input name="action">) shadows form.action.
 // Read real HTML attributes, not DOM properties exposed by form controls.
 const attr=(el,name)=>el?Element.prototype.getAttribute.call(el,name):null;
 const editable=el=>{
  if(!el?.matches('input,textarea,select')||el.disabled||el.readOnly||['hidden','button','submit','reset','image'].includes(el.type))return null;
  const f=el.form;if(!f?.hasAttribute('data-live')||(attr(f,'method')||'get').toLowerCase()!=='post')return null;
  return el;
 };
 const state=el=>el.type==='checkbox'||el.type==='radio'?el.checked:el.multiple&&el.options?JSON.stringify([...el.options].map(x=>x.selected)):el.value;
 const remember=el=>{if(el&&!initial.has(el))initial.set(el,state(el));};
 const rememberForms=root=>root.querySelectorAll('form[data-live] input,form[data-live] textarea,form[data-live] select').forEach(el=>remember(editable(el)));
 rememberForms(document);
 // Autofill/password managers may emit trusted input events on other forms.
 // Only controls the user focuses or points at can become dirty.
 document.addEventListener('focusin',e=>{if(e.isTrusted){const el=editable(e.target);if(pointerControl!==el)pointerControl=null;remember(el);}});
 document.addEventListener('pointerdown',e=>{if(e.isTrusted){pointerControl=editable(e.target)||editable(e.target.closest('label')?.control);remember(pointerControl);}});
 const markDirty=e=>{
  const el=editable(e.target);if(!e.isTrusted||!el||(document.activeElement!==el&&pointerControl!==el))return;
  // All rendered controls have a baseline; dynamically added controls get one
  // on focus/pointerdown. An untouched autofilled control is never marked.
  if(!initial.has(el))remember(el);
  if(el.type==='radio'){
   for(const c of el.form.elements){if(c.type==='radio'&&c.name===el.name){if(initial.has(c)&&state(c)!==initial.get(c))dirty.add(c);else dirty.delete(c);}}
  }else if(state(el)!==initial.get(el))dirty.add(el);else dirty.delete(el);
 };
 const otherDirty=f=>[...dirty].some(el=>el.isConnected&&editable(el)&&el.form!==f&&state(el)!==initial.get(el));
 const clearForm=f=>{for(const el of f.elements){dirty.delete(el);initial.delete(el);remember(editable(el));}};
 const msg=(form,text)=>{let n=form.querySelector('.form-error');if(!n){n=document.createElement('p');n.className='form-error';n.setAttribute('role','alert');form.append(n);}n.textContent=text;n.tabIndex=-1;n.focus();};
 const applyFilter=el=>{const target=document.getElementById(el.dataset.filter);if(!target)return;const q=el.value.trim().toLocaleLowerCase('pl');const kind=[...document.querySelectorAll('[data-kind-filter]')].find(x=>x.dataset.kindFilter===el.dataset.filter)?.value||'';let count=0;target.querySelectorAll('.data-row').forEach(row=>{const match=(row.dataset.search||row.textContent).toLocaleLowerCase('pl').includes(q)&&(!kind||row.dataset.kind===kind);row.hidden=!match;const next=row.nextElementSibling;if(next?.classList.contains('editor-row'))next.hidden=!match;if(match)count++;});const n=document.querySelector('[data-count="'+el.dataset.filter+'"]');if(n)n.textContent=count;};
 document.addEventListener('input',e=>{if(e.target.matches('[data-filter]'))applyFilter(e.target);markDirty(e);});
 document.addEventListener('change',e=>{markDirty(e);if(e.target.matches('[data-kind-filter]')){const input=[...document.querySelectorAll('[data-filter]')].find(x=>x.dataset.filter===e.target.dataset.kindFilter);if(input)applyFilter(input);}});
 document.addEventListener('click',async e=>{
  const b=e.target.closest('[data-open]');if(b){const d=document.getElementById(b.dataset.open);if(d){e.preventDefault();d.open=true;d.scrollIntoView({block:'nearest'});d.querySelector('input:not([type=hidden]),textarea,select')?.focus({preventScroll:true});}return;}
  const c=e.target.closest('[data-cancel]');if(c){const f=c.closest('form');if(f)HTMLFormElement.prototype.reset.call(f);if(f){clearForm(f);f.querySelector('.form-error')?.remove();}const d=c.closest('details');if(d)d.open=false;return;}
  const copy=e.target.closest('.copy-token');if(copy){const box=copy.closest('.secret'),code=box.querySelector('code'),status=box.querySelector('.copy-status');try{await navigator.clipboard.writeText(code.textContent);status.textContent=' Skopiowano';}catch{const r=document.createRange();r.selectNodeContents(code);const sel=window.getSelection();sel.removeAllRanges();sel.addRange(r);status.textContent=' Zaznaczono – naciśnij Ctrl+C.';}}
 });
 document.addEventListener('submit',async e=>{
  const f=e.target;const btn=e.submitter;
  if(!(f instanceof HTMLFormElement)||(attr(btn,'formmethod')??attr(f,'method')??'get').toLowerCase()!=='post')return;
  if(f.dataset.confirm&&!confirm(f.dataset.confirm)){e.preventDefault();return;}
  if(!f.hasAttribute('data-live'))return;
  e.preventDefault();if(busy)return;
  if(otherDirty(f)&&!confirm('Inne formularze mają niezapisane zmiany. Kontynuować i je odrzucić?'))return;
  let url;
  try{url=new URL((attr(btn,'formaction')??attr(f,'action'))||location.href,document.baseURI||location.href);}
  catch{msg(f,'Nieprawidłowy adres formularza.');return;}
  if(url.origin!==location.origin){msg(f,'Nieprawidłowy adres formularza.');return;}
  const body=new URLSearchParams(new FormData(f));const old=btn?.textContent;
  busy=true;if(btn){btn.disabled=true;btn.textContent='Zapisywanie…';}f.querySelector('.form-error')?.remove();
  try{
   const response=await fetch(url,{method:'POST',body,credentials:'same-origin',headers:{'X-Arkadia-Live':'1'},cache:'no-store'});
   const text=await response.text();const doc=new DOMParser().parseFromString(text,'text/html');
   if(!response.ok||doc.querySelector('main > .error')){msg(f,doc.querySelector('main > .error')?.textContent||doc.body.textContent.trim().slice(0,500)||'Błąd HTTP '+response.status);return;}
   if(new URL(response.url).pathname==='/login'){location.assign('/login');return;}
   const next=doc.querySelector('main');if(!next)throw Error('Nieoczekiwana odpowiedź serwera');
   const filters=[...document.querySelectorAll('[data-filter]')].map(x=>[x.dataset.filter,x.value]);
   const kinds=[...document.querySelectorAll('[data-kind-filter]')].map(x=>[x.dataset.kindFilter,x.value]);
   const opened=[...document.querySelectorAll('details[open][data-key]')].filter(x=>x!==f.closest('details')).map(x=>x.dataset.key);
   const pos=window.scrollY;const target=document.importNode(next,true);main().replaceWith(target);dirty.clear();pointerControl=null;rememberForms(target);
   if(response.redirected)history.replaceState(null,'',response.url);
   document.title=doc.title||document.title;
   target.querySelectorAll('details[data-key]').forEach(x=>{if(opened.includes(x.dataset.key))x.open=true;});
   for(const [key,val] of kinds){const x=[...target.querySelectorAll('[data-kind-filter]')].find(x=>x.dataset.kindFilter===key);if(x)x.value=val;}
   for(const [key,val] of filters){const x=[...target.querySelectorAll('[data-filter]')].find(x=>x.dataset.filter===key);if(x){x.value=val;applyFilter(x);}}
   const notice=target.querySelector('[data-notice]');const serverNotice=target.querySelector('.notice[role=status]:not([data-notice])');if(notice){notice.textContent=serverNotice?.textContent.trim()||'Zapisano zmiany.';serverNotice?.remove();}
   if(target.querySelector('.secret'))target.querySelector('.secret').scrollIntoView({block:'center'});else window.scrollTo(0,pos);
  }catch{msg(f,'Nie udało się potwierdzić zapisu. Sprawdź połączenie i odśwież dane przed ponowieniem.');}
  finally{busy=false;if(btn?.isConnected){btn.disabled=false;btn.textContent=old;}}
 });
})();
