// ═══ WAW Router Dashboard JS ═══

// ── Sidebar toggle (mobile) ──────────────────────────────
function toggleSidebar() {
    document.getElementById('sidebar').classList.toggle('show');
    document.getElementById('sidebarOverlay').classList.toggle('show');
}

function closeSidebar() {
    document.getElementById('sidebar').classList.remove('show');
    document.getElementById('sidebarOverlay').classList.remove('show');
}

// ── Password eye toggle ─────────────────────────────────
function togglePw(inputId, btn) {
    const inp = document.getElementById(inputId);
    const icon = btn.querySelector('i');
    if (inp.type === 'password') {
        inp.type = 'text';
        icon.className = 'bi bi-eye-slash';
    } else {
        inp.type = 'password';
        icon.className = 'bi bi-eye';
    }
}

// ── Toast ────────────────────────────────────────────────
function toast(msg, icon) {
    const t = document.getElementById('toast');
    document.getElementById('toastMsg').textContent = msg;
    document.getElementById('toastIcon').innerHTML = icon || '<i class="bi bi-check-circle text-success"></i>';
    t.style.display = 'block';
    setTimeout(() => t.style.display = 'none', 3000);
}

function copyText(id, btn) {
    const txt = document.getElementById(id).textContent;
    navigator.clipboard.writeText(txt).then(() => toast('Copied!', '<i class="bi bi-copy text-info"></i>'));
}

