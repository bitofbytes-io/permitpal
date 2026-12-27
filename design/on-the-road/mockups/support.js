class DCLogic{constructor(p){this.props=p||{}}setState(o){Object.assign(this.state,o);window.__draw()}forceUpdate(){window.__draw()}}
document.addEventListener('DOMContentLoaded',()=>{const x=document.querySelector('x-dc'),tpl=x.innerHTML,src=document.querySelector('[data-dc-script]').textContent;
const C=(0,eval)('('+src.trim()+')');const c=new C({});c.props={};
const get=(v,p)=>p.trim().split('.').reduce((o,k)=>o==null?undefined:o[k],v);
function sub(node,v){if(node.nodeType===3){node.textContent=node.textContent.replace(/{{(.*?)}}/g,(m,p)=>{const r=get(v,p);if(r===undefined){console.error('HOLE '+p);document.title='HOLE '+p}return r??''});return}
if(node.nodeType!==1)return;const t=node.tagName.toLowerCase();
if(t==='sc-for'){const list=get(v,node.getAttribute('list').replace(/[{}]/g,''))||[];const as=node.getAttribute('as');const f=document.createDocumentFragment();list.forEach((it,i)=>{const cl=node.cloneNode(true);const vv={...v,[as]:it,$index:i};[...cl.childNodes].forEach(k=>{cl.removeChild(k);f.appendChild(k);sub(k,vv)})});node.replaceWith(f);return}
if(t==='sc-if'){const on=get(v,node.getAttribute('value').replace(/[{}]/g,''));if(!on){node.remove();return}const f=document.createDocumentFragment();[...node.childNodes].forEach(k=>{f.appendChild(k);sub(k,v)});node.replaceWith(f);return}
for(const a of [...node.attributes]){if(!a.value.includes('{{'))continue;const whole=a.value.match(/^{{([^}]*)}}$/);if(/^on/i.test(a.name)&&whole){const fn=get(v,whole[1]);node.removeAttribute(a.name);node.addEventListener(a.name.slice(2).toLowerCase(),fn);continue}
if(whole){const r=get(v,whole[1]);if(r===undefined)document.title='HOLE '+whole[1];if(r===false||r==null)node.removeAttribute(a.name);else node.setAttribute(a.name,r===true?'':r);continue}
node.setAttribute(a.name,a.value.replace(/{{(.*?)}}/g,(m,p)=>{const r=get(v,p);if(r===undefined)document.title='HOLE '+p;return r??''}))}
[...node.childNodes].forEach(k=>sub(k,v))}
window.__draw=()=>{x.innerHTML=tpl;const v=c.renderVals();[...x.childNodes].forEach(k=>sub(k,v))};window.__c=c;window.__draw();
const clicks=new URLSearchParams(location.search).get('click');if(clicks)clicks.split(',').forEach(q=>{const [l,n]=q.split('*');for(let i=0;i<(+n||1);i++)document.querySelector('[aria-label="'+l+'"],[data-t="'+l+'"]').click()});
const st=new URLSearchParams(location.search).get('set');if(st)c.setState(JSON.parse(st));
document.fonts.ready.then(()=>{const root=[...x.children].find(e=>e.tagName==='DIV'),R=root.getBoundingClientRect(),bad=[];if(document.title.startsWith('HOLE'))bad.push(document.title);
root.querySelectorAll('*').forEach(e=>{if(e.closest('svg')&&e.tagName!=='svg')return;const r=e.getBoundingClientRect();if(!r.width)return;const own=[...e.childNodes].some(n=>n.nodeType===3&&n.textContent.trim());
if(own&&(e.scrollWidth>e.clientWidth+1&&getComputedStyle(e).display!=='inline'))bad.push('WIDE '+e.textContent.trim().slice(0,40)+' '+e.scrollWidth+'>'+e.clientWidth);
if(own&&!e.closest('[data-scroll]')&&(r.right>R.right+1||r.bottom>R.bottom+1||r.left<R.left-1||r.top<R.top-1))bad.push('OUT '+e.textContent.trim().slice(0,40)+' '+[r.left,r.top,r.right,r.bottom].map(Math.round))});
const pre=document.createElement('pre');pre.id='report';pre.style.display='none';pre.textContent='root '+Math.round(R.width)+'x'+Math.round(R.height)+' scrollH '+root.scrollHeight+'\n'+bad.join('\n');document.body.appendChild(pre)})});