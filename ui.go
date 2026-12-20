package main

const indexHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>GitHub 访问助手</title>
<link rel="icon" type="image/png" href="/favicon.ico">
<style>
  * { box-sizing: border-box; }
  body {
    margin: 0; font-family: -apple-system, "Segoe UI", "Microsoft YaHei", sans-serif;
    background: #0d1117; color: #e6edf3; -webkit-font-smoothing: antialiased;
  }
  .wrap { max-width: 960px; margin: 0 auto; padding: 28px 22px 48px; }
  header { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin-bottom: 10px; }
  .logo { width: 38px; height: 38px; border-radius: 10px; flex: 0 0 auto; }
  h1 { font-size: 21px; margin: 0; letter-spacing: .3px; }
  .ver { font-size: 12px; color: #6e7681; align-self: flex-end; padding-bottom: 3px; }
  .sub { color: #8b949e; font-size: 13px; margin: 0 0 22px; line-height: 1.7; }
  .grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; margin-bottom: 18px; }
  .stat { background: #161b22; border: 1px solid #21262d; border-radius: 12px; padding: 14px 16px; }
  .stat .k { font-size: 12px; color: #7d8590; margin-bottom: 6px; }
  .stat .v { font-size: 16px; font-weight: 600; }
  .ok { color: #3fb950; } .warn { color: #d29922; } .bad { color: #f85149; }
  .actions { display: flex; gap: 10px; flex-wrap: wrap; margin-bottom: 20px; }
  button {
    font-family: inherit; font-size: 14px; padding: 10px 18px; border-radius: 10px;
    border: 1px solid #30363d; background: #21262d; color: #e6edf3; cursor: pointer;
    transition: .15s; font-weight: 500;
  }
  button:hover:not(:disabled) { background: #30363d; border-color: #3d444d; }
  button:disabled { opacity: .45; cursor: not-allowed; }
  button.primary { background: #1f6feb; border-color: #1f6feb; color: #fff; }
  button.primary:hover:not(:disabled) { background: #388bfd; border-color: #388bfd; }
  .card { background: #161b22; border: 1px solid #21262d; border-radius: 14px; padding: 6px 0 0; overflow: hidden; margin-bottom: 18px; }
  .card h2 { font-size: 13px; color: #8b949e; font-weight: 600; margin: 14px 18px 10px; letter-spacing: .4px; }
  table { width: 100%; border-collapse: collapse; font-size: 13.5px; }
  th { text-align: left; color: #7d8590; font-weight: 500; font-size: 12px; padding: 8px 18px; border-bottom: 1px solid #21262d; }
  td { padding: 9px 18px; border-bottom: 1px solid #1c2128; font-variant-numeric: tabular-nums; }
  tr:last-child td { border-bottom: none; }
  .badge { display: inline-block; padding: 2px 8px; border-radius: 999px; font-size: 12px; }
  .b-ok { background: rgba(63,185,80,.12); color: #3fb950; }
  .b-mid { background: rgba(210,153,34,.14); color: #d29922; }
  .b-bad { background: rgba(248,81,73,.12); color: #f85149; }
  .mono { font-family: ui-monospace, Consolas, monospace; }
  .muted { color: #7d8590; }
  .row { display: flex; align-items: center; gap: 10px; padding: 12px 18px; border-top: 1px solid #1c2128; flex-wrap: wrap; font-size: 13.5px; }
  select { background: #21262d; color: #e6edf3; border: 1px solid #30363d; border-radius: 8px; padding: 7px 10px; font-family: inherit; font-size: 13.5px; }
  input[type=checkbox] { width: 15px; height: 15px; accent-color: #1f6feb; }
  pre#log { margin: 0; padding: 12px 18px 16px; font-size: 12.5px; line-height: 1.7; color: #8b949e; max-height: 220px; overflow: auto; white-space: pre-wrap; font-family: ui-monospace, Consolas, monospace; }
  .spinner { width: 13px; height: 13px; border: 2px solid #58a6ff; border-top-color: transparent; border-radius: 50%; display: inline-block; animation: spin .8s linear infinite; vertical-align: -2px; margin-right: 6px; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .path { word-break: break-all; font-size: 12px; }
  footer { color: #484f58; font-size: 12px; line-height: 1.8; }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <img class="logo" src="/favicon.ico" alt="logo">
    <h1>GitHub 访问助手</h1>
    <span class="ver" id="ver"></span>
  </header>
  <p class="sub">通过 DNS 优选 + 真实 TLS 握手测速，为 GitHub 及其资源域名挑选当前最快的可用 IP，写入系统 hosts 后立即生效。无需安装证书、无需代理软件。</p>

  <div class="grid">
    <div class="stat"><div class="k">运行状态</div><div class="v" id="s-run">就绪</div></div>
    <div class="stat"><div class="k">可用域名</div><div class="v" id="s-ok">—</div></div>
    <div class="stat"><div class="k">最近一次</div><div class="v" id="s-last" style="font-size:14px">尚未运行</div></div>
  </div>

  <div class="actions">
    <button class="primary" id="btn-run">一键优化（测速 + 写入）</button>
    <button id="btn-test">仅测速</button>
    <button id="btn-restore">恢复默认</button>
    <button id="btn-exit">退出工具</button>
  </div>

  <div class="card">
    <h2>域名测速结果</h2>
    <table>
      <thead><tr><th style="width:34%">域名</th><th style="width:24%">优选 IP</th><th style="width:14%">延迟</th><th style="width:28%">说明</th></tr></thead>
      <tbody id="tbody"><tr><td colspan="4" class="muted" style="padding:22px 18px">正在初始化…</td></tr></tbody>
    </table>
  </div>

  <div class="card">
    <h2>设置</h2>
    <div class="row">
      <span>自动刷新</span>
      <select id="sel-auto">
        <option value="0">关闭</option>
        <option value="30">每 30 分钟</option>
        <option value="60">每 1 小时</option>
        <option value="180">每 3 小时</option>
        <option value="360">每 6 小时</option>
      </select>
      <label style="display:flex;align-items:center;gap:7px;margin-left:8px">
        <input type="checkbox" id="chk-clean"> <span>停用 hosts 中其它 GitHub 旧记录（避免冲突）</span>
      </label>
    </div>
    <div class="row"><span class="muted">hosts 路径</span><span class="mono path" id="s-path">—</span></div>
  </div>

  <div class="card">
    <h2>运行日志</h2>
    <pre id="log">等待中…</pre>
  </div>

  <footer>
    写入 hosts 需要管理员权限，启动时会自动请求提权。<br>
    若某个域名测速全部失败，工具会沿用上一次写入的记录，不会写入坏数据。全部改动都在标记区块内，可随时「恢复默认」。
  </footer>
</div>

<script>
function el(id) { return document.getElementById(id); }

function badge(r) {
  if (!r.ok) return '<span class="badge b-bad">不可用</span>';
  if (r.latency <= 120) return '<span class="badge b-ok">' + r.latency + ' ms</span>';
  if (r.latency <= 350) return '<span class="badge b-mid">' + r.latency + ' ms</span>';
  return '<span class="badge b-bad">' + r.latency + ' ms</span>';
}

function render(s) {
  el('ver').textContent = 'v' + s.version;
  el('s-path').textContent = s.hostsPath;
  el('s-last').textContent = s.lastRun ? s.lastRun : '尚未运行';

  var run = el('s-run');
  if (s.running) {
    run.innerHTML = '<span class="spinner"></span>测速中';
    run.className = 'v warn';
  } else if (!s.admin) {
    run.innerHTML = '只读模式';
    run.className = 'v warn';
  } else {
    run.innerHTML = '就绪';
    run.className = 'v ok';
  }

  var list = s.results || [];
  var ok = 0;
  list.forEach(function (r) { if (r.ok) ok++; });
  el('s-ok').textContent = list.length ? (ok + ' / ' + list.length) : '—';

  var tb = el('tbody');
  if (!list.length) {
    tb.innerHTML = '<tr><td colspan="4" class="muted" style="padding:22px 18px">暂无数据，点击上方按钮开始测速。</td></tr>';
  } else {
    var html = '';
    list.forEach(function (r) {
      html += '<tr><td class="mono">' + r.host + '</td>' +
        '<td class="mono">' + (r.ip || '<span class="muted">—</span>') + '</td>' +
        '<td>' + badge(r) + '</td>' +
        '<td class="muted">' + (r.note || '') + (r.source ? ' · ' + r.source : '') + '</td></tr>';
    });
    tb.innerHTML = html;
  }

  el('btn-run').disabled = s.running;
  el('btn-test').disabled = s.running;

  if (document.activeElement !== el('sel-auto')) el('sel-auto').value = String(s.autoMinutes);
  el('chk-clean').checked = !!s.cleanOthers;

  var logs = s.logs || [];
  var pre = el('log');
  var atBottom = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 24;
  pre.textContent = logs.join('\n');
  if (atBottom) pre.scrollTop = pre.scrollHeight;
}

function poll() {
  fetch('/api/state').then(function (r) { return r.json(); }).then(render).catch(function () {
    el('s-run').innerHTML = '已断开';
    el('s-run').className = 'v bad';
  });
}

function post(url, body) {
  return fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {})
  });
}

el('btn-run').onclick = function () { post('/api/run', { write: true }); setTimeout(poll, 150); };
el('btn-test').onclick = function () { post('/api/run', { write: false }); setTimeout(poll, 150); };
el('btn-restore').onclick = function () {
  if (!confirm('将移除本工具写入的 hosts 记录并恢复原有内容，确定继续？')) return;
  post('/api/restore').then(function () { setTimeout(poll, 300); });
};
el('btn-exit').onclick = function () {
  if (!confirm('退出后 hosts 中的优化记录会保留（可再次运行本工具更新），确定退出？')) return;
  post('/api/exit');
  document.body.innerHTML = '<div style="padding:60px;text-align:center;color:#7d8590;font-family:sans-serif">工具已退出，可以关闭此页面。</div>';
};
function saveSettings() {
  post('/api/settings', {
    autoMinutes: parseInt(el('sel-auto').value, 10) || 0,
    cleanOthers: el('chk-clean').checked
  });
}
el('sel-auto').onchange = saveSettings;
el('chk-clean').onchange = saveSettings;

poll();
setInterval(poll, 1000);
</script>
</body>
</html>
`