// ── Helpers ──────────────────────────────────────────────
function maskKey(key) { if (!key) return '-'; return key.length < 8 ? '****' : key.slice(0, 4) + '****' + key.slice(-4); }
function escHtml(s) { if (!s) return ''; return String(s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;'); }

function timeAgo(dateStr) {
    const now = new Date();
    const then = new Date(dateStr);
    const diff = Math.floor((now - then) / 1000);
    if (diff < 60) return diff + 's ago';
    if (diff < 3600) return Math.floor(diff / 60) + 'm ago';
    if (diff < 86400) return Math.floor(diff / 3600) + 'h ago';
    return Math.floor(diff / 86400) + 'd ago';
}

// ── Auth helper ──────────────────────────────────────────
async function apiFetch(url, options = {}) {
    const res = await fetch(url, {
        ...options,
        headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
        credentials: 'include'
    });
    if (res.status === 401) { window.location.href = '/login'; return null; }
    return res;
}

// ── Section loader ───────────────────────────────────────
const _sectionCache = {};

async function loadSectionContent(name) {
    if (_sectionCache[name]) return;
    try {
        const res = await fetch('/partials/' + name + '.html');
        if (res.ok) {
            const html = await res.text();
            const container = document.getElementById('section-' + name);
            if (container) {
                container.innerHTML = html;
                _sectionCache[name] = true;
            }
        }
    } catch (e) {
        console.error('Failed to load section:', name, e);
    }
}

async function showSection(name) {
    const sections = ['dashboard','providers','models','analytics','apikeys','settings'];
    await Promise.all(sections.map(s => loadSectionContent(s)));

    sections.forEach(s => {
        const el = document.getElementById('section-' + s);
        if (el) el.style.display = (s === name) ? 'block' : 'none';
    });
    document.querySelectorAll('.sidebar .nav-link').forEach(l => l.classList.remove('active'));
    if (event && event.target.closest) {
        const link = event.target.closest('.nav-link');
        if (link) link.classList.add('active');
    }
    closeSidebar();

    if (name === 'dashboard') loadDashboard();
    if (name === 'providers') loadProviders();
    if (name === 'models') loadModels();
    if (name === 'analytics') loadAnalytics();
    if (name === 'apikeys') loadAPIKeys();
    if (name === 'settings') loadSettings();
}

// ── Dashboard ─────────────────────────────────────────────
async function loadDashboard() {
    const [p, k, s] = await Promise.all([
        apiFetch('/api/admin/providers'),
        apiFetch('/api/admin/apikeys'),
        apiFetch('/api/admin/stats')
    ]);
    if (!p || !k || !s) return;
    const providers = await p.json();
    const apiKeys = await k.json();
    const stats = await s.json();

    document.getElementById('statProviders').textContent = providers.length;
    document.getElementById('statActive').textContent = providers.filter(x => x.is_active).length;
    document.getElementById('statApiKeys').textContent = apiKeys.filter(x => x.is_active).length;
    document.getElementById('statTotalReqs').textContent = (stats.total_requests || 0).toLocaleString();
    const totalTokens = (stats.total_tokens_in || 0) + (stats.total_tokens_out || 0);
    document.getElementById('statTotalTokens').textContent = totalTokens.toLocaleString();
    document.getElementById('proxyEndpoint').textContent = window.location.origin + '/v1';
}

// ── Providers ─────────────────────────────────────────────
async function loadProviders() {
    const res = await apiFetch('/api/admin/providers');
    if (!res) return;
    const providers = await res.json();
    if (!providers.length) {
        document.getElementById('providersTable').innerHTML = '<tr><td colspan="8" class="text-center text-muted-custom">Belum ada provider.</td></tr>';
        return;
    }
    document.getElementById('providersTable').innerHTML = providers.map(p => `
        <tr>
            <td><strong>${escHtml(p.name)}</strong></td>
            <td><small>${escHtml(p.base_url)}</small></td>
            <td>${(p.model || '').split(',').filter(Boolean).map(m => `<span class="badge me-1" style="background:rgba(59,130,246,.2);color:#60a5fa;font-size:.7rem;">${escHtml(m)}</span>`).join('') || '<span class="text-muted-custom">-</span>'}</td>
            <td><code>${maskKey(p.api_key)}</code></td>
            <td>${p.priority}</td>
            <td><span class="badge ${p.is_active ? 'badge-active' : 'badge-inactive'}">${p.is_active ? 'Active' : 'Inactive'}</span></td>
            <td>
                <button class="btn btn-outline-blue btn-sm-custom me-1" onclick='editProvider(${JSON.stringify(p)})'><i class="bi bi-pencil"></i></button>
                <button class="btn btn-outline-success btn-sm-custom me-1" onclick="testProvider(${p.id})" title="Test"><i class="bi bi-lightning"></i></button>
                <button class="btn ${p.is_active ? 'btn-danger' : 'btn-blue'} btn-sm-custom me-1" onclick="toggleProvider(${p.id}, ${!p.is_active})">${p.is_active ? '<i class="bi bi-pause"></i>' : '<i class="bi bi-play"></i>'}</button>
                <button class="btn btn-outline-danger btn-sm-custom" onclick="deleteProvider(${p.id})"><i class="bi bi-trash"></i></button>
            </td>
        </tr>
    `).join('');
}

// Tag input helpers
function handleModelTagKey(e) {
    if (e.key === 'Enter' || e.key === ',') {
        e.preventDefault();
        const input = e.target;
        const val = input.value.replace(/,/g, '').trim();
        if (val) addModelTag(val);
        input.value = '';
    }
}

function addModelTag(model) {
    const container = document.getElementById('providerModelTags');
    const input = container.querySelector('input');
    const existing = Array.from(container.querySelectorAll('.tag-badge')).map(t => t.dataset.model);
    if (existing.includes(model)) return;
    const badge = document.createElement('span');
    badge.className = 'tag-badge';
    badge.dataset.model = model;
    badge.innerHTML = `${escHtml(model)} <span class="tag-remove" onclick="this.parentElement.remove()">&times;</span>`;
    container.insertBefore(badge, input);
}

function getProviderModelTags() {
    const container = document.getElementById('providerModelTags');
    return Array.from(container.querySelectorAll('.tag-badge')).map(t => t.dataset.model);
}

function clearProviderModelTags() {
    const container = document.getElementById('providerModelTags');
    container.querySelectorAll('.tag-badge').forEach(b => b.remove());
}

function openProviderModal(provider = null) {
    document.getElementById('providerId').value = provider?.id || '';
    document.getElementById('providerModalTitle').textContent = provider ? 'Edit Provider' : 'Tambah Provider';
    document.getElementById('providerName').value = provider?.name || '';
    document.getElementById('providerBaseURL').value = provider?.base_url || '';
    clearProviderModelTags();
    const models = (provider?.model || '').split(',').filter(Boolean);
    if (models.length) {
        models.forEach(m => addModelTag(m.trim()));
    }
    document.getElementById('providerModelInput').value = '';
    document.getElementById('providerAPIKey').value = provider?.api_key || '';
    document.getElementById('providerPriority').value = provider?.priority || 1;
    const apiInp = document.getElementById('providerAPIKey');
    apiInp.type = 'password';
    const apiBtn = apiInp.parentElement.querySelector('.btn-toggle-pw i');
    if (apiBtn) apiBtn.className = 'bi bi-eye';
    new bootstrap.Modal(document.getElementById('providerModal')).show();
}

function editProvider(p) { openProviderModal(p); }

async function saveProvider() {
    const id = document.getElementById('providerId').value;
    const payload = {
        name: document.getElementById('providerName').value,
        type: 'openai-compatible',
        base_url: document.getElementById('providerBaseURL').value,
        model: getProviderModelTags().join(','),
        api_key: document.getElementById('providerAPIKey').value,
        priority: parseInt(document.getElementById('providerPriority').value) || 1,
        is_active: true
    };
    const url = id ? `/api/admin/providers/${id}` : '/api/admin/providers';
    const method = id ? 'PUT' : 'POST';
    const res = await apiFetch(url, { method, body: JSON.stringify(payload) });
    if (!res) return;
    if (res.ok) {
        bootstrap.Modal.getInstance(document.getElementById('providerModal')).hide();
        toast('Provider disimpan!', '<i class="bi bi-check-circle text-success"></i>');
        loadProviders();
    } else {
        const e = await res.json();
        toast(e.error || 'Gagal menyimpan', '<i class="bi bi-x-circle text-danger"></i>');
    }
}

async function toggleProvider(id) {
    const res = await apiFetch(`/api/admin/providers/${id}/toggle`, { method: 'POST' });
    if (!res || !res.ok) return;
    toast('Status provider diubah', '<i class="bi bi-check-circle text-success"></i>');
    loadProviders();
}

async function deleteProvider(id) {
    if (!confirm('Yakin hapus provider ini?')) return;
    const res = await apiFetch(`/api/admin/providers/${id}`, { method: 'DELETE' });
    if (!res || !res.ok) return;
    toast('Provider dihapus', '<i class="bi bi-check-circle text-success"></i>');
    loadProviders();
}

async function testProvider(id) {
    toast('Menguji provider...', '<i class="bi bi-lightning text-info"></i>');
    const res = await apiFetch(`/api/admin/providers/${id}/test`, { method: 'POST' });
    if (!res) return;
    const data = await res.json();
    showTestResult(data);
}

function showTestResult(data) {
    const isSuccess = data.status === 'ok';
    document.getElementById('testResultTitle').innerHTML = isSuccess
        ? '<i class="bi bi-check-circle text-success me-2"></i>Test Berhasil'
        : '<i class="bi bi-x-circle text-danger me-2"></i>Test Gagal';

    // Summary
    const summaryEl = document.getElementById('testResultSummary');
    summaryEl.innerHTML = `
        <div class="d-flex gap-3 flex-wrap" style="font-size:.85rem;">
            <div><span class="text-muted-custom">Status:</span> <span class="badge ${isSuccess ? 'badge-active' : 'badge-inactive'}">${isSuccess ? 'OK' : 'FAILED'}</span></div>
            ${data.model ? `<div><span class="text-muted-custom">Model:</span> <code>${escHtml(data.model)}</code></div>` : ''}
            ${data.latency ? `<div><span class="text-muted-custom">Latency:</span> <span>${data.latency}ms</span></div>` : ''}
        </div>
        <div class="mt-1 text-muted-custom" style="font-size:.8rem;">${escHtml(data.message || '')}</div>
    `;

    // Attempt logs
    const logsEl = document.getElementById('testResultLogs');
    if (!data.attempts || !data.attempts.length) {
        logsEl.innerHTML = '<div class="text-muted-custom">No attempt logs available.</div>';
    } else {
        logsEl.innerHTML = '<h6 class="mt-2 mb-2" style="font-size:.85rem;"><i class="bi bi-list-ol me-1"></i>Attempt Logs</h6>' +
            data.attempts.map((a, i) => {
                const statusColor = a.status_code >= 200 && a.status_code < 300 ? '#16a34a' : (a.status_code > 0 ? '#dc2626' : '#6b7280');
                const statusText = a.status_code > 0 ? a.status_code : 'ERR';
                const responseStr = a.response ? JSON.stringify(a.response, null, 2) : '';
                return `
                <div class="p-2 rounded mb-2" style="background:var(--bg-dark);border:1px solid var(--border);font-size:.78rem;">
                    <div class="d-flex justify-content-between align-items-center mb-1">
                        <div>
                            <span class="badge me-1" style="background:${statusColor};font-size:.68rem;">${statusText}</span>
                            <code style="font-size:.75rem;word-break:break-all;">${escHtml(a.url)}</code>
                        </div>
                        ${a.latency_ms ? `<span class="text-muted-custom">${a.latency_ms}ms</span>` : ''}
                    </div>
                    ${a.error ? `<div class="text-danger" style="font-size:.72rem;"><i class="bi bi-exclamation-triangle me-1"></i>${escHtml(a.error)}</div>` : ''}
                    ${responseStr ? `<details class="mt-1"><summary style="cursor:pointer;font-size:.72rem;color:var(--muted);">Response Body</summary><pre style="font-size:.7rem;color:var(--text);background:var(--bg-card);padding:8px;border-radius:4px;max-height:200px;overflow:auto;margin-top:4px;white-space:pre-wrap;word-break:break-all;">${escHtml(responseStr)}</pre></details>` : ''}
                </div>`;
            }).join('');
    }

    new bootstrap.Modal(document.getElementById('testResultModal')).show();
}

// ── Models ────────────────────────────────────────────────
let _providersCache = [];

async function ensureProvidersCache() {
    if (_providersCache.length) return;
    const res = await apiFetch('/api/admin/providers');
    if (res && res.ok) _providersCache = await res.json();
}

async function loadModels() {
    const res = await apiFetch('/api/admin/combos');
    if (!res) return;
    const combos = await res.json();
    const container = document.getElementById('modelsList');
    if (!combos.length) {
        container.innerHTML = '<div class="text-center text-muted-custom py-4">Belum ada model. Klik "Tambah Model" untuk membuat model virtual.</div>';
        return;
    }
    container.innerHTML = combos.map(c => {
        const entries = (c.entries || []);
        const mappings = entries.map(e => `<span class="badge me-1 mb-1" style="background:#475569;font-size:.72rem;">${escHtml(e.provider?.name || '?')} → ${escHtml(e.model)}</span>`).join('');
        return `
        <div class="card-custom p-3 mb-3">
            <div class="d-flex justify-content-between align-items-start">
                <div>
                    <div class="d-flex align-items-center gap-2 mb-1">
                        <strong style="font-size:1rem;">${escHtml(c.name)}</strong>
                        <span class="badge ${c.is_active ? 'badge-active' : 'badge-inactive'}">${c.is_active ? 'Active' : 'Inactive'}</span>
                    </div>
                    ${c.display_name ? `<div class="text-muted-custom" style="font-size:.8rem;">${escHtml(c.display_name)}</div>` : ''}
                    ${c.description ? `<div class="text-muted-custom" style="font-size:.75rem;">${escHtml(c.description)}</div>` : ''}
                </div>
                <div class="d-flex gap-2">
                    <button class="btn btn-outline-blue btn-sm-custom" onclick='editModel(${JSON.stringify(c).replace(/'/g, "&#39;")})'><i class="bi bi-pencil"></i></button>
                    <button class="btn btn-danger btn-sm-custom" onclick="deleteModel(${c.id})"><i class="bi bi-trash"></i></button>
                </div>
            </div>
            <div class="mt-2">
                <div class="text-muted-custom" style="font-size:.7rem;">Provider Mapping (priority order)</div>
                <div class="mt-1">${mappings || '<span class="text-muted-custom" style="font-size:.75rem;">No mappings</span>'}</div>
            </div>
        </div>`;
    }).join('');
}

function buildProviderModelOptions() {
    const opts = [];
    _providersCache.forEach(p => {
        const models = (p.model || '').split(',').filter(Boolean);
        models.forEach(m => {
            opts.push({ providerId: p.id, providerName: p.name, model: m.trim(), value: `${p.id}|${m.trim()}` });
        });
    });
    return opts;
}

function addModelEntry(providerId = '', model = '') {
    const container = document.getElementById('modelEntries');
    const idx = container.children.length;
    const options = buildProviderModelOptions();
    const selectedValue = providerId && model ? `${providerId}|${model}` : '';
    const optsHtml = options.map(o => `<option value="${o.value}" ${o.value === selectedValue ? 'selected' : ''}>${escHtml(o.providerName)}/${escHtml(o.model)}</option>`).join('');
    const row = document.createElement('div');
    row.className = 'd-flex gap-2 align-items-center p-2 rounded';
    row.style.cssText = 'background:var(--bg-dark);border:1px solid var(--border);';
    row.innerHTML = `
        <span class="text-muted-custom" style="font-size:.75rem;min-width:24px;">#${idx + 1}</span>
        <select class="form-select form-select-custom form-select-sm flex-fill" data-role="provider-model">
            <option value="">Pilih Provider / Model</option>
            ${optsHtml}
        </select>
        <button type="button" class="btn btn-sm text-danger" onclick="this.parentElement.remove()"><i class="bi bi-x-lg"></i></button>
    `;
    container.appendChild(row);
}

async function openModelModal() {
    await ensureProvidersCache();
    const res = await apiFetch('/api/admin/providers');
    if (res && res.ok) _providersCache = await res.json();
    document.getElementById('modelId').value = '';
    document.getElementById('modelModalTitle').textContent = 'Tambah Model';
    document.getElementById('modelName').value = '';
    document.getElementById('modelDisplayName').value = '';
    document.getElementById('modelDescription').value = '';
    document.getElementById('modelEntries').innerHTML = '';
    addModelEntry();
    new bootstrap.Modal(document.getElementById('modelModal')).show();
}

function editModel(c) {
    ensureProvidersCache().then(async () => {
        const res = await apiFetch('/api/admin/providers');
        if (res && res.ok) _providersCache = await res.json();
        document.getElementById('modelId').value = c.id;
        document.getElementById('modelModalTitle').textContent = 'Edit Model';
        document.getElementById('modelName').value = c.name || '';
        document.getElementById('modelDisplayName').value = c.display_name || '';
        document.getElementById('modelDescription').value = c.description || '';
        document.getElementById('modelEntries').innerHTML = '';
        (c.entries || []).forEach(e => addModelEntry(e.provider_id, e.model));
        if (!c.entries || !c.entries.length) addModelEntry();
        new bootstrap.Modal(document.getElementById('modelModal')).show();
    });
}

async function saveModel() {
    const id = document.getElementById('modelId').value;
    const entries = [];
    document.querySelectorAll('#modelEntries > div').forEach((row, i) => {
        const sel = row.querySelector('[data-role="provider-model"]');
        if (sel && sel.value) {
            const [providerId, model] = sel.value.split('|');
            entries.push({ provider_id: parseInt(providerId), model: model, priority: i + 1 });
        }
    });
    if (!entries.length) {
        toast('Minimal 1 provider mapping harus diisi', '<i class="bi bi-x-circle text-danger"></i>');
        return;
    }
    const payload = {
        name: document.getElementById('modelName').value,
        display_name: document.getElementById('modelDisplayName').value,
        description: document.getElementById('modelDescription').value,
        strategy: 'fallback',
        entries: entries
    };
    const url = id ? `/api/admin/combos/${id}` : '/api/admin/combos';
    const method = id ? 'PUT' : 'POST';
    const res = await apiFetch(url, { method, body: JSON.stringify(payload) });
    if (!res) return;
    if (res.ok) {
        bootstrap.Modal.getInstance(document.getElementById('modelModal')).hide();
        toast(id ? 'Model diperbarui!' : 'Model dibuat!', '<i class="bi bi-check-circle text-success"></i>');
        loadModels();
    } else {
        const e = await res.json();
        toast(e.error || 'Gagal menyimpan', '<i class="bi bi-x-circle text-danger"></i>');
    }
}

async function deleteModel(id) {
    if (!confirm('Yakin hapus model ini?')) return;
    const res = await apiFetch('/api/admin/combos/' + id, { method: 'DELETE' });
    if (!res || !res.ok) return;
    toast('Model dihapus', '<i class="bi bi-check-circle text-success"></i>');
    loadModels();
}

// ── Analytics ─────────────────────────────────────────────
async function loadAnalytics() {
    const [statsRes, logsRes] = await Promise.all([
        apiFetch('/api/admin/model-stats'),
        apiFetch('/api/admin/logs?per_page=50')
    ]);
    if (!statsRes || !logsRes) return;
    const modelStats = await statsRes.json();
    const logsData = await logsRes.json();
    const logs = logsData.logs || [];

    let totalReqs = 0, totalIn = 0, totalOut = 0;
    modelStats.forEach(m => {
        totalReqs += m.total_requests;
        totalIn += m.total_tokens_in;
        totalOut += m.total_tokens_out;
    });
    document.getElementById('analyticsTotalReqs').textContent = totalReqs.toLocaleString();
    document.getElementById('analyticsTokensIn').textContent = totalIn.toLocaleString();
    document.getElementById('analyticsTokensOut').textContent = totalOut.toLocaleString();

    const cardsContainer = document.getElementById('analyticsModelCards');
    if (!modelStats.length) {
        cardsContainer.innerHTML = '<div class="col-12 text-center text-muted-custom py-4">Belum ada data usage.</div>';
    } else {
        cardsContainer.innerHTML = modelStats.map(m => {
            const providers = (m.providers || []).map(p =>
                `<span class="badge me-1 mb-1" style="background:#475569;font-size:.7rem;">${escHtml(p.provider_name)} → ${escHtml(p.upstream_model)}</span>`
            ).join('');
            return `
            <div class="col-lg-4 col-md-6 col-12">
                <div class="card-custom p-3 h-100">
                    <div class="d-flex justify-content-between align-items-start mb-2">
                        <strong style="font-size:.95rem;">${escHtml(m.model)}</strong>
                        <span class="badge" style="background:rgba(59,130,246,.2);color:#60a5fa;font-size:.72rem;">${m.total_requests.toLocaleString()} reqs</span>
                    </div>
                    ${providers ? `<div class="mb-2">${providers}</div>` : ''}
                    <div class="d-flex gap-3 mb-2" style="font-size:.82rem;">
                        <div>
                            <div class="text-muted-custom" style="font-size:.68rem;">Input Tokens</div>
                            <span class="text-success">${m.total_tokens_in.toLocaleString()}</span>
                        </div>
                        <div>
                            <div class="text-muted-custom" style="font-size:.68rem;">Output Tokens</div>
                            <span style="color:#f97316;">${m.total_tokens_out.toLocaleString()}</span>
                        </div>
                    </div>
                    <div class="d-flex gap-3" style="font-size:.78rem;">
                        <div>
                            <div class="text-muted-custom" style="font-size:.68rem;">Avg Latency</div>
                            <span>${m.avg_latency_ms}ms</span>
                        </div>
                        <div>
                            <div class="text-muted-custom" style="font-size:.68rem;">Last Used</div>
                            <span>${m.last_used_at ? timeAgo(m.last_used_at) : '-'}</span>
                        </div>
                    </div>
                </div>
            </div>`;
        }).join('');
    }

    const table = document.getElementById('analyticsRecentTable');
    if (!logs.length) {
        table.innerHTML = '<tr><td colspan="7" class="text-center text-muted-custom">Belum ada request.</td></tr>';
    } else {
        table.innerHTML = logs.map(l => {
            const statusBadge = l.status_code >= 200 && l.status_code < 300
                ? `<span class="badge badge-active">${l.status_code}</span>`
                : `<span class="badge badge-inactive">${l.status_code}</span>`;
            return `
            <tr>
                <td><strong>${escHtml(l.model || '-')}</strong></td>
                <td><small>${escHtml(l.provider?.name || '-')}</small></td>
                <td>${(l.tokens_in || 0).toLocaleString()}</td>
                <td>${(l.tokens_out || 0).toLocaleString()}</td>
                <td>${l.latency_ms}ms</td>
                <td>${statusBadge}</td>
                <td><small class="text-muted-custom">${timeAgo(l.created_at)}</small></td>
            </tr>`;
        }).join('');
    }
}

// ── API Keys ─────────────────────────────────────────────
let _apiKeyShowModal = null;
let _allApiKeys = [];
let _apiKeyPage = 1;
const API_KEYS_PER_PAGE = 10;

const AVAILABLE_MODELS = [];

async function fetchAvailableModels() {
    const res = await apiFetch('/api/admin/combos');
    if (!res || !res.ok) return;
    const combos = await res.json();
    AVAILABLE_MODELS.length = 0;
    combos.filter(c => c.is_active).forEach(c => AVAILABLE_MODELS.push(c.name));
}

function renderModelCheckboxes(selectedModels = []) {
    const container = document.getElementById('apiKeyModelsGroup');
    if (!AVAILABLE_MODELS.length) {
        container.innerHTML = '<span class="text-muted-custom" style="font-size:.8rem;">Belum ada model. Buat model di halaman Models terlebih dahulu.</span>';
        return;
    }
    container.innerHTML = AVAILABLE_MODELS.map(m => `
        <div class="form-check">
            <input class="form-check-input" type="checkbox" value="${escHtml(m)}" id="model_${escHtml(m)}" ${selectedModels.includes(m) ? 'checked' : ''}>
            <label class="form-check-label text-muted-custom" for="model_${escHtml(m)}">${escHtml(m)}</label>
        </div>
    `).join('');
}

function getSelectedModels() {
    const checks = document.querySelectorAll('#apiKeyModelsGroup input[type=checkbox]:checked');
    return Array.from(checks).map(c => c.value);
}

async function openAPIKeyModal() {
    await fetchAvailableModels();
    document.getElementById('apiKeyName').value = '';
    document.getElementById('apiKeyDailyLimit').value = '0';
    document.getElementById('apiKeyTokenLimit').value = '0';
    document.getElementById('apiKeyExpiresAt').value = '';
    renderModelCheckboxes(AVAILABLE_MODELS);
    new bootstrap.Modal(document.getElementById('apiKeyModal')).show();
}

async function createAPIKey() {
    const models = getSelectedModels();
    const payload = {
        name: document.getElementById('apiKeyName').value,
        allowed_models: models.join(','),
        daily_limit: parseInt(document.getElementById('apiKeyDailyLimit').value) || 0,
        token_limit: parseInt(document.getElementById('apiKeyTokenLimit').value) || 0,
        expires_at: document.getElementById('apiKeyExpiresAt').value || ''
    };
    const res = await apiFetch('/api/admin/apikeys', { method: 'POST', body: JSON.stringify(payload) });
    if (!res) return;
    if (res.ok) {
        const data = await res.json();
        bootstrap.Modal.getInstance(document.getElementById('apiKeyModal')).hide();
        toast('API Key dibuat!', '<i class="bi bi-check-circle text-success"></i>');
        document.getElementById('apiKeyDisplay').value = data.key;
        _apiKeyShowModal = new bootstrap.Modal(document.getElementById('apiKeyShowModal'));
        _apiKeyShowModal.show();
        loadAPIKeys();
    } else {
        const e = await res.json();
        toast(e.error || 'Gagal', '<i class="bi bi-x-circle text-danger"></i>');
    }
}

function closeAPIKeyShowModal() {
    if (_apiKeyShowModal) _apiKeyShowModal.hide();
}

async function loadAPIKeys() {
    const res = await apiFetch('/api/admin/apikeys');
    if (!res) return;
    _allApiKeys = await res.json();
    renderAPIKeysPage();
}

function renderAPIKeysPage() {
    const grid = document.getElementById('apikeysGrid');
    if (!_allApiKeys.length) {
        grid.innerHTML = '<div class="col-12 text-center text-muted-custom py-4">Belum ada API key.</div>';
        document.getElementById('apikeysPagination').style.display = 'none';
        return;
    }
    document.getElementById('apikeysPagination').style.display = 'flex';

    const totalPages = Math.ceil(_allApiKeys.length / API_KEYS_PER_PAGE);
    if (_apiKeyPage > totalPages) _apiKeyPage = totalPages;
    if (_apiKeyPage < 1) _apiKeyPage = 1;

    const start = (_apiKeyPage - 1) * API_KEYS_PER_PAGE;
    const pageKeys = _allApiKeys.slice(start, start + API_KEYS_PER_PAGE);

    grid.innerHTML = pageKeys.map(k => renderAPIKeyCard(k)).join('');

    document.getElementById('apiKeyPageInfo').textContent = `Page ${_apiKeyPage} of ${totalPages}`;
    document.getElementById('apiKeyPrevBtn').disabled = _apiKeyPage <= 1;
    document.getElementById('apiKeyNextBtn').disabled = _apiKeyPage >= totalPages;
}

function apiKeyPrevPage() { if (_apiKeyPage > 1) { _apiKeyPage--; renderAPIKeysPage(); } }
function apiKeyNextPage() {
    const totalPages = Math.ceil(_allApiKeys.length / API_KEYS_PER_PAGE);
    if (_apiKeyPage < totalPages) { _apiKeyPage++; renderAPIKeysPage(); }
}

function renderAPIKeyCard(k) {
    const baseUrl = window.location.origin + '/v1';
    const masked = maskKey(k.key);
    const models = k.allowed_models || 'All Models';
    const dailyLimit = k.daily_limit === 0 ? 'Unlimited' : k.daily_limit;
    const tokenLimit = k.token_limit === 0 ? 'Unlimited' : k.token_limit;
    const expiredDate = k.expires_at ? new Date(k.expires_at).toLocaleDateString('id-ID', { year:'numeric', month:'short', day:'numeric' }) : 'Never';
    const isExpired = k.expires_at && new Date(k.expires_at) < new Date();

    return `
    <div class="col-lg-3 col-md-6 col-12">
        <div class="card-custom p-3 h-100 d-flex flex-column">
            <div class="d-flex justify-content-between align-items-start mb-2">
                <strong class="text-truncate me-2" style="font-size:.95rem;">${escHtml(k.name)}</strong>
                <span class="badge ${k.is_active ? 'badge-active' : 'badge-inactive'} flex-shrink-0">${k.is_active ? 'Active' : 'Inactive'}</span>
            </div>
            <div class="mb-2">
                <div class="text-muted-custom" style="font-size:.7rem;">Base URL</div>
                <div class="d-flex align-items-center gap-2">
                    <small class="text-truncate" style="color:#60a5fa;font-size:.78rem;">${escHtml(baseUrl)}</small>
                    <button class="btn btn-sm p-0 text-muted-custom" onclick="copyValue('${escHtml(baseUrl)}')" title="Copy"><i class="bi bi-copy" style="font-size:.8rem;"></i></button>
                </div>
            </div>
            <div class="mb-2">
                <div class="text-muted-custom" style="font-size:.7rem;">API Key</div>
                <div class="d-flex align-items-center gap-2">
                    <code style="font-size:.78rem;">${masked}</code>
                    <button class="btn btn-sm p-0 text-muted-custom" onclick="copyFullApiKey(${k.id})" title="Copy full key"><i class="bi bi-copy" style="font-size:.8rem;"></i></button>
                </div>
            </div>
            <div class="mb-2">
                <div class="text-muted-custom" style="font-size:.7rem;">Models</div>
                <div class="d-flex align-items-center gap-2">
                    <small style="font-size:.78rem;">${escHtml(models)}</small>
                    <button class="btn btn-sm p-0 text-muted-custom" onclick="copyValue('${escHtml(models)}')" title="Copy"><i class="bi bi-copy" style="font-size:.8rem;"></i></button>
                </div>
            </div>
            <div class="d-flex gap-3 mb-2" style="font-size:.78rem;">
                <div>
                    <div class="text-muted-custom" style="font-size:.7rem;">Daily</div>
                    <span>${k.daily_used}/${dailyLimit}</span>
                </div>
                <div>
                    <div class="text-muted-custom" style="font-size:.7rem;">Token</div>
                    <span>${k.token_used}/${tokenLimit}</span>
                </div>
            </div>
            <div class="mb-3">
                <div class="text-muted-custom" style="font-size:.7rem;">Expired</div>
                <small style="font-size:.78rem;" class="${isExpired ? 'text-danger' : ''}">${isExpired ? '<i class="bi bi-exclamation-triangle"></i> ' : ''}${expiredDate}</small>
            </div>
            <div class="mt-auto d-flex gap-2">
                <button class="btn btn-outline-blue btn-sm-custom flex-fill" onclick='editAPIKey(${JSON.stringify(k)})'><i class="bi bi-pencil me-1"></i>Edit</button>
                <button class="btn btn-danger btn-sm-custom" onclick="deleteKey(${k.id})"><i class="bi bi-trash"></i></button>
            </div>
        </div>
    </div>`;
}

function copyValue(val) {
    navigator.clipboard.writeText(val).then(() => toast('Copied!', '<i class="bi bi-copy text-info"></i>'));
}

async function copyFullApiKey(id) {
    const res = await apiFetch('/api/admin/apikeys/' + id + '/full');
    if (!res) return;
    const data = await res.json();
    navigator.clipboard.writeText(data.key).then(() => toast('API Key copied!', '<i class="bi bi-copy text-info"></i>'));
}

function editAPIKey(k) {
    document.getElementById('editApiKeyId').value = k.id;
    document.getElementById('editApiKeyDailyLimit').value = k.daily_limit;
    document.getElementById('editApiKeyTokenLimit').value = k.token_limit;
    document.getElementById('editApiKeyExpiresAt').value = k.expires_at ? k.expires_at.substring(0, 10) : '';
    new bootstrap.Modal(document.getElementById('apiKeyEditModal')).show();
}

async function updateAPIKey() {
    const id = document.getElementById('editApiKeyId').value;
    const payload = {
        daily_limit: parseInt(document.getElementById('editApiKeyDailyLimit').value) || 0,
        token_limit: parseInt(document.getElementById('editApiKeyTokenLimit').value) || 0,
        expires_at: document.getElementById('editApiKeyExpiresAt').value || ''
    };
    const res = await apiFetch('/api/admin/apikeys/' + id, { method: 'PUT', body: JSON.stringify(payload) });
    if (!res) return;
    if (res.ok) {
        bootstrap.Modal.getInstance(document.getElementById('apiKeyEditModal')).hide();
        toast('API Key diperbarui!', '<i class="bi bi-check-circle text-success"></i>');
        loadAPIKeys();
    } else {
        const e = await res.json();
        toast(e.error || 'Gagal memperbarui', '<i class="bi bi-x-circle text-danger"></i>');
    }
}

async function deleteKey(id) {
    if (!confirm('Yakin hapus API key ini?')) return;
    const res = await apiFetch('/api/admin/apikeys/' + id, { method: 'DELETE' });
    if (!res || !res.ok) return;
    toast('API key dihapus', '<i class="bi bi-check-circle text-success"></i>');
    loadAPIKeys();
}

// ── Settings ──────────────────────────────────────────────
let _adminHasChangedPw = false;

async function loadSettings() {
    const res = await apiFetch('/api/admin/me');
    if (!res || !res.ok) return;
    const me = await res.json();
    _adminHasChangedPw = me.has_changed_password;
    document.getElementById('currentUsername').value = me.username;
    document.getElementById('newUsername').value = '';
    // Show/hide old password field based on whether password was ever changed
    document.getElementById('oldPasswordRow').style.display = _adminHasChangedPw ? 'block' : 'none';
    if (_adminHasChangedPw) {
        document.getElementById('oldPassword').setAttribute('required', '');
    } else {
        document.getElementById('oldPassword').removeAttribute('required');
    }
    document.getElementById('changePasswordForm').reset();
    document.getElementById('passwordStrength').innerHTML = '';
    document.getElementById('passwordMatch').innerHTML = '';
}

function updatePasswordStrength() {
    const pw = document.getElementById('newPassword').value;
    const el = document.getElementById('passwordStrength');
    if (!pw) { el.innerHTML = ''; return; }
    let score = 0;
    if (pw.length >= 8) score++;
    if (pw.length >= 12) score++;
    if (/[A-Z]/.test(pw)) score++;
    if (/[a-z]/.test(pw)) score++;
    if (/[0-9]/.test(pw)) score++;
    if (/[^A-Za-z0-9]/.test(pw)) score++;
    const levels = [
        { max: 2, label: 'Lemah', color: '#dc2626', width: '25%' },
        { max: 3, label: 'Cukup', color: '#f97316', width: '50%' },
        { max: 4, label: 'Kuat', color: '#eab308', width: '75%' },
        { max: 6, label: 'Sangat Kuat', color: '#16a34a', width: '100%' },
    ];
    const level = levels.find(l => score <= l.max) || levels[levels.length - 1];
    el.innerHTML = `<div style="height:4px;background:var(--border);border-radius:2px;margin-top:4px;">
        <div style="height:100%;width:${level.width};background:${level.color};border-radius:2px;transition:width .3s;"></div>
    </div>
    <small style="color:${level.color};font-size:.72rem;">${level.label}</small>`;
    checkPasswordMatch();
}

function checkPasswordMatch() {
    const pw = document.getElementById('newPassword').value;
    const confirm = document.getElementById('confirmPassword').value;
    const el = document.getElementById('passwordMatch');
    if (!confirm) { el.innerHTML = ''; return; }
    if (pw === confirm) {
        el.innerHTML = '<small style="color:#16a34a;font-size:.72rem;"><i class="bi bi-check-circle"></i> Password cocok</small>';
    } else {
        el.innerHTML = '<small style="color:#dc2626;font-size:.72rem;"><i class="bi bi-x-circle"></i> Password tidak cocok</small>';
    }
}

async function changePassword(e) {
    e.preventDefault();
    const newPw = document.getElementById('newPassword').value;
    const confirmPw = document.getElementById('confirmPassword').value;
    if (newPw !== confirmPw) {
        toast('Password tidak cocok', '<i class="bi bi-x-circle text-danger"></i>');
        return;
    }
    const payload = { new_password: newPw };
    if (_adminHasChangedPw) {
        payload.old_password = document.getElementById('oldPassword').value;
    }
    const res = await apiFetch('/api/admin/change-password', { method: 'POST', body: JSON.stringify(payload) });
    if (!res) return;
    const data = await res.json();
    if (res.ok) {
        toast('Password berhasil diubah!', '<i class="bi bi-check-circle text-success"></i>');
        document.getElementById('changePasswordForm').reset();
        document.getElementById('passwordStrength').innerHTML = '';
        document.getElementById('passwordMatch').innerHTML = '';
        _adminHasChangedPw = true;
        document.getElementById('oldPasswordRow').style.display = 'block';
        document.getElementById('oldPassword').setAttribute('required', '');
    } else {
        toast(data.error || 'Gagal', '<i class="bi bi-x-circle text-danger"></i>');
    }
}

async function changeUsername(e) {
    e.preventDefault();
    const payload = { new_username: document.getElementById('newUsername').value };
    const res = await apiFetch('/api/admin/change-username', { method: 'POST', body: JSON.stringify(payload) });
    if (!res) return;
    const data = await res.json();
    if (res.ok) {
        toast('Username berhasil diubah!', '<i class="bi bi-check-circle text-success"></i>');
        document.getElementById('currentUsername').value = data.username;
        document.getElementById('newUsername').value = '';
        document.getElementById('topbarUser').textContent = data.username;
    } else {
        toast(data.error || 'Gagal', '<i class="bi bi-x-circle text-danger"></i>');
    }
}

// ── Init ─────────────────────────────────────────────────
document.addEventListener('DOMContentLoaded', function() {
    showSection('dashboard');
});
