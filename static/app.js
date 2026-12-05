const $ = (id) => document.getElementById(id);
let devices = [];
let toastTimer;
const typeLabels = {roteador:'Roteador',switch:'Switch',servidor:'Servidor',impressora:'Impressora','access point':'Access point',outro:'Outro'};
const typeIcons = {roteador:'↗',switch:'⇄',servidor:'▣',impressora:'▤','access point':'⌁',outro:'◇'};
async function api(path, options={}) {
  const response = await fetch(path, {...options,headers:{'Content-Type':'application/json',...(options.headers||{})}});
  if (response.status === 204) return null;
  const body = await response.json().catch(()=>({}));
  if (!response.ok) throw new Error(body.error || `Erro HTTP  ${response.status}`);
  return body;
}
function escapeHTML(value) { return String(value ?? '').replace(/[&lt;&gt;"']/g, c => ({'&':'&amp;','&lt;':'&lt;','&gt;':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
function timeLabel(value) { if(!value) return 'Ainda não verificado'; const d = new Date(value); return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString('pt-BR',{dateStyle:'short',timeStyle:'medium'}); }
function showToast(message) { $('toast').textContent=message; $('toast').classList.add('show'); clearTimeout(toastTimer); toastTimer=setTimeout(()=>$('toast').classList.remove('show'),3200); }
function showNotice(message, type='error') { $('notice').textContent=message; $('notice').className=`notice show  ${type}`; setTimeout(()=>$('notice').classList.remove('show'),5000); }
function statusPill(d) { const label = d.status==='online'?'Online':d.status==='offline'?'Offline':'Aguardando'; return `&lt;span class="pill  ${escapeHTML(d.status)}"&gt;&lt;span class="dot  ${d.status==='online'?'green':d.status==='offline'?'red':''}"&gt;&lt;/span&gt; ${label}&lt;/span&gt;`; }
function render() {
  const filter = $('search').value.trim().toLocaleLowerCase('pt-BR');
  const filtered = devices.filter(d => ` ${d.name}  ${d.host}  ${d.type}`.toLocaleLowerCase('pt-BR').includes(filter));
  $('total').textContent=devices.length;
  $('online').textContent=devices.filter(d=>d.status==='online').length;
  $('offline').textContent=devices.filter(d=>d.status==='offline').length;
  $('unknown').textContent=devices.filter(d=>d.status!=='online'&&d.status!=='offline').length;
  $('rows').innerHTML=filtered.map(d=>`&lt;tr&gt;
    &lt;td&gt;&lt;div class="device"&gt;&lt;div class="deviceicon"&gt; ${typeIcons[d.type]||'◇'}&lt;/div&gt;&lt;div&gt;&lt;div class="devname"&gt; ${escapeHTML(d.name)}&lt;/div&gt;&lt;div class="muted"&gt; ${escapeHTML(typeLabels[d.type]||'Outro')} ${d.enabled?'':' · desativado'}&lt;/div&gt;&lt;/div&gt;&lt;/div&gt;&lt;/td&gt;
    &lt;td&gt;&lt;div class="address-line"&gt; ${escapeHTML(d.host)}&lt;/div&gt;&lt;div class="muted"&gt;TCP/ ${d.port}&lt;/div&gt;&lt;/td&gt;
    &lt;td&gt; ${statusPill(d)}&lt;div class="muted"&gt; ${escapeHTML(d.message||'')}&lt;/div&gt;&lt;/td&gt;
    &lt;td&gt; ${d.status==='online'?` ${Number(d.latencyMs)||0} ms`:'—'}&lt;/td&gt;
    &lt;td&gt; ${escapeHTML(timeLabel(d.lastChecked))}&lt;div class="muted"&gt;A cada  ${d.intervalSeconds}s&lt;/div&gt;&lt;/td&gt;
    &lt;td&gt;&lt;div class="actions"&gt;&lt;button class="button secondary small" data-check=" ${escapeHTML(d.id)}" title="Verificar agora"&gt;↻ Verificar&lt;/button&gt;&lt;button class="button danger" data-delete=" ${escapeHTML(d.id)}" title="Excluir dispositivo"&gt;Excluir&lt;/button&gt;&lt;/div&gt;&lt;/td&gt;
  &lt;/tr&gt;`).join('');
  $('empty').style.display=filtered.length?'none':'block';
  if(devices.length &amp;&amp; !filtered.length) $('empty').innerHTML='&lt;strong&gt;Nenhum resultado&lt;/strong&gt;Tente outro termo de busca.';
  else $('empty').innerHTML='&lt;strong&gt;Nenhum dispositivo cadastrado&lt;/strong&gt;Adicione um roteador, switch, servidor ou outro equipamento para começar.';
  $('updatedAt').textContent='Atualizado às '+new Date().toLocaleTimeString('pt-BR');
}
async function refresh(showError=true) { try { devices=await api('/api/devices'); render(); } catch(e) { if(showError) showNotice(`Não foi possível carregar os dispositivos:  ${e.message}`); } }
function openModal() { $('deviceForm').reset(); $('port').value='443'; $('interval').value='30'; $('enabled').value='true'; $('modalBack').classList.add('show'); $('name').focus(); }
function closeModal() { $('modalBack').classList.remove('show'); }
$('addBtn').addEventListener('click',openModal); $('closeModal').addEventListener('click',closeModal); $('cancelBtn').addEventListener('click',closeModal);
$('modalBack').addEventListener('click',e=>{if(e.target===$('modalBack'))closeModal();});
$('refreshBtn').addEventListener('click',()=>refresh()); $('search').addEventListener('input',render);
$('deviceForm').addEventListener('submit',async e=>{
  e.preventDefault(); const f=new FormData(e.currentTarget);
  const input={name:f.get('name'),host:f.get('host'),port:Number(f.get('port')),type:f.get('type'),intervalSeconds:Number(f.get('intervalSeconds')),enabled:f.get('enabled')==='true'};
  try { await api('/api/devices',{method:'POST',body:JSON.stringify(input)}); closeModal(); await refresh(); showToast('Dispositivo cadastrado com sucesso'); }
  catch(err) { showNotice(err.message); }
});
$('rows').addEventListener('click',async e=>{
  const check=e.target.closest('[data-check]'); const del=e.target.closest('[data-delete]');
  if(check) { try { await api(`/api/devices/ ${encodeURIComponent(check.dataset.check)}/check`,{method:'POST'}); showToast('Verificação solicitada'); setTimeout(()=>refresh(false),700); } catch(err) { showNotice(err.message); } }
  if(del) { const d=devices.find(x=>x.id===del.dataset.delete); if(!d || !confirm(`Excluir o dispositivo " ${d.name}"?`))return; try { await api(`/api/devices/ ${encodeURIComponent(d.id)}`,{method:'DELETE'}); await refresh(); showToast('Dispositivo excluído'); } catch(err) { showNotice(err.message); } }
});
refresh(); setInterval(()=>refresh(false),5000);
