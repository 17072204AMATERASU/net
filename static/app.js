const $ = (id) => document.getElementById(id);
let devices = [];
let toastTimer;

const typeLabels = {
  roteador: 'Roteador',
  switch: 'Switch',
  servidor: 'Servidor',
  impressora: 'Impressora',
  'access point': 'Access point',
  outro: 'Outro'
};
const typeIcons = {
  roteador: '↗',
  switch: '⇄',
  servidor: '▣',
  impressora: '▤',
  'access point': '⌁',
  outro: '◇'
};

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {'Content-Type': 'application/json', ...(options.headers || {})}
  });
  if (response.status === 204) return null;
  const body = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(body.error || `Erro HTTP ${response.status}`);
  return body;
}

function escapeHTML(value) {
  return String(value ?? '').replace(/[&<>\"']/g, character => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;'
  })[character]);
}

function timeLabel(value) {
  if (!value) return 'Ainda não verificado';
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? '—'
    : date.toLocaleString('pt-BR', {dateStyle: 'short', timeStyle: 'medium'});
}

function showToast(message) {
  $('toast').textContent = message;
  $('toast').classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $('toast').classList.remove('show'), 3200);
}

function showNotice(message, type = 'error') {
  $('notice').textContent = message;
  $('notice').className = `notice show ${type}`;
  setTimeout(() => $('notice').classList.remove('show'), 5000);
}

function statusPill(device) {
  const label = device.status === 'online'
    ? 'Online'
    : device.status === 'offline'
      ? 'Offline'
      : 'Aguardando';
  const dotClass = device.status === 'online'
    ? 'green'
    : device.status === 'offline'
      ? 'red'
      : '';
  return `<span class="pill ${escapeHTML(device.status)}"><span class="dot ${dotClass}"></span> ${label}</span>`;
}

function render() {
  const filter = $('search').value.trim().toLocaleLowerCase('pt-BR');
  const filtered = devices.filter(device =>
    ` ${device.name} ${device.host} ${device.type}`
      .toLocaleLowerCase('pt-BR')
      .includes(filter)
  );

  $('total').textContent = devices.length;
  $('online').textContent = devices.filter(device => device.status === 'online').length;
  $('offline').textContent = devices.filter(device => device.status === 'offline').length;
  $('unknown').textContent = devices.filter(device => device.status !== 'online' && device.status !== 'offline').length;

  $('rows').innerHTML = filtered.map(device => `<tr>
    <td><div class="device"><div class="deviceicon">${typeIcons[device.type] || '◇'}</div><div><div class="devname">${escapeHTML(device.name)}</div><div class="muted">${escapeHTML(typeLabels[device.type] || 'Outro')}${device.enabled ? '' : ' · desativado'}</div></div></div></td>
    <td><div class="address-line">${escapeHTML(device.host)}</div><div class="muted">TCP/${device.port}</div></td>
    <td>${statusPill(device)}<div class="muted">${escapeHTML(device.message || '')}</div></td>
    <td>${device.status === 'online' ? `${Number(device.latencyMs) || 0} ms` : '—'}</td>
    <td>${escapeHTML(timeLabel(device.lastChecked))}<div class="muted">A cada ${device.intervalSeconds}s</div></td>
    <td><div class="actions"><button class="button secondary small" data-check="${escapeHTML(device.id)}" title="Verificar agora">↻ Verificar</button><button class="button danger" data-delete="${escapeHTML(device.id)}" title="Excluir dispositivo">Excluir</button></div></td>
  </tr>`).join('');

  $('empty').style.display = filtered.length ? 'none' : 'block';
  if (devices.length && !filtered.length) {
    $('empty').innerHTML = '<strong>Nenhum resultado</strong>Tente outro termo de busca.';
  } else {
    $('empty').innerHTML = '<strong>Nenhum dispositivo cadastrado</strong>Adicione um roteador, switch, servidor ou outro equipamento para começar.';
  }
  $('updatedAt').textContent = 'Atualizado às ' + new Date().toLocaleTimeString('pt-BR');
}

async function refresh(showError = true) {
  try {
    devices = await api('/api/devices');
    render();
  } catch (error) {
    if (showError) showNotice(`Não foi possível carregar os dispositivos: ${error.message}`);
  }
}

function openModal() {
  $('deviceForm').reset();
  $('port').value = '443';
  $('interval').value = '30';
  $('enabled').value = 'true';
  $('modalBack').classList.add('show');
  $('name').focus();
}

function closeModal() {
  $('modalBack').classList.remove('show');
}

$('addBtn').addEventListener('click', openModal);
$('closeModal').addEventListener('click', closeModal);
$('cancelBtn').addEventListener('click', closeModal);
$('modalBack').addEventListener('click', event => {
  if (event.target === $('modalBack')) closeModal();
});
$('refreshBtn').addEventListener('click', () => refresh());
$('search').addEventListener('input', render);

$('deviceForm').addEventListener('submit', async event => {
  event.preventDefault();
  const form = new FormData(event.currentTarget);
  const input = {
    name: form.get('name'),
    host: form.get('host'),
    port: Number(form.get('port')),
    type: form.get('type'),
    intervalSeconds: Number(form.get('intervalSeconds')),
    enabled: form.get('enabled') === 'true'
  };
  try {
    await api('/api/devices', {method: 'POST', body: JSON.stringify(input)});
    closeModal();
    await refresh();
    showToast('Dispositivo cadastrado com sucesso');
  } catch (error) {
    showNotice(error.message);
  }
});

$('rows').addEventListener('click', async event => {
  const check = event.target.closest('[data-check]');
  const remove = event.target.closest('[data-delete]');
  if (check) {
    try {
      await api(`/api/devices/${encodeURIComponent(check.dataset.check)}/check`, {method: 'POST'});
      showToast('Verificação solicitada');
      setTimeout(() => refresh(false), 700);
    } catch (error) {
      showNotice(error.message);
    }
  }
  if (remove) {
    const device = devices.find(item => item.id === remove.dataset.delete);
    if (!device || !confirm(`Excluir o dispositivo "${device.name}"?`)) return;
    try {
      await api(`/api/devices/${encodeURIComponent(device.id)}`, {method: 'DELETE'});
      await refresh();
      showToast('Dispositivo excluído');
    } catch (error) {
      showNotice(error.message);
    }
  }
});

refresh();
setInterval(() => refresh(false), 5000);
