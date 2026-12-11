/* zhexuexi-panel 面板前端：原生 JS，无外部依赖。所有数据走 /api/v1/*（契约 §3）。 */
'use strict';

/* ---------- 工具 ---------- */
const $ = (s, r) => (r || document).querySelector(s);
const $$ = (s, r) => Array.from((r || document).querySelectorAll(s));
// 安全绑定：元素不存在时静默跳过，绝不抛错（新旧 index.html 混用时新 app.js
// 引用的新元素可能不在旧页面里；单个绑定失败也不能拖垮后面的初始化）。
// on() 查整个 document；onIn() 在给定的根（弹窗/分页容器）里查。
function on(sel, ev, fn, root) { const el = $(sel, root); if (el) el.addEventListener(ev, fn); return el; }
function onIn(root, sel, ev, fn) { return on(sel, ev, fn, root); }
const esc = (v) => String(v == null ? '' : v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

function toast(msg, kind) {
  const el = document.createElement('div');
  el.className = 'toast' + (kind ? ' ' + kind : '');
  el.textContent = msg;
  const wrap = $('#toast-wrap');
  if (!wrap) return; // 容器缺失时静默丢弃，绝不抛错
  wrap.appendChild(el);
  setTimeout(() => el.remove(), 4500);
}
function fmtBytes(n) {
  n = Number(n) || 0;
  if (n < 1024) return n + ' B';
  const u = ['KB', 'MB', 'GB', 'TB'];
  let v = n, i = -1;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return v.toFixed(v >= 100 ? 0 : 2) + ' ' + u[i];
}
function fmtDur(sec) {
  sec = Math.max(0, Math.floor(Number(sec) || 0));
  const d = Math.floor(sec / 86400), h = Math.floor(sec % 86400 / 3600), m = Math.floor(sec % 3600 / 60);
  if (d > 0) return d + ' 天 ' + h + ' 小时';
  if (h > 0) return h + ' 小时 ' + m + ' 分钟';
  return m + ' 分钟';
}
function fmtDate(s) {
  if (!s) return '—';
  const d = new Date(s);
  return isNaN(d) ? String(s) : d.toLocaleDateString('zh-CN') + ' ' + d.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
}
function daysLeftText(expiry) {
  if (!expiry) return { text: '永久', cls: 'grey', days: null };
  const days = Math.ceil((new Date(expiry) - Date.now()) / 86400000);
  if (days < 0) return { text: '已到期 ' + Math.abs(days) + ' 天', cls: 'red', days };
  if (days === 0) return { text: '今天到期', cls: 'red', days };
  return { text: '剩余 ' + days + ' 天', cls: days <= 7 ? 'red' : days <= 30 ? 'yellow' : 'green', days };
}
function disabledReasonText(r) {
  // v1.4.3：手动停用的原因原文就是“手动停用”（disableUserForwardsManual
  // 传的字面量），老代码里的 'manual' 也认；其它原因沿用旧映射。
  return r === 'expired' ? '已到期' : r === 'traffic' ? '流量用完' : r === 'both' ? '流量用完且已到期' : r === 'manual' || r === '手动停用' ? '手动停用' : '';
}
function copyText(text, btn) {
  const done = () => { toast('已复制'); if (btn) { const t = btn.textContent; btn.textContent = '已复制 ✓'; setTimeout(() => { btn.textContent = t; }, 1500); } };
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(text).then(done).catch(() => fallbackCopy(text, done));
  } else fallbackCopy(text, done);
}
function fallbackCopy(text, done) {
  const ta = document.createElement('textarea');
  ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0';
  document.body.appendChild(ta); ta.select();
  // execCommand 返回 false 或抛错都算复制失败，要如实提示，不能报“已复制”：
  // 面板常是 IP＋明文 HTTP 访问，navigator.clipboard 在非安全上下文里不可用，
  // 兜底这条路就是复制成败的最后一道关。
  let ok = false;
  try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
  if (ok) done(); else toast('复制失败，请手动复制', 'err');
  ta.remove();
}
// 复制二维码图片到剪贴板（需要浏览器支持 ClipboardItem）；不支持就提示改用下载
function copyImage(dataURI, btn) {
  const done = () => { toast('二维码图片已复制'); if (btn) { const t = btn.textContent; btn.textContent = '已复制 ✓'; setTimeout(() => { btn.textContent = t; }, 1500); } };
  const fail = () => toast('浏览器不支持复制图片，请用下载保存', 'err');
  if (!window.ClipboardItem || !navigator.clipboard || !navigator.clipboard.write) { fail(); return; }
  fetch(dataURI).then((r) => r.blob()).then((blob) =>
    navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]).then(done, fail)
  ).catch(fail);
}
// 下载二维码图片为 PNG 文件（走 blob URL，各浏览器都认）
function downloadImage(dataURI, name) {
  fetch(dataURI).then((r) => r.blob()).then((blob) => {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob); a.download = name || '二维码.png'; a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 5000);
    toast('二维码图片已开始下载');
  }).catch(() => toast('下载失败，请重试', 'err'));
}
// 历史记录导出：纯文本，一行一条链接；每组先中转（/任意门）后直连，组与组之间空一行
function linksExportText(groups) {
  const parts = (groups || []).map((g) => (g.links || []).map((lk) => lk.link).join('\n')).filter((t) => t !== '');
  if (!parts.length) return '';
  return parts.join('\n\n') + '\n';
}
function linksExportFileName() {
  const d = new Date();
  const p2 = (n) => String(n).padStart(2, '0');
  return '节点链接-' + d.getFullYear() + p2(d.getMonth() + 1) + p2(d.getDate()) + '.txt';
}
function downloadTextFile(name, text) {
  const blob = new Blob([text], { type: 'text/plain;charset=utf-8' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob); a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
  toast('已导出 ' + name, 'ok');
}
function downloadFile(name, text) {
  const blob = new Blob([text], { type: 'application/json' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob); a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
}

/* ---------- API ---------- */
async function api(path, opts, noAuthRedirect) {
  const res = await fetch(path, Object.assign({ headers: { 'Content-Type': 'application/json' } }, opts || {}));
  let data = null;
  try { data = await res.json(); } catch (e) { /* 非 JSON 响应 */ }
  // 登录请求本身的 401 是“密码错了”，不是会话过期：不走过期分支，让服务端文案（账号或密码不对）原样透到登录框
  if (res.status === 401 && !noAuthRedirect) { showLogin(); throw new Error('登录已过期，请重新登录'); }
  if (res.status === 403) throw Object.assign(new Error((data && data.error) || '无权限（403）：当前 IP 不在白名单内，或会话无效'), { data });
  if (res.status === 409) throw Object.assign(new Error((data && data.error) || '正在操作，请稍等（409）'), { data });
  if (res.status === 429) throw Object.assign(new Error((data && data.error) || '请求过于频繁或登录失败过多被锁定，请稍后再试（429）'), { data });
  if (!res.ok) throw Object.assign(new Error((data && data.error) || ('请求失败（HTTP ' + res.status + '）')), { data });
  if (data && data.ok === false) throw Object.assign(new Error(data.error || '操作失败'), { data });
  return data || {};
}
async function apiPost(path, body, noAuthRedirect) { return api(path, { method: 'POST', body: JSON.stringify(body || {}) }, noAuthRedirect); }
// apiPostForm: multipart 上传（不设 Content-Type，让浏览器自己带 boundary，
// 否则后端收不到文件）。401 照样当会话过期处理。
async function apiPostForm(path, formData) {
  const res = await fetch(path, { method: 'POST', body: formData });
  let data = null;
  try { data = await res.json(); } catch (e) { /* 非 JSON 响应 */ }
  if (res.status === 401) { showLogin(); throw new Error('登录已过期，请重新登录'); }
  if (!res.ok) throw new Error((data && data.error) || ('请求失败（HTTP ' + res.status + '）'));
  if (data && data.ok === false) throw new Error(data.error || '操作失败');
  return data || {};
}

/* ---------- 弹窗 ---------- */
// 统一弹窗（v1.3.21）：全面板唯一一种弹窗样式——同一遮罩、同一卡片、同一关闭
// 方式（右上角 × 按钮 + 点遮罩关闭 + Esc 关闭）。内容包在 .modal-body 里；
// 弹窗里再有异步改写（如体检结果、中央详情）只改 .modal-body 或里面的子节点，
// 绝不整块替换 .modal，保证 × 按钮不被洗掉。
function openModal(html, wide) {
  const root = $('#modal-root');
  if (!root) return null; // 弹窗容器缺失时直接放弃，绝不抛错
  root.innerHTML = '<div class="modal-backdrop"><div class="modal' + (wide ? ' wide' : '') + '" role="dialog" aria-modal="true">' +
    '<button class="modal-x" type="button" aria-label="关闭弹窗">×</button><div class="modal-body">' + html + '</div></div></div>';
  onIn(root, '.modal-backdrop', 'click', (e) => { if (e.target.classList.contains('modal-backdrop')) closeModal(); });
  onIn(root, '.modal-x', 'click', () => closeModal());
  // 弹窗里的“关闭”按钮（data-modal-close）：以前没绑过，点了没反应
  // （1.4.88：分发记录“查看节点”弹窗底部的关闭点了两次都没关上，
  // 只能点右上角 ×；订阅转换三个带关闭按钮的弹窗同款）。
  onIn(root, '[data-modal-close]', 'click', () => closeModal());
  return $('.modal', root);
}
function closeModal() { const r = $('#modal-root'); if (r) r.innerHTML = ''; }
// v1.4.98：“!”说明弹窗单独一层（#info-note-root），不再顶掉 #modal-root
// 里的底下弹窗：打开时只填自己这一层，关时也只清空自己这一层，底下
// 的入站编辑等表单原样留着、填了一半的值不丢。右上角 ×、点遮罩、Esc
// 都只关这一层。“去教程页看完整版”仍是老行为：两层都关再跳教程页。
function openInfoNote(html) {
  const root = $('#info-note-root');
  if (!root) return openModal(html); // 容器缺失时退回老路，绝不抛错
  root.innerHTML = '<div class="modal-backdrop"><div class="modal" role="dialog" aria-modal="true">' +
    '<button class="modal-x" type="button" aria-label="关闭弹窗">×</button><div class="modal-body">' + html + '</div></div></div>';
  onIn(root, '.modal-backdrop', 'click', (e) => { if (e.target.classList.contains('modal-backdrop')) closeInfoNote(); });
  onIn(root, '.modal-x', 'click', () => closeInfoNote());
  return $('.modal', root);
}
function closeInfoNote() { const r = $('#info-note-root'); if (r) r.innerHTML = ''; }
function infoNoteOpen() { const r = $('#info-note-root'); return !!(r && r.querySelector('.modal')); }
function confirmModal(title, bodyHtml, okLabel, danger) {
  return new Promise((resolve) => {
    const m = openModal('<h2>' + esc(title) + '</h2><div>' + bodyHtml + '</div>' +
      '<div class="btn-row"><button class="btn ' + (danger ? 'danger' : '') + '" id="cf-ok" type="button">' + esc(okLabel || '确认') + '</button>' +
      '<button class="btn secondary" id="cf-cancel" type="button">取消</button></div>');
    onIn(m, '#cf-ok', 'click', () => { closeModal(); resolve(true); });
    onIn(m, '#cf-cancel', 'click', () => { closeModal(); resolve(false); });
  });
}

/* ---------- 主题 ---------- */
// v1.4.37：玻璃拟物主题加入，三档循环 玻璃→浅色→深色→玻璃；无保存值时默认
// 玻璃（不再跟随系统），已保存浅色／深色的老用户继续尊重其选择；与设置页
// “界面主题”卡片共用同一个 localStorage 键 zhexuexi-panel-theme。
// v1.4.102：七套液态玻璃主题加入（湖光／落日／深夜／云白／雾蓝／深蓝／石墨，
// 样图「液态玻璃 UI 样图」即规格），十档循环；默认主题仍是玻璃，原有三套
// 保留可切回；顶栏按钮与设置页主题弹窗共用同一键。
const THEMES = ['glass', 'light', 'dark', 'lake', 'sunset', 'night', 'pure-white', 'pure-mist', 'pure-navy', 'pure-graphite'];
const THEME_LABELS = { glass: '🥛 玻璃', light: '☀️ 浅色', dark: '🌙 深色', lake: '🌊 湖光', sunset: '🌇 落日', night: '🌌 深夜', 'pure-white': '🤍 云白', 'pure-mist': '🌫️ 雾蓝', 'pure-navy': '🔵 深蓝', 'pure-graphite': '⬛ 石墨' };
const THEME_TITLES = {
  glass: '当前：玻璃主题，点击切换到浅色',
  light: '当前：浅色主题，点击切换到深色',
  dark: '当前：深色主题，点击切换到湖光',
  lake: '当前：湖光主题，点击切换到落日',
  sunset: '当前：落日主题，点击切换到深夜',
  night: '当前：深夜主题，点击切换到云白',
  'pure-white': '当前：云白主题，点击切换到雾蓝',
  'pure-mist': '当前：雾蓝主题，点击切换到深蓝',
  'pure-navy': '当前：深蓝主题，点击切换到石墨',
  'pure-graphite': '当前：石墨主题，点击切换到玻璃',
};
const THEME_DESCS = {
  glass: '浅蓝灰底、磨砂白卡片、大圆角；顶栏常驻玻璃（默认）',
  light: '原来的浅色外观：白底、浅灰边框',
  dark: '原来的深色外观：深蓝灰底，夜间看不刺眼',
  lake: '湖光渐变底色：浅蓝到湖绿，玻璃折射最明显',
  sunset: '落日渐变底色：紫到橙红，晚霞一样的暖底',
  night: '深夜渐变底色：深蓝夜空＋星点，夜晚主题的样子',
  'pure-white': '纯色云白底色：没有渐变，干净的浅底',
  'pure-mist': '纯色雾蓝底色：没有渐变，淡淡的蓝灰',
  'pure-navy': '纯色深蓝底色：没有渐变，品牌深蓝',
  'pure-graphite': '纯色石墨底色：没有渐变，深灰',
};
function applyTheme(mode) {
  const root = document.documentElement;
  root.dataset.theme = THEMES.includes(mode) ? mode : 'glass';
  const btn = $('#theme-btn');
  if (btn) { btn.textContent = THEME_LABELS[root.dataset.theme]; btn.title = THEME_TITLES[root.dataset.theme]; }
  syncThemeCard(root.dataset.theme);
}
function initTheme() {
  const saved = localStorage.getItem('zhexuexi-panel-theme');
  applyTheme(saved || 'glass');
  on('#theme-btn', 'click', () => {
    const cur = document.documentElement.dataset.theme;
    const next = THEMES[(THEMES.indexOf(cur) + 1) % THEMES.length];
    localStorage.setItem('zhexuexi-panel-theme', next);
    applyTheme(next);
  });
  // 设置页“界面主题”卡片：只留当前主题一行＋“点击选择主题”按钮，点开
  // 弹窗选（v1.4.103：十张 radio 卡太占地方；弹窗用统一 openModal）。
  on('#theme-pick-btn', 'click', openThemePicker);
}
// v1.4.103：主题选择弹窗——十个主题选项沿用原来每项的 emoji 标题＋描述，
// 当前主题标 selected；点一项立即生效（applyTheme＋localStorage，与顶栏
// 循环按钮同一键），同步顶栏按钮文案，然后关闭弹窗回到设置页。弹窗本身走
// 统一 openModal（body 级 fixed 顶层浮层、实面玻璃，×／点遮罩／Esc 关闭；
// 关闭只关弹窗，不跳页面）。
function openThemePicker() {
  const cur = document.documentElement.dataset.theme || 'glass';
  const items = THEMES.map((v) => '<button type="button" class="radio-card theme-opt' + (v === cur ? ' selected' : '') + '" data-theme="' + v + '">' +
    '<span class="opt-title">' + THEME_LABELS[v] + '</span><div class="opt-desc">' + THEME_DESCS[v] + '</div></button>').join('');
  const m = openModal('<h2>选择界面主题</h2><p class="muted">点一个立即生效，浏览器会记住你的选择。</p>' + items);
  if (!m) return;
  $$('.theme-opt', m).forEach((b) => b.addEventListener('click', () => {
    const v = b.dataset.theme;
    if (!THEMES.includes(v)) return;
    localStorage.setItem('zhexuexi-panel-theme', v);
    applyTheme(v);
    closeModal();
  }));
}
// v1.4.103：设置页主题卡片与顶栏按钮同步（当前主题名＋描述）。
function syncThemeCard(mode) {
  const label = $('#theme-current-label');
  if (label) label.textContent = THEME_LABELS[mode] || THEME_LABELS.glass;
  const desc = $('#theme-current-desc');
  if (desc) desc.textContent = THEME_DESCS[mode] || THEME_DESCS.glass;
}
// v1.4.103：右上「新建」菜单加回来（1.4.102 按“保持原来布局”撤掉它，
// 用户 2026-12-11 明确说要留着，以最新指令为准恢复；实现从 1.4.101 原样
// 拿回）：body 级 fixed 顶层浮层＋实面玻璃＋弹簧弹出。点按钮切换；点菜单项
// 跳到对应页并关闭；点外部／Esc／滚动／缩放关闭。菜单项全是现有页面的入
// 口，不新增流程。定位按按钮自身 rect 锚到按钮下方（1.4.101 悬浮胶囊顶栏
// 与 1.4.102 满宽顶栏都适用，定位逻辑不用改）。
const LG_MENU_ITEMS = [
  { id: 'add', label: '添加落地', sub: '老一代落地，填 IP／域名与原始链接' },
  { id: 'nodes', label: '入网新节点', sub: '后端节点，生成入网令牌与安装命令' },
  { id: 'subscription', label: '新建订阅用户', sub: '先建档位与分组，再建用户发订阅' },
  { id: 'subconvert', label: '生成分发订阅', sub: '订阅转换，生成 /sc/ 分发链接' },
];
let lgMenuElCache = null;
let lgMenuOutsideWired = false;
function lgMenuEl() {
  if (lgMenuElCache) return lgMenuElCache;
  const m = document.createElement('div');
  m.className = 'lg-menu';
  m.setAttribute('role', 'menu');
  m.innerHTML = LG_MENU_ITEMS.map((it) =>
    '<button type="button" class="lg-menu-item" role="menuitem" data-lg-goto="' + it.id + '">' +
    esc(it.label) + '<small>' + esc(it.sub) + '</small></button>').join('');
  m.addEventListener('click', (e) => {
    const b = e.target.closest('[data-lg-goto]');
    if (!b) return;
    closeLgMenu();
    goto(b.dataset.lgGoto);
  });
  document.body.appendChild(m);
  lgMenuElCache = m;
  return m;
}
function lgMenuPosition() {
  const m = lgMenuElCache, btn = $('#lg-new-btn');
  if (!m || !btn) return;
  const r = btn.getBoundingClientRect();
  const w = m.offsetWidth || 218;
  m.style.left = Math.max(8, Math.min(r.right - w, window.innerWidth - w - 8)) + 'px';
  m.style.top = (r.bottom + 8) + 'px';
}
function lgMenuEsc(e) { if (e.key === 'Escape') closeLgMenu(); }
function openLgMenu() {
  const m = lgMenuEl();
  lgMenuPosition();
  m.classList.add('open');
  const btn = $('#lg-new-btn');
  if (btn) btn.setAttribute('aria-expanded', 'true');
  if (!lgMenuOutsideWired) {
    lgMenuOutsideWired = true;
    document.addEventListener('click', (e) => {
      if (!e.target.closest('.lg-menu') && !e.target.closest('#lg-new-btn')) closeLgMenu();
    });
    window.addEventListener('scroll', closeLgMenu, true);
    window.addEventListener('resize', lgMenuPosition);
    document.addEventListener('keydown', lgMenuEsc);
  }
}
function closeLgMenu() {
  if (lgMenuElCache) lgMenuElCache.classList.remove('open');
  const btn = $('#lg-new-btn');
  if (btn) btn.setAttribute('aria-expanded', 'false');
}
function initLgMenu() {
  on('#lg-new-btn', 'click', (e) => {
    e.stopPropagation();
    if (lgMenuElCache && lgMenuElCache.classList.contains('open')) closeLgMenu();
    else openLgMenu();
  });
}
// v1.4.71：手机上点选选项卡后把选中项滚进视野——选项卡行横滑时（设置 7 项、
// 教程 9/11 项），选中的那项可能在屏外、看不见；只在 ≤640px 生效（matchMedia
// 守卫），桌面端行为不变。behavior 用 auto（立刻定位），免得量测与点选后
// 还在平滑滚动。
document.addEventListener('click', (ev) => {
  if (!window.matchMedia || !window.matchMedia('(max-width: 640px)').matches) return;
  const tab = ev.target && ev.target.closest ? ev.target.closest('[role="tab"]') : null;
  if (!tab) return;
  tab.scrollIntoView({ behavior: 'auto', inline: 'nearest', block: 'nearest' });
});
/* ---------- 导航 / 路由 ---------- */
const PAGES = [
  { id: 'overview', title: '总览', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="3.5" width="7" height="7" rx="2" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><rect x="3.5" y="3.5" width="7" height="7" rx="2"/><rect x="13.5" y="3.5" width="7" height="7" rx="2"/><rect x="3.5" y="13.5" width="7" height="7" rx="2"/><rect x="13.5" y="13.5" width="7" height="7" rx="2"/></svg>' },
  { id: 'add', title: '添加落地', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="3.5" width="17" height="17" rx="4.5" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/><path d="M12 8.5v7M8.5 12h7"/></svg>' },
  { id: 'manage', title: '落地管理', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4" y="3.5" width="16" height="6.5" rx="2" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><rect x="4" y="3.5" width="16" height="6.5" rx="2"/><rect x="4" y="14" width="16" height="6.5" rx="2"/><path d="M11 6.75h5.5M11 17.25h5.5"/><path d="M7.5 6.75h.01M7.5 17.25h.01"/></svg>' },
  { id: 'nodes', title: '节点', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="18" r="2.2" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><circle cx="6" cy="6" r="2.2"/><circle cx="18" cy="6" r="2.2"/><circle cx="12" cy="18" r="2.2"/><path d="M8.2 6h7.6M6.98 7.97l4.04 8.06M17.02 7.97l-4.04 8.06"/></svg>' },
  { id: 'links', title: '节点链接', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4.5" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>' },
  { id: 'certs', title: '落地证书', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="15.5" cy="16.5" r="3" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><rect x="5" y="3.5" width="14" height="17" rx="2"/><path d="M8.5 9h7M8.5 12.5h7"/><circle cx="15.5" cy="16.5" r="3"/><path d="M14.4 16.5l.8.8 1.5-1.7"/></svg>' },
  { id: 'service', title: '服务与日志', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3.2" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><circle cx="12" cy="12" r="3.2"/><path d="M12 2.8v2.6M12 18.6v2.6M2.8 12h2.6M18.6 12h2.6M5.5 5.5l1.8 1.8M16.7 16.7l1.8 1.8M18.5 5.5l-1.8 1.8M7.3 16.7l-1.8 1.8"/></svg>' },
  { id: 'settings', title: '设置', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="9" cy="7" r="2.2" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><circle cx="15" cy="12" r="2.2" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><circle cx="8" cy="17" r="2.2" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><path d="M4 7h2.8M11.2 7H20M4 12h8.8M17.2 12H20M4 17h1.8M10.2 17H20"/><circle cx="9" cy="7" r="2.2"/><circle cx="15" cy="12" r="2.2"/><circle cx="8" cy="17" r="2.2"/></svg>' },
  { id: 'subscription', title: '订阅', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="8" r="3.5" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><circle cx="12" cy="8" r="3.5"/><path d="M4.5 20c1.2-3.6 4-5.5 7.5-5.5s6.3 1.9 7.5 5.5"/></svg>' },
  { id: 'firewall', title: '端口管理', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="5" width="17" height="14" rx="2.5" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><rect x="3.5" y="5" width="17" height="14" rx="2.5"/><g fill="currentColor" stroke="none"><circle cx="8" cy="9.8" r="1.05"/><circle cx="12" cy="9.8" r="1.05"/><circle cx="16" cy="9.8" r="1.05"/><circle cx="8" cy="14.2" r="1.05"/><circle cx="12" cy="14.2" r="1.05"/><circle cx="16" cy="14.2" r="1.05"/></g></svg>' },
  { id: 'traffic', title: '流量', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4v16h16"/><rect x="7.3" y="13" width="2.4" height="7" rx="1.2" fill="#2B7FFF" fill-opacity="0.25" stroke="none"/><rect x="11.3" y="9" width="2.4" height="11" rx="1.2" fill="#2B7FFF" fill-opacity="0.5" stroke="none"/><rect x="15.3" y="12" width="2.4" height="8" rx="1.2" fill="#2B7FFF" fill-opacity="0.85" stroke="none"/></svg>' },
  { id: 'central', title: '集中管理', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="2.5" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><circle cx="12" cy="12" r="2.5"/><circle cx="5.5" cy="5.5" r="1.8"/><circle cx="18.5" cy="5.5" r="1.8"/><circle cx="5.5" cy="18.5" r="1.8"/><circle cx="18.5" cy="18.5" r="1.8"/><path d="M10.2 10.2L6.8 6.8M13.8 10.2l3.4-3.4M10.2 13.8l-3.4 3.4M13.8 13.8l3.4 3.4"/></svg>' },
  { id: 'tutorial', title: '教程', icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4.5A2.5 2.5 0 0 1 6.5 2H12v18H6.5A2.5 2.5 0 0 0 4 22.5V4.5z" style="fill:var(--ic-fill,rgba(43,127,255,0.14))" stroke="none"/><path d="M4 4.5A2.5 2.5 0 0 1 6.5 2H12v18H6.5A2.5 2.5 0 0 0 4 22.5V4.5z"/><path d="M20 4.5A2.5 2.5 0 0 0 17.5 2H12v18h5.5a2.5 2.5 0 0 1 2.5 2.5V4.5z"/><path d="M12 2v18"/></svg>' },
];
// v1.4.84：管理面板流量看板页（只在管理面板出现，完整面板仍用老的
// 流量页）。图标复用流量页的同一支 SVG（不另写一份，1443 测试数
// icon 仍为 13 个）。
PAGES.push({ id: 'trafficdash', title: '流量', icon: PAGES.find((p) => p.id === 'traffic').icon, managerOnly: true });
PAGES.push({ id: 'subconvert', title: '订阅转换', icon: PAGES.find((p) => p.id === 'links').icon });
let currentPage = 'overview';
let landingsCache = [];
let statusCache = null;
let settingsCache = null;
let logsTimer = null;
// 管理面板模式（v1.2.8）：true = 这台面板只做集中管理；本地页全部隐藏，
// 只留集中管理、订阅、节点与设置；由 /api/v1/me 下发，设置页可切换（切完整页刷新）。
let managerOnly = false;
const MANAGER_PAGES = ['trafficdash', 'central', 'subscription', 'nodes', 'subconvert', 'tutorial', 'settings'];
function visiblePages() {
  if (!managerOnly) return PAGES.filter((p) => !p.managerOnly);
  // 管理面板模式：按 MANAGER_PAGES 的顺序排（集中管理在前，设置在后），
  // 不能直接 filter PAGES——PAGES 里设置排在集中管理前面，导航会先显示设置。
  return MANAGER_PAGES.map((id) => PAGES.find((p) => p.id === id)).filter(Boolean);
}

function buildNav() {
  const side = $('#side-nav');
  if (!side) return; // 导航容器缺失时直接跳过
  side.innerHTML = '';
  visiblePages().forEach((p) => {
    const b1 = document.createElement('button');
    b1.type = 'button'; b1.className = 'nav-item'; b1.dataset.page = p.id;
    b1.innerHTML = '<span class="ico">' + p.icon + '</span><span class="lbl">' + esc(p.title) + '</span>';
    b1.title = p.title;
    b1.addEventListener('click', () => goto(p.id));
    side.appendChild(b1);
  });
  applyNavMini(); // v1.4.43：导航重建后恢复收起态（登录后模式定了会再建一次导航）
}
// v1.4.43：导航收起——侧边栏只留图标（64px），状态记 localStorage，下次打开还生效。
const NAV_MINI_KEY = 'zhexuexi-panel-nav-mini';
function navMiniOn() { try { return localStorage.getItem(NAV_MINI_KEY) === '1'; } catch (e) { return false; } }
function applyNavMini() {
  const bar = $('#sidebar');
  const btn = $('#nav-mini-btn');
  const mini = navMiniOn();
  if (bar) bar.classList.toggle('mini', mini);
  if (btn) {
    btn.textContent = mini ? '»' : '« 收起导航';
    btn.setAttribute('aria-expanded', mini ? 'false' : 'true');
    btn.title = mini ? '展开导航' : '收起导航';
  }
}
function toggleNavMini() {
  try { localStorage.setItem(NAV_MINI_KEY, navMiniOn() ? '0' : '1'); } catch (e) { /* 忽略 */ }
  applyNavMini();
}
function initNavMini() {
  on('#nav-mini-btn', 'click', toggleNavMini);
  applyNavMini();
}
/* ---------- 手机抽屉菜单 ---------- */
function openDrawer() {
  const bar = $('#sidebar');
  if (!bar) return;
  bar.classList.add('open');
  const scrim = $('#scrim');
  if (scrim) { scrim.classList.remove('hidden'); scrim.hidden = false; }
  const btn = $('#menu-btn');
  if (btn) btn.setAttribute('aria-expanded', 'true');
  document.body.style.overflow = 'hidden';
}
function closeDrawer() {
  const bar = $('#sidebar');
  if (!bar) return;
  bar.classList.remove('open');
  const scrim = $('#scrim');
  if (scrim) { scrim.classList.add('hidden'); scrim.hidden = true; }
  const btn = $('#menu-btn');
  if (btn) btn.setAttribute('aria-expanded', 'false');
  document.body.style.overflow = '';
}
function initDrawer() {
  on('#menu-btn', 'click', () => {
    const bar = $('#sidebar');
    if (bar && bar.classList.contains('open')) closeDrawer(); else openDrawer();
  });
  on('#sidebar-close', 'click', closeDrawer);
  on('#scrim', 'click', closeDrawer);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeDrawer(); });
  window.addEventListener('resize', () => { if (window.innerWidth > 640) closeDrawer(); });
}
function goto(page) {
  if (page === 'users') page = 'subscription'; // v1.4.33：旧 #users 书签/入口统一跳订阅工作区
  closeDrawer(); // 手机上选了页面就收起抽屉；桌面端是空操作
  // 管理面板模式下本地页不存在：直接跳到流量看板
  if (managerOnly && !MANAGER_PAGES.includes(page)) page = 'trafficdash';
  currentPage = page;
  $$('.page').forEach((s) => s.classList.toggle('active', s.id === 'page-' + page));
  $$('.nav-item').forEach((b) => b.classList.toggle('active', b.dataset.page === page));
  const def = PAGES.find((p) => p.id === page);
  const title = $('#page-title');
  if (title) title.textContent = def ? def.title : '总览';
  if (location.hash !== '#' + page) history.replaceState(null, '', '#' + page);
  window.scrollTo(0, 0);
  loadPage(page);
}
function loadPage(page) {
  stopLogsTimer();
  if (page === 'overview') return loadOverview();
  else if (page === 'manage') return loadManage();
  else if (page === 'nodes') { loadNodes(); loadRelayRoutes(); return loadNodeCerts(); }
  else if (page === 'links') return loadLinks();
  else if (page === 'certs') return loadCerts();
  else if (page === 'service') return loadService();
  else if (page === 'settings') return loadSettingsPage();
  else if (page === 'subscription' || page === 'users') return loadSubscriptionPage();
  else if (page === 'firewall') return loadFirewall();
  else if (page === 'traffic') return loadTrafficPage();
  else if (page === 'trafficdash') return loadTrafficDash();
  else if (page === 'subconvert') return loadSubConvert();
  else if (page === 'central') return loadCentral();
  else if (page === 'tutorial') return loadTutorialPage();
  return Promise.resolve();
}
function stopLogsTimer() { if (logsTimer) { clearInterval(logsTimer); logsTimer = null; } }

/* ---------- 登录 ---------- */
function hideLoading() {
  const lv = $('#loading-view');
  if (lv) { lv.classList.add('hidden'); lv.hidden = true; }
}
function showLogin() {
  // class 与 hidden 属性一起切：只靠 class 的话，style.css 加载失败时两边会堆在一起
  hideLoading();
  const app = $('#app'), login = $('#login-view');
  if (app) { app.classList.add('hidden'); app.hidden = true; }
  if (login) { login.classList.remove('hidden'); login.hidden = false; }
  loadLoginPublic();
}
function showApp() {
  hideLoading();
  const app = $('#app'), login = $('#login-view');
  if (login) { login.classList.add('hidden'); login.hidden = true; }
  if (app) { app.classList.remove('hidden'); app.hidden = false; }
}

// 登录页公开信息（v1.3.21）：公告与签名走公开接口读，不走登录会话；
// 公告用 textContent 输出（纯文本，不解析 HTML），没设置就不显示；
// 签名设置了就替换副标题，没设置就留服务端渲染的默认文案不动。
// 拉不到（网络问题/接口异常）就静默跳过，不影响登录。
async function loadLoginPublic() {
  const noticeBox = $('#login-notice'), sub = $('#login-sub');
  if (!noticeBox && !sub) return;
  let d = null;
  try {
    const r = await fetch('/api/v1/public-info');
    if (!r.ok) return;
    d = await r.json();
  } catch (e) { return; }
  if (!d) return;
  if (noticeBox) {
    const notice = (d.login_notice || '').trim();
    if (!notice) { noticeBox.classList.add('hidden'); noticeBox.hidden = true; }
    else { noticeBox.textContent = d.login_notice; noticeBox.classList.remove('hidden'); noticeBox.hidden = false; }
  }
  if (sub) {
    const sig = (d.login_signature || '').trim();
    if (sig) sub.textContent = d.login_signature;
  }
}
// 显隐切换：class 与 hidden 属性一起切（只靠 class 的话，style.css 加载失败时会堆在一起）
function setVisible(el, show) {
  if (!el) return;
  el.classList.toggle('hidden', !show);
  el.hidden = !show;
}
// 刷新当前页（弹窗里的续期/续量/编辑等操作完调它：人在哪页就刷哪页，不硬跳管理页）
function refreshCurrentPage() { return loadPage(currentPage); }
// 落地显示名：有名称用名称，没有用落地地址（后端 status 的 name 字段已按这个规则给）
function displayNameOf(l) { return (l && (l.name || l.cert_domain || l.domain || l.landing)) || ''; }
async function checkMe() {
  try {
    const me = await api('/api/v1/me');
    const userEl = $('#side-user');
    if (userEl) userEl.textContent = me.username || 'admin';
    if (me.version) { const verEl = $('#side-version'); if (verEl) verEl.textContent = me.version; }
    // v1.4.41：顶栏本机 IP 不再依赖总览页——登录时 /api/v1/me 已带
    // machine_ip（handleMe），在这里顺手填上；管理面板模式下总览页
    // 隐藏、loadOverview 永远不跑，之前顶栏一直是“—”。
    if (me.machine_ip) { const ipEl = $('#machine-ip'); if (ipEl) ipEl.textContent = me.machine_ip; }
    // v1.4.90：顶栏机器状态紧凑条同样不依赖总览页——登录时顺手取一次
    // /api/v1/monitor，管理与完整模式都显示、各页都显示。
    loadTopbarMachine();
    managerOnly = !!me.manager_only;
    buildNav(); // 模式定了才建导航：管理面板只显示集中管理与设置
    showApp();
    const hash = (location.hash || '').replace('#', '');
    // v1.4.84：管理面板默认打开流量看板页（完整面板仍默认总览）。
    goto(visiblePages().some((p) => p.id === hash) ? hash : (managerOnly ? 'trafficdash' : 'overview'));
    return true;
  } catch (e) {
    showLogin();
    return false;
  }
}
// 整页重载的小包装：生产行为与直接调 location.reload() 完全一致，
// 包一层只是方便 jsdom 测试截住调用再断言（jsdom 的 location.reload
// 是不可重定义的自有属性，没法直接打桩）。
function reloadPage() { location.reload(); }
function initLogin() {
  on('#login-form', 'submit', async (e) => {
    e.preventDefault();
    const username = $('#login-user').value.trim();
    const password = $('#login-pass').value;
    // 二次验证开着时，第二步才填验证码：第一步服务端返回 need_totp，
    // 展开验证码输入框，等用户再提交一次（账号密码留在框里，不用重填）。
    const totpRow = $('#login-totp-row');
    const code = (totpRow && !totpRow.hidden) ? $('#login-totp').value.trim() : '';
    if (!username || !password) { $('#login-error').textContent = '请输入用户名和密码'; $('#login-error').classList.remove('hidden'); return; }
    const btn = $('#login-btn'); btn.disabled = true; btn.textContent = '登录中…';
    $('#login-error').classList.add('hidden'); $('#login-locked').classList.add('hidden');
    try {
      const r = await apiPost('/api/v1/login', { username, password, code: code || undefined }, true);
      if (r && r.need_totp) {
        setVisible(totpRow, true);
        $('#login-totp').focus();
        return;
      }
      $('#login-pass').value = '';
      const t = $('#login-totp'); if (t) t.value = '';
      // 登录成功后重载一次页面：标签页里跑的可能是升级前的旧版 app.js
      //（index.html/app.js 虽然都发 no-cache，但只对新请求有效，管不到
      // 已经跑起来的旧 bundle）。重载后浏览器重新拉最新版；重载后会话
      // 已建立，不会再走登录提交，不会循环。need_totp 那路（只展开验证
      // 码框）与登录失败不走这里，不重载。
      if (await checkMe()) reloadPage();
    } catch (err) {
      const msg = String(err.message || '');
      if (msg.indexOf('429') >= 0 || msg.indexOf('锁定') >= 0 || msg.indexOf('locked') >= 0) $('#login-locked').classList.remove('hidden');
      const box = $('#login-error');
      if (msg.indexOf('验证码') >= 0) box.textContent = '验证码不对，请重试';
      else if (msg.indexOf('401') >= 0 || msg.indexOf('账号或密码') >= 0 || msg.indexOf('用户名或密码') >= 0) box.textContent = '用户名或密码错误，请重试';
      else box.textContent = msg;
      box.classList.remove('hidden');
    } finally { btn.disabled = false; btn.textContent = '登录'; }
  });
  on('#logout-btn', 'click', async () => {
    try { await apiPost('/api/v1/logout', {}); } catch (e) { /* 忽略 */ }
    showLogin();
  });
}

/* ---------- 状态灯 / 用量条 ---------- */
function statusBadge(l) {
  if (l.disabled) return '<span class="badge grey">已停用' + (disabledReasonText(l.disabled_reason) ? '（' + disabledReasonText(l.disabled_reason) + '）' : '') + '</span>';
  if (l.online === false) return '<span class="badge red">离线</span>';
  if (l.online === true) return '<span class="badge green">在线</span>';
  return '<span class="badge grey">未知</span>';
}
/* ---------- 落地延迟显示（v1.1.11） ---------- */
// 在线只显示毫秒数（延迟高不高不做红黄判定，避免误判），后面跟上次探测时间；
// 离线标红并写清失败原因（超时 / 拒绝连接 / DNS 解析失败等），后面同样跟上次探测时间；
// 还没探测过显示“尚未探测”。
function latencyHtml(l) {
  const when = l.latency_checked_at ? ' <span class="small">（上次探测 ' + esc(fmtDate(l.latency_checked_at)) + '）</span>' : '';
  if (l.online === true) return esc(l.latency_ms == null ? '—' : l.latency_ms + ' ms') + when;
  if (l.online === false) return '<span style="color:var(--red)">' + esc(l.latency_error || '离线') + '</span>' + when;
  return '— <span class="small">（尚未探测）</span>';
}
function trafficBarHtml(l) {
  const t = l.traffic || {};
  // v1.3.32：agent 在线时流量是节点侧推来的总量，标来源。
  const src = l.metering_source === 'agent' ? ' · 节点侧' : '';
  // v1.3.40：倍率不是 1 时标出来（订阅用量已按倍率折算）。
  const mult = (l.traffic_multiplier && l.traffic_multiplier !== 1) ? ' · 倍率 ×' + l.traffic_multiplier : '';
  if (!t.limit_bytes) return '<div class="bar-row"><span>流量：不限' + src + mult + '</span><span>' + fmtBytes(t.used_bytes || 0) + ' 已用</span></div>';
  const pct = Math.min(100, Number(t.pct) || 0);
  const cls = pct >= 100 ? 'bad' : pct >= 80 ? 'warn' : '';
  const mode = t.limit_mode === 'monthly' ? '按月' : '总量';
  return '<div class="bar-row"><span>流量（' + mode + '）' + src + mult + '</span><span>' + pct + '% · ' + fmtBytes(t.used_bytes || 0) + ' / ' + fmtBytes(t.limit_bytes) + '</span></div>' +
    '<div class="bar"><i class="' + cls + '" style="width:' + pct + '%"></i></div>';
}
function certBadge(days) {
  if (days == null) return '<span class="badge grey">未知</span>';
  if (days < 0) return '<span class="badge red">已过期 ' + Math.abs(days) + ' 天</span>';
  if (days < 7) return '<span class="badge red">剩余 ' + days + ' 天</span>';
  if (days < 30) return '<span class="badge yellow">剩余 ' + days + ' 天</span>';
  return '<span class="badge green">剩余 ' + days + ' 天</span>';
}
function linksHtml(links, qr) {
  if (!links || !links.length) return '<p class="muted">暂无链接。</p>';
  // 组内链接太多时只展开前 6 条，其余收起，避免一张卡片无限长
  const SHOW = 6;
  let h = '';
  links.forEach((lk, i) => {
    if (i === SHOW) h += '<div class="extra-links hidden">';
    h += '<div class="link-box"><div class="small">' + esc(lk.label || '链接') + '</div><code>' + esc(lk.link) + '</code>' +
      '<div class="btn-row"><button class="btn secondary sm" type="button" data-copy="' + esc(lk.link) + '">复制链接</button></div></div>';
  });
  if (links.length > SHOW) h += '</div><div class="btn-row"><button class="btn secondary sm" type="button" data-expand-links="' + (links.length - SHOW) + '">展开其余 ' + (links.length - SHOW) + ' 条链接</button></div>';
  if (qr) {
    h += '<div class="qr-wrap">';
    Object.keys(qr).forEach((k) => {
      if (qr[k]) h += '<figure data-qr="' + esc(qr[k]) + '"><img src="' + esc(qr[k]) + '" alt="' + esc(k) + ' 二维码"><figcaption>' + esc(k) + ' 二维码</figcaption>' +
        '<div class="btn-row"><button class="btn secondary sm" type="button" data-copy-img>复制图片</button>' +
        '<button class="btn secondary sm" type="button" data-download-img="' + esc(qrFileName(k)) + '">下载图片</button></div></figure>';
    });
    h += '</div>';
  }
  return h;
}
// 二维码下载文件名：标签只留字母数字中文横线，如 中转-二维码.png
function qrFileName(label) {
  const s = String(label || '链接').replace(/[^\w\u4e00-\u9fa5-]+/g, '');
  return (s || '链接') + '-二维码.png';
}
// 事件委托：所有 data-copy 按钮
document.addEventListener('click', (e) => {
  const b = e.target.closest('[data-copy]');
  if (b) copyText(b.dataset.copy, b);
  const ci = e.target.closest('[data-copy-img]');
  if (ci) { const f = ci.closest('figure'); if (f && f.dataset.qr) copyImage(f.dataset.qr, ci); }
  const di = e.target.closest('[data-download-img]');
  if (di) { const f = di.closest('figure'); if (f && f.dataset.qr) downloadImage(f.dataset.qr, di.dataset.downloadImg); }
  const g = e.target.closest('[data-goto]');
  if (g) goto(g.dataset.goto);
  const x = e.target.closest('[data-expand-links]');
  if (x) {
    const box = x.closest('.card, .central-link-body, .modal-body');
    const extra = box ? box.querySelector('.extra-links') : null;
    if (!extra) return;
    const nowHidden = extra.classList.toggle('hidden');
    x.textContent = nowHidden ? '展开其余 ' + x.dataset.expandLinks + ' 条链接' : '收起';
  }
});

/* ---------- 总览 ---------- */
async function loadOverview() {
  loadMachineCard(); // 机器状态卡片独立加载，总览其他部分失败也不影响它
  try {
    const s = await api('/api/v1/status');
    statusCache = s;
    landingsCache = s.landings || [];
    const r = s.realm || {};
    $('#overview-stats').innerHTML =
      statCard('realm 状态', r.running ? '<span class="dot green"></span>运行中' : '<span class="dot red"></span>未运行', '版本 ' + esc(r.version || '—')) +
      statCard('已运行时间', fmtDur(r.uptime_seconds || 0), 'BBR：' + (r.bbr ? '已开启' : '未开启')) +
      statCard('落地数量', String(landingsCache.length) + ' 个', '分流：80 ' + (s.share80 ? '分流中' : '直通') + ' / 443 ' + (s.share443 ? '分流中' : '直通')) +
      statCard('面板版本', esc(s.panel_version || '—'), '端口默认 11111，可在设置里改');
    renderLandingCards();
    // v1.3.20：落地列表搜索（输入即过滤，回到第 1 页）。
    wireListSearch('#landing-search', (q) => { landingSearch = q; overviewPage = 1; renderLandingCards(); });
    // 空状态文案：中转还没装（status 带 note）时提示加第一个落地会自动装中转；
    // 中转已装但一个落地都没有时只提示去添加落地。
    if (!landingsCache.length) {
      if (s.note) {
        $('#overview-empty').innerHTML = '中转还没装好，也没有落地节点。<br>去「添加落地」加第一个落地，中转会自动装好。<br><button class="btn" type="button" data-goto="add" style="margin-top:10px">＋ 添加第一个落地</button>';
      } else {
        $('#overview-empty').innerHTML = '还没有落地节点，去「添加落地」加第一个吧。';
      }
    }
    if (s.panel_version) $('#side-version').textContent = s.panel_version;
    // v1.4.25：顶栏显示本机 IP（status 回的 machine_ip，优先公网 IP）。
    if (s.machine_ip) { const ipEl = $('#machine-ip'); if (ipEl) ipEl.textContent = s.machine_ip; }
  } catch (e) {
    $('#overview-stats').innerHTML = '<div class="card"><div class="error-box">总览加载失败：' + esc(e.message) + '</div></div>';
  }
  // 更新横幅（上次更新后的体检结果）
  try {
    const st = await api('/api/v1/settings');
    settingsCache = st;
    if (st.update_available) {
      $('#update-banner').innerHTML = '<div class="warn-box">发现新版本 ' + esc(st.latest_version || '') + '（当前 ' + esc(st.version || '') + '），去「设置 → 检查更新」可以更新。更新只重启面板，不影响转发。</div>';
    } else $('#update-banner').innerHTML = '';
  } catch (e) { /* 设置读不到不阻塞总览 */ }
}
function statCard(label, value, sub) {
  return '<div class="card"><div class="stat-label">' + esc(label) + '</div><div class="stat-num" style="font-size:22px">' + value + '</div><div class="small">' + esc(sub || '') + '</div></div>';
}
/* ---------- 机器状态卡片（总览顶部） ---------- */
async function loadMachineCard() {
  const wrap = $('#machine-card');
  if (!wrap) return;
  try {
    const m = await api('/api/v1/monitor');
    renderMachineCard(m);
  } catch (e) { wrap.innerHTML = ''; }
}
function renderMachineCard(m) {
  const wrap = $('#machine-card');
  if (!wrap) return;
  const st = (m && m.stats) || {};
  const alerts = (m && m.alerts) || {};
  const row = (label, pct, sub, key) => {
    const lvl = alerts[key] || 'ok';
    const badge = lvl === 'critical' ? '<span class="badge red">严重</span>' : lvl === 'warn' ? '<span class="badge yellow">警告</span>' : '<span class="badge green">正常</span>';
    const cls = lvl === 'critical' ? 'bad' : lvl === 'warn' ? 'warn' : '';
    const shown = pct == null ? '—' : (Math.round(pct * 10) / 10) + '%';
    return '<div class="card"><div style="display:flex;justify-content:space-between;gap:8px;flex-wrap:wrap"><div class="stat-label">' + esc(label) + '</div>' + badge + '</div>' +
      '<div class="stat-num" style="font-size:22px">' + shown + '</div>' +
      '<div class="small">' + esc(sub || '') + '</div>' +
      '<div class="bar"><i class="' + cls + '" style="width:' + Math.min(100, Number(pct) || 0) + '%"></i></div></div>';
  };
  const diskSub = '根分区：共 ' + fmtBytes(st.disk_total_bytes || 0) + '，可用 ' + fmtBytes(st.disk_free_bytes || 0);
  const memSub = '共 ' + fmtBytes(st.mem_total_bytes || 0) + '，可用 ' + fmtBytes(st.mem_avail_bytes || 0);
  const cpuSub = '1 分钟平均负载 ' + (st.cpu_load1 == null ? '—' : st.cpu_load1) + ' / ' + (st.cpu_cores || '—') + ' 核';
  wrap.innerHTML = '<h2 style="margin-top:4px">机器状态</h2><div class="grid cols-3">' +
    row('磁盘（根分区）', st.disk_pct, diskSub, 'disk') +
    row('内存', st.mem_pct, memSub, 'mem') +
    row('CPU 负载（1 分钟平均负载 / 核心数）', st.cpu_pct, cpuSub, 'cpu') + '</div>';
}
/* ---------- 顶栏机器状态紧凑条（1.4.90，跟本机 IP 同一行） ---------- */
// 总览页的三张大卡片放不进 60px 的顶栏，这里只取一行紧凑条：磁盘 % ·
// 内存 % · CPU 负载（1 分钟平均／核数），圆点颜色按 /api/v1/monitor 返回的
// 级别标（正常绿／警告黄／严重红，判定与总览卡片同一套）。管理与完整模式
// 都显示、各页都显示；登录时取一次、点顶栏刷新时再取一次，不新增后台轮询。
// 取不到就留空、不报错；窄屏下整条隐藏（与本机 IP 同款处理）。
async function loadTopbarMachine() {
  const wrap = $('#topbar-machine');
  if (!wrap) return;
  try {
    const m = await api('/api/v1/monitor');
    renderTopbarMachine(m);
  } catch (e) { wrap.innerHTML = ''; }
}
function renderTopbarMachine(m) {
  const wrap = $('#topbar-machine');
  if (!wrap) return;
  const st = (m && m.stats) || {};
  const alerts = (m && m.alerts) || {};
  const pct = (v) => (v == null ? '—' : (Math.round(v * 10) / 10) + '%');
  const dot = (key) => {
    const lvl = alerts[key] || 'ok';
    return '<span class="tm-dot' + (lvl === 'critical' ? ' critical' : lvl === 'warn' ? ' warn' : '') + '"></span>';
  };
  const cpu = (st.cpu_load1 == null ? '—' : st.cpu_load1) + '/' + (st.cpu_cores || '—');
  wrap.innerHTML =
    '<span class="tm-item" title="磁盘（根分区）：共 ' + esc(fmtBytes(st.disk_total_bytes || 0)) + '，可用 ' + esc(fmtBytes(st.disk_free_bytes || 0)) + '">' + dot('disk') + '磁盘 ' + pct(st.disk_pct) + '</span>' +
    '<span class="tm-item" title="内存：共 ' + esc(fmtBytes(st.mem_total_bytes || 0)) + '，可用 ' + esc(fmtBytes(st.mem_avail_bytes || 0)) + '">' + dot('mem') + '内存 ' + pct(st.mem_pct) + '</span>' +
    '<span class="tm-item" title="CPU：1 分钟平均负载 ' + esc(String(st.cpu_load1 == null ? '—' : st.cpu_load1)) + ' / ' + esc(String(st.cpu_cores || '—')) + ' 核">' + dot('cpu') + 'CPU ' + cpu + '</span>';
}
// 紧凑卡片分页：每页 12 张（桌面 3 列 × 4 行），与列表分页每页 20 条区分开
const CARD_PAGE_SIZE = 12;
function paginateCards(list, page) {
  const total = list.length;
  const totalPages = Math.max(1, Math.ceil(total / CARD_PAGE_SIZE));
  const cur = Math.min(Math.max(page || 1, 1), totalPages);
  return { slice: list.slice((cur - 1) * CARD_PAGE_SIZE, cur * CARD_PAGE_SIZE), total, totalPages, cur };
}
// 小卡片一行流量文字：已用 / 上限（百分比），不限只显示已用
function trafficMiniText(l) {
  const t = l.traffic || {};
  // v1.3.32：agent 在线时卡片流量是节点侧推来的总量，标来源免得和中转侧混淆。
  const src = l.metering_source === 'agent' ? ' · 节点侧' : '';
  // v1.3.40：倍率不是 1 时标出来。
  const mult = (l.traffic_multiplier && l.traffic_multiplier !== 1) ? ' · 倍率 ×' + l.traffic_multiplier : '';
  if (!t.limit_bytes) return '不限 · 已用 ' + fmtBytes(t.used_bytes || 0) + src + mult;
  return fmtBytes(t.used_bytes || 0) + ' / ' + fmtBytes(t.limit_bytes) + '（' + (Math.min(100, Number(t.pct) || 0)) + '%）' + src + mult;
}
// 紧凑小卡片：只显示名称、在线状态、模式、证书剩余天数、流量已用/上限、到期；
// 点小卡片弹完整卡片弹窗；右上角小“编辑”按钮直接开编辑弹窗（点它不弹完整卡片）
function landingMiniCard(l, relayAddr) {
  const exp = daysLeftText(l.expiry);
  return '<div class="mini-card' + (l.online === false ? ' offline' : '') + '" data-mini="' + l.index + '" role="button" tabindex="0">' +
    '<div class="mini-top"><h3>' + esc(displayNameOf(l)) + '</h3>' + statusBadge(l) + '</div>' +
    '<div class="mini-row"><span>模式</span><b>' + (l.mode === 'door' ? '任意门' : '标准') + '</b></div>' +
    '<div class="mini-row"><span>证书</span><b>' + certBadge(l.cert_days_left) + '</b></div>' +
    '<div class="mini-row"><span>流量</span><b>' + esc(trafficMiniText(l)) + '</b></div>' +
    '<div class="mini-row"><span>到期</span><b><span class="badge ' + exp.cls + '">' + esc(exp.text) + '</span></b></div>' +
    '<div class="btn-row"><button class="btn secondary sm" type="button" data-mini-edit="' + l.index + '">编辑</button>' +
    '<button class="btn secondary sm" type="button" data-mini-open="' + l.index + '">详情</button>' +
    '<button class="btn secondary sm" type="button" data-mini-sub="' + l.index + '">订阅</button></div></div>';
}
// 完整卡片内容（弹窗里用）：全部字段 + 链接/二维码 + 全部操作按钮
function landingDetailHtml(l, relayAddr) {
  const exp = daysLeftText(l.expiry);
  const ports = (l.ports || []).map((p) => esc(p.proto) + ' ' + esc(p.listen) + '→' + esc(p.remote)).join('、') || '—';
  let h = '<div style="display:flex;justify-content:space-between;gap:8px;flex-wrap:wrap">' +
    '<h2>' + esc(displayNameOf(l)) + '</h2>' + statusBadge(l) + '</div>' +
    '<div class="kv"><span>落地</span><b>' + esc(l.landing) + '</b></div>' +
    '<div class="kv"><span>监听端口</span><b>' + ports + '</b></div>' +
    '<div class="kv"><span>类型</span><b>' + esc(l.mode_note || '—') + '</b></div>' +
    '<div class="kv"><span>模式</span><b>' + modeText(l, relayAddr) + '</b></div>' +
    '<div class="kv"><span>延迟</span><b>' + latencyHtml(l) + '</b></div>' +
    '<div class="kv"><span>证书</span><b>' + certBadge(l.cert_days_left) + ' · ' + esc(l.renew_mode || '') + '</b></div>' +
    '<div class="kv"><span>到期</span><b><span class="badge ' + exp.cls + '">' + esc(exp.text) + '</span>' + (l.expiry ? '（' + esc(fmtDate(l.expiry)) + '）' : '') + '</b></div>' +
    '<div style="margin-top:10px">' + trafficBarHtml(l) + '</div>' +
    ((l.subnodes && l.subnodes.length) ? '<div class="small">子节点：' + l.subnodes.map((sn) => esc(sn.domain)).join('、') + '</div>' : '');
  if (l.subnodes && l.subnodes.length) {
    h += '<h3 style="margin-top:14px">子节点（同一落地机上的多个节点，共用一条转发）</h3>' +
      l.subnodes.map((sn) =>
        '<div class="kv"><span>🔹 ' + esc(sn.domain) + '</span><span><button class="btn ghost sm" type="button" data-del-sub="' + esc(sn.domain) + '" data-idx="' + l.index + '">删除该节点</button></span></div>').join('');
  }
  h += '<h3 style="margin-top:14px">节点链接</h3>';
  if (l.links && l.links.length) h += linksHtml(l.links, l.qr);
  else h += '<p class="muted">还没存原始节点链接，卡片上拼不出中转链接。</p><div class="btn-row"><button class="btn secondary sm" type="button" data-paste-orig="' + l.index + '">粘贴原始链接生成中转链接</button></div>';
  h += '<div class="btn-row">' +
    '<button class="btn secondary sm" type="button" data-addnode="' + l.index + '">＋ 给落地加节点</button>' +
    '<button class="btn secondary sm" type="button" data-sub-landing="' + l.index + '">订阅</button>' +
    '<button class="btn secondary sm" type="button" data-renew="' + l.index + '">续期</button>' +
    '<button class="btn secondary sm" type="button" data-addtraffic="' + l.index + '">续量</button>' +
    '<button class="btn secondary sm" type="button" data-trafficset="' + l.index + '">流量限制</button>' +
    '<button class="btn sm" type="button" data-edit="' + l.index + '">编辑</button>' +
    '<button class="btn secondary sm" type="button" data-goto="links">查看链接</button>' +
    '<button class="btn secondary sm" type="button" data-goto="certs">落地证书</button>' +
    '<button class="btn danger sm" type="button" data-del="' + l.index + '">删除（进回收站）</button></div>';
  return h;
}
// 点小卡片弹完整卡片弹窗；弹窗里的操作按钮走同一套函数
function showLandingDetail(l) {
  const relayAddr = (statusCache && statusCache.relay_addr) || '';
  const m = openModal(landingDetailHtml(l, relayAddr) +
    '<div class="btn-row"><button class="btn secondary" id="detail-close" type="button">关闭</button></div>');
  if (!m) return;
  onIn(m, '#detail-close', 'click', closeModal);
  $$('[data-addnode]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); addNodeWizard(Number(b.dataset.addnode)); }));
  $$('[data-sub-landing]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); openIndMergedCreateModal([{ panel: 'local', landing: Number(b.dataset.subLanding) }]); }));
  $$('[data-renew]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); renewLanding(Number(b.dataset.renew)); }));
  $$('[data-addtraffic]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); addTraffic(Number(b.dataset.addtraffic)); }));
  $$('[data-trafficset]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); trafficSettings(Number(b.dataset.trafficset)); }));
  $$('[data-edit]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); editLanding(Number(b.dataset.edit)); }));
  $$('[data-del]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); deleteLanding(Number(b.dataset.del)); }));
  $$('[data-paste-orig]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); pasteOrigLink(Number(b.dataset.pasteOrig)); }));
  $$('[data-del-sub]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); deleteSubnode(Number(b.dataset.idx), b.dataset.delSub); }));
  $$('[data-goto]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); goto(b.dataset.goto); }));
}
// 给一组小卡片容器接点击事件：点卡片弹详情，点“编辑”直接开编辑弹窗
function wireMiniCards(wrap) {
  $$('[data-mini]', wrap).forEach((card) => {
    card.addEventListener('click', (e) => {
      if (e.target.closest('[data-mini-edit]') || e.target.closest('[data-mini-open]') || e.target.closest('[data-mini-sub]')) return;
      const l = landingsCache.find((x) => x.index === Number(card.dataset.mini));
      if (l) showLandingDetail(l);
    });
    card.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        const l = landingsCache.find((x) => x.index === Number(card.dataset.mini));
        if (l) showLandingDetail(l);
      }
    });
  });
  $$('[data-mini-edit]', wrap).forEach((b) => b.addEventListener('click', (e) => { e.stopPropagation(); editLanding(Number(b.dataset.miniEdit)); }));
  $$('[data-mini-open]', wrap).forEach((b) => b.addEventListener('click', (e) => {
    e.stopPropagation();
    const l = landingsCache.find((x) => x.index === Number(b.dataset.miniOpen));
    if (l) showLandingDetail(l);
  }));
  $$('[data-mini-sub]', wrap).forEach((b) => b.addEventListener('click', (e) => {
    e.stopPropagation();
    openIndMergedCreateModal([{ panel: 'local', landing: Number(b.dataset.miniSub) }]);
  }));
}
let overviewPage = 1;
function modeText(l, relayAddr) {
  if (l.mode === 'door') return '任意门模式' + (relayAddr ? '（中转地址：' + esc(relayAddr) + '）' : '');
  return '标准模式';
}
let landingSearch = ''; // v1.3.20：落地列表搜索关键词（分页前先过滤）
function renderLandingCards(page) {
  if (page) overviewPage = page;
  const wrap = $('#landing-cards');
  $('#overview-empty').classList.toggle('hidden', landingsCache.length > 0);
  if (!landingsCache.length) { wrap.innerHTML = ''; return; }
  // v1.4.35（P1-10）：总览只留最近 6 个落地（搜索后仍只取前 6 个匹配项），
  // 完整列表只在落地管理页；下面常驻“查看全部 → 落地管理”链接。
  const filtered = landingsCache.filter((l) => matchSubText(landingSearch, [displayNameOf(l), l.landing, l.domain, l.cert_domain]));
  if (!filtered.length) { wrap.innerHTML = '<div class="empty">没有匹配的落地，换个关键词试试。</div>'; return; }
  const relayAddr = (statusCache && statusCache.relay_addr) || '';
  const shown = filtered.slice(0, 6);
  wrap.innerHTML = shown.map((l) => landingMiniCard(l, relayAddr)).join('') +
    '<div class="btn-row"><button class="btn secondary" type="button" data-goto="manage">查看全部（' + filtered.length + ' 个）→ 落地管理</button></div>';
  wireMiniCards(wrap);
}

/* ---------- 一键体检 + 一键修复 ---------- */
// 体检结果走统一弹窗（v1.3.21）：以前是服务页行内卡片，现在点“体检”弹弹窗，
// 异步回来的结果只写弹窗里的 .modal-body，右上角 × 不会被洗掉。
function initCheck() {
  on('#check-btn', 'click', async () => {
    const m = openModal('<h2>体检结果</h2><p class="muted">体检中，请稍候…</p>');
    if (!m) return;
    const body = m.querySelector('.modal-body');
    try {
      const c = await apiPost('/api/v1/check', {});
      let h = '<h2>体检结果</h2>';
      (c.sections || []).forEach((sec) => {
        h += '<h3 style="margin-top:12px">' + esc(sec.name) + ' <span class="badge ' + (sec.status === 'pass' ? 'green' : sec.status === 'warn' ? 'yellow' : 'red') + '">' + esc(sec.status) + '</span></h3>';
        (sec.items || []).forEach((it) => {
          h += '<div class="kv"><span>' + (it.level === 'pass' ? '✅' : it.level === 'warn' ? '⚠️' : '❌') + ' ' + esc(it.message) + '</span></div>';
        });
      });
      const issues = c.issues || [];
      if (issues.length) {
        h += '<h3 style="margin-top:12px">发现的问题（一键修复）</h3>';
        issues.forEach((is, i) => {
          // v1.3.46：只有可修复的才画“一键修复”按钮；没有修复办法的
          // （fix=manual，如指纹不一致）改成“查看原因”按钮。
          const fixable = is.fix && is.fix !== 'manual';
          h += '<div class="kv"><span>❌ ' + esc(is.message || is.code) + '</span><span><button class="btn sm" type="button" data-fix="' + i + '">' + (fixable ? '一键修复' : '查看原因') + '</button></span></div>';
        });
        body.dataset.issues = JSON.stringify(issues);
      } else h += '<div class="ok-box" style="margin-top:12px">全部正常，没有发现问题。</div>';
      body.innerHTML = h;
      $$('[data-fix]', body).forEach((b) => b.addEventListener('click', () => {
        const is = JSON.parse(body.dataset.issues)[Number(b.dataset.fix)];
        if (is.fix && is.fix !== 'manual') fixIssue(is); else viewIssue(is);
      }));
    } catch (e) {
      body.innerHTML = '<div class="error-box">体检失败：' + esc(e.message) + '</div>';
    }
  });
}
// “查看原因”按钮（v1.3.46）：没有一键修复办法的问题，直接弹原因文案，
// 不发修复请求（以前点“一键修复”会调后端拿 400 / 误 toast“修复已执行”）。
function viewIssue(issue) {
  if (!issue) return;
  openModal('<h2>问题原因</h2><p>' + esc(issue.message || issue.code) + '</p><p class="muted">这个问题没有一键修复办法，请按上面原因手动处理。</p>');
}
async function fixIssue(issue) {
  if (!issue) return;
  if (issue.fix === 'manual_renew') { toast('该问题需要手动续签，请到「落地证书」页按六步引导操作'); goto('certs'); return; }
  if (issue.fix === 'choose_share') {
    const ok = await confirmModal('端口冲突', '<p>该问题需要选择分流方式。请到「添加落地」重新提交，提交时端口冲突会弹出方式选择。</p>', '去添加落地');
    if (ok) goto('add');
    return;
  }
  try {
    const r = await apiPost('/api/v1/fix', { issue_code: issue.code, landing: issue.landing });
    if (r.need_choice) { toast('需要先选择分流方式，请到「添加落地」重新提交'); goto('add'); return; }
    // v1.3.46：后端回 need_manual（tls_unreachable 定位到 realm 之外的原因等）
    // 时展示原因 + 指引，绝不再 toast“修复已执行”。
    if (r.need_manual) {
      await confirmModal('需要手动处理', '<p>' + esc(r.reason || issue.message || issue.code) + '</p>' + (r.guide ? '<p class="muted">指引：' + esc(r.guide) + '</p>' : ''), '知道了');
      return;
    }
    toast('修复已执行：' + (r.msg || issue.code), 'ok');
    loadOverview();
  } catch (e) { toast('修复失败：' + e.message, 'err'); }
}

/* ---------- 添加落地（含端口冲突方式选择） ---------- */
function initAddForm() {
  const preset = $('#add-preset');
  if (!preset) return; // 添加落地表单不在旧页面里时直接跳过
  const syncPreset = () => {
    const sbWrap = $('#sb-mode-wrap');
    if (sbWrap) sbWrap.classList.toggle('hidden', preset.value !== '2');
    const cpWrap = $('#custom-ports-wrap');
    if (cpWrap) cpWrap.classList.toggle('hidden', preset.value !== '3');
  };
  preset.addEventListener('change', syncPreset); syncPreset();
  const modeSel = $('#add-mode');
  const syncMode = () => {
    const w = $('#add-relay-addr-wrap');
    if (w) w.classList.toggle('hidden', !modeSel || modeSel.value !== 'door');
  };
  if (modeSel) { modeSel.addEventListener('change', syncMode); syncMode(); }
  on('#add-duration', 'change', (e) => {
    const w = $('#duration-custom-wrap');
    if (w) w.classList.toggle('hidden', e.target.value !== 'custom');
  });
  on('#add-form', 'submit', async (e) => {
    e.preventDefault();
    const payload = buildAddPayload();
    if (!payload) return;
    await submitAdd(payload, null);
  });
}
// 流量倍率取值（v1.3.40）：空着 = 1；须在 0.1–100 之间，否则报错返回 null。
function parseTrafficMultiplier(el) {
  if (!el) return 1;
  const raw = el.value.trim();
  if (raw === '') return 1;
  const v = Number(raw);
  if (!v || v < 0.1 || v > 100) { toast('流量倍率填 0.1–100，默认 1', 'err'); return null; }
  return v;
}
function buildAddPayload() {
  const landing = $('#add-landing').value.trim();
  const certDomain = $('#add-cert-domain').value.trim();
  if (!landing) { toast('请填写落地 IP 或域名', 'err'); return null; }
  if (!/^[A-Za-z0-9.-]+$/.test(landing)) { toast('落地 IP 或域名格式不正确', 'err'); return null; }
  if (certDomain && !/^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/.test(certDomain)) { toast('证书域名格式不正确，如 example.com', 'err'); return null; }
  const preset = $('#add-preset').value;
  let customPorts = '';
  if (preset === '3') {
    customPorts = $('#add-custom-ports').value.trim();
    if (!customPorts) { toast('自定义端口必填，如 443,8388', 'err'); return null; }
    if (!/^[\d,: ]+$/.test(customPorts)) { toast('自定义端口格式不正确，只能是数字、逗号和冒号', 'err'); return null; }
  }
  let duration = Number($('#add-duration').value) || 0;
  if ($('#add-duration').value === 'custom') {
    duration = Number($('#add-duration-custom').value) || 0;
    if (duration < 1 || duration > 3650) { toast('自定义天数请填 1–3650', 'err'); return null; }
  }
  const trafficGb = Number($('#add-traffic').value) || 0;
  if (trafficGb < 0) { toast('流量上限不能为负', 'err'); return null; }
  const speed = Number($('#add-speed').value) || 0;
  if (speed < 0) { toast('限速不能为负', 'err'); return null; }
  const mult = parseTrafficMultiplier($('#add-traffic-multiplier'));
  if (mult == null) return null;
  const mode = $('#add-mode') ? $('#add-mode').value : 'standard';
  const relayAddr = (mode === 'door' && $('#add-relay-addr')) ? $('#add-relay-addr').value.trim() : '';
  const name = $('#add-name') ? $('#add-name').value.trim() : '';
  if (name && name.length > 64) { toast('名称不能超过 64 字', 'err'); return null; }
  const origLink = $('#add-orig-link') ? $('#add-orig-link').value.trim() : '';
  if (origLink && !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(origLink)) { toast('原始节点链接格式不正确，需以 vless://、trojan://、ss://、vmess://、hysteria2://、anytls:// 或 tuic:// 开头', 'err'); return null; }
  const linkName = $('#add-link-name') ? $('#add-link-name').value.trim() : '';
  if (linkName && linkName.length > 64) { toast('节点名称不能超过 64 字', 'err'); return null; }
  return {
    landing, preset, mode,
    name: name || undefined,
    orig_link: origLink || undefined,
    link_name: linkName || undefined,
    relay_addr: relayAddr || undefined,
    sb_mode: preset === '2' ? $('#add-sb-mode').value : undefined,
    custom_ports: customPorts || undefined,
    want_udp: $('#add-want-udp').checked,
    cert_domain: certDomain || undefined,
    cert_mode: $('#add-cert-mode') ? $('#add-cert-mode').value : undefined,
    duration_days: duration,
    traffic_limit_bytes: Math.round(trafficGb * 1073741824),
    traffic_limit_mode: trafficGb > 0 ? $('#add-traffic-mode').value : undefined,
    traffic_multiplier: mult,
    speed_limit_mbps: speed,
  };
}
async function submitAdd(payload, shareChoice) {
  const btn = $('#add-submit'); btn.disabled = true; btn.textContent = '添加中，请稍候…';
  try {
    const body = Object.assign({}, payload);
    if (shareChoice) { body.share_mode = shareChoice.mode; if (shareChoice.overrides) body.listen_overrides = shareChoice.overrides; }
    const r = await apiPost('/api/v1/landings', body);
    if (r.need_choice) { await showShareChoice(r, payload); return; }
    openModal('<h2>✅ 落地添加成功</h2>' +
      (r.door_note ? '<div class="warn-box">' + esc(r.door_note) + '</div>' : '') +
      ((r.qr && Object.keys(r.qr).length) ? '' : '<p class="muted">二维码生成失败，仅显示链接。</p>') +
      linksHtml(r.links, r.qr));
    toast('落地添加成功', 'ok');
    loadOverview();
    // v1.4.31（P0-7）：成功后清空添加表单，免得关掉结果弹窗后还留在添加页、
    // 表单里还是刚填的全套值、再点一次就重复建一个。reset 回到 HTML 默认值，
    // 再触发三个联动 select 的 change 把条件显示区（sing-box／自定义端口／
    // 任意门地址／自定义天数）同步回隐藏态。
    const addForm = $('#add-form');
    if (addForm) {
      addForm.reset();
      ['#add-preset', '#add-mode', '#add-duration'].forEach((s) => { const el = $(s); if (el) el.dispatchEvent(new Event('change')); });
    }
  } catch (e) {
    const msg = String(e.message || '');
    // 后端也可能把 need_choice 放在错误体里
    toast('添加失败：' + msg, 'err');
  } finally { btn.disabled = false; btn.textContent = '提交并添加落地'; }
}
async function showShareChoice(resp, payload, submitFn) {
  // submitFn 可选：不传时走本地提交（submitAdd）；集中管理传自己的提交函数
  // （调主面板代理接口），复用同一个分流选择弹窗。
  const options = resp.options || [];
  const conflicts = (resp.conflicts || []).join('、') || '端口冲突';
  const m = openModal('<h2>端口冲突，请选择处理方式</h2>' +
    '<p>以下端口已被占用：<b>' + esc(conflicts) + '</b>。请选择一种方式继续添加：</p>' +
    '<div id="share-opts">' + options.map((o) =>
      '<label class="radio-card" data-opt="' + esc(o.id) + '"><input type="radio" name="share-mode" value="' + esc(o.id) + '"> ' +
      '<span class="opt-title">' + esc(o.title) + '</span><div class="opt-desc">' + esc(o.desc || '') + '</div></label>').join('') + '</div>' +
    '<div id="share-overrides" class="hidden"><label>高位监听端口 <button type="button" class="info-btn" data-info="h99" aria-label="查看说明">!</button><span class="hint" hidden>方式 1 需要：把被占端口改到高位端口，如 80→10080、443→10443</span></label>' +
    '<input id="override-80" placeholder="80 → 10080（可空）"><input id="override-443" placeholder="443 → 10443（可空）" style="margin-top:8px"></div>' +
    '<div class="btn-row"><button class="btn" id="share-ok" type="button">按此方式继续添加</button>' +
    '<button class="btn secondary" id="share-cancel" type="button">取消</button></div>');
  $$('.radio-card', m).forEach((card) => card.addEventListener('click', () => {
    $$('.radio-card', m).forEach((c) => c.classList.remove('selected'));
    card.classList.add('selected');
    const v = card.dataset.opt;
    $('#share-overrides', m).classList.toggle('hidden', v !== '1');
  }));
  onIn(m, '#share-cancel', 'click', closeModal);
  onIn(m, '#share-ok', 'click', async () => {
    const sel = $('input[name="share-mode"]:checked', m);
    if (!sel) { toast('请先选择一种方式', 'err'); return; }
    const overrides = {};
    const o80 = $('#override-80', m).value.trim(), o443 = $('#override-443', m).value.trim();
    if (sel.value === '1') {
      if (o80) { const n = Number(o80); if (n < 1 || n > 65535) { toast('10080 这类高位端口请填 1–65535', 'err'); return; } overrides['80'] = n; }
      if (o443) { const n = Number(o443); if (n < 1 || n > 65535) { toast('10443 这类高位端口请填 1–65535', 'err'); return; } overrides['443'] = n; }
    }
    closeModal();
    const choice = { mode: sel.value, overrides: Object.keys(overrides).length ? overrides : undefined };
    if (submitFn) { await submitFn(choice); return; }
    await submitAdd(payload, choice);
  });
}

/* ---------- 落地管理 ---------- */
let managePage = 1;
let manageSearch = ''; // v1.4.35（P1-10）：落地管理页搜索词，与总览同一套字段
async function loadManage(page) {
  if (page) managePage = page;
  const wrap = $('#manage-list');
  try {
    const s = await api('/api/v1/status');
    statusCache = s;
    landingsCache = s.landings || [];
    if (!landingsCache.length) { wrap.innerHTML = '<div class="empty">还没有落地节点。</div>'; }
    else {
      // v1.4.35（P1-10）：落地管理页补上与总览相同的搜索框（名称/地址/证书域名），
      // 完整列表只放这里；与总览同一套 landingMiniCard＋paginateCards。
      const filtered = landingsCache.filter((l) => matchSubText(manageSearch, [displayNameOf(l), l.landing, l.domain, l.cert_domain]));
      if (!filtered.length) { wrap.innerHTML = '<div class="empty">没有匹配的落地，换个关键词试试。</div>'; }
      else {
      // 与总览同一套紧凑小卡片：点卡片弹完整卡片（子节点删除等操作都在弹窗里）
      const pg = paginateCards(filtered, managePage);
      managePage = pg.cur;
      const relayAddr = s.relay_addr || '';
      wrap.innerHTML = '<div class="landing-grid">' + pg.slice.map((l) => landingMiniCard(l, relayAddr)).join('') + '</div>' +
        pagerHtml(pg.total, pg.cur, pg.totalPages, 'mgcards', { suppressSize: true });
      wireMiniCards(wrap);
      if (pg.totalPages > 1) wirePager(wrap, 'mgcards', pg.cur, pg.totalPages, (p) => loadManage(p));
      }
    }
  } catch (e) {
    wrap.innerHTML = '<div class="card"><div class="error-box">加载失败：' + esc(e.message) + '</div></div>';
  }
  loadRecycle();
  // v1.4.35（P1-10）：落地管理页搜索框只绑一次（wireListSearch 有 dataset.wired 守卫）。
  wireListSearch('#manage-search', (q) => { manageSearch = q; managePage = 1; loadManage(); });
}
let recyclePage = 1;
async function loadRecycle(page) {
  if (page) recyclePage = page;
  const wrap = $('#recycle-list');
  try {
    const r = await api('/api/v1/recycle');
    const items = r.items || r.recycle || [];
    if (!items.length) { wrap.innerHTML = '<div class="empty">回收站是空的。</div>'; return; }
    const pg = paginate(items, recyclePage);
    recyclePage = pg.cur;
    wrap.innerHTML = pg.slice.map((it) => '<div class="card" style="margin-bottom:12px"><div class="kv"><span>落地</span><b>' + esc(it.landing || '') + '（' + esc(it.domain || '') + '）</b></div>' +
      '<div class="kv"><span>删除时间</span><b>' + esc(fmtDate(it.deleted_at)) + '</b></div>' +
      '<div class="kv"><span>可恢复至</span><b>' + esc(fmtDate(it.expires_at || it.restore_before)) + '</b></div>' +
      '<div class="btn-row"><button class="btn sm" type="button" data-restore="' + esc(it.id || it.recycle_id || '') + '">恢复</button>' +
      '<button class="btn danger sm" type="button" data-purge="' + esc(it.id || it.recycle_id || '') + '">彻底删除</button></div></div>').join('') + pagerHtml(pg.total, pg.cur, pg.totalPages, 'recycle');
    $$('[data-restore]', wrap).forEach((b) => b.addEventListener('click', async () => {
      try { await apiPost('/api/v1/recycle/' + encodeURIComponent(b.dataset.restore) + '/restore', {}); toast('已恢复，去「落地管理」查看', 'ok'); loadManage(); }
      catch (e) { toast('恢复失败：' + e.message, 'err'); }
    }));
    $$('[data-purge]', wrap).forEach((b) => b.addEventListener('click', async () => {
      const ok = await confirmModal('彻底删除', '<p>彻底删除后该落地无法再从回收站恢复（只清面板记录）。确定吗？</p>', '彻底删除', true);
      if (!ok) return;
      try { await api('/api/v1/recycle/' + encodeURIComponent(b.dataset.purge), { method: 'DELETE' }); toast('已彻底删除', 'ok'); loadManage(); }
      catch (e) { toast('删除失败：' + e.message, 'err'); }
    }));
    if (pg.totalPages > 1 || pg.total > 10) wirePager(wrap, 'recycle', pg.cur, pg.totalPages, (p) => loadRecycle(p));
  } catch (e) {
    wrap.innerHTML = '<div class="empty">回收站不可用：' + esc(e.message) + '</div>';
  }
}
/* ---------- 节点（轻量节点后端，v1.4.0 切片 1） ---------- */
function nodeHealthLabel(h) {
  if (h === 'online') return '在线';
  if (h === 'offline') return '离线';
  return '尚未入网';
}
// 健康圆点（v1.4.5）：在线绿点、离线红点、尚未入网灰点；与文字同义，
// 颜色只做一眼区分，不替代文字（色弱用户仍能读文字）。
// v1.4.8：在线绿点改成呼吸式（.dot.green.pulse，CSS 脉动动画），
// 列表与详情弹窗都走这个函数，一处改全覆盖；红点与灰点保持静态。
function nodeHealthDot(h) {
  if (h === 'online') return '<span class="dot green pulse"></span>';
  if (h === 'offline') return '<span class="dot red"></span>';
  return '<span class="dot grey"></span>';
}
// 列表健康标题（v1.4.6）：优先跟上报健康（backend_health.status），
// 而不是只看最后拉配置的时间（n.health）。agent 还在拉配置但 Xray
// 停了时，标题应显示红字“Xray 未运行”，而不是绿“在线”——
// 1.4.5 真机实测：详情已红、列表标题仍绿，两边打架。
function nodeListHealth(n) {
  const bh = n.backend_health || {};
  if (bh.status === 'online') return { status: 'online', label: '在线' };
  if (bh.status === 'offline') {
    if ((bh.detail || '').indexOf('Xray 未运行') === 0) return { status: 'offline', label: 'Xray 未运行' };
    return { status: 'offline', label: '离线' };
  }
  // 没上报过：回退到 LastSeen 口径（n.health）。
  if (n.health === 'online') return { status: 'online', label: '在线' };
  if (n.health === 'offline') return { status: 'offline', label: '离线' };
  return { status: 'never', label: '尚未入网' };
}
function nodeListHealthHtml(n) {
  const h = nodeListHealth(n);
  return nodeHealthDot(h.status) + esc(h.label);
}
let nodesCache = []; // v1.4.12：节点列表全量缓存（搜索／分页都在前端做，不新加后端接口）
let nodesPage = 1;
let nodesSearch = '';
let nodesPageSize = 10; // v1.4.12：每页条数，10／20／50／100，默认 10
// v1.4.14：列表视图切换（卡片↔列表）：节点与证书各记一个选择，
// localStorage 键与设置页／twin 模式同款 zhexuexi-panel-* 前缀；
// 读不到／值不对／隐私模式存不了都回默认卡片视图。
const NODES_VIEW_KEY = 'zhexuexi-panel-nodes-view';
const CERTS_VIEW_KEY = 'zhexuexi-panel-certs-view';
function loadListView(key) {
  try { const v = localStorage.getItem(key); return v === 'list' || v === 'card' ? v : 'card'; } catch (e) { return 'card'; }
}
function saveListView(key, v) {
  try { localStorage.setItem(key, v); } catch (e) { /* 存不了就每次回卡片 */ }
}
let nodesView = loadListView(NODES_VIEW_KEY);
let certsView = loadListView(CERTS_VIEW_KEY);
// syncViewToggle 切换按钮的文案与 aria-pressed：卡片视图时按钮写
// “列表视图”（点一下切过去），列表视图时写“卡片视图”。
function syncViewToggle(btnId, view) {
  const b = $(btnId);
  if (!b) return;
  b.textContent = view === 'list' ? '卡片视图' : '列表视图';
  b.setAttribute('aria-pressed', view === 'list' ? 'true' : 'false');
}
// applyListViewClass 列表容器在两种视图间切 class：卡片视图用
// .nodes-grid（方形小卡片网格），列表视图用 .list-view（紧凑行）。
function applyListViewClass(wrap, view) {
  if (!wrap) return;
  wrap.classList.toggle('nodes-grid', view === 'card');
  wrap.classList.toggle('list-view', view === 'list');
}
// 前端列表按指定条数切页（节点列表每页条数可选，不沿用 PAGE_SIZE=20；
// 总页数变少、当前页越界时自动落到最后一页，与 paginate 同口径）。
function paginateSize(list, page, size) {
  const total = list.length;
  const per = Math.max(1, Number(size) || 10);
  const totalPages = Math.max(1, Math.ceil(total / per));
  const cur = Math.min(Math.max(page || 1, 1), totalPages);
  return { slice: list.slice((cur - 1) * per, cur * per), total, totalPages, cur };
}
// 紧凑小卡片（v1.4.12）：照抄 landingMiniCard 那套 .mini-card（顶行
// 名字＋健康、下面几行 mini-row、底部 btn-row 四个小按钮），v1.4.13 起
// 排成方形小卡片网格（#nodes-list 加 nodes-grid 类，见 style.css）。
// 健康标题与圆点走 nodeListHealthHtml（1.4.6 口径：跟上报健康走，
// Xray 未运行时标题就是“Xray 未运行”；圆点与文字的相邻写法别改，
// test-1406／1408 靠它断言）；“上报健康”行保留完整 detail（1.4.4 的
// 回归断言要读它）；“入网”行不单列——没入网时健康标题就是“尚未入网”。
// 节点四个操作按钮（v1.4.14：卡片与列表行共用同一套，免得两边 drift）：
// 详情／入站模板／重新生成令牌／删除，data-* 属性与 wireNodeCardButtons
// 绑的四种一致，行里点了一样生效。v1.4.18：第三个按钮改短叫“重新生成
// 令牌”（卡片 280px 宽要一行排下四个；点开后的二次确认标题仍是全名
// “重新生成入网令牌”，见 wireNodeCardButtons）。
function nodeActionButtons(n) {
  return '<button class="btn secondary sm" type="button" data-nodedetail="' + esc(String(n.id)) + '" data-detailname="' + esc(n.name || '') + '">详情</button>' +
    '<button class="btn secondary sm" type="button" data-inbounds="' + esc(String(n.id)) + '" data-inbname="' + esc(n.name || '') + '" data-inbaddr="' + esc(n.address || '') + '">入站模板</button>' +
    '<button class="btn secondary sm" type="button" data-regen="' + esc(String(n.id)) + '" data-regenname="' + esc(n.name || '') + '">重新生成令牌</button>' +
    '<button class="btn danger sm" type="button" data-delnodes="' + esc(String(n.id)) + '" data-delname="' + esc(n.name || '') + '">删除</button>';
}
// 版本比较（v1.4.53，与后端 isNewerVersion 同口径）：去 v 前缀、按段数字
// 比，缺失段按 0 算；解析失败回落字符串比较。不要直接字符串比较版本号
// （"0.1.9" > "0.1.13" 是字符串比较的经典坑）。
function compareVersions(a, b) {
  const pa = String(a || '').trim().replace(/^v/, '').split('.');
  const pb = String(b || '').trim().replace(/^v/, '').split('.');
  const n = Math.max(pa.length, pb.length);
  for (let i = 0; i < n; i++) {
    const x = parseInt(pa[i] || '0', 10);
    const y = parseInt(pb[i] || '0', 10);
    if (Number.isNaN(x) || Number.isNaN(y)) {
      const s = String(a || '').localeCompare(String(b || ''));
      return s < 0 ? -1 : (s > 0 ? 1 : 0);
    }
    if (x !== y) return x < y ? -1 : 1;
  }
  return 0;
}
// isAgentBehind：节点 agent 版本落后于目标版本时标提醒。目标为空、
// 当前版本为空（从未上报过）时都不标——没上报过不等于落后，别误报。
function isAgentBehind(current, target) {
  const t = String(target || '').trim();
  const c = String(current || '').trim();
  if (!t || !c) return false;
  return compareVersions(t, c) > 0;
}
// agentVersionCell：卡片／列表行／详情弹窗共用的 agent 版本格——落后时
// 在版本号后加“需升级”提醒与目标版本。
function agentVersionCell(n) {
  const v = esc(n.agent_version || '—');
  if (!isAgentBehind(n.agent_version, n.target_agent_version)) return v;
  return v + ' <span class="badge yellow">需升级</span> <span class="muted small">目标 ' + esc(n.target_agent_version) + '</span>';
}
// nodeV6Badge 节点列表 v6 角标（v1.4.79）：上报过 v6 的节点名字旁挂
// IPv6 角标，没 v6 的不显示。行数据 ipv6 来自 nodeRowForList 顶层字段。
function nodeV6Badge(n) {
  return String(n.ipv6 || '').trim() ? ' <span class="badge blue">IPv6</span>' : '';
}
function nodeMiniCard(n) {
  const h = nodeListHealth(n);
  return '<div class="mini-card static' + (h.status === 'offline' ? ' offline' : '') + '" data-node-card="' + esc(String(n.id)) + '">' +
    '<div class="mini-top"><h3>' + esc(n.name || '') + nodeV6Badge(n) + '<span class="nowrap">（' + esc(n.address || '') + '）</span></h3><span>' + nodeListHealthHtml(n) + '</span></div>' +
    '<div class="mini-row"><span>上报健康</span><b>' + esc((n.backend_health && n.backend_health.detail) || '尚未上报') + '</b></div>' +
    '<div class="mini-row"><span>agent 版本</span><b>' + agentVersionCell(n) + '</b></div>' +
    '<div class="mini-row"><span>已应用配置版本</span><b>' + esc(String(n.config_version == null ? '—' : n.config_version)) + '</b></div>' +
    '<div class="mini-row"><span>最后在线</span><b>' + esc(n.last_seen ? fmtDate(n.last_seen) : '—') + '</b></div>' +
    '<div class="btn-row">' + nodeActionButtons(n) + '</div></div>';
}
// 节点列表行（v1.4.14，列表视图）：紧凑行，一行一条；卡片里的信息
// 一个不少（名称、地址、健康、上报健康、agent 版本、已应用配置版本、
// 最后在线、四个操作按钮），只是横向排。健康标题与圆点仍走
// nodeListHealthHtml（1.4.6 口径，Xray 未运行时标题就是“Xray 未运行”）。
function nodeListRow(n) {
  return '<div class="list-row" data-node-row="' + esc(String(n.id)) + '">' +
    '<span class="cell cell-name">' + esc(n.name || '') + nodeV6Badge(n) + '</span>' +
    '<span class="cell">' + esc(n.address || '') + '</span>' +
    '<span class="cell">' + nodeListHealthHtml(n) + '</span>' +
    '<span class="cell cell-wrap"><span class="muted">上报健康：</span>' + esc((n.backend_health && n.backend_health.detail) || '尚未上报') + '</span>' +
    '<span class="cell"><span class="muted">agent 版本：</span>' + agentVersionCell(n) + '</span>' +
    '<span class="cell"><span class="muted">已应用配置版本：</span>' + esc(String(n.config_version == null ? '—' : n.config_version)) + '</span>' +
    '<span class="cell"><span class="muted">最后在线：</span>' + esc(n.last_seen ? fmtDate(n.last_seen) : '—') + '</span>' +
    '<span class="btn-row">' + nodeActionButtons(n) + '</span></div>';
}
// 节点列表渲染（v1.4.12）：先按搜索词过滤（节点名／地址，前端本地过滤），
// 再按每页条数切页；搜索后总页数跟着变，当前页越界时 paginateSize 会
// 落到最后一页。分页条复用 pagerHtml（上一页／下一页／页码／跳至第 N 页）。
function renderNodesList() {
  const wrap = $('#nodes-list');
  if (!wrap) return;
  // v1.4.14：按记住的视图切容器 class 与切换按钮文案（默认卡片视图）。
  applyListViewClass(wrap, nodesView);
  syncViewToggle('#nodes-view-toggle', nodesView);
  if (!nodesCache.length) { wrap.innerHTML = '<div class="empty">还没有节点。上面填名字与地址，生成入网令牌后去新落地机上跑安装命令。</div>'; return; }
  const filtered = nodesCache.filter((n) => matchSubText(nodesSearch, [n.name, n.address]));
  if (!filtered.length) { wrap.innerHTML = '<div class="empty">没有匹配的节点，换个关键词试试。</div>'; return; }
  const pg = paginateSize(filtered, nodesPage, nodesPageSize);
  nodesPage = pg.cur;
  wrap.innerHTML = pg.slice.map((n) => nodesView === 'list' ? nodeListRow(n) : nodeMiniCard(n)).join('') + pagerHtml(pg.total, pg.cur, pg.totalPages, 'nodes', { suppressSize: true });
  if (pg.totalPages > 1) wirePager(wrap, 'nodes', pg.cur, pg.totalPages, (p) => { nodesPage = p; renderNodesList(); });
  wireNodeCardButtons(wrap);
}
function wireNodeCardButtons(wrap) {
  $$('[data-nodedetail]', wrap).forEach((b) => b.addEventListener('click', () => openNodeDetailModal(Number(b.dataset.nodedetail), b.dataset.detailname)));
  $$('[data-inbounds]', wrap).forEach((b) => b.addEventListener('click', () => loadNodeInbounds(Number(b.dataset.inbounds), b.dataset.inbname, b.dataset.inbaddr)));
  $$('[data-regen]', wrap).forEach((b) => b.addEventListener('click', async () => {
    // v1.4.12：重新生成入网令牌先弹二次确认（与删除节点同一个
    // confirmModal）。文案按 node_backend.go 核过：令牌一次性、30 分钟
    // 有效（nodeBackendJoinTokenTTL）；入网时令牌换长期 mTLS 客户端证书
    // 后即作废（handleNodeBackendJoin），之后拉配置走证书、不走令牌；
    // 重新生成只改 JoinTokenHash／JoinTokenExpires（handleNodesRegenJoinToken），
    // 已入网的节点不受影响。
    const ok = await confirmModal('重新生成入网令牌：' + (b.dataset.regenname || b.dataset.regen),
      '<p>重新生成后，旧的入网令牌立即作废；已入网的节点不受影响，照常用（节点入网时已用令牌换过长期 mTLS 客户端证书，之后拉配置走证书，不走令牌）；新令牌 30 分钟内有效，只用于重装节点时入网。</p>', '重新生成', false);
    if (!ok) return;
    try {
      const r2 = await apiPost('/api/v1/nodes/' + encodeURIComponent(b.dataset.regen) + '/join-token', {});
      showNodesOnce(r2.join_token || '', r2.install_command || '');
      toast('已重新生成入网令牌，旧令牌立即作废', 'ok');
    } catch (e) { toast('重新生成失败：' + e.message, 'err'); }
  }));
  $$('[data-delnodes]', wrap).forEach((b) => b.addEventListener('click', () => deleteNode(b.dataset.delnodes, b.dataset.delname)));
}
async function loadNodes() {
  const wrap = $('#nodes-list');
  if (!wrap) return;
  try {
    const r = await api('/api/v1/nodes');
    nodesCache = r.nodes || [];
    renderNodesList();
    // v1.4.59：节点列表刷新时，统计页正开着就跟着刷新（节点增删后数字别留旧的）。
    if (nodesTabCurrent === 'stats') loadNodeStats();
    // 路由行里的目标节点名靠 nodesCache 对地址：节点到了就重画一次路由行。
    if (relayRoutesCache.length) renderRelayRoutes();
  } catch (e) {
    wrap.innerHTML = '<div class="card"><div class="error-box">加载失败：' + esc(e.message) + '</div></div>';
  }
}
function showNodesOnce(token, cmd) {
  const box = $('#nodes-once');
  if (!box) return;
  $('#nodes-once-token').value = token;
  $('#nodes-once-cmd').value = cmd;
  box.classList.remove('hidden'); box.hidden = false;
  window.scrollTo(0, 0);
}
// 节点详情弹窗（v1.4.4，切片 4）：上报健康块＋流量块（本期按人合计、
// 各入站总量）。数字全部来自 agent 的 60 秒上报，面板不主动探节点；
// 失联时显示上次数据，不清零。
// 节点详情弹窗的 HTML（v1.4.19，切片 9）：openNodeDetailModal（本机）与
// openCentralNodeDetail（远程代理）共用——两边接口形状一致（节点行＋
// 入站＋流量＋健康），抽出来免得两份 drift。改文案只改这里。
// 订阅链接模式（v1.4.25）：后端订阅 twin 链接按节点配——direct 只出
// 直连（A），relay 只出中转（B），both 两条都出；空值默认 both。
// 链接名本身只带 -A／-B 后缀，不出现「中转」「直连」；这两个词只在
// 设置界面的说明文字里出现。
function normalizeLinkMode(v) { return v === 'direct' || v === 'relay' || v === 'both' ? v : 'both'; }
function linkModeLabel(v) { return v === 'direct' ? '仅 A' : v === 'relay' ? '仅 B' : 'A 和 B'; }
// 订阅级链接模式（v1.4.27）：空值＝跟随节点（按节点模式出），显式值
// 优先于节点级。与节点级 normalizeLinkMode 不同——这里空值是合法值，
// 不能归一化成 both；列表里缺字段的老记录也按跟随节点显示。
function normalizeSubLinkMode(v) { return v === 'direct' || v === 'relay' || v === 'both' ? v : ''; }
function subLinkModeLabel(v) { return v === 'direct' ? '仅 A' : v === 'relay' ? '仅 B' : v === 'both' ? 'A 和 B' : '跟随节点'; }
function subLinkModeOptions(selected) {
  const cur = normalizeSubLinkMode(selected);
  return '<option value=""' + (cur === '' ? ' selected' : '') + '>跟随节点（默认）</option>' +
    '<option value="direct"' + (cur === 'direct' ? ' selected' : '') + '>仅 A 直连</option>' +
    '<option value="relay"' + (cur === 'relay' ? ' selected' : '') + '>仅 B 中转</option>' +
    '<option value="both"' + (cur === 'both' ? ' selected' : '') + '>A 和 B 都出</option>';
}
// 入站上游三档（v1.4.51）：follow＝跟随节点（默认）、custom＝自定义上游、
// direct＝直连。老数据没 upstream_mode 时按旧 upstream 开关算：没设
// 过／开＝跟随节点，关＝直连（与后端 normalizeUpstreamMode 同口径）。
function inboundUpstreamMode(inb) {
  const m = String((inb || {}).upstream_mode || '').trim();
  if (m === 'follow' || m === 'custom' || m === 'direct') return m;
  return (inb.upstream === undefined || !!inb.upstream) ? 'follow' : 'direct';
}
// 出口 IP 版本（v1.4.99）：auto＝自动（默认）、v4＝只用 IPv4、
// v6＝只用 IPv6；老数据没 egress_ip_version 时按 auto（与后端
// normalizeEgressIPVersion 同口径）。只在走上游（follow／custom）
// 的入站上有意义，直连入站不显示。
function inboundEgressVersion(inb) {
  const v = String((inb || {}).egress_ip_version || '').trim();
  return v === 'v4' || v === 'v6' ? v : 'auto';
}
function egressVersionLabel(v) {
  return v === 'v4' ? '只用 IPv4' : v === 'v6' ? '只用 IPv6' : '自动';
}
// upstreamCapLookup 在探测表里找一条上游的探测结果（v1.4.99）：
// caps 是 [{host, port, ipv6, udp}]，按 host:port 匹配（地址忽略
// 大小写与首尾空格）；找不到返回 null＝未探测到，按不支持处理。
function upstreamCapLookup(caps, host, port) {
  const h = String(host || '').trim().toLowerCase();
  const p = Number(port) || 0;
  if (!h || !p) return null;
  const list = Array.isArray(caps) ? caps : [];
  return list.find((c) => c && String(c.host || '').trim().toLowerCase() === h && Number(c.port) === p) || null;
}
// egressV6Check “只用 IPv6”这档能不能选（v1.4.99）：节点与上游
// 都有 v6 才能选，否则返回 {ok:false, reason}（前端据此置灰选项
// 并写明原因；原因文案是通用说法，不写具体节点名、IP、域名或数值）。
// mode 是入站上游档位（follow／custom／direct）；host／port 是生效
// 的上游地址端口（follow 用节点上配的，custom 用表单里填的）。
function egressV6Check(mode, host, port, nodeIPv6, caps) {
  if (mode === 'direct') return { ok: false, reason: '直连入站不用选出口 IP 版本' };
  if (!String(nodeIPv6 || '').trim()) return { ok: false, reason: '节点没有 IPv6 地址' };
  if (mode === 'custom' && (!String(host || '').trim() || !Number(port))) return { ok: false, reason: '先填自定义上游地址与端口' };
  if (mode === 'follow' && !String(host || '').trim()) return { ok: false, reason: '节点没配上游' };
  const cap = upstreamCapLookup(caps, host, port);
  if (!cap) return { ok: false, reason: '上游还没上报探测结果' };
  if (!cap.ipv6) return { ok: false, reason: '上游不支持 IPv6' };
  return { ok: true, reason: '' };
}
// upstreamCapLabel 一条探测结果的文案（v1.4.99）：cap 为 null＝
// 未探测（自动档按只用 IPv4）；否则 IPv6 与 UDP 各一项，支持／不支持。
function upstreamCapLabel(cap) {
  if (!cap) return '未探测（自动按只用 IPv4）';
  return 'IPv6：' + (cap.ipv6 ? '支持' : '不支持') + '；UDP：' + (cap.udp ? '支持' : '不支持');
}
// upstreamCapsLabel 整张探测表的文案（v1.4.99，节点详情页用）：
// 空表＝从没收到过，显示“未探测”；否则每条上游一行地址端口加两项结果。
function upstreamCapsLabel(caps) {
  const list = Array.isArray(caps) ? caps : [];
  if (!list.length) return '未探测（等节点上报）';
  return list.map((c) => String(c.host || '') + ':' + (c.port || '—') + '（IPv6：' + (c.ipv6 ? '支持' : '不支持') + '，UDP：' + (c.udp ? '支持' : '不支持') + '）').join('；');
}
// 一条入站的SOCKS5上游出口文案（v1.4.51，v1.4.61 改文案）：卡片SOCKS5上游出口行与
// 详情汇总共用。upHost 是节点级上游地址（空＝没配）；跟随节点且节点没
// 配上游时是直连（未配上游）；显式选直连时是直连（不走代理）。
function inboundUpstreamLabel(inb, upHost) {
  const mode = inboundUpstreamMode(inb);
  if (mode === 'custom') return '经自定义上游 ' + String(inb.upstream_host || '') + ':' + (inb.upstream_port || '—');
  if (mode === 'direct') return '直连（不走代理）';
  return upHost ? '经节点上游' : '直连（未配上游）';
}
// 入站有没有中转（v1.4.62）：只看已启用的中转路由——目标地址是这台
// 节点地址、协议与入站传输匹配（TCP 入站找 TCP 路由、UDP 入站找 UDP
// 路由；UDP 判定与后端 routeIsUDP 同口径：proto 是 udp 或 use_udp
// 开着）。路由数据复用节点页已拉的 relayRoutesCache（进节点页时
// loadRelayRoutes 拉过；loadNodeInbounds 打开弹窗时再拉一次，免得
// 读到旧缓存把有中转读成仅直连）。中转面板名取当前选中的中转机
// （relayPanelName，登记名），取不到退化成“经中转”。
// 注意：只按目标地址相等算——路由填的是域名、节点地址是 IP（或反
// 过来）时对不上，算仅直连；停用的路由、协议不匹配的路由都不算。
function relayRouteIsUDP(rt) {
  return String((rt || {}).proto || '').trim().toLowerCase() === 'udp' || !!(rt || {}).use_udp;
}
function inboundRelayLabel(inb) {
  let wantUDP;
  if (ibIsTCP(inb)) wantUDP = false;
  else if (inb.transport === 'quic') wantUDP = true;
  else return '仅直连'; // 传输既非 TCP 系也非 quic（UDP），没有对应的中转路由协议
  const addr = String(currentInboundsNodeAddress || '').trim().toLowerCase();
  if (!addr) return '仅直连';
  const hit = (relayRoutesCache || []).find((rt) => rt && rt.enabled &&
    String(rt.remote_addr || '').trim().toLowerCase() === addr &&
    relayRouteIsUDP(rt) === wantUDP &&
    // v1.4.95：按端口匹配——只认指向这个入站端口的路由；路由指到别的
    // 端口时这条入站没有中转。中转专用入站的路由必须指到它自己的端口。
    Number(rt.remote_port) === Number(inb.port));
  if (!hit) return '仅直连';
  const name = String(relayPanelName || '').trim();
  // v1.4.95：中转专用入站只出中转链接，这里写明它只走中转。
  if (inb.relay_only) return name ? '仅中转（经' + name + '）' : '仅中转';
  return name ? '经' + name + '中转' : '经中转';
}
// 走上游的入站汇总文案（v1.4.51）：只读汇总，不做第二处开关。
// 跟随节点的入站只在节点配了上游时才算走上游；自定义上游的入站
// 各自走自己的代理、与节点上游无关；直连的入站不列。upHost 为空
// 且没有自定义入站时返回 ''（调用方整行不渲染）。
function upstreamInboundsLabel(inbounds, upHost) {
  const list = inbounds || [];
  if (!list.length) return '暂无入站';
  const follow = list.filter((ib) => inboundUpstreamMode(ib) === 'follow');
  const custom = list.filter((ib) => inboundUpstreamMode(ib) === 'custom');
  const parts = [];
  if (follow.length && upHost) {
    parts.push(follow.length === list.length ? '全部入站（' + list.length + ' 个）' : follow.map((ib) => ib.inbound_tag || '').filter(Boolean).join('、') + ' 走节点上游');
  }
  custom.forEach((ib) => parts.push((ib.inbound_tag || '') + ' 走自定义上游 ' + String(ib.upstream_host || '') + ':' + (ib.upstream_port || '—')));
  if (!parts.length) return '没有入站走上游';
  return parts.join('；');
}
// ipv6StatusText IPv6 探活状态文案（v1.4.79 建，v1.4.80 改）：读
// bh.tls_probe.ipv6（15 分钟一轮探活的结果）；ok＝通，fail＝不通（附
// 哪项不过），unchecked＝未检测（附原因，如“面板本机无 IPv6，无法探测”），
// 没探到＝未检测。
function ipv6StatusText(bh) {
  const p = (bh.tls_probe && bh.tls_probe.ipv6) || null;
  if (!p) return '未检测';
  if (p.status === 'ok') return '通';
  if (p.status === 'fail') return '不通（' + (p.detail || '探活失败') + '）';
  if (p.status === 'unchecked') return '未检测' + (p.detail ? '（' + p.detail + '）' : '');
  return '未检测';
}
// ipv6RowHtml 节点详情 IPv6 行＋开关（v1.4.79）：行恒渲染，有 v6 显示
// 地址＋状态，没 v6 显示“本节点机没有ipv6”；开关默认开（ipv6_enabled
// 为 null 时按开处理），没 v6 或远程节点时置灰。
function ipv6RowHtml(n, bh, linkModeEditable) {
  const hasV6 = !!String(bh.ipv6 || n.ipv6 || '').trim();
  const enabled = n.ipv6_enabled == null ? true : !!n.ipv6_enabled;
  const disabled = (!hasV6 || linkModeEditable === false) ? ' disabled' : '';
  const addr = hasV6 ? esc(bh.ipv6 || n.ipv6) + '（' + ipv6StatusText(bh) + '）' : '本节点机没有ipv6';
  return '<div class="kv"><span>IPv6</span><b>' + addr + '</b></div>' +
    '<div class="checkbox-row"><input type="checkbox" id="node-ipv6-enabled"' + (enabled ? ' checked' : '') + disabled + ' data-prev="' + (enabled ? 'on' : 'off') + '">' +
    '<label for="node-ipv6-enabled" style="margin:0;font-weight:400">IPv6 开关 <button type="button" class="info-btn" data-info="h188" aria-label="查看说明">!</button><span class="hint" hidden>默认开：有 IPv6 的节点订阅里出 -v6 链接；关掉后只出 v4 链接</span></label></div>';
}
function nodeDetailModalHtml(d, nodeName, nodeId, linkModeEditable) {
  const n = d.node || {};
  const bh = d.backend_health || n.backend_health || {};
  const tr = d.traffic || { users: [], inbounds: [], up_period: 0, down_period: 0, up_total: 0, down_total: 0 };
  const users = tr.users || [];
  const inbounds = tr.inbounds || [];
  const linkMode = normalizeLinkMode(n.link_mode);
  // 远程节点详情共用本模板：远程节点的模式须到远程面板上改，本机
  // 不代写，select 置灰（避免 PUT 到本机错误的节点 id 上）。
  const linkModeDisabled = linkModeEditable === false ? ' disabled' : '';
  const linkModeHint = linkModeEditable === false ? '远程节点的链接模式请到远程面板上改。' : 'A＝直连链接（链接名后缀 -A），B＝中转链接（链接名后缀 -B）。「仅 A」只出直连，「A 和 B」两条都出，「仅 B」只出中转；改完立即生效，下次拉订阅就按新模式出链接。';
  // 上游 SOCKS5 代理（v1.4.46）：SOCKS5上游出口方式直连（未配上游）／经上游 host:port；表单只
  // 在本机节点详情里出现，远程节点共用模板时只显示SOCKS5上游出口方式（上游须到
  // 远程面板上改，与链接模式同款做法）。老数据／老面板没这几个字段时
  // 按没配上游（直连（未配上游））显示。
  const upHost = String(n.upstream_host || '').trim();
  const upPort = n.upstream_port || '';
  const upUser = String(n.upstream_username || '');
  const upstreamModeLabel = upHost ? '经 SOCKS5 上游 ' + upHost + ':' + (upPort || '—') : '直连（未配上游）';
  const upstreamForm = linkModeEditable === false ? '<p class="muted small">远程节点的上游代理请到远程面板上改。</p>' :
    '<div class="form-grid node-upstream-form">' +
    '<div><label for="node-upstream-host">上游地址 <button type="button" class="info-btn" data-info="h100" aria-label="查看说明">!</button><span class="hint" hidden>选填，IP 或域名</span></label><input id="node-upstream-host" value="' + esc(upHost) + '" placeholder="如 203.0.113.10"></div>' +
    '<div><label for="node-upstream-port">上游端口 <button type="button" class="info-btn" data-info="h101" aria-label="查看说明">!</button><span class="hint" hidden>配了地址时必填，1–65535</span></label><input id="node-upstream-port" type="number" min="1" max="65535" value="' + esc(String(upPort)) + '" placeholder="1080"></div>' +
    '<div><label for="node-upstream-user">上游用户名 <button type="button" class="info-btn" data-info="h102" aria-label="查看说明">!</button><span class="hint" hidden>选填，无账号就空着</span></label><input id="node-upstream-user" value="' + esc(upUser) + '"></div>' +
    '<div><label for="node-upstream-pass">上游密码 <button type="button" class="info-btn" data-info="h103" aria-label="查看说明">!</button><span class="hint" hidden>选填，留空＝不改</span> <button type="button" class="ib-help-btn" data-ib-help="node-upstream" aria-label="上游 SOCKS5 代理填写说明" aria-expanded="false">!</button></label><input id="node-upstream-pass" type="password" autocomplete="new-password" placeholder="留空不改"></div>' +
    '</div>' +
    '<p class="muted small">TCP/UDP 均走该代理；HY2/TUIC 需商家支持 UDP，否则不通。地址留空＝停用上游，改回直连；换了地址后用户名／密码留空表示新上游无账号／无密码。</p>' +
    '<div class="error-box hidden" id="node-upstream-error" hidden></div>' +
    '<div class="btn-row"><button class="btn" type="button" id="node-upstream-save">保存上游代理</button></div>';
  // sing-box 行（v1.4.7，切片 5）：只在节点配了 sing-box 入站
  // （HY2／TUIC／AnyTLS）时显示；无 sing-box 入站的节点上 agent
  // 本就不起 sing-box，Running=false 不是故障，不显示。
  const hasSingbox = (d.inbounds || []).some((ib) => ib.protocol === 'hysteria2' || ib.protocol === 'tuic' || ib.protocol === 'anytls');
  // v1.4.18：版本号标出来（“核心版本 1.14.4”），别光秃秃塞在括号里；
  // singbox_version 为空时兜底显示 —（与“核心版本”行 Xray 为空时同款）。
  const sbRow = hasSingbox ? '<div class="kv"><span>sing-box</span><b>' + esc(bh.singbox_running ? '运行中' : '未运行') + '（核心版本 ' + esc(bh.singbox_version || '—') + '，重启 ' + esc(String(bh.singbox_restarts == null ? '—' : bh.singbox_restarts)) + ' 次）</b></div>' : '';
  // 核心版本（v1.4.10）：以上报的 xray_version 为准（backend_health
  // 里新加的 xray_version，节点行里本来就有）；没上报过就不编版本号，显示 —。
  const coreVer = String(bh.xray_version || n.xray_version || '').trim();
  // 节点日志（v1.4.75，⑥）：agent 每 60 秒上报捎带每核心最近错误行
  // （只含错误级，不含访问日志）。bh.logs 是 core → 行数组；
  // logs_at 取最后上报时间。节点失联时标“最近日志为 X 分钟前”。
  const logCores = ['xray', 'sing-box'];
  const logLabels = { 'xray': 'Xray', 'sing-box': 'sing-box' };
  const logsObj = (bh.logs && typeof bh.logs === 'object') ? bh.logs : {};
  const logsAtRaw = bh.logs_at || bh.last_traffic_at || '';
  const logsAtMs = logsAtRaw ? new Date(typeof logsAtRaw === 'number' ? logsAtRaw * 1000 : logsAtRaw).getTime() : NaN;
  const logsStale = !isNaN(logsAtMs) ? Math.floor((Date.now() - logsAtMs) / 60000) : null;
  const logsOfflineNote = (bh.status && bh.status !== 'online' && logsStale != null) ? '节点失联，最近日志为 ' + logsStale + ' 分钟前。' : '';
  const logsSection = '<h3>节点日志</h3>' +
    (logsOfflineNote ? '<p class="muted small">' + esc(logsOfflineNote) + '</p>' : '') +
    logCores.map((core) => {
      const lines = Array.isArray(logsObj[core]) ? logsObj[core] : [];
      return '<h4>' + logLabels[core] + (lines.length ? '（最近 ' + lines.length + ' 行错误日志）' : '') + '</h4>' +
        (lines.length ? '<pre class="log-lines">' + lines.map((l) => esc(String(l))).join('\n') + '</pre>' : '<p class="muted small">最近没有错误日志。</p>');
    }).join('');
  return '<h2>节点详情：' + esc(nodeName || n.name || nodeId) + '</h2>' +
    '<h3>上报健康</h3>' +
    '<div class="kv"><span>状态</span><b>' + nodeHealthDot(bh.status) + esc(bh.detail || '尚未上报') + '</b></div>' +
    '<div class="kv"><span>最后上报</span><b>' + esc(bh.last_traffic_at ? fmtDate(typeof bh.last_traffic_at === 'number' ? bh.last_traffic_at * 1000 : bh.last_traffic_at) : '—') + '</b></div>' +
    (bh.last_error ? '<div class="kv"><span>最后错误</span><b>' + esc(bh.last_error) + '</b></div>' : '') +
    '<div class="kv"><span>核心版本</span><b>' + esc(coreVer ? 'Xray ' + coreVer : '—') + '</b></div>' +
    '<div class="kv"><span>agent 版本</span><b>' + agentVersionCell(n) + '</b></div>' +
    // IPv6（v1.4.76，③；v1.4.79 开关＋状态）：agent 随 60 秒上报带本机
    // 全球单播 v6 地址；没上报（老 agent 或本机无 v6，如 9929）时行
    // 不再省略，明确显示“本节点机没有ipv6”。
    ipv6RowHtml(n, bh, linkModeEditable) +
    '<div class="kv"><span>Xray 重启次数</span><b>' + esc(String(bh.xray_restarts == null ? '—' : bh.xray_restarts)) + '</b></div>' +
    sbRow +
    '<div class="kv"><span>CPU／内存</span><b>' + esc(bh.cpu_percent == null ? '—' : String(bh.cpu_percent) + '% ／ ' + String(bh.mem_mb == null ? '—' : bh.mem_mb) + ' MB') + '</b></div>' +
    logsSection +
    '<h3>订阅链接</h3>' +
    '<div><label for="node-link-mode">节点链接模式 <button type="button" class="info-btn" data-info="h104" aria-label="查看说明">!</button><span class="hint" hidden>决定后端订阅里这台节点每条入站出几条链接</span></label>' +
    '<select id="node-link-mode" data-prev="' + linkMode + '"' + linkModeDisabled + '>' +
    '<option value="direct"' + (linkMode === 'direct' ? ' selected' : '') + '>仅 A</option>' +
    '<option value="both"' + (linkMode === 'both' ? ' selected' : '') + '>A 和 B</option>' +
    '<option value="relay"' + (linkMode === 'relay' ? ' selected' : '') + '>仅 B</option></select></div>' +
    '<p class="muted small">' + linkModeHint + '</p>' +
    '<h3>上游 SOCKS5 代理</h3>' +
    '<div class="kv"><span>SOCKS5上游出口方式</span><b id="node-upstream-mode">' + esc(upstreamModeLabel) + '</b></div>' +
    // v1.4.51：走上游的入站汇总（只读一行，不做第二处开关）；节点没
    // 配上游且没有自定义上游的入站时整行不渲染。
    ((upHost || (d.inbounds || []).some((ib) => inboundUpstreamMode(ib) === 'custom')) ? '<div class="kv"><span>走上游的入站</span><b id="node-upstream-inbounds">' + esc(upstreamInboundsLabel(d.inbounds, upHost)) + '</b></div>' : '') +
    // v1.4.99：上游能力探测（agent 随 60 秒上报带 upstream_caps）——
    // 每条上游的 IPv6／UDP 各一项；从没收到过时显示“未探测”，自
    // 动档按只用 IPv4。
    '<div class="kv"><span>上游能力探测</span><b id="node-upstream-caps">' + esc(upstreamCapsLabel(d.upstream_caps)) + '</b></div>' +
    upstreamForm +
    '<h3>流量（本期按人合计）</h3>' +
    '<div class="kv"><span>本期上行／下行</span><b>' + esc(fmtBytes(tr.up_period || 0)) + ' ／ ' + esc(fmtBytes(tr.down_period || 0)) + '</b></div>' +
    '<div class="kv"><span>累计上行／下行</span><b>' + esc(fmtBytes(tr.up_total || 0)) + ' ／ ' + esc(fmtBytes(tr.down_total || 0)) + '</b></div>' +
    (users.length ? users.map((u) => '<div class="kv"><span>' + esc(u.username || u.user_id || '') + '</span><b>本期 ' + esc(fmtBytes((u.up_period || 0) + (u.down_period || 0))) + '（上 ' + esc(fmtBytes(u.up_period || 0)) + '／下 ' + esc(fmtBytes(u.down_period || 0)) + '）</b></div>').join('') : '<p class="muted small">本期还没有按人流量。</p>') +
    '<h3>各入站总量（累计）</h3>' +
    (inbounds.length ? inbounds.map((ib) => '<div class="kv"><span>' + esc(ib.inbound_tag || '') + '</span><b>上 ' + esc(fmtBytes(ib.up || 0)) + ' ／ 下 ' + esc(fmtBytes(ib.down || 0)) + '</b></div>').join('') : '<p class="muted small">还没有入站流量。</p>') +
    '<div class="btn-row"><button class="btn secondary" id="node-detail-close" type="button">关闭</button></div>';
}
async function openNodeDetailModal(nodeId, nodeName) {
  let d;
  try { d = await api('/api/v1/nodes/' + encodeURIComponent(nodeId)); }
  catch (e) { toast('加载节点详情失败：' + e.message, 'err'); return; }
  const m = openModal(nodeDetailModalHtml(d, nodeName, nodeId));
  if (m) onIn(m, '#node-detail-close', 'click', closeModal);
  // v1.4.25：链接模式改 select 立即 PUT，不整页刷新；失败恢复原值。
  if (m) onIn(m, '#node-link-mode', 'change', async (e) => {
    const sel = e.target;
    const prev = normalizeLinkMode(sel.dataset.prev);
    const next = sel.value;
    if (next === prev) return;
    if (normalizeLinkMode(next) !== next) { sel.value = prev; toast('链接模式不合法', 'err'); return; }
    try {
      const r = await api('/api/v1/nodes/' + encodeURIComponent(nodeId) + '/link-mode', { method: 'PUT', body: JSON.stringify({ link_mode: next }) });
      const saved = normalizeLinkMode(r.link_mode || next);
      sel.dataset.prev = saved;
      sel.value = saved;
      toast('节点链接模式已改成「' + linkModeLabel(saved) + '」，下次拉订阅生效', 'ok');
    } catch (err) { sel.value = prev; toast('修改失败：' + err.message, 'err'); }
  });
  // v1.4.79：IPv6 开关改 checkbox 立即 PUT，不整页刷新；失败恢复原值。
  if (m) onIn(m, '#node-ipv6-enabled', 'change', async (e) => {
    const cb = e.target;
    const prev = cb.dataset.prev === 'on';
    const next = cb.checked;
    if (next === prev) return;
    try {
      const r = await api('/api/v1/nodes/' + encodeURIComponent(nodeId) + '/ipv6-enabled', { method: 'PUT', body: JSON.stringify({ ipv6_enabled: next }) });
      const saved = !!r.ipv6_enabled;
      cb.checked = saved;
      cb.dataset.prev = saved ? 'on' : 'off';
      toast(saved ? 'IPv6 已打开，下次拉订阅生效' : 'IPv6 已关掉，下次拉订阅不再出 -v6 链接', 'ok');
    } catch (err) { cb.checked = prev; toast('修改失败：' + err.message, 'err'); }
  });
  // v1.4.46：上游 SOCKS5 代理保存（本地节点才有表单；远程节点共用模板时
  // 不渲染表单，这段 wiring 找不到按钮就什么都不做）。失败弹窗保持打开、
  // 错误写进本节的错误区（与入站编辑弹窗同款做法），成功只 toast、不关
  // 详情弹窗，SOCKS5上游出口方式一行就地更新。
  if (m) onIn(m, '#node-upstream-save', 'click', async () => {
    const errBox = $('#node-upstream-error', m);
    const showErr = (msg) => { if (errBox) { errBox.textContent = msg; errBox.classList.remove('hidden'); errBox.hidden = false; } toast(msg, 'err'); };
    if (errBox) { errBox.textContent = ''; errBox.classList.add('hidden'); errBox.hidden = true; }
    const host = ($('#node-upstream-host', m).value || '').trim();
    const port = parseInt(($('#node-upstream-port', m).value || '').trim(), 10);
    const username = ($('#node-upstream-user', m).value || '').trim();
    const password = $('#node-upstream-pass', m).value || '';
    if (host && (!port || port < 1 || port > 65535)) { showErr('上游端口要在 1–65535 之间'); return; }
    if (host && username.length > 128) { showErr('上游用户名最多 128 个字'); return; }
    if (host && password.length > 256) { showErr('上游密码最多 256 个字'); return; }
    const btn = $('#node-upstream-save', m);
    if (btn) { btn.disabled = true; btn.textContent = '保存中…'; }
    try {
      const r = await api('/api/v1/nodes/' + encodeURIComponent(nodeId) + '/upstream', { method: 'PUT', body: JSON.stringify({ upstream_host: host, upstream_port: host ? port : 0, upstream_username: username, upstream_password: password }) });
      const modeEl = $('#node-upstream-mode', m);
      const savedHost = String((r && r.upstream_host) || '');
      if (modeEl) modeEl.textContent = savedHost ? '经 SOCKS5 上游 ' + savedHost + ':' + r.upstream_port : '直连（未配上游）';
      // v1.4.51：走上游的入站汇总行就地更新。节点上游停用且没有自定
      // 义上游的入站时行隐藏；之前没配上游（行没渲染）现在配上了，
      // 插一行；地址换了但之前已配，按打开弹窗时拉到的入站档位重
      // 算（档位本身这次没动；三档迁移在 load() 时已做完）。
      const upIbEl = $('#node-upstream-inbounds', m);
      const hasCustomUp = (d.inbounds || []).some((ib) => inboundUpstreamMode(ib) === 'custom');
      if (!savedHost && !hasCustomUp) {
        if (upIbEl) { const row = upIbEl.closest('.kv'); if (row) row.remove(); }
      } else if (upIbEl) {
        upIbEl.textContent = upstreamInboundsLabel(d.inbounds, savedHost);
      } else {
        const modeRow = modeEl && modeEl.closest('.kv');
        if (modeRow) {
          const div = document.createElement('div');
          div.className = 'kv';
          const sp = document.createElement('span');
          sp.textContent = '走上游的入站';
          const b = document.createElement('b');
          b.id = 'node-upstream-inbounds';
          b.textContent = upstreamInboundsLabel(d.inbounds, savedHost);
          div.appendChild(sp); div.appendChild(b);
          modeRow.after(div);
        }
      }
      const pw = $('#node-upstream-pass', m);
      if (pw) pw.value = '';
      toast(savedHost ? '上游 SOCKS5 代理已保存，节点 60 秒内应用' : '上游代理已停用，节点改回直连（未配上游），60 秒内应用', 'ok');
    } catch (err) { showErr('保存失败：' + err.message); } finally {
      if (btn) { btn.disabled = false; btn.textContent = '保存上游代理'; }
    }
  });
}
// 远程节点详情（v1.4.19，切片 9）：经管理面板代理调远程的
// /api/v1/central/nodes/{remote_id}/{node_id}，形状与本地节点详情一致，
// 弹窗与 openNodeDetailModal 共用 nodeDetailModalHtml。
async function openCentralNodeDetail(remoteId, nodeId, nodeName) {
  let d;
  try { d = await api('/api/v1/central/nodes/' + encodeURIComponent(remoteId) + '/' + encodeURIComponent(nodeId)); }
  catch (e) { toast('加载远程节点详情失败：' + e.message, 'err'); return; }
  const m = openModal(nodeDetailModalHtml(d, nodeName, nodeId, false));
  if (m) onIn(m, '#node-detail-close', 'click', closeModal);
}
async function deleteNode(id, name) {
  const ok = await confirmModal('删除节点', '<p>确定删除节点 <b>' + esc(name || id) + '</b> 吗？</p><p>删除后节点下次拉配置会拿到空配置并自停；流量历史保留。</p>', '删除', true);
  if (!ok) return;
  try {
    await api('/api/v1/nodes/' + encodeURIComponent(id), { method: 'DELETE', body: JSON.stringify({}) });
    toast('已删除', 'ok'); loadNodes();
  } catch (e) {
    if (String(e.message || '').indexOf('中转路由') !== -1) {
      // v1.4.18：孤儿路由列出来再让用户选（§5.1：弹窗警告孤儿路由，
      // 列出路由；e.data 是 api() 挂上的响应体，见 api 的 !res.ok 分支）。
      const orphans = (e.data && e.data.orphan_routes) || [];
      const list = orphans.length ? '<p>以下中转路由指向该节点：</p><ul>' + orphans.map((rt) => '<li>' + esc(String(rt.listen_addr || '')) + ' → ' + esc(String(rt.remote_addr || '')) + ':' + esc(String(rt.remote_port == null ? '' : rt.remote_port)) + '（' + esc(String(rt.proto || '')) + '）</li>').join('') + '</ul>' : '';
      const ok2 = await confirmModal('有中转路由指向该节点', '<p>有中转路由指向该节点，一起删除这些路由吗？</p>' + list + '<p>一起删除后中转配置会重下发、realm 重启；不一起删就先取消、去中转路由里删掉它们再回来。</p>', '一起删除', true);
      if (!ok2) return;
      try {
        await api('/api/v1/nodes/' + encodeURIComponent(id), { method: 'DELETE', body: JSON.stringify({ delete_routes: true }) });
        toast('已删除（路由一起删了）', 'ok'); loadNodes();
      } catch (e2) { toast('删除失败：' + e2.message, 'err'); }
      return;
    }
    toast('删除失败：' + e.message, 'err');
  }
}
/* ---------- 中转路由（v1.4.18，切片 8） ---------- */
// 面板改路由，本机 realm 配置跟着变并重启生效（后端 node_relay.go）。
// 列表与添加／编辑表单都在节点页下方（index.html 的中转路由卡片＋
// <template id="nodes-relay-route-template">，弹窗复用 openModal）。
// 保存成功关弹窗回列表（与入站弹窗同款）；失败留弹窗内、错误留在
// #nodes-relay-error 里，不用重填。保存后重启 realm，已建立的中转
// 连接会断开须重连——确认框与 toast 里都写明。
let relayRoutesCache = [];
let relayRoutesSearch = ''; // v1.4.35（P1-8）：中转路由列表搜索词
let relayRoutesPage = 1; // v1.4.35（P1-8）：中转路由列表当前页
let relayRoutesLocal = true;
let relayRemotesCache = null; // C 方案：已登记的远程面板（中转机候选），null=未拉过
let relayPanelId = null; // 当前选中的中转机（远程面板 id），null=本机中转或未选
let relayPanelName = ''; // 当前选中的中转机名字
let relayRoutesHint = ''; // 管理面板没登记中转机／远程连不上时，后端回的提示
function relayRouteNodeName(id) {
  const n = nodesCache.find((x) => Number(x.id) === Number(id));
  return n ? (n.name || n.address || String(id)) : ('节点 ' + id);
}
// relayRouteTargetLabel 路由目标的显示：有节点记录写“节点名 地址:端口”；
// 只填地址的路由（remote_node_id 为 0）写“地址:端口”，地址能在本机
// 节点列表里对上时补节点名（如美国01）。
function relayRouteTargetLabel(rt) {
  const addr = String(rt.remote_addr || '') + ':' + String(rt.remote_port == null ? '' : rt.remote_port);
  if (rt.remote_node_id) return relayRouteNodeName(rt.remote_node_id) + ' ' + addr;
  const hit = (nodesCache || []).find((n) => (n.address || '') === rt.remote_addr);
  return hit ? ((hit.name || hit.address) + ' ' + addr) : addr;
}
// renderRelayPanelSel 中转机下拉框（只在管理面板经代理时显示）：
// 远程面板列表＋每台的 realm 状态，默认选中跑着 realm 的那台。
function renderRelayPanelSel() {
  const row = $('#nodes-relay-panel-row');
  const sel = $('#nodes-relay-panel');
  if (!row || !sel) return;
  if (!relayPanelId || !relayRemotesCache || !relayRemotesCache.length) {
    row.hidden = true;
    return;
  }
  row.hidden = false;
  sel.innerHTML = relayRemotesCache.map((x) => '<option value="' + esc(x.id) + '"' + (x.id === relayPanelId ? ' selected' : '') + '>' + esc(x.name) + (x.realm ? '（中转运行中）' : '（未运行中转）') + '</option>').join('');
  sel.onchange = () => {
    relayPanelId = sel.value;
    const hit = relayRemotesCache.find((x) => x.id === relayPanelId);
    relayPanelName = hit ? hit.name : '';
    loadRelayRoutes();
  };
}
// relayApplyToast 保存／删除／重下发后的提示：下发了就报重启，
// 没下发就把原因说清（路由已保存，点“重新下发”可重试）。
function relayApplyToast(r, verb) {
  if (r && r.applied) { toast(verb + '，中转配置已下发、realm 已重启（已建立的中转连接会断开，须重连）', 'ok'); return; }
  if (r && r.apply_error) { toast(verb + '，但未下发到中转：' + r.apply_error + '，可点“重新下发”重试', 'err'); return; }
  toast(verb + '（没有变化，不用重启）', 'ok');
}
async function loadRelayRoutes() {
  const wrap = $('#nodes-relay-routes');
  if (!wrap) return;
  try {
    if (relayRemotesCache === null) {
      try {
        const rr = await api('/api/v1/central/remotes');
        relayRemotesCache = (rr.remotes || []).map((x) => ({ id: x.id, name: x.name || x.id, realm: !!x.realm_running }));
      } catch (e) { relayRemotesCache = []; }
    }
    let r;
    if (relayPanelId) {
      // 已选好中转机（管理面板）：直接拉那台的路由。
      r = await api('/api/v1/relay-routes?zhexuexi_panel_id=' + encodeURIComponent(relayPanelId));
    } else {
      r = await api('/api/v1/relay-routes');
      if (r.local_relay === false && !r.proxied && relayRemotesCache.length) {
        // 管理面板、登记了多台远程面板、后端没法默认：选一台再拉
        // （只有一台时后端已默认代理，上面那次就拿到了）。
        const withRealm = relayRemotesCache.find((x) => x.realm) || relayRemotesCache[0];
        relayPanelId = withRealm.id;
        relayPanelName = withRealm.name;
        r = await api('/api/v1/relay-routes?zhexuexi_panel_id=' + encodeURIComponent(relayPanelId));
      }
    }
    relayRoutesLocal = r.local_relay !== false;
    relayRoutesHint = r.relay_hint || '';
    if (r.proxied) {
      relayPanelId = r.zhexuexi_panel_id || r.relay_panel_id || relayPanelId;
      relayPanelName = r.zhexuexi_panel_name || r.relay_panel_name || relayPanelName;
    }
    relayRoutesCache = r.routes || [];
    renderRelayPanelSel();
    renderRelayRoutes();
  } catch (e) {
    wrap.innerHTML = '<div class="card"><div class="error-box">加载失败：' + esc(e.message) + '</div></div>';
  }
}
function renderRelayRoutes() {
  const wrap = $('#nodes-relay-routes');
  if (!wrap) return;
  const note = $('#nodes-relay-note');
  if (note) {
    if (relayPanelId) note.textContent = '经代理管理「' + relayPanelName + '」上的中转路由，保存后直接下发到这台中转机。';
    else if (relayRoutesHint) note.textContent = relayRoutesHint;
    else if (!relayRoutesLocal) note.textContent = '本机是管理面板，没有中转：路由只保存，不会下发到中转机。';
    else note.textContent = '';
  }
  if (!relayRoutesCache.length) { wrap.innerHTML = '<div class="empty">还没有中转路由。点“添加路由”，中转机收到流量就按这里转到目标节点。</div>'; return; }
  // v1.4.35（P1-8）：中转路由列表加搜索（监听地址／目标／协议），条数多了再加分页
  // （每页条数走全站统一的 pagerHtml 选择，存在 localStorage 里）。
  const filteredRoutes = relayRoutesCache.filter((rt) => matchSubText(relayRoutesSearch, [rt.listen_addr, relayRouteTargetLabel(rt), rt.proto, rt.transport]));
  if (!filteredRoutes.length) { wrap.innerHTML = '<div class="empty">没有匹配的中转路由，换个关键词试试。</div>'; return; }
  const pgRoutes = paginateSize(filteredRoutes, relayRoutesPage, storedPageSize());
  relayRoutesPage = pgRoutes.cur;
  wrap.innerHTML = pgRoutes.slice.map((rt) => {
    const key = esc(String(rt.relay_id == null ? 0 : rt.relay_id)) + '|' + esc(String(rt.listen_addr || ''));
    return '<div class="list-row" data-relay-row="' + key + '">' +
      '<span class="cell"><b>' + esc(String(rt.listen_addr || '')) + '</b></span>' +
      '<span class="cell">→ ' + esc(relayRouteTargetLabel(rt)) + '</span>' +
      '<span class="cell">' + esc(String((rt.proto || 'tcp').toUpperCase())) + (rt.transport && rt.transport !== 'tcp' ? '／' + esc(String(rt.transport)) : '') + '</span>' +
      '<span class="cell">' + (rt.enabled ? '启用' : '停用') + '</span>' +
      '<span class="btn-row"><button class="btn secondary sm" type="button" data-relay-edit="' + key + '">编辑</button>' +
      '<button class="btn danger sm" type="button" data-relay-del="' + key + '">删除</button></span></div>';
  }).join('') + pagerHtml(pgRoutes.total, pgRoutes.cur, pgRoutes.totalPages, 'relayroutes');
  $$('[data-relay-edit]', wrap).forEach((b) => b.addEventListener('click', () => {
    const parts = String(b.dataset.relayEdit || '').split('|');
    const rt = relayRoutesCache.find((x) => String(x.relay_id == null ? 0 : x.relay_id) === parts[0] && String(x.listen_addr || '') === parts[1]);
    if (rt) openRelayRouteModal(rt);
  }));
  $$('[data-relay-del]', wrap).forEach((b) => b.addEventListener('click', () => {
    const parts = String(b.dataset.relayDel || '').split('|');
    deleteRelayRoute(Number(parts[0] || 0), parts[1] || '');
  }));
  if (pgRoutes.totalPages > 1 || pgRoutes.total > 10) wirePager(wrap, 'relayroutes', pgRoutes.cur, pgRoutes.totalPages, (p) => { relayRoutesPage = p; renderRelayRoutes(); });
}
function openRelayRouteModal(route) {
  const tpl = document.getElementById('nodes-relay-route-template');
  if (!tpl) return;
  const isEdit = !!route;
  const m = openModal('', true);
  if (!m) return;
  const body = m.querySelector('.modal-body');
  if (!body) return;
  body.appendChild(tpl.content.cloneNode(true));
  const title = body.querySelector('#nodes-relay-route-title');
  if (title) title.textContent = isEdit ? '编辑中转路由' : '添加中转路由';
  const nodeSel = body.querySelector('#nodes-relay-node');
  const listenInput = body.querySelector('#nodes-relay-listen');
  const remoteAddr = body.querySelector('#nodes-relay-remote-addr');
  const remotePort = body.querySelector('#nodes-relay-remote-port');
  const protoSel = body.querySelector('#nodes-relay-proto');
  const enabledSel = body.querySelector('#nodes-relay-enabled');
  const errBox = body.querySelector('#nodes-relay-error');
  const listenNote = body.querySelector('#nodes-relay-listen-note');
  const showErr = (msg) => { if (!errBox) return; errBox.textContent = msg; errBox.classList.remove('hidden'); errBox.hidden = false; };
  // 目标节点下拉：已配好的节点＋手动填写（不选节点）；手动填只是备用
  // 口子，选节点自动填落地地址更省事。没建节点也能建路由（只填地址）。
  nodeSel.innerHTML = nodesCache.map((n) => '<option value="' + esc(String(n.id)) + '">' + esc(n.name || n.address || String(n.id)) + '（' + esc(n.address || '') + '）</option>').join('') +
    '<option value="">手动填写地址（不选节点）</option>';
  if (isEdit) {
    // 路由有节点记录就选中它；只填地址的路由（remote_node_id 为 0）
    // 或节点已被删的，选“手动填写地址”，落地地址按原值留着。
    nodeSel.value = (route.remote_node_id && nodesCache.some((n) => String(n.id) === String(route.remote_node_id))) ? String(route.remote_node_id) : '';
    listenInput.value = route.listen_addr || '';
    listenInput.disabled = true;
    if (listenNote) listenNote.hidden = false;
    remoteAddr.value = route.remote_addr || '';
    remotePort.value = route.remote_port == null ? '' : String(route.remote_port);
    protoSel.value = route.proto || 'tcp';
    enabledSel.value = route.enabled ? 'true' : 'false';
  } else {
    remotePort.value = '443';
    if (nodesCache.length) nodeSel.value = String(nodesCache[0].id);
  }
  // 落地地址自动填（R7）：只在地址空着、或地址仍是上次自动填的值时
  // 跟节点走；用户手填过（值已不是自动填的）就不再覆盖。新建弹窗
  // 打开时也调同一套逻辑填一次默认选中节点的地址，不另写一份。
  // 只记自动填的值、不用 input 事件判脏：直接改 .value 的手填
  // （如测试与粘贴）也不会触发 input 事件，按值比对才认得出来。
  let autoRemoteAddr = '';
  const fillRemoteAddrFromNode = () => {
    if (remoteAddr.value.trim() !== '' && remoteAddr.value.trim() !== autoRemoteAddr) return;
    const n = nodesCache.find((x) => String(x.id) === nodeSel.value);
    if (n) { remoteAddr.value = n.address || ''; autoRemoteAddr = remoteAddr.value; }
  };
  nodeSel.addEventListener('change', fillRemoteAddrFromNode);
  if (!isEdit) fillRemoteAddrFromNode();
  // 目标入站下拉（v1.4.95）：选节点后拉该节点入站列表，选中自动填落地
  // 端口和协议；中转专用入站标出来。手动填端口保留（选“手动填端口”）。
  // 拉不到入站列表时下拉里只剩手动填，不拦建路由。
  const targetSel = body.querySelector('#nodes-relay-target-inbound');
  const loadTargetInbounds = async (nodeId, wantPort, wantProto) => {
    if (!targetSel) return;
    targetSel.innerHTML = '<option value="">手动填端口</option>';
    if (!nodeId) return;
    try {
      const r = await api('/api/v1/nodes/' + encodeURIComponent(nodeId) + '/inbounds');
      const list = r.inbounds || [];
      for (const inb of list) {
        if (!inb.enabled) continue;
        const o = document.createElement('option');
        o.value = String(inb.inbound_id);
        o.dataset.port = String(inb.port);
        o.dataset.transport = String(inb.transport || '');
        o.textContent = (inb.inbound_tag || ('入站 ' + inb.inbound_id)) + ' — ' + inb.port + '（' + (inb.protocol || '') + '）' + (inb.relay_only ? '（中转专用）' : '');
        targetSel.appendChild(o);
      }
      // 编辑时按原落地端口＋协议回选（同端口多个入站时优先同协议族）。
      if (wantPort != null) {
        const opts = Array.from(targetSel.options).slice(1);
        const hit = opts.find((o) => Number(o.dataset.port) === Number(wantPort) && ((o.dataset.transport === 'quic') ? 'udp' : 'tcp') === String(wantProto || 'tcp')) || opts.find((o) => Number(o.dataset.port) === Number(wantPort));
        if (hit) targetSel.value = hit.value;
      }
    } catch (e) { /* 拉不到只剩手动填，不拦 */ }
  };
  if (targetSel) {
    targetSel.addEventListener('change', () => {
      const o = targetSel.options[targetSel.selectedIndex];
      if (!o || !o.value) return;
      remotePort.value = o.dataset.port || remotePort.value;
      protoSel.value = o.dataset.transport === 'quic' ? 'udp' : 'tcp';
    });
    nodeSel.addEventListener('change', () => loadTargetInbounds(Number(nodeSel.value) || 0));
    const initNodeId = isEdit ? (route.remote_node_id || (nodesCache.find((n) => (n.address || '') === String(route.remote_addr || '')) || {}).id || 0) : (Number(nodeSel.value) || 0);
    loadTargetInbounds(initNodeId, isEdit ? route.remote_port : null, isEdit ? route.proto : null);
  }
  const form = body.querySelector('#nodes-relay-form');
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const nodeId = Number(nodeSel.value) || 0;
    const listen = listenInput.value.trim();
    if (!listen) { showErr('监听地址不能为空，如 0.0.0.0:30004。'); return; }
    const addr = remoteAddr.value.trim();
    if (!nodeId && !addr) { showErr('没选目标节点时请直接填落地地址。'); return; }
    const port = Number(remotePort.value);
    if (!port || port < 1 || port > 65535) { showErr('落地端口须是 1–65535。'); return; }
    const payload = {
      relay_id: isEdit ? (route.relay_id == null ? 0 : route.relay_id) : 0,
      // 经代理建路由时（管理面板），目标节点 id 不发过去：中转面板的
      // 节点编号是另一套，传了会指错节点；路由只填远端 IP:端口，节点
      // 下拉框只是用来自动填落地地址。
      listen_addr: listen, remote_node_id: relayPanelId ? 0 : nodeId,
      remote_addr: addr, remote_port: port,
      proto: protoSel.value, enabled: enabledSel.value === 'true',
    };
    if (relayPanelId) payload.zhexuexi_panel_id = relayPanelId;
    try {
      const r = isEdit
        ? await api('/api/v1/relay-routes', { method: 'PUT', body: JSON.stringify(payload) })
        : await apiPost('/api/v1/relay-routes', payload);
      closeModal();
      relayApplyToast(r, isEdit ? '已保存路由' : '已添加路由');
      loadRelayRoutes();
    } catch (err) { showErr(err.message); }
  });
  // v1.4.52：取消按钮（与添加入站弹窗同款做法）：点后直接关弹窗，不提交、
  // 不保存任何内容；模板是克隆的，关弹窗即丢弃，下次打开是全新表单。
  onIn(m, '#nodes-relay-cancel', 'click', closeModal);
}
// maybeOfferRelayRetarget 建完中转专用入站后的一键改指（v1.4.95）：
// 找出指向本节点同协议普通入站的已启用路由，问管理员要不要一并改指
// 到新端口。手动改指，不自动改——改指即改计费，须显式确认。改指走
// 现有 PUT /api/v1/relay-routes（relay_id＋listen_addr 定位），不
// 新增接口。没匹配的路由时静默返回，不打扰。
async function maybeOfferRelayRetarget(nodeId, nodeAddr, created) {
  let routes = [];
  try {
    // v1.4.96：拉路由要带中转机编号（与 loadRelayRoutes 同款；1.4.95
    // 这里调了一个不存在的函数名、报错又被 catch 吞掉，确认框恒不弹）：
    // 管理面板登记多台远程面板时后端没法默认，不带编号回空列表。
    // 已选好中转机直接拉那台；没选时先拉本机，拿到 local_relay=false
    // 且未 proxied 再选 realm 在跑的那台重拉。
    if (relayRemotesCache === null) {
      try {
        const rr = await api('/api/v1/central/remotes');
        relayRemotesCache = (rr.remotes || []).map((x) => ({ id: x.id, name: x.name || x.id, realm: !!x.realm_running }));
      } catch (e) { relayRemotesCache = []; }
    }
    let r;
    if (relayPanelId) {
      r = await api('/api/v1/relay-routes?zhexuexi_panel_id=' + encodeURIComponent(relayPanelId));
    } else {
      r = await api('/api/v1/relay-routes');
      if (r.local_relay === false && !r.proxied && relayRemotesCache.length) {
        const withRealm = relayRemotesCache.find((x) => x.realm) || relayRemotesCache[0];
        relayPanelId = withRealm.id;
        relayPanelName = withRealm.name;
        r = await api('/api/v1/relay-routes?zhexuexi_panel_id=' + encodeURIComponent(relayPanelId));
      }
    }
    routes = r.routes || r.items || [];
  } catch (e) { return; }
  const proto = created.transport === 'quic' ? 'udp' : 'tcp';
  const matches = [];
  for (const rt of routes) {
    if (!rt.enabled) continue;
    if (String(rt.remote_addr || '') !== String(nodeAddr || '')) continue;
    if (String(rt.proto || 'tcp') !== proto) continue;
    if (Number(rt.remote_port) === Number(created.port)) continue;
    // 目标须是本节点同协议普通入站的端口（不是别的入站／别的节点）。
    const target = (currentInboundsCache || []).find((x) => x.enabled && !x.relay_only && x.protocol === created.protocol && Number(x.port) === Number(rt.remote_port));
    if (!target) continue;
    matches.push(rt);
  }
  if (!matches.length) return;
  const rows = matches.map((rt) => '<li>' + esc(String(rt.listen_addr || '')) + ' → ' + esc(String(rt.remote_addr || '')) + ':' + esc(String(rt.remote_port)) + '（改指到 ' + esc(String(created.port)) + '）</li>').join('');
  const ok = await confirmModal('改指中转路由', '<p>本节点有 ' + matches.length + ' 条已启用中转路由指向同协议普通入站，是否一并改指到新建的中转专用入站（端口 ' + esc(String(created.port)) + '）？</p><p>改指后这些路由的中转流量按中转专用入站的倍率（' + esc(String(created.multiplier)) + '×）计费。</p><ul>' + rows + '</ul>', '一并改指');
  if (!ok) return;
  let done = 0;
  for (const rt of matches) {
    try {
      const payload = { relay_id: rt.relay_id == null ? 0 : rt.relay_id, listen_addr: rt.listen_addr, remote_node_id: rt.remote_node_id || 0, remote_addr: rt.remote_addr, remote_port: Number(created.port), proto: rt.proto, enabled: true };
      if (relayPanelId) payload.zhexuexi_panel_id = relayPanelId;
      await api('/api/v1/relay-routes', { method: 'PUT', body: JSON.stringify(payload) });
      done++;
    } catch (e) { toast('路由 ' + String(rt.listen_addr || '') + ' 改指失败：' + (e.message || e), 'err'); }
  }
  if (done) { toast('已改指 ' + done + ' 条路由到中转专用入站', 'ok'); loadRelayRoutes(); }
}
async function deleteRelayRoute(relayId, listen) {
  const rt = relayRoutesCache.find((x) => Number(x.relay_id == null ? 0 : x.relay_id) === Number(relayId) && String(x.listen_addr || '') === String(listen));
  const label = rt ? (rt.listen_addr + ' → ' + relayRouteTargetLabel(rt)) : (listen || '');
  const ok = await confirmModal('删除中转路由', '<p>确定删除路由 <b>' + esc(label) + '</b> 吗？</p><p>删除后中转配置会重下发、realm 重启，已建立的中转连接会断开、须重连；目标节点本身不受影响。</p>', '删除', true);
  if (!ok) return;
  try {
    const delBody = { relay_id: relayId, listen_addr: listen };
    if (relayPanelId) delBody.zhexuexi_panel_id = relayPanelId;
    const r = await api('/api/v1/relay-routes', { method: 'DELETE', body: JSON.stringify(delBody) });
    relayApplyToast(r, '已删除路由');
    loadRelayRoutes();
  } catch (e) { toast('删除失败：' + e.message, 'err'); }
}
/* ---------- 入站模板（v1.4.1 切片 2） ---------- */
let currentInboundsNodeId = null;
let currentInboundsNodeName = '';
let currentInboundsNodeAddress = '';
let currentInboundsNodeUpstreamHost = ''; // v1.4.48：当前入站列表所属节点的上游地址（空＝没配上游）
let currentInboundsNodeUpstreamPort = 0; // v1.4.99：节点上游端口（添加表单跟随节点时配对探测结果用）
let currentInboundsNodeIPv6 = ''; // v1.4.99：节点上报的 IPv6 地址（空＝本机无 v6，“只用 IPv6”不可选）
let currentInboundsNodeCaps = []; // v1.4.99：节点上报的上游能力探测表 [{host, port, ipv6, udp}]
let currentEditInboundId = null;
let inboundsSearch = ''; // v1.4.35（P1-8）：入站列表搜索词
let inboundsPage = 1; // v1.4.35（P1-8）：入站列表当前页
let currentInboundsCache = []; // v1.4.35（P1-8）：入站列表全量缓存（搜索／分页在前端做）

const IB_PROTOCOLS = {
  'vless-reality': { protocol: 'vless', transport: 'reality', security: 'reality' },
  'vless-xhttp': { protocol: 'vless', transport: 'xhttp', security: 'reality' },
  'vless-tls': { protocol: 'vless', transport: 'tcp', security: 'tls' },
  'trojan': { protocol: 'trojan', transport: 'tcp', security: 'tls' },
  'hysteria2': { protocol: 'hysteria2', transport: 'quic', security: 'tls' },
  'tuic': { protocol: 'tuic', transport: 'quic', security: 'tls' },
  'anytls': { protocol: 'anytls', transport: 'tcp', security: 'tls' },
  'shadowsocks': { protocol: 'shadowsocks', transport: 'tcp', security: 'none' },
  'ss2022': { protocol: 'shadowsocks', transport: 'tcp', security: 'none' },
  'socks': { protocol: 'socks', transport: 'tcp', security: 'none' },
};
// SNI 与 REALITY 指纹预设（v1.4.4，切片 4）：用户亲口定的 UI 预设，
// 下拉框里列全部预设＋“自定义”选项，点开不按输入过滤；选“自定义”
// 才出文本框手填。SNI 五个是 1.4.2 定的，datalist 做法已删掉；指纹
// 八个是 1.4.4 新加的。
const SNI_PRESETS = ['www.microsoft.com', 'www.apple.com', 'www.amazon.com', 'www.cloudflare.com', 'www.bing.com'];
const REALITY_FP_PRESETS = ['chrome', 'firefox', 'safari', 'ios', 'android', 'edge', 'qq', 'random'];
const PRESET_CUSTOM_VALUE = '__custom';
// presetOptionsHtml 一组预设下拉框的 option 列表（v1.4.13 起 presetSelectHtml
// 与 rebuildSniSelect 共用）：（留空）＋ extraOptions（已签发证书域名，
// 在前）＋ presets ＋自定义…。返回 { opts, selVal }：current 在预设或
// extraOptions 里时选中它，否则落到“自定义”。泛域名条目只用来帮填：
// current 本身是泛域名（如 *.example.com）时不算“选中了预设”，落到
// “自定义”文本框里（让用户把 * 改成子域名再提交）。
function presetOptionsHtml(presets, current, extraOptions) {
  const cur = String(current || '');
  const extra = extraOptions || [];
  const inOptions = presets.indexOf(cur) !== -1 || extra.some((o) => o.value === cur && o.value.slice(0, 2) !== '*.');
  const selVal = cur === '' ? '' : (inOptions ? cur : PRESET_CUSTOM_VALUE);
  const opts = '<option value="">（留空）</option>' +
    extra.map((o) => '<option value="' + esc(o.value) + '"' + (o.value === selVal ? ' selected' : '') + '>' + esc(o.label || o.value) + '</option>').join('') +
    presets.map((p) => '<option value="' + esc(p) + '"' + (p === selVal ? ' selected' : '') + '>' + esc(p) + '</option>').join('') +
    '<option value="' + PRESET_CUSTOM_VALUE + '"' + (selVal === PRESET_CUSTOM_VALUE ? ' selected' : '') + '>自定义…</option>';
  return { opts, selVal };
}
// presetSelectHtml 一组“下拉框＋自定义文本框”的 HTML：current 在预设
// 里时下拉框选中它、文本框隐藏；不在预设里时下拉框选“自定义”、文本
// 框显示并填 current。selectId／customId 由调用方定（页面与弹窗各
// 用一套 id，不撞）。extraOptions 可选：插在预设前面的头部选项
// （v1.4.13：编辑弹窗的 SNI 框传已签发证书域名，见 certSniOptions）。
function presetSelectHtml(selectId, customId, presets, current, customPlaceholder, extraOptions) {
  const cur = String(current || '');
  const built = presetOptionsHtml(presets, current, extraOptions);
  return '<select id="' + selectId + '">' + built.opts + '</select>' +
    '<input id="' + customId + '" placeholder="' + esc(customPlaceholder || '') + '" value="' + esc(built.selVal === PRESET_CUSTOM_VALUE ? cur : '') + '"' + (built.selVal === PRESET_CUSTOM_VALUE ? '' : ' style="display:none;margin-top:6px"') + '>';
}
// certSniOptions 已签发证书域名拼成 SNI 下拉框的头部选项（v1.4.13）：
// 只列有效的（未过期，nodeCertValid 为真），去重；泛域名条目标出来
// （如 *.example.com（一级子域名都可用）），option 的 value 必须是
// 干净的域名，括号说明只放显示文本里。复用 nodeCertsCache，不新存
// 一份、不新加后端接口。缓存为空时返回 []，下拉框退化成原来的预设＋
// 自定义，不报错。
function certSniOptions() {
  const seen = {};
  const out = [];
  nodeCertsCache.forEach((c) => {
    if (!nodeCertValid(c)) return;
    const d = String(c.domain || '').trim().toLowerCase();
    if (!d || seen[d]) return;
    seen[d] = true;
    out.push({ value: d, label: d.slice(0, 2) === '*.' ? d + '（一级子域名都可用）' : d });
  });
  return out;
}
// rebuildSniSelect 把一个已在 DOM 里的 SNI 下拉框重建成“已签发证书域名
// 在前＋5 个 SNI 预设＋自定义…”（v1.4.13，添加弹窗打开时调一次；证书
// 列表是 loadNodeInbounds 时 loadNodeCerts 拉过的，缓存是新鲜的）。
// 当前值能保留就保留：已选证书域名／预设留在下拉框里，手填的值留在
// 自定义文本框里；缓存为空时退化成原来的预设＋自定义。
function rebuildSniSelect(sel, cus) {
  if (!sel) return;
  const cur = sel.value === PRESET_CUSTOM_VALUE ? (cus ? cus.value : '') : sel.value;
  const built = presetOptionsHtml(SNI_PRESETS, cur, certSniOptions());
  sel.innerHTML = built.opts;
  if (!cus) return;
  if (built.selVal === PRESET_CUSTOM_VALUE) { cus.value = cur; cus.style.display = ''; }
  else { cus.value = ''; cus.style.display = 'none'; }
}
// wireCertSniSelect 泛域名条目选后的处理（v1.4.13）：选了泛域名不直接
// 提交——切到“自定义…”，把 *.example.com 预填进自定义文本框，让用户
// 把 * 改成自己的子域名再提交（入站域名必须是具体子域名）。在
// wirePresetSelect 之后绑：先让它把自定义框隐藏，再由这里重新显示并
// 预填（光标落在 * 上，方便直接改）。改完值后照常调一次 syncCertGate，
// 让置灰按文本框里的具体子域名算。
// 注意：这里只帮填域名框，不决定用哪张证书——证书绑定是后端下发时
// nodeCertForDomain 自动匹配（精确优先、再泛域名），下拉选择不影响它，
// 也不存证书 ref；DNS 解析也不变，每个子域名仍各做 A 记录。
function wireCertSniSelect(selectId, customId, root) {
  const sel = (root || document).querySelector('#' + selectId);
  const cus = (root || document).querySelector('#' + customId);
  if (!sel || !cus) return;
  sel.addEventListener('change', () => {
    const v = sel.value;
    if (v.slice(0, 2) !== '*.') return;
    cus.value = v;
    sel.value = PRESET_CUSTOM_VALUE;
    cus.style.display = '';
    cus.focus();
    try { cus.setSelectionRange(0, 1); } catch (e) { /* 选不中 * 也不影响提交 */ }
    syncCertGate();
  });
}
// presetSelectValue 读一组预设下拉框的值：选了预设就返回预设，选了
// “自定义”就返回文本框里手填的值。
function presetSelectValue(selectEl, customEl) {
  if (!selectEl) return '';
  if (selectEl.value === PRESET_CUSTOM_VALUE) return (customEl ? customEl.value : '').trim();
  return selectEl.value;
}
// wirePresetSelect 给一组预设下拉框绑 change：切到“自定义”时显示文本
// 框、切回预设时隐藏。root 不传时在整个 document 里找。
function wirePresetSelect(selectId, customId, root) {
  const sel = (root || document).querySelector('#' + selectId);
  const cus = (root || document).querySelector('#' + customId);
  if (!sel || !cus) return;
  sel.addEventListener('change', () => {
    if (sel.value === PRESET_CUSTOM_VALUE) { cus.style.display = ''; cus.focus(); }
    else cus.style.display = 'none';
  });
}
function ibProtocolLabel(inb) {
  if (inb.protocol === 'vless' && inb.transport === 'reality') return 'VLESS＋REALITY＋Vision';
  if (inb.protocol === 'vless' && inb.transport === 'xhttp') return 'VLESS＋REALITY＋XHTTP';
  if (inb.protocol === 'vless' && inb.security === 'tls') return 'VLESS＋TLS＋Vision';
  if (inb.protocol === 'vless') return 'VLESS';
  if (inb.protocol === 'shadowsocks') return (String(inb.ss_method || '').indexOf('2022-') === 0 ? 'Shadowsocks 2022' : 'Shadowsocks');
  if (inb.protocol === 'hysteria2') return 'Hysteria2';
  if (inb.protocol === 'tuic') return 'TUIC';
  if (inb.protocol === 'anytls') return 'AnyTLS';
  if (inb.protocol === 'trojan') return 'Trojan';
  if (inb.protocol === 'socks') return 'SOCKS5';
  return inb.protocol || '';
}
function ibIsTCP(inb) { return ['tcp', 'reality', 'xhttp', 'tls'].indexOf(inb.transport) !== -1; }
function showInboundsError(msg) {
  const box = $('#nodes-inbounds-error');
  if (!box) return;
  if (!msg) { box.classList.add('hidden'); box.hidden = true; box.textContent = ''; return; }
  box.textContent = msg; box.classList.remove('hidden'); box.hidden = false;
}
// 入站模板改弹窗（v1.4.12）：以前点“入站模板”是在节点列表下方 inline
// 展开一张表单，现在点开统一弹窗（openModal，遮罩／Esc／×／点别处关、
// 一次只开一个，与详情弹窗和入站编辑弹窗同一套）。表单 HTML 放在
// index.html 的 <template id="nodes-inbounds-template"> 里，每次打开
// 时克隆一份放进弹窗、现场绑定；关弹窗即丢弃，下次打开是全新表单。
// 帮助提示框 #ib-help-pop 本来就挂在 body 下、position:fixed，不会
// 被弹窗裁掉。编辑弹窗保存后调 loadNodeInbounds：弹窗已关就重新打开
// 入站模板弹窗（回到刚才的位置、列表已刷新）；添加表单在 v1.4.13 起是
// 单独的弹窗（openNodeIbAddModal），提交成功后同样关掉添加弹窗、调
// loadNodeInbounds 回到入站模板弹窗；提交失败时弹窗保持打开，报错显示
// 在弹窗内，表单原样保留不用重填。
function openNodeInboundsModal() {
  const tpl = document.getElementById('nodes-inbounds-template');
  if (!tpl) return null;
  const m = openModal('', true);
  if (!m) return null;
  const body = m.querySelector('.modal-body');
  if (!body) return null;
  body.appendChild(tpl.content.cloneNode(true));
  const title = body.querySelector('#nodes-inbounds-title');
  if (title) title.textContent = '入站模板 —— ' + currentInboundsNodeName;
  wireNodeInboundsModal(m);
  return m;
}
function wireNodeInboundsModal(m) {
  // 入站模板（v1.4.1 切片 2）：只留三件套按钮与“手动添加入站”按钮
  // （v1.4.13 起添加表单搬进单独的弹窗，见 openNodeIbAddModal／
  // wireNodeIbAddModal）。
  onIn(m, '#nodes-trio-btn', 'click', async () => {
    if (!currentInboundsNodeId) { toast('先在上面点一个节点的“入站模板”', 'err'); return; }
    try {
      const r = await apiPost('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds/default-trio', { domain: $('#nodes-trio-domain', m).value.trim() });
      toast('已生成 ' + (r.created || []).length + ' 条入站' + (r.note ? '：' + r.note : ''), 'ok');
      loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (e) { showInboundsError(e.message); }
  });
  onIn(m, '#nodes-ib-add-open', 'click', () => { openNodeIbAddModal(); });
  syncCertGate();
}
// 手动添加入站改单独弹窗（v1.4.13）：以前添加表单嵌在入站模板弹窗里
// （列表下方、“添加入站” h3 下面），现在拆出来单独成一个弹窗；入站模板
// 弹窗保持原样（只留三件套＋入站列表），两个入口不合并。表单 HTML 放在
// index.html 的 <template id="nodes-ib-add-template"> 里，每次打开时克隆
// 一份放进弹窗、现场绑定；关弹窗即丢弃，下次打开是全新表单。提交成功后
// 关掉添加弹窗、重新打开入站模板弹窗（列表已刷新，照编辑弹窗
// openInboundEditModal 的做法）；提交失败时弹窗保持打开，报错显示在
// 弹窗内，表单原样保留不用重填。
function openNodeIbAddModal() {
  const tpl = document.getElementById('nodes-ib-add-template');
  if (!tpl) return null;
  const m = openModal('', true);
  if (!m) return null;
  const body = m.querySelector('.modal-body');
  if (!body) return null;
  body.appendChild(tpl.content.cloneNode(true));
  const title = body.querySelector('#nodes-ib-add-title');
  if (title) title.textContent = '手动添加入站 —— ' + currentInboundsNodeName;
  wireNodeIbAddModal(m);
  return m;
}
// relayDefaultMultiplier 中转专用入站默认倍率（v1.4.95）：本节点首条
// 已启用、非中转专用、同协议普通入站倍率 ×2，没有时默认 2；
// 9929 的普通入站倍率是 2 → 默认 4，其余节点普通入站是 1 → 默认 2。
function relayDefaultMultiplier(proto) {
  const list = currentInboundsCache || [];
  for (const inb of list) {
    if (!inb.enabled || inb.relay_only || inb.protocol !== proto) continue;
    const m = Number(inb.multiplier) || 1;
    return Math.min(100, Math.round(m * 2 * 10) / 10);
  }
  return 2;
}
function wireNodeIbAddModal(m) {
  // 添加表单的绑定（v1.4.13 前在 wireNodeInboundsModal 里，整块搬过来）。
  // SNI 与 REALITY 指纹是真正下拉框（v1.4.4）：select＋自定义文本框，见 presetSelectHtml。
  // v1.4.13：打开时按已签发证书重建 SNI 下拉框（有效证书域名在前＋5 个
  // 预设＋自定义…；缓存为空时退化成原来的预设＋自定义），泛域名条目选
  // 后进自定义框（wireCertSniSelect，在 wirePresetSelect 之后绑）。
  rebuildSniSelect($('#nodes-ib-sni', m), $('#nodes-ib-sni-custom', m));
  wirePresetSelect('nodes-ib-sni', 'nodes-ib-sni-custom', m);
  wireCertSniSelect('nodes-ib-sni', 'nodes-ib-sni-custom', m);
  wirePresetSelect('nodes-ib-reality-fingerprint', 'nodes-ib-reality-fingerprint-custom', m);
  const ssMethodWrap = $('#nodes-ib-ss-method-wrap', m);
  const ssPwWrap = $('#nodes-ib-ss-pw-wrap', m);
  const socksUserWrap = $('#nodes-ib-socks-user-wrap', m);
  const socksPwWrap = $('#nodes-ib-socks-pw-wrap', m);
  // v1.4.51：SOCKS5上游出口三档——跟随节点（默认）／自定义上游／直连；不
  // 再置灰（自定义与直连都不依赖节点上游；跟随节点时节点没配上
  // 游就是直连）。选自定义时才显示自定义地址等 4 个字段。
  const upModeSel = $('#nodes-ib-upstream-mode', m);
  const upCustomWrap = $('#nodes-ib-upstream-custom-wrap', m);
  const syncUpstreamCustom = () => { if (upCustomWrap) upCustomWrap.style.display = upModeSel && upModeSel.value === 'custom' ? '' : 'none'; syncEgressVersion(); };
  // 出口 IP 版本（v1.4.99）：只在走上游（follow／custom）时显示，
  // 直连时整行藏起来；“只用 IPv6”按节点 v6＋生效上游的探测结果置
  // 灰并写明原因（跟随节点用节点上配的上游，自定义用表单里填的）。
  const egressWrap = $('#nodes-ib-egress-version-wrap', m);
  const egressSel = $('#nodes-ib-egress-version', m);
  const egressNote = $('#nodes-ib-egress-version-note', m);
  function syncEgressVersion() {
    const mode = upModeSel ? upModeSel.value : 'follow';
    const show = mode === 'follow' || mode === 'custom';
    if (egressWrap) egressWrap.style.display = show ? '' : 'none';
    if (!show || !egressSel) return;
    let host = '';
    let port = 0;
    if (mode === 'custom') {
      host = ($('#nodes-ib-upstream-host', m).value || '').trim();
      port = parseInt(($('#nodes-ib-upstream-port', m).value || '').trim(), 10) || 0;
    } else {
      host = currentInboundsNodeUpstreamHost || '';
      port = currentInboundsNodeUpstreamPort || 0;
    }
    const chk = egressV6Check(mode, host, port, currentInboundsNodeIPv6, currentInboundsNodeCaps);
    const v6opt = egressSel.querySelector('option[value="v6"]');
    if (v6opt) { v6opt.disabled = !chk.ok; v6opt.title = chk.ok ? '' : chk.reason; }
    if (!chk.ok && egressSel.value === 'v6') egressSel.value = 'auto';
    if (egressNote) {
      egressNote.hidden = chk.ok;
      egressNote.textContent = chk.ok ? '' : '只用 IPv6 暂不可选：' + chk.reason;
    }
  }
  if (upModeSel) { syncUpstreamCustom(); onIn(m, '#nodes-ib-upstream-mode', 'change', syncUpstreamCustom); }
  onIn(m, '#nodes-ib-upstream-host', 'input', syncEgressVersion);
  onIn(m, '#nodes-ib-upstream-port', 'input', syncEgressVersion);
  // 端口跳跃（v1.4.76，②）：只在 HY2/TUIC 时显示端口段输入框；
  // 其他协议填了后端也拦（validateInbound），前端先藏起来。
  const hopWrap = $('#nodes-ib-hop-ports-wrap', m);
  const syncHopPorts = () => { const v = $('#nodes-ib-protocol', m); if (hopWrap) hopWrap.style.display = v && (v.value === 'hysteria2' || v.value === 'tuic') ? '' : 'none'; };
  syncHopPorts();
  if (ssMethodWrap) ssMethodWrap.style.display = 'none';
  if (ssPwWrap) ssPwWrap.style.display = 'none';
  if (socksUserWrap) socksUserWrap.style.display = 'none';
  if (socksPwWrap) socksPwWrap.style.display = 'none';
  // 中转专用入站（v1.4.95）：勾上后端口留空自动分配、倍率预填
  // 2×同协议普通入站（可改）；取消勾选恢复勾选前的倍率。
  const relayCb = $('#nodes-ib-relay-only', m);
  const relayOn = () => !!(relayCb && relayCb.checked);
  let relayMultSaved = null;
  const syncRelayOnly = () => {
    const on = relayOn();
    const portEl = $('#nodes-ib-port', m);
    const multEl = $('#nodes-ib-multiplier', m);
    if (portEl) portEl.placeholder = on ? '留空自动分配' : '8443';
    if (!multEl) return;
    if (!on) {
      if (relayMultSaved != null) { multEl.value = relayMultSaved; relayMultSaved = null; }
      return;
    }
    if (relayMultSaved == null) relayMultSaved = multEl.value;
    multEl.value = String(relayDefaultMultiplier(IB_PROTOCOLS[$('#nodes-ib-protocol', m).value].protocol));
  };
  if (relayCb) onIn(m, '#nodes-ib-relay-only', 'change', syncRelayOnly);
  onIn(m, '#nodes-ib-protocol', 'change', () => {
    const v = $('#nodes-ib-protocol', m).value;
    const ss = v === 'shadowsocks' || v === 'ss2022';
    const sk = v === 'socks';
    if (ssMethodWrap) ssMethodWrap.style.display = ss ? '' : 'none';
    if (ssPwWrap) ssPwWrap.style.display = ss ? '' : 'none';
    if (socksUserWrap) socksUserWrap.style.display = sk ? '' : 'none';
    if (socksPwWrap) socksPwWrap.style.display = sk ? '' : 'none';
    // 备用协议默认端口（v1.4.10，切片 6）：SS／SS2022 8388、SOCKS5 1080；
    // 只在端口空着时填，不覆盖用户手填的值。勾了中转专用就不填
    // （8388／1080 不在专用端口段里，留空等后端自动分配，v1.4.95）。
    const portEl = $('#nodes-ib-port', m);
    if (portEl && !portEl.value.trim() && !relayOn()) {
      if (ss) portEl.value = '8388';
      else if (sk) portEl.value = '1080';
    }
    if (v === 'ss2022') $('#nodes-ib-ss-method', m).value = '2022-blake3-aes-128-gcm';
    if (v === 'shadowsocks') $('#nodes-ib-ss-method', m).value = 'aes-256-gcm';
    // 端口跳跃（v1.4.76，②）：换协议时端口段输入框跟着显隐。
    syncHopPorts();
    // v1.4.95：勾了中转专用时换协议，倍率跟着重算（2×新协议普通入站）。
    syncRelayOnly();
    // v1.4.11：提示框还开着时，内容按新协议刷新（端口／SNI／密码等口径会变）。
    ibHelpRefresh();
    // v1.4.12：换协议时证书置灰跟着刷新（TLS 协议没证书选不了）。
    syncCertGate();
  });
  // v1.4.12：改 SNI／域名时证书置灰跟着刷新（按域名有没有证书）。
  onIn(m, '#nodes-ib-sni', 'change', syncCertGate);
  onIn(m, '#nodes-ib-sni-custom', 'input', syncCertGate);
  onIn(m, '#nodes-inbound-add-form', 'submit', async (e) => {
    e.preventDefault();
    ibHelpHide(); // v1.4.11：提交时关掉字段帮助提示框。
    if (!currentInboundsNodeId) { toast('先在上面点一个节点的“入站模板”', 'err'); return; }
    const proto = $('#nodes-ib-protocol', m).value;
    const mm = IB_PROTOCOLS[proto];
    const tag = $('#nodes-ib-tag', m).value.trim();
    const port = parseInt($('#nodes-ib-port', m).value, 10);
    // 备用协议端口留空时走后端模板默认值（SS／SS2022 8388、SOCKS5 1080），
    // 其他协议端口必填（v1.4.10，切片 6）；中转专用入站端口留空走
    // 后端自动分配（v1.4.95）。
    const isBackupProto = proto === 'shadowsocks' || proto === 'ss2022' || proto === 'socks';
    const relayOnly = relayOn();
    if (!tag || (port && (port < 1 || port > 65535)) || (!port && !isBackupProto && !relayOnly)) { toast('tag 与端口（1–65535）都要填', 'err'); return; }
    // v1.4.95：XHTTP 入站不能勾中转专用（XHTTP 只作服务端 fallback，
    // 不进订阅，也不出中转链接）；后端 validateInbound 也拦，这里先拦
    // 一句，不用等后端往返。
    if (relayOnly && proto === 'vless-xhttp') { toast('中转专用入站不支持 XHTTP：XHTTP 只作服务端 fallback，不进订阅', 'err'); return; }
    const body = { inbound_tag: tag, protocol: mm.protocol, transport: mm.transport, security: mm.security, port: port || 0, listen: $('#nodes-ib-listen', m).value.trim(), sni: presetSelectValue($('#nodes-ib-sni', m), $('#nodes-ib-sni-custom', m)), relay_only: relayOnly };
    // v1.4.12：TLS 入站＋域名没有可用证书就拦住（先在下方节点证书里签发）。
    const block = certGateBlocks(proto, body.sni, '', '');
    if (block) { toast(block, 'err'); return; }
    // v1.4.13：入站域名不能是泛域名——泛域名条目选后已进自定义框预填，
    // 用户须把 * 改成具体子域名再提交；原样留着 *. 的直接拦住（后端
    // validateInbound 只判空，不拦泛域名，这里是唯一一道关）。
    if (body.sni.slice(0, 2) === '*.') { toast('入站域名不能是泛域名：把 * 改成具体子域名再提交（如 hy2ceshi.example.com）', 'err'); return; }
    const fpAdd = presetSelectValue($('#nodes-ib-reality-fingerprint', m), $('#nodes-ib-reality-fingerprint-custom', m));
    if (fpAdd) body.reality_fingerprint = fpAdd;
    if (proto === 'shadowsocks' || proto === 'ss2022') {
      body.ss_method = $('#nodes-ib-ss-method', m).value;
      const ssPw = $('#nodes-ib-ss-password', m).value.trim();
      if (ssPw) body.ss_password = ssPw;
      // SS2022 密码不是普通随机串：按方法长度生成 base64 密钥
      // （128-gcm 16 字节，其余 32 字节；agent 0.1.7 实测口径），
      // 否则后端校验 400、节点上 Xray 也会报 bad key 拒掉。
      else if (proto === 'ss2022') body.ss_password = randomSS2022Key($('#nodes-ib-ss-method', m).value === '2022-blake3-aes-128-gcm' ? 16 : 32);
      else body.ss_password = randomPassword1401(16);
    }
    if (proto === 'socks') {
      const su = $('#nodes-ib-socks-username', m).value.trim();
      if (su) body.socks_username = su;
      body.socks_password = $('#nodes-ib-socks-password', m).value.trim() || randomPassword1401(16);
    }
    // v1.4.51：倍率与编辑框同口径（parseTrafficMultiplier：空着＝1，
    // 0.1–100 之外报错拦住）；SOCKS5上游出口三档始终提交（默认跟随节点）。
    const multAdd = parseTrafficMultiplier($('#nodes-ib-multiplier', m));
    if (multAdd == null) return;
    body.multiplier = multAdd;
    // 端口跳跃（v1.4.76，②）：只在 HY2/TUIC 时提交；留空 = 用全局默认。
    const hpAdd = ($('#nodes-ib-hop-ports', m) || {}).value;
    if (hpAdd && hpAdd.trim()) body.hop_ports = hpAdd.trim();
    const upModeAdd = upModeSel ? upModeSel.value : 'follow';
    body.upstream_mode = upModeAdd;
    // v1.4.99：出口 IP 版本只在走上游时提交（直连不发，后端归一化也会清掉）。
    if (upModeAdd !== 'direct' && egressSel) body.egress_ip_version = egressSel.value;
    if (upModeAdd === 'custom') {
      const cuHost = $('#nodes-ib-upstream-host', m).value.trim();
      const cuPort = parseInt($('#nodes-ib-upstream-port', m).value, 10);
      if (!cuHost) { toast('自定义上游要填上游地址', 'err'); return; }
      if (!cuPort || cuPort < 1 || cuPort > 65535) { toast('自定义上游端口要在 1–65535 之间', 'err'); return; }
      body.upstream_host = cuHost;
      body.upstream_port = cuPort;
      const cuUser = $('#nodes-ib-upstream-user', m).value.trim();
      if (cuUser) body.upstream_username = cuUser;
      const cuPass = $('#nodes-ib-upstream-pass', m).value;
      if (cuPass) body.upstream_password = cuPass;
    }
    try {
      const r = await apiPost('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds', body);
      toast('入站已添加，节点 60 秒内应用', 'ok');
      // v1.4.13：提交成功后关掉添加弹窗、重新打开入站模板弹窗（列表已刷新，
      // 照编辑弹窗 openInboundEditModal 的做法）。提交失败走 catch，弹窗保持
      // 打开、报错显示在弹窗内，表单原样保留不用重填。
      closeModal();
      // v1.4.95：建完中转专用入站，问要不要把指向本节点同协议普通入站的
      // 已启用路由一并改指到新端口（手动改指，改指即改计费，不自动改）。
      if (r && r.inbound && r.inbound.relay_only) await maybeOfferRelayRetarget(currentInboundsNodeId, currentInboundsNodeAddress, r.inbound);
      loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (err2) { showInboundsError(err2.message); }
  });
  // v1.4.52：取消按钮（与编辑入站弹窗同款做法）：点后直接关弹窗，不提交、
  // 不保存任何内容；模板是克隆的，关弹窗即丢弃，下次打开是全新表单。
  onIn(m, '#nodes-ib-add-cancel', 'click', closeModal);
  syncCertGate();
}
async function loadNodeInbounds(nodeId, nodeName, nodeAddress) {
  currentInboundsNodeId = nodeId; currentInboundsNodeName = nodeName || '';
  // 节点地址只在点“入站模板”时传进来（SOCKS5 配置卡要显示它）；
  // 列表内刷新（停用／编辑／换端口后重载）不传时保留上次的值。
  if (nodeAddress != null) currentInboundsNodeAddress = nodeAddress;
  // 弹窗还没开就先开（点“入站模板”走这里）；已经开着只刷新列表，
  // 不重建弹窗（表单里填了一半的值不丢）。
  if (!document.querySelector('#nodes-inbounds-list')) {
    // v1.4.35（P1-8）：新开入站模板弹窗时搜索与页码回到初始态。
    inboundsSearch = ''; inboundsPage = 1;
    if (!openNodeInboundsModal()) return;
  } else {
    const t = document.querySelector('#nodes-inbounds-title');
    if (t) t.textContent = '入站模板 —— ' + currentInboundsNodeName;
  }
  showInboundsError('');
  try {
    // 证书先拉（入站列表的证书列与置灰都读它；拉不到就当作没有证书）。
    await loadNodeCerts();
    // v1.4.62：中转行读 relayRoutesCache，进弹窗时再拉一次中转路由，
    // 免得刚进节点页就点开弹窗、缓存还没回来，把有中转读成仅直连。
    await loadRelayRoutes();
    const r = await api('/api/v1/nodes/' + encodeURIComponent(nodeId) + '/inbounds');
    // v1.4.48：回包带 upstream_host，编辑框开关置灰与卡片出口行都读它。
    currentInboundsNodeUpstreamHost = String(r.upstream_host || '').trim();
    // v1.4.99：回包再带 upstream_port／ipv6／upstream_caps，出口 IP
    // 版本选项（“只用 IPv6”置灰）与入站卡片探测行都读它们。
    currentInboundsNodeUpstreamPort = Number(r.upstream_port) || 0;
    currentInboundsNodeIPv6 = String(r.ipv6 || '').trim();
    currentInboundsNodeCaps = Array.isArray(r.upstream_caps) ? r.upstream_caps : [];
    renderNodeInbounds(r.inbounds || []);
  } catch (e) { showInboundsError('加载入站失败：' + e.message); }
}
function renderNodeInbounds(inbounds) {
  const wrap = $('#nodes-inbounds-list');
  if (!wrap) return;
  // 443 端口主人：TCP 443 与 UDP 443 各是谁在占。
  let tcp443 = null, udp443 = null;
  inbounds.forEach((inb) => {
    if (!inb.enabled || inb.port !== 443) return;
    if (ibIsTCP(inb) && !tcp443) tcp443 = inb;
    if (inb.transport === 'quic' && !udp443) udp443 = inb;
  });
  $('#nodes-443-owner').textContent = 'TCP 443：' + (tcp443 ? tcp443.inbound_tag + ' 占用' : '空闲') + '；UDP 443：' + (udp443 ? udp443.inbound_tag + ' 占用' : '空闲') + '。TCP 443 与 UDP 443 各只能一个入站占，冲突时保存会报错并写明是哪两个入站。';
  currentInboundsCache = inbounds.slice();
  // v1.4.100：有孪生的原入站 tag 集（卡片上标“已有上游孪生”，免得
  // 用户以为上游丢了——上游在孪生上，原入站回直连是设计如此）。
  const twinOrigTags = {};
  currentInboundsCache.forEach((x) => { if (x.upstream_twin_of) twinOrigTags[String(x.upstream_twin_of).trim()] = true; });
  // v1.4.35（P1-8）：入站列表加搜索（名称／协议／端口／SNI），条数多了再加分页。
  // v1.4.95：搜“中转专用”能筛出中转专用入站。
  // v1.4.100：搜“上游孪生”／“C 链接”能筛出上游孪生入站。
  const filteredInbounds = currentInboundsCache.filter((inb) => matchSubText(inboundsSearch, [inb.inbound_tag, ibProtocolLabel(inb), String(inb.port), inb.sni, inb.domain, inb.relay_only ? '中转专用' : '', inb.upstream_twin_of ? '上游孪生 C 链接' : '']));
  if (!filteredInbounds.length) { wrap.innerHTML = inbounds.length ? '<div class="empty">没有匹配的入站，换个关键词试试。</div>' : '<div class="empty">还没有入站。点“一键生成默认三件套”，或点“手动添加入站”。</div>'; wireInboundsSearch(); return; }
  const pgInbounds = paginateSize(filteredInbounds, inboundsPage, storedPageSize());
  inboundsPage = pgInbounds.cur;
  wrap.innerHTML = pgInbounds.slice.map((inb) => {
    const isReality = inb.transport === 'reality' || inb.transport === 'xhttp';
    // 证书列（v1.4.12，切片 7）：REALITY 行显示“无证书”；TLS 入站
    // （HY2／TUIC／AnyTLS／Trojan／VLESS＋TLS）有证书显示域名与剩余
    // 天数，没有显示“无证书（须先签发）”且整行置灰、启用／编辑／换端口／
    // 轮换密钥点不开（删除保留可用，免得坏入站删不掉）；其它协议不显示
    // 证书行（用不上证书）。
    const needsCert = inb.protocol === 'hysteria2' || inb.protocol === 'tuic' || inb.protocol === 'anytls' || inb.protocol === 'trojan' || (inb.protocol === 'vless' && inb.security === 'tls');
    const certDomain = needsCert ? (inb.domain || inb.sni || '') : '';
    const cert = needsCert ? nodeCertForDomain(certDomain) : null;
    const noCert = needsCert && !cert;
    const certCell = isReality ? '无证书' : (needsCert ? (cert ? '证书：' + cert.domain + '（剩余 ' + (cert.days_left == null ? '—' : cert.days_left) + ' 天）' : '无证书（须先签发）') : null);
    const dis = noCert ? ' disabled title="没有可用证书，先在下方节点证书里签发"' : '';
    return '<div class="card' + (noCert ? ' ib-no-cert' : '') + '" style="margin-bottom:12px"><div class="kv"><span>入站</span><b>' + esc(inb.inbound_tag || '') + '</b></div>' +
      '<div class="kv"><span>协议</span><b>' + esc(ibProtocolLabel(inb)) + '</b></div>' +
      // v1.4.95：中转专用入站卡片上标出来（只出中转链接、不出直连链接）。
      (inb.relay_only ? '<div class="kv"><span>用途</span><b>中转专用（只出中转链接）</b></div>' : '') +
      // v1.4.100：上游孪生入站卡片上标出来（只出 C 链接、不出直连链接）。
      (inb.upstream_twin_of ? '<div class="kv"><span>用途</span><b>上游孪生（只出 C 链接） <button type="button" class="info-btn" data-info="h204" aria-label="查看说明">!</button></b></div>' : '') +
      // v1.4.100：有孪生的原入站卡片上标出来（上游在孪生上，原入站回直连）。
      (!inb.upstream_twin_of && twinOrigTags[String(inb.inbound_tag || '').trim()] ? '<div class="kv"><span>上游孪生</span><b>已有（C 链接在孪生入站上） <button type="button" class="info-btn" data-info="h204" aria-label="查看说明">!</button></b></div>' : '') +
      '<div class="kv"><span>端口</span><b>' + esc(String(inb.port)) + '（' + (ibIsTCP(inb) ? 'TCP' : (inb.transport === 'quic' ? 'UDP' : inb.transport)) + '）</b></div>' +
      '<div class="kv"><span>监听地址</span><b>' + esc(inb.listen || '0.0.0.0') + '</b></div>' +
      '<div class="kv"><span>SNI / 域名</span><b>' + esc(inb.sni || inb.domain || '—') + '</b></div>' +
      (certCell != null ? '<div class="kv"><span>证书</span><b>' + esc(certCell) + '</b></div>' : '') +
      (isReality ? '<div class="kv"><span>REALITY 公钥</span><b style="word-break:break-all">' + esc(inb.reality_public_key || '—') + '</b></div><div class="kv"><span>short id</span><b>' + esc(inb.reality_short_id || '—') + '</b></div>' : '') +
      (inb.protocol === 'shadowsocks' ? '<div class="kv"><span>加密方法</span><b>' + esc(inb.ss_method || '—') + '</b></div>' : '') +
      // SOCKS5 手动配置卡（v1.4.10，切片 6；§8.4）：地址用节点地址，
      // 端口／用户名／密码照入站字段显示；SOCKS5 不进订阅，手动填客户端。
      (inb.protocol === 'socks' ? '<div class="kv"><span>SOCKS5 地址</span><b>' + esc(currentInboundsNodeAddress || inb.listen || '—') + '</b></div>' +
      '<div class="kv"><span>SOCKS5 端口</span><b>' + esc(String(inb.port)) + '</b></div>' +
      '<div class="kv"><span>SOCKS5 用户名</span><b>' + esc(inb.socks_username || '—') + '</b></div>' +
      '<div class="kv"><span>SOCKS5 密码</span><b>' + esc(inb.socks_password || '—') + '</b></div>' : '') +
      // v1.4.47：流量倍率不是 1 时标出来（跟落地卡片同款写法）；入站倍率
      // 现在真正生效：计费按 入站倍率 × 节点倍率 × 中转倍率 三层相乘。
      (inb.multiplier && inb.multiplier !== 1 ? '<div class="kv"><span>流量倍率</span><b>×' + esc(String(inb.multiplier)) + '</b></div>' : '') +
      // 端口跳跃（v1.4.76，②）：HY2/TUIC 入站单独填了段才显示；没填
      // 用全局默认，卡片上不写（订阅链接里照常带全局默认段）。
      ((inb.protocol === 'hysteria2' || inb.protocol === 'tuic') && inb.hop_ports ? '<div class="kv"><span>端口跳跃段</span><b>' + esc(inb.hop_ports) + '</b></div>' : '') +
      // v1.4.51：SOCKS5上游出口按入站上游三档显示（跟随节点／自定义地址／直连）；
      // 跟随节点且节点没配上游时是直连（未配上游）；老数据没 mode 时按旧开关兜底。
      // v1.4.62：中转行——有匹配的中转路由（目标是这台节点、协议匹配、
      // 已启用）显示“经××中转”，没有显示“仅直连”。“SOCKS5上游出口”说的是
      // 节点出站走不走 SOCKS5 代理，中转是另一回事，别混。
      '<div class="kv"><span>中转</span><b>' + esc(inboundRelayLabel(inb)) + '</b></div>' +
      '<div class="kv"><span>SOCKS5上游出口</span><b>' + esc(inboundUpstreamLabel(inb, currentInboundsNodeUpstreamHost)) + '</b></div>' +
      // v1.4.99：出口 IP 版本与上游能力探测——只在走上游（follow／
      // custom）的入站上显示；直连入站没有上游，这两行不出现。
      // 探测行读列表接口现算的 inb.upstream_cap（按 host:port 配好
      // 的那条，没探到是 null，显示“未探测”）。
      (inboundUpstreamMode(inb) === 'direct' ? '' :
        '<div class="kv"><span>出口 IP 版本</span><b>' + esc(egressVersionLabel(inboundEgressVersion(inb))) + '</b></div>' +
        '<div class="kv"><span>上游能力探测</span><b>' + esc(upstreamCapLabel(inb.upstream_cap || null)) + '</b></div>') +
      '<div class="kv"><span>状态</span><b>' + (inb.enabled ? '启用' : '停用') + '</b></div>' +
      '<div class="btn-row ib-btn-row">' +
      '<button class="btn secondary sm" type="button" data-ib-toggle="' + esc(String(inb.inbound_id)) + '" data-ib-enabled="' + (inb.enabled ? '1' : '0') + '"' + dis + '>' + (inb.enabled ? '停用' : '启用') + '</button>' +
      '<button class="btn secondary sm" type="button" data-ib-edit="' + esc(String(inb.inbound_id)) + '"' + dis + '>编辑</button>' +
      '<button class="btn secondary sm" type="button" data-ib-change-port="' + esc(String(inb.inbound_id)) + '" data-ib-tag="' + esc(inb.inbound_tag || '') + '"' + dis + '>换端口</button>' +
      (isReality ? '<button class="btn secondary sm" type="button" data-ib-rotate="' + esc(String(inb.inbound_id)) + '" data-ib-tag="' + esc(inb.inbound_tag || '') + '"' + dis + '>轮换密钥</button>' : '') +
      // 单条入站链接＋二维码（v1.4.22，v1.4.23 补全到八种协议）：
      // 后端在入站列表里给 linkable／link_reason；不支持的（XHTTP
      // 只作服务端 fallback、VLESS 明文）按钮置灰并写明原因。
      // 点开弹窗选用户后显示链接与二维码。
      '<button class="btn secondary sm" type="button" data-ib-link="' + esc(String(inb.inbound_id)) + '"' + (inb.linkable === false ? ' disabled title="' + esc(inb.link_reason || '该入站不支持单条链接') + '"' : '') + '>复制链接</button>' +
      '<button class="btn secondary sm" type="button" data-ib-qr="' + esc(String(inb.inbound_id)) + '"' + (inb.linkable === false ? ' disabled title="' + esc(inb.link_reason || '该入站不支持单条链接') + '"' : '') + '>二维码</button>' +
      '<button class="btn danger sm" type="button" data-ib-del="' + esc(String(inb.inbound_id)) + '" data-ib-tag="' + esc(inb.inbound_tag || '') + '">删除</button></div></div>';
  }).join('') + pagerHtml(pgInbounds.total, pgInbounds.cur, pgInbounds.totalPages, 'inbounds');
  $$('[data-ib-toggle]', wrap).forEach((b) => b.addEventListener('click', async () => {
    try {
      await api('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds/' + encodeURIComponent(b.dataset.ibToggle), { method: 'PUT', body: JSON.stringify({ enabled: b.dataset.ibEnabled !== '1' }) });
      toast('已' + (b.dataset.ibEnabled === '1' ? '停用' : '启用') + '，节点 60 秒内应用', 'ok');
      loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (e) { showInboundsError(e.message); }
  }));
  $$('[data-ib-edit]', wrap).forEach((b) => b.addEventListener('click', () => {
    const inb = inbounds.find((x) => String(x.inbound_id) === String(b.dataset.ibEdit));
    if (!inb) return;
    openInboundEditModal(inb);
  }));
  $$('[data-ib-change-port]', wrap).forEach((b) => b.addEventListener('click', async () => {
    const ok = await confirmModal('一键换端口', '<p>确定给入站 <b>' + esc(b.dataset.ibTag || '') + '</b> 换一个随机空闲端口吗？</p><p>换完节点 60 秒内应用，订阅自动更新，不用重新导入。</p>', '换端口', false);
    if (!ok) return;
    try {
      const r = await apiPost('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds/' + encodeURIComponent(b.dataset.ibChangePort) + '/change-port', {});
      toast('端口已换成 ' + r.new_port + '，节点 60 秒内应用，订阅自动更新', 'ok');
      loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (e) { showInboundsError(e.message); }
  }));
  $$('[data-ib-del]', wrap).forEach((b) => b.addEventListener('click', async () => {
    const ok = await confirmModal('删除入站', '<p>确定删除入站 <b>' + esc(b.dataset.ibTag || b.dataset.ibDel) + '</b> 吗？</p><p>节点 60 秒内下线该入站。</p>', '删除', true);
    if (!ok) return;
    try {
      await api('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds/' + encodeURIComponent(b.dataset.ibDel), { method: 'DELETE' });
      toast('已删除', 'ok'); loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (e) { showInboundsError(e.message); }
  }));
  $$('[data-ib-rotate]', wrap).forEach((b) => b.addEventListener('click', async () => {
    const ok = await confirmModal('轮换 REALITY 密钥', '<p>确定轮换入站 <b>' + esc(b.dataset.ibTag || '') + '</b> 的 REALITY 密钥吗？</p><p>轮换后旧订阅链接失效，用户须重新导入。</p>', '轮换', true);
    if (!ok) return;
    try {
      const r = await apiPost('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds/' + encodeURIComponent(b.dataset.ibRotate) + '/rotate-reality-key', {});
      toast(r.note || '密钥已换，旧订阅链接失效', 'ok');
      loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (e) { showInboundsError(e.message); }
  }));
  // 单条入站链接＋二维码（v1.4.22）：「复制链接」「二维码」共用同一个
  // 弹窗（openInboundLinkModal），先选用户再显示链接与二维码。
  $$('[data-ib-link]', wrap).forEach((b) => b.addEventListener('click', () => {
    const inb = inbounds.find((x) => String(x.inbound_id) === String(b.dataset.ibLink));
    if (inb) openInboundLinkModal(inb);
  }));
  $$('[data-ib-qr]', wrap).forEach((b) => b.addEventListener('click', () => {
    const inb = inbounds.find((x) => String(x.inbound_id) === String(b.dataset.ibQr));
    if (inb) openInboundLinkModal(inb);
  }));
  if (pgInbounds.totalPages > 1 || pgInbounds.total > 10) wirePager(wrap, 'inbounds', pgInbounds.cur, pgInbounds.totalPages, (p) => { inboundsPage = p; renderNodeInbounds(currentInboundsCache); });
  wireInboundsSearch();
}
// 入站列表搜索框绑定（v1.4.35，P1-8）：搜索框在入站模板弹窗的 template 里，
// 每次打开弹窗都是新克隆的元素，wireListSearch 的 dataset.wired 守卫按
// 元素算，不会跨弹窗叠加。
function wireInboundsSearch() {
  wireListSearch('#nodes-inbounds-search', (q) => { inboundsSearch = q; inboundsPage = 1; renderNodeInbounds(currentInboundsCache); });
}
// 单条入站链接＋二维码（v1.4.22，v1.4.23 补全到八种协议）：入站卡片上的「复制链接」「二维码」
// 共用这一个弹窗。先选用户（UUID 制协议：链接里嵌这个用户的 UUID；换用户链接就
// 变了，旧链接失效；SS／SOCKS5：凭证是入站级全员共用，换用户链接内容不变），
// 再显示这条入站的链接与二维码（复用订阅页的
// linksHtml 布局：链接框＋复制按钮、二维码图＋复制／下载按钮）。
// 链接与订阅里同一条入站的链接逐字一致（后端同一套拼法）。
// 节点上还没有用户时给直白提示＋去建用户的入口（订阅用户页）。
// 拉取失败时报错留在弹窗里，不关弹窗，换个用户可再试。
async function openInboundLinkModal(inb) {
  const tag = inb.inbound_tag || '';
  const m = openModal('<h2>入站链接 —— ' + esc(tag) + '</h2>' +
    '<p class="muted">这条入站的单条链接：扫码或复制后直接导入客户端就能连，不用走整个订阅。链接与订阅里同一条入站的链接完全一致。</p>' +
    '<div id="ib-link-body"><p class="muted">正在加载用户…</p></div>' +
    '<div class="btn-row"><button class="btn secondary" type="button" id="ib-link-back">返回入站模板</button></div>');
  if (!m) return;
  // 返回入站模板（v1.4.22）：链接弹窗一次只开一个，打开它就顶掉了入站
  // 模板弹窗；点返回时重新打开模板弹窗（列表重新拉取），照编辑弹窗的
  // 做法，不让用户回到节点列表再手动点一次。
  const back = m.querySelector('#ib-link-back');
  if (back) back.addEventListener('click', () => {
    closeModal();
    if (currentInboundsNodeId) loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
  });
  const body = m.querySelector('#ib-link-body');
  if (!body) return;
  let users = [];
  try {
    const r = await api('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/users');
    users = r.users || [];
  } catch (e) {
    body.innerHTML = '<p>加载用户失败：' + esc(e.message) + '</p>';
    return;
  }
  if (!users.length) {
    body.innerHTML = '<p>这个节点还没有用户：先去「订阅用户」里新建一个用户（新建时勾上这个节点），再回来复制链接。</p>' +
      '<div class="btn-row"><button class="btn" type="button" id="ib-link-goto-users">去订阅用户里建用户</button></div>';
    const go = body.querySelector('#ib-link-goto-users');
    if (go) go.addEventListener('click', () => { closeModal(); goto('subscription'); });
    return;
  }
  // 用户下拉框（真正 select，不是 datalist）：选项是能访问这个节点的
  // 用户；独立合并订阅的用户标出来。默认选中第一个，打开就直接出它的链接。
  // SS／SOCKS5（v1.4.23）：凭证是入站级全员共用，轮换影响全部人；
  // 换用户链接内容不变，别以为换用户链接就变。
  const sharedCred = inb.protocol === 'shadowsocks' || inb.protocol === 'socks';
  const optHtml = users.map((u) => {
    const kind = String(u.user_id || '').indexOf('indmerged:') === 0 ? '（独立合并订阅）' : '';
    return '<option value="' + esc(u.user_id || '') + '">' + esc((u.username || u.user_id || '') + kind) + '</option>';
  }).join('');
  body.innerHTML = '<label for="ib-link-user">用户：</label>' +
    '<select id="ib-link-user">' + optHtml + '</select>' +
    (sharedCred ?
      '<p class="muted" id="ib-link-shared-hint">凭证是入站级全员共用，轮换影响全部人；换用户链接内容不变。</p>' :
      '<p class="muted">选一个能访问这个节点的用户：链接里嵌这个用户的 UUID；换用户链接就变了，旧链接失效。</p>') +
    '<div id="ib-link-result"><p class="muted">正在生成链接…</p></div>';
  const sel = body.querySelector('#ib-link-user');
  const result = body.querySelector('#ib-link-result');
  const load = async () => {
    const key = sel ? sel.value : '';
    if (!key || !result) return;
    result.innerHTML = '<p class="muted">正在生成链接…</p>';
    try {
      const r = await api('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds/' + encodeURIComponent(inb.inbound_id) + '/link?user_id=' + encodeURIComponent(key));
      const label = r.label || tag || '入站';
      result.innerHTML = linksHtml([{ label: label, link: r.link }], r.qr ? { [label]: r.qr } : null) +
        (r.qr ? '' : '<p class="muted">二维码生成失败，仅显示链接。</p>');
    } catch (e) {
      result.innerHTML = '<p>生成链接失败：' + esc(e.message) + '</p>';
    }
  };
  if (sel) sel.addEventListener('change', load);
  load();
}
function ibCompositeValue(inb) {
  if (inb.protocol === 'vless' && inb.transport === 'reality') return 'vless-reality';
  if (inb.protocol === 'vless' && inb.transport === 'xhttp') return 'vless-xhttp';
  if (inb.protocol === 'vless' && inb.security === 'tls') return 'vless-tls';
  if (inb.protocol === 'vless') return 'vless-tls';
  if (inb.protocol === 'shadowsocks') return (String(inb.ss_method || '').indexOf('2022-') === 0 ? 'ss2022' : 'shadowsocks');
  if (inb.protocol === 'hysteria2') return 'hysteria2';
  if (inb.protocol === 'tuic') return 'tuic';
  if (inb.protocol === 'anytls') return 'anytls';
  if (inb.protocol === 'trojan') return 'trojan';
  if (inb.protocol === 'socks') return 'socks';
  return 'vless-reality';
}
// 编辑入站（v1.4.2，切片 3）：点编辑弹 modal 对话框改，不在页面最下方
// 展开表单。能改全部字段，包括入站 tag（改名后端按 PUT 改 tag 处理，
// 同一条入站换名，订阅跟着新 tag 走，不用删了重建）。
// SNI 与 REALITY 指纹是真正下拉框（v1.4.4）：select 列全部预设＋“自定义”
// 出文本框，不按输入过滤（datalist 做法已删）；改 SNI 时后端同步 dest
// 与 serverNames（SNI 是唯一事实来源，见 syncRealitySNIFields）。
function openInboundEditModal(inb) {
  currentEditInboundId = inb.inbound_id;
  const proto = ibCompositeValue(inb);
  // v1.4.51：SOCKS5上游出口三档（跟随节点／自定义上游／直连），不再置灰
  // （自定义与直连都不依赖节点上游；跟随节点时节点没配上游就是
  // 直连）。老数据没 mode 时按旧开关兜底（见 inboundUpstreamMode）。
  const editUpMode = inboundUpstreamMode(inb);
  const editUpHost = String(inb.upstream_host || '');
  const editUpPort = inb.upstream_port || '';
  const editUpUser = String(inb.upstream_username || '');
  const editUpHasPw = !!inb.upstream_has_password;
  const opt = (v, label) => '<option value="' + v + '"' + (v === proto ? ' selected' : '') + '>' + label + '</option>';
  const m = openModal('<h2>编辑入站</h2>' +
    '<form id="nodes-inbound-edit-form">' +
    '<div class="form-grid">' +
    // v1.4.100：上游孪生入站的编辑弹窗顶部标出来（只出 C 链接）；
    // 上游与连接配置在原入站上改、保存时同步到这里，这里能改的是
    // 出口档位与启用状态（详见“!”弹窗 h204）。
    (inb.upstream_twin_of ? '<div style="grid-column:1/-1"><b>上游孪生（只出 C 链接）</b> <button type="button" class="info-btn" data-info="h204" aria-label="查看说明">!</button><span class="hint" hidden>这条入站是原入站的上游孪生；上游与连接配置在原入站上改，保存时同步到这里；这里能改的是出口档位与启用状态</span></div>' : '') +
    // v1.4.100：有孪生的原入站，编辑弹窗顶部也标一句（上游在孪生上）。
    (!inb.upstream_twin_of && (currentInboundsCache || []).some((x) => x && String(x.upstream_twin_of || '').trim() === String(inb.inbound_tag || '').trim()) ? '<div style="grid-column:1/-1"><b>已有上游孪生（C 链接在孪生入站上）</b> <button type="button" class="info-btn" data-info="h204" aria-label="查看说明">!</button><span class="hint" hidden>上游已挪到孪生入站上，原入站回直连；要停用上游，删除孪生入站或把它改成直连</span></div>' : '') +
    '<div><label for="nodes-ib-edit-tag">入站 tag/名称 <button type="button" class="info-btn" data-info="h105" aria-label="查看说明">!</button><span class="hint" hidden>必填，节点内唯一；改名即换 tag</span></label><input id="nodes-ib-edit-tag" value="' + esc(inb.inbound_tag || '') + '" maxlength="64" required></div>' +
    '<div><label for="nodes-ib-edit-protocol">协议</label><select id="nodes-ib-edit-protocol">' +
    opt('vless-reality', 'VLESS＋REALITY＋Vision（TCP）') + opt('vless-xhttp', 'VLESS＋REALITY＋XHTTP（TCP）') +
    opt('vless-tls', 'VLESS＋TLS＋Vision（TCP）') + opt('trojan', 'Trojan（TCP＋TLS）') +
    opt('hysteria2', 'Hysteria2（UDP）') + opt('tuic', 'TUIC（UDP）') + opt('anytls', 'AnyTLS（TCP＋TLS）') +
    opt('shadowsocks', 'Shadowsocks') + opt('ss2022', 'Shadowsocks 2022') + opt('socks', 'SOCKS5') +
    '</select></div>' +
    '<div><label for="nodes-ib-edit-port">端口 <button type="button" class="info-btn" data-info="h106" aria-label="查看说明">!</button><span class="hint" hidden>必填，1–65535</span></label><input id="nodes-ib-edit-port" type="number" min="1" max="65535" value="' + esc(String(inb.port)) + '" required></div>' +
    '<div><label for="nodes-ib-edit-listen">监听地址 <button type="button" class="info-btn" data-info="h107" aria-label="查看说明">!</button><span class="hint" hidden>0.0.0.0 = 全部网卡</span></label><input id="nodes-ib-edit-listen" value="' + esc(inb.listen || '0.0.0.0') + '" placeholder="0.0.0.0"></div>' +
    '<div><label for="nodes-ib-edit-sni">SNI / 域名 <button type="button" class="info-btn" data-info="h108" aria-label="查看说明">!</button><span class="hint" hidden>点下拉选常用大站，选“自定义”可手填</span></label>' + presetSelectHtml('nodes-ib-edit-sni', 'nodes-ib-edit-sni-custom', SNI_PRESETS, inb.sni || inb.domain || '', '手填 SNI / 域名，如 example.com', certSniOptions()) + '</div>' +
    '<div id="nodes-ib-edit-ss-method-wrap"><label for="nodes-ib-edit-ss-method">SS 加密方法</label><select id="nodes-ib-edit-ss-method">' +
    ['aes-256-gcm', 'aes-128-gcm', 'chacha20-poly1305', '2022-blake3-aes-128-gcm', '2022-blake3-aes-256-gcm', '2022-blake3-chacha20-poly1305'].map((mm) => '<option value="' + mm + '"' + (inb.ss_method === mm ? ' selected' : '') + '>' + mm + '</option>').join('') +
    '</select></div>' +
    '<div id="nodes-ib-edit-ss-pw-wrap"><label for="nodes-ib-edit-ss-password">SS 密码 <button type="button" class="info-btn" data-info="h109" aria-label="查看说明">!</button><span class="hint" hidden>留空不改；SS2022 密码须是 base64 定长密钥</span></label><input id="nodes-ib-edit-ss-password" placeholder="留空不改"></div>' +
    '<div id="nodes-ib-edit-socks-user-wrap"><label for="nodes-ib-edit-socks-username">SOCKS5 用户名</label><input id="nodes-ib-edit-socks-username" value="' + esc(inb.socks_username || '') + '"></div>' +
    '<div id="nodes-ib-edit-socks-pw-wrap"><label for="nodes-ib-edit-socks-password">SOCKS5 密码 <button type="button" class="info-btn" data-info="h110" aria-label="查看说明">!</button><span class="hint" hidden>留空不改</span></label><input id="nodes-ib-edit-socks-password" placeholder="留空不改"></div>' +
    '<div id="nodes-ib-edit-flow-wrap"><label for="nodes-ib-edit-flow">VLESS flow <button type="button" class="info-btn" data-info="h111" aria-label="查看说明">!</button><span class="hint" hidden>Vision 入站填 xtls-rprx-vision，空着不填也行</span></label><input id="nodes-ib-edit-flow" value="' + esc(inb.flow || '') + '" placeholder="xtls-rprx-vision"></div>' +
    '<div id="nodes-ib-edit-reality-dest-wrap"><label for="nodes-ib-edit-reality-dest">REALITY 回落目标 <button type="button" class="info-btn" data-info="h112" aria-label="查看说明">!</button><span class="hint" hidden>默认跟着 SNI 走（SNI:443），一般不用改</span></label><input id="nodes-ib-edit-reality-dest" value="' + esc(inb.reality_dest || '') + '" placeholder="www.example.com:443"></div>' +
    '<div id="nodes-ib-edit-reality-sn-wrap"><label for="nodes-ib-edit-reality-server-names">REALITY serverNames <button type="button" class="info-btn" data-info="h113" aria-label="查看说明">!</button><span class="hint" hidden>默认跟着 SNI 走，一般不用改</span></label><input id="nodes-ib-edit-reality-server-names" value="' + esc(inb.reality_server_names || '') + '" placeholder="www.example.com"></div>' +
    '<div id="nodes-ib-edit-reality-fp-wrap"><label for="nodes-ib-edit-reality-fingerprint">REALITY 指纹 <button type="button" class="info-btn" data-info="h114" aria-label="查看说明">!</button><span class="hint" hidden>点下拉选预设，选“自定义”可手填</span></label>' + presetSelectHtml('nodes-ib-edit-reality-fingerprint', 'nodes-ib-edit-reality-fingerprint-custom', REALITY_FP_PRESETS, inb.reality_fingerprint || 'chrome', '手填指纹，如 chrome') + '</div>' +
    '<div><label for="nodes-ib-edit-multiplier">流量倍率 <button type="button" class="info-btn" data-info="h115" aria-label="查看说明">!</button><span class="hint" hidden>默认 1，0.1–100</span></label><input id="nodes-ib-edit-multiplier" type="number" min="0.1" max="100" step="0.1" value="' + esc(String(inb.multiplier == null ? 1 : inb.multiplier)) + '"></div>' +
    '<div><div class="checkbox-row"><input id="nodes-ib-edit-relay-only" type="checkbox"' + (inb.relay_only ? ' checked' : '') + '><label for="nodes-ib-edit-relay-only" style="margin:0;font-weight:400">中转专用入站</label></div><button type="button" class="info-btn" data-info="h201" aria-label="查看说明">!</button><span class="hint" hidden>勾上后只出中转链接、不出直连链接；端口留空自动分配，倍率默认 2×同协议普通入站</span><button type="button" class="ib-help-btn" data-ib-help="relay-only" aria-label="中转专用入站填写说明" aria-expanded="false">!</button></div>' +
    '<div id="nodes-ib-edit-hop-ports-wrap"><label for="nodes-ib-edit-hop-ports">端口跳跃段 <button type="button" class="info-btn" data-info="h116" aria-label="查看说明">!</button><span class="hint" hidden>只对 HY2/TUIC 有效；留空用全局默认（设置页“端口跳跃”卡，默认 21000-30000）；段内不能含本节点其他入站的端口</span></label><input id="nodes-ib-edit-hop-ports" value="' + esc(inb.hop_ports || '') + '" placeholder="21000-30000" maxlength="13"></div>' +
    '<div><label for="nodes-ib-edit-upstream-mode">SOCKS5上游出口 <button type="button" class="info-btn" data-info="h117" aria-label="查看说明">!</button><span class="hint" hidden>跟随节点＝走节点上配的上游（没配就是直连）；自定义＝这入站自己填一套代理；直连＝永远不走代理；设了上游会另建 C 链接孪生入站，原入站回直连</span><button type="button" class="ib-help-btn" data-ib-help="inbound-upstream" aria-label="入站SOCKS5上游出口填写说明" aria-expanded="false">!</button></label><select id="nodes-ib-edit-upstream-mode">' +
    '<option value="follow"' + (editUpMode === 'follow' ? ' selected' : '') + '>跟随节点（默认）</option>' +
    '<option value="custom"' + (editUpMode === 'custom' ? ' selected' : '') + '>自定义上游</option>' +
    '<option value="direct"' + (editUpMode === 'direct' ? ' selected' : '') + '>直连</option></select></div>' +
    // v1.4.99：出口 IP 版本——只在走上游（follow／custom）时显示，
    // 直连时整行藏起来；回显存值（老数据没字段按自动）；“只用 IPv6”
    // 按节点 v6＋生效上游的探测结果置灰（见 syncEditEgressVersion）。
    '<div id="nodes-ib-edit-egress-version-wrap"><label for="nodes-ib-edit-egress-version">出口 IP 版本 <button type="button" class="info-btn" data-info="h203" aria-label="查看说明">!</button><span class="hint" hidden>只在走上游的入站上出现；自动＝按能力走，有 IPv6 才走 IPv6、否则只走 IPv4</span></label><select id="nodes-ib-edit-egress-version">' +
    '<option value="auto"' + (inboundEgressVersion(inb) === 'auto' ? ' selected' : '') + '>自动（默认）</option>' +
    '<option value="v4"' + (inboundEgressVersion(inb) === 'v4' ? ' selected' : '') + '>只用 IPv4</option>' +
    '<option value="v6"' + (inboundEgressVersion(inb) === 'v6' ? ' selected' : '') + '>只用 IPv6</option></select><p class="muted small" id="nodes-ib-edit-egress-version-note" hidden></p></div>' +
    '<div id="nodes-ib-edit-upstream-custom-wrap" style="grid-column:1/-1;' + (editUpMode === 'custom' ? '' : 'display:none') + '"><div class="form-grid">' +
    '<div><label for="nodes-ib-edit-upstream-host">自定义上游地址 <button type="button" class="info-btn" data-info="h118" aria-label="查看说明">!</button><span class="hint" hidden>必填，IP 或域名</span></label><input id="nodes-ib-edit-upstream-host" value="' + esc(editUpHost) + '" placeholder="如 203.0.113.10"></div>' +
    '<div><label for="nodes-ib-edit-upstream-port">自定义上游端口 <button type="button" class="info-btn" data-info="h119" aria-label="查看说明">!</button><span class="hint" hidden>必填，1–65535</span></label><input id="nodes-ib-edit-upstream-port" type="number" min="1" max="65535" value="' + esc(String(editUpPort)) + '" placeholder="1080"></div>' +
    '<div><label for="nodes-ib-edit-upstream-user">自定义上游用户名 <button type="button" class="info-btn" data-info="h120" aria-label="查看说明">!</button><span class="hint" hidden>留空不改（换地址后留空＝无账号）</span></label><input id="nodes-ib-edit-upstream-user" value="' + esc(editUpUser) + '"></div>' +
    '<div><label for="nodes-ib-edit-upstream-pass">自定义上游密码 <button type="button" class="info-btn" data-info="h121" aria-label="查看说明">!</button><span class="hint" hidden>' + (editUpHasPw ? '已设置，留空不改；换地址后留空＝无密码' : '选填，无密码就空着') + '</span></label><input id="nodes-ib-edit-upstream-pass" type="password" autocomplete="new-password" placeholder="留空不改"></div>' +
    '</div></div>' +
    '<div><label for="nodes-ib-edit-enabled">启用 <button type="button" class="info-btn" data-info="h122" aria-label="查看说明">!</button><span class="hint" hidden>关掉后节点 60 秒内下线该入站</span></label><select id="nodes-ib-edit-enabled"><option value="true"' + (inb.enabled ? ' selected' : '') + '>启用</option><option value="false"' + (!inb.enabled ? ' selected' : '') + '>停用</option></select></div>' +
    '</div>' +
    '<div class="error-box hidden" id="nodes-ib-edit-error" hidden></div>' +
    '<div class="btn-row"><button class="btn" type="submit">保存修改</button><button class="btn secondary" type="button" id="nodes-ib-edit-cancel">取消</button></div>' +
    '</form>');
  if (!m) return;
  // v1.4.12：没有可用证书时 TLS 协议选项置灰（点不开）；已是该协议的
  // 老入站仍可打开（选中的 disabled option 值照常读，不影响保存其它字段）。
  const editProtoSel = $('#nodes-ib-edit-protocol', m);
  if (editProtoSel) {
    const hasAnyCert = nodeCertsCache.some((c) => nodeCertValid(c));
    Array.from(editProtoSel.options).forEach((o) => { if (certGateNeedsCert(o.value)) o.disabled = !hasAnyCert; });
  }
  const syncEdit = () => {
    const v = $('#nodes-ib-edit-protocol', m).value;
    const ss = v === 'shadowsocks' || v === 'ss2022';
    const sk = v === 'socks';
    const rl = v === 'vless-reality' || v === 'vless-xhttp';
    const vl = v === 'vless-reality' || v === 'vless-xhttp' || v === 'vless-tls';
    const show = (id, on) => { const el = $(id, m); if (el) el.style.display = on ? '' : 'none'; };
    show('#nodes-ib-edit-ss-method-wrap', ss);
    show('#nodes-ib-edit-ss-pw-wrap', ss);
    show('#nodes-ib-edit-socks-user-wrap', sk);
    show('#nodes-ib-edit-socks-pw-wrap', sk);
    show('#nodes-ib-edit-flow-wrap', vl);
    show('#nodes-ib-edit-reality-dest-wrap', rl);
    show('#nodes-ib-edit-reality-sn-wrap', rl);
    show('#nodes-ib-edit-reality-fp-wrap', rl);
    // 端口跳跃（v1.4.76，②）：只在 HY2/TUIC 时显示端口段输入框。
    show('#nodes-ib-edit-hop-ports-wrap', v === 'hysteria2' || v === 'tuic');
    if (v === 'ss2022' && $('#nodes-ib-edit-ss-method', m).value.indexOf('2022-') !== 0) $('#nodes-ib-edit-ss-method', m).value = '2022-blake3-aes-128-gcm';
    if (v === 'shadowsocks' && $('#nodes-ib-edit-ss-method', m).value.indexOf('2022-') === 0) $('#nodes-ib-edit-ss-method', m).value = 'aes-256-gcm';
  };
  syncEdit();
  // 中转专用入站（v1.4.95）：勾上后倍率预填 2×同协议普通入站（可改），
  // 端口留空自动分配（原端口不在 10000–60000 段内时清空）；取消勾选
  // 恢复原值。换协议时倍率跟着重算。
  const editRelayCb = $('#nodes-ib-edit-relay-only', m);
  const editRelayOn = () => !!(editRelayCb && editRelayCb.checked);
  let editRelayMultSaved = null;
  let editRelayPortSaved = null;
  const syncEditRelayOnly = () => {
    const on = editRelayOn();
    const portEl = $('#nodes-ib-edit-port', m);
    const multEl = $('#nodes-ib-edit-multiplier', m);
    if (portEl) {
      portEl.placeholder = on ? '留空自动分配' : '';
      if (on) {
        const cur = parseInt(portEl.value, 10);
        if (!cur || cur < 10000 || cur > 60000) {
          if (editRelayPortSaved == null) editRelayPortSaved = portEl.value;
          portEl.value = '';
        }
      } else if (editRelayPortSaved != null) { portEl.value = editRelayPortSaved; editRelayPortSaved = null; }
    }
    if (!multEl) return;
    if (!on) {
      if (editRelayMultSaved != null) { multEl.value = editRelayMultSaved; editRelayMultSaved = null; }
      return;
    }
    if (editRelayMultSaved == null) editRelayMultSaved = multEl.value;
    multEl.value = String(relayDefaultMultiplier(IB_PROTOCOLS[$('#nodes-ib-edit-protocol', m).value].protocol));
  };
  if (editRelayCb) onIn(m, '#nodes-ib-edit-relay-only', 'change', syncEditRelayOnly);
  // v1.4.51：SOCKS5上游出口选自定义时才显示自定义地址等 4 个字段。
  const editUpModeSel = $('#nodes-ib-edit-upstream-mode', m);
  const editUpCustomWrap = $('#nodes-ib-edit-upstream-custom-wrap', m);
  const syncEditUpstreamCustom = () => { if (editUpCustomWrap) editUpCustomWrap.style.display = editUpModeSel && editUpModeSel.value === 'custom' ? '' : 'none'; syncEditEgressVersion(); };
  if (editUpModeSel) onIn(m, '#nodes-ib-edit-upstream-mode', 'change', syncEditUpstreamCustom);
  // 出口 IP 版本（v1.4.99）：与添加表单同一套做法（见 wireNodeIbAddModal
  // 里的 syncEgressVersion）；探测结果按地址端口在整张探测表里查。
  const editEgressWrap = $('#nodes-ib-edit-egress-version-wrap', m);
  const editEgressSel = $('#nodes-ib-edit-egress-version', m);
  const editEgressNote = $('#nodes-ib-edit-egress-version-note', m);
  function syncEditEgressVersion() {
    const mode = editUpModeSel ? editUpModeSel.value : 'follow';
    const show = mode === 'follow' || mode === 'custom';
    if (editEgressWrap) editEgressWrap.style.display = show ? '' : 'none';
    if (!show || !editEgressSel) return;
    let host = '';
    let port = 0;
    if (mode === 'custom') {
      host = ($('#nodes-ib-edit-upstream-host', m).value || '').trim();
      port = parseInt(($('#nodes-ib-edit-upstream-port', m).value || '').trim(), 10) || 0;
    } else {
      host = currentInboundsNodeUpstreamHost || '';
      port = currentInboundsNodeUpstreamPort || 0;
    }
    const chk = egressV6Check(mode, host, port, currentInboundsNodeIPv6, currentInboundsNodeCaps);
    const v6opt = editEgressSel.querySelector('option[value="v6"]');
    if (v6opt) { v6opt.disabled = !chk.ok; v6opt.title = chk.ok ? '' : chk.reason; }
    if (!chk.ok && editEgressSel.value === 'v6') editEgressSel.value = 'auto';
    if (editEgressNote) {
      editEgressNote.hidden = chk.ok;
      editEgressNote.textContent = chk.ok ? '' : '只用 IPv6 暂不可选：' + chk.reason;
    }
  }
  syncEditEgressVersion();
  onIn(m, '#nodes-ib-edit-upstream-host', 'input', syncEditEgressVersion);
  onIn(m, '#nodes-ib-edit-upstream-port', 'input', syncEditEgressVersion);
  wirePresetSelect('nodes-ib-edit-sni', 'nodes-ib-edit-sni-custom', m);
  wireCertSniSelect('nodes-ib-edit-sni', 'nodes-ib-edit-sni-custom', m); // v1.4.13：与添加表单同一套做法
  wirePresetSelect('nodes-ib-edit-reality-fingerprint', 'nodes-ib-edit-reality-fingerprint-custom', m);
  onIn(m, '#nodes-ib-edit-protocol', 'change', () => { syncEdit(); syncEditRelayOnly(); });
  onIn(m, '#nodes-ib-edit-cancel', 'click', closeModal);
  // v1.4.31（P0-1）：保存失败弹窗保持打开，错误写进编辑弹窗内的错误区
  // （与添加入站弹窗同一做法）；以前是先 showInboundsError 再 closeModal，
  // 但那个错误区在已被顶掉的模板弹窗里，错误直接丢了、表单也丢了。
  const showEditInboundErr = (msg) => {
    const eb = $('#nodes-ib-edit-error', m);
    if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; }
    toast(msg, 'err');
  };
  onIn(m, '#nodes-inbound-edit-form', 'submit', async (e) => {
    e.preventDefault();
    if (!currentInboundsNodeId || !currentEditInboundId) return;
    const tag = $('#nodes-ib-edit-tag', m).value.trim();
    // v1.4.95：中转专用入站端口留空（0）走后端自动分配（原端口不在
    // 10000–60000 段里时）；普通入站端口必填。XHTTP 不能勾中转专用。
    const relayOnlyEdit = editRelayOn();
    const port = parseInt($('#nodes-ib-edit-port', m).value, 10);
    if (!tag) { showEditInboundErr('入站 tag/名称不能为空'); return; }
    if ((!port && !relayOnlyEdit) || (port && (port < 1 || port > 65535))) { showEditInboundErr('端口要在 1–65535 之间'); return; }
    if (relayOnlyEdit && $('#nodes-ib-edit-protocol', m).value === 'vless-xhttp') { showEditInboundErr('中转专用入站不支持 XHTTP：XHTTP 只作服务端 fallback，不进订阅'); return; }
    const p = IB_PROTOCOLS[$('#nodes-ib-edit-protocol', m).value];
    const sni = presetSelectValue($('#nodes-ib-edit-sni', m), $('#nodes-ib-edit-sni-custom', m));
    // v1.4.12：TLS 入站＋域名没有可用证书就拦住（原来就是这套协议＋域名
    // 的老入站只改其它字段不拦，免得无证书的老入站连端口都改不了）。
    const block = certGateBlocks($('#nodes-ib-edit-protocol', m).value, sni, ibCompositeValue(inb), inb.domain || inb.sni || '');
    if (block) { showEditInboundErr(block); return; }
    // v1.4.13：入站域名不能是泛域名（与添加表单同一道关，见 wireNodeIbAddModal）。
    if (sni.slice(0, 2) === '*.') { showEditInboundErr('入站域名不能是泛域名：把 * 改成具体子域名再提交（如 hy2ceshi.example.com）'); return; }
    const body = { inbound_tag: tag, protocol: p.protocol, transport: p.transport, security: p.security, port: port || 0, listen: $('#nodes-ib-edit-listen', m).value.trim(), sni, enabled: $('#nodes-ib-edit-enabled', m).value === 'true', relay_only: relayOnlyEdit };
    const mult = parseFloat($('#nodes-ib-edit-multiplier', m).value);
    if (mult) body.multiplier = mult;
    // 端口跳跃（v1.4.76，②）：只在 HY2/TUIC 时提交；留空 = 用全局默认。
    const hpEdit = (($('#nodes-ib-edit-hop-ports', m) || {}).value || '').trim();
    if (hpEdit) body.hop_ports = hpEdit;
    // v1.4.51：SOCKS5上游出口三档始终提交；选自定义时地址／端口必填，
    // 用户名／密码留空＝不改（换地址后留空＝新上游没配这项）。
    const upModeEdit = $('#nodes-ib-edit-upstream-mode', m).value;
    body.upstream_mode = upModeEdit;
    // v1.4.99：出口 IP 版本只在走上游时提交（直连不发，后端归一化也会清掉）。
    if (upModeEdit !== 'direct' && editEgressSel) body.egress_ip_version = editEgressSel.value;
    if (upModeEdit === 'custom') {
      const cuHost = $('#nodes-ib-edit-upstream-host', m).value.trim();
      const cuPort = parseInt($('#nodes-ib-edit-upstream-port', m).value, 10);
      if (!cuHost) { showEditInboundErr('自定义上游要填上游地址'); return; }
      if (!cuPort || cuPort < 1 || cuPort > 65535) { showEditInboundErr('自定义上游端口要在 1–65535 之间'); return; }
      body.upstream_host = cuHost;
      body.upstream_port = cuPort;
      const cuUser = $('#nodes-ib-edit-upstream-user', m).value.trim();
      if (cuUser) body.upstream_username = cuUser;
      const cuPass = $('#nodes-ib-edit-upstream-pass', m).value;
      if (cuPass) body.upstream_password = cuPass;
    }
    if (p.protocol === 'vless' && $('#nodes-ib-edit-flow', m).value.trim()) body.flow = $('#nodes-ib-edit-flow', m).value.trim();
    if (p.protocol === 'hysteria2' || p.protocol === 'tuic' || p.protocol === 'anytls' || p.protocol === 'trojan' || (p.protocol === 'vless' && p.security === 'tls')) body.domain = sni;
    if ($('#nodes-ib-edit-protocol', m).value === 'shadowsocks' || $('#nodes-ib-edit-protocol', m).value === 'ss2022') {
      body.ss_method = $('#nodes-ib-edit-ss-method', m).value;
      if ($('#nodes-ib-edit-ss-password', m).value.trim()) body.ss_password = $('#nodes-ib-edit-ss-password', m).value.trim();
    }
    if ($('#nodes-ib-edit-protocol', m).value === 'socks') {
      if ($('#nodes-ib-edit-socks-username', m).value.trim()) body.socks_username = $('#nodes-ib-edit-socks-username', m).value.trim();
      if ($('#nodes-ib-edit-socks-password', m).value.trim()) body.socks_password = $('#nodes-ib-edit-socks-password', m).value.trim();
    }
    if (p.transport === 'reality' || p.transport === 'xhttp') {
      if ($('#nodes-ib-edit-reality-dest', m).value.trim()) body.reality_dest = $('#nodes-ib-edit-reality-dest', m).value.trim();
      if ($('#nodes-ib-edit-reality-server-names', m).value.trim()) body.reality_server_names = $('#nodes-ib-edit-reality-server-names', m).value.trim();
      const fp = presetSelectValue($('#nodes-ib-edit-reality-fingerprint', m), $('#nodes-ib-edit-reality-fingerprint-custom', m));
      if (fp) body.reality_fingerprint = fp;
    }
    try {
      const res = await api('/api/v1/nodes/' + encodeURIComponent(currentInboundsNodeId) + '/inbounds/' + encodeURIComponent(currentEditInboundId), { method: 'PUT', body: JSON.stringify(body) });
      // v1.4.100：孪生被改成直连时后端删了孪生（deleted_twin），提示里写明。
      toast(res && res.deleted_twin ? '已保存，上游孪生（C 链接）已删除' : '已保存，节点 60 秒内应用', 'ok');
      closeModal();
      loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (err2) { showEditInboundErr('保存失败：' + err2.message); }
  });
}
function randomPassword1401(n) {
  // 字符集与后端 auth.go 的 randomPassword 一致（去掉 0／1／I／L／O／i／l／o
  // 这些易混淆字符；v1.4.10 前前端这里多一个 L，两边已对齐）。
  const chars = 'ABCDEFGHJKMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789';
  const buf = new Uint32Array(n || 16);
  window.crypto.getRandomValues(buf);
  let out = '';
  for (let i = 0; i < buf.length; i++) out += chars[buf[i] % chars.length];
  return out;
}
// randomSS2022Key 生成 SS2022 的 base64 密钥（agent 0.1.7 实测口径）：
// n 字节随机数，标准 base64 编码（带 = 补齐，与 Xray 要求的格式一致）。
function randomSS2022Key(n) {
  const buf = new Uint8Array(n);
  window.crypto.getRandomValues(buf);
  let s = '';
  for (let i = 0; i < buf.length; i++) s += String.fromCharCode(buf[i]);
  return btoa(s);
}
// ---------- 字段帮助（v1.4.11 入站表单，v1.4.13 起与证书卡片共用，
// v1.4.18 补中转路由、v1.4.27 补档位与订阅用户、v1.4.29 补公告与
// 客户端远程配置） ----------
// 每个字段 label 旁的 ! 按钮点开一个共享提示框（#ib-help-pop）：
// 入站表单字段＋证书卡片（cert-domain／cert-provider）＋中转路由
// （route-*）＋档位（plan-*）＋订阅用户（user-*）＋公告
// （announcement-*）＋客户端远程配置（client-config-text）共用同一套
// 机制（ibHelpWire 是 document 级委托，点任意 [data-ib-help]
// 都弹提示框；Esc／×／点别处关、一次只开一个都现成，不用另起一套）。
// 点 ! 打开、再点关、点别处关、Esc 关、一次只开一个。
// 全站 data-ib-help 指向的键都必须在这里有条目（jsdom test-1432 静态
// 断言）；ibHelpShow 查不到条目时直接不打开弹窗。
// 点 ! 打开、再点关、点别处关、Esc 关、一次只开一个。
// 内容以实现为准：端口／SNI／密码等口径见 node_inbounds.go 的
// validateInbound 与新建默认值（1.4.10 切片 6）；SS2022 密钥长度是
// agent 0.1.7 实测口径；SOCKS5 用户名空着节点上应用失败（agent 的
// renderSocksInbound 要求用户名非空）。带 proto 参数的是跟协议联动
// 的字段：打开时按当前选的协议生成内容，切换协议时若提示框还开着，
// 内容跟着刷新（见协议 change 处理里的 ibHelpRefresh）。
const IB_HELP = {
  tag: {
    title: '入站 tag/名称',
    body: () => [
      '填什么：给这条入站起个名字，节点内唯一，列表里显示的就是它。',
      '必填：不能为空，同一个节点里不能重复，重复会保存失败。',
      '建议：协议加端口，如 ss-8388、reality-443，一眼看出是哪条入站。',
    ],
  },
  protocol: {
    title: '协议',
    body: () => [
      '填什么：这条入站跑什么协议，决定客户端用什么方式连接。',
      '必填，默认 VLESS＋REALITY。',
      '建议：新节点先用上面“一键生成默认三件套”（REALITY＋XHTTP＋HY2）；SS、SS2022、SOCKS5 是备用协议，默认不开，按需添加；XHTTP 只作服务端 fallback，不进订阅。',
    ],
  },
  port: {
    title: '端口',
    body: (p) => {
      const lines = ['填什么：入站监听的端口，客户端连的就是这个端口，范围 1–65535。'];
      if (p === 'shadowsocks' || p === 'ss2022' || p === 'socks') {
        lines.push('选填：留空走默认端口（SS／SS2022 是 8388，SOCKS5 是 1080）；想换就手填。切换协议时端口空着会自动填默认端口，手填的值不会被覆盖。');
      } else {
        lines.push('必填：这个协议端口不能为空。');
      }
      lines.push('建议：REALITY、TLS 类一般用 443；TCP 443 与 UDP 443 各只能一个启用的入站占着（HY2 和 TUIC 都是 UDP 443，同时只能开一个）；停用的入站不占端口。');
      return lines;
    },
  },
  listen: {
    title: '监听地址',
    body: () => [
      '填什么：入站绑哪块网卡的 IP。',
      '选填：留空等于 0.0.0.0，监听全部网卡。',
      '建议：一般留空；多 IP 的机器想只走某块网卡时再填指定 IP；填了一定要是合法 IP，不然保存失败。',
    ],
  },
  sni: {
    title: 'SNI / 域名',
    body: (p) => {
      if (p === 'vless-reality' || p === 'vless-xhttp') return [
        '填什么：REALITY 的伪装目标域名，握手时对外看起来像在访问这个网站；回落目标与 serverNames 都从它派生。',
        '必填：留空会先填占位值 www.example.com 顶上，但占位值不能用，部署前必须改成真实域名。',
        '建议：下拉选五个预设大站之一（如 www.microsoft.com），或选“自定义”手填。',
      ];
      if (p === 'vless-tls' || p === 'trojan' || p === 'anytls') return [
        '填什么：TLS 证书的域名，也是客户端连接时用的 SNI。',
        '必填：必须是真实域名，证书就签给这个域名。',
        '建议：填节点域名，如 example.com；域名须先 A 记录解析到这台节点。',
      ];
      if (p === 'hysteria2' || p === 'tuic') return [
        '填什么：HY2／TUIC 的域名，客户端连接时用的 SNI，证书按这个域名签发。',
        '必填：必须是真实域名。',
        '建议：填节点域名，如 example.com；域名须先 A 记录解析到这台节点；HY2 和 TUIC 都是 UDP 443，同时只能开一个。',
      ];
      return [
        '这个协议不用填 SNI：没有 TLS 握手，填了也不起作用。',
        '留空即可。',
      ];
    },
  },
  'reality-fingerprint': {
    title: 'REALITY 指纹',
    body: (p) => {
      if (p === 'vless-reality' || p === 'vless-xhttp') return [
        '填什么：REALITY 握手时模仿的浏览器 TLS 指纹。',
        '选填：留空默认 chrome。',
        '建议：一般用默认 chrome；下拉有 8 个预设（chrome、firefox、safari、ios、android、edge、qq、random），选“自定义”可手填；只能用字母、数字、下划线、连字符，最多 64 个字。',
      ];
      return ['只对 REALITY 入站有效；当前协议不是 REALITY，填了也不起作用。'];
    },
  },
  'relay-only': {
    title: '中转专用入站',
    body: (p) => {
      if (p === 'vless-xhttp') return [
        'XHTTP 入站不能勾：XHTTP 只作服务端 fallback，不进订阅，也不出中转链接。',
      ];
      return [
        '填什么：这个入站是不是只给中转路由用。',
        '选填，默认不勾（普通入站）。',
        '建议：勾上后它只出中转链接、不出直连链接（订阅里的 A 链接不含它，B 链接才走它）；端口留空自动分配（10000–60000，避开跳跃段与已占端口），倍率默认 2×同协议普通入站、可改；建好后会问要不要把指向同协议普通入站的路由改指过来。',
      ];
    },
  },
  'ss-method': {
    title: 'SS 加密方法',
    body: (p) => {
      if (p === 'ss2022') return [
        '填什么：SS2022 的加密方法，决定密码密钥要多长。',
        '必填。',
        '建议：默认 2022-blake3-aes-128-gcm（16 字节密钥）；2022-blake3-aes-256-gcm 与 2022-blake3-chacha20-poly1305 要 32 字节密钥；只能选 2022- 开头的方法。',
      ];
      return [
        '填什么：Shadowsocks 的加密方法。',
        '必填。',
        '建议：默认 aes-256-gcm；三种可选（aes-256-gcm、aes-128-gcm、chacha20-poly1305），不要选 2022- 开头的方法，那是 SS2022 用的。',
      ];
    },
  },
  'ss-password': {
    title: 'SS 密码',
    body: (p) => {
      if (p === 'ss2022') return [
        '填什么：SS2022 的密钥，必须是 base64 编码的定长密钥，不是普通密码。',
        '选填：留空按方法自动生成（128-gcm 16 字节，256-gcm／chacha20 32 字节）。',
        '建议：留空自动生成最省事；手填必须是合法 base64 且长度对上，否则保存时直接报 400；普通随机串不能用，节点上 Xray 会报 bad key 拒掉。',
      ];
      return [
        '填什么：客户端连接用的密码。',
        '选填：留空自动生成 16 位随机密码。',
        '建议：留空让它生成就行；手填也行，任意密码都可以。',
      ];
    },
  },
  'socks-username': {
    title: 'SOCKS5 用户名',
    body: () => [
      '填什么：SOCKS5 的登录用户名，客户端填这个用户名连接。',
      '必填：不填的话节点上应用这条入站会失败（agent 要求用户名非空）。',
      '建议：填一个好记的用户名，如 user1；和密码一起填进客户端。',
    ],
  },
  'socks-password': {
    title: 'SOCKS5 密码',
    body: () => [
      '填什么：SOCKS5 的登录密码。',
      '选填：留空自动生成 16 位随机密码。',
      '建议：留空自动生成；手填也行。',
    ],
  },
  'cert-domain': {
    title: '证书域名',
    body: () => [
      '填什么：要签证书的域名。',
      '必填。',
      '建议：填单个子域名（如 hy2ceshi.example.com）只给它自己用；填泛域名（如 *.example.com）一张覆盖该域名下所有一级子域名，两个都有时单个优先；泛域名不覆盖裸域（如 example.com 本身）；签发前须先把 A 记录解析到节点：每个子域名各做一条 A 记录，指到自己节点的 IP（不同节点 IP 不同，一条泛解析指不到多台机器）。',
    ],
  },
  'cert-provider': {
    title: 'DNS 服务商',
    body: () => [
      '填什么：写 TXT 记录验证域名归属的 DNS 服务商。',
      '必填：下拉选一家。',
      '建议：凭证在设置页 DNS 服务商卡片里配，配好后这里才会出现；手动模式不用配凭证。Cloudflare 须先在面板设置里配好 Zone DNS Edit 权限的 Token（cfut_ 开头）；手动模式走两步签发（面板给 TXT 值，用户自己去 DNS 加记录，再回来点验证）。',
    ],
  },
  // 中转路由字段（v1.4.18，切片 8）：与入站表单共用同一套 ! 机制。
  'route-node': {
    title: '目标节点',
    body: () => [
      '填什么：流量要转到哪台后端节点，下拉选一台；也可以不选，直接在落地地址里填 IP 或域名。',
      '选填：不选节点时，落地地址必填。',
      '建议：选一台已入网的节点最省事，落地地址自动填；节点换了地址时改落地地址，不用改监听地址。',
    ],
  },
  'route-listen': {
    title: '监听地址',
    body: () => [
      '填什么：中转机上收流量的地址，格式 IP:端口，如 0.0.0.0:30004；只填端口（如 30004）也行，自动补成 0.0.0.0:30004。',
      '必填：1–65535，不能与落地监听、按人转发、面板端口撞，也不能与已有路由重复。',
      '建议：中转监听端口与落地端口可以相同（如都用 443），撞的是监听端口之间，不是监听与落地之间；监听地址是路由的键，建好后不可改，改监听请删了重建。',
    ],
  },
  'route-remote-addr': {
    title: '落地地址',
    body: () => [
      '填什么：目标节点的 IP 或域名，流量转到这里；端口不填在这里，另填落地端口。',
      '不选目标节点时必填；选了节点时可空着用节点地址。',
      '建议：一般选节点、空着就行；节点换了地址时改这里，不用改监听地址。',
    ],
  },
  'route-remote-port': {
    title: '落地端口',
    body: () => [
      '填什么：目标节点上入站的端口，如 REALITY 的 443、HY2 的 443。',
      '必填：1–65535。',
      '建议：跟目标节点入站模板里的端口填成一致，不然转过去没人接。',
    ],
  },
  'route-target-inbound': {
    title: '目标入站',
    body: () => [
      '填什么：这条路由要转到目标节点上的哪个入站。',
      '选填：选了自动填落地端口和协议；选“手动填端口”就自己填。',
      '建议：中转流量想单独计倍率时，选标了“中转专用”的入站——它的倍率是普通入站的 2 倍；没建专用入站时选普通入站，B 链接和 A 链接按同一个倍率计。',
    ],
  },
  'route-proto': {
    title: '协议',
    body: () => [
      '填什么：这条路由转 TCP 还是 UDP。',
      '必填，默认 TCP。',
      '建议：REALITY／VLESS／Trojan 选 TCP；HY2／TUIC 选 UDP——选了 UDP 的路由存在时，面板会把 config.toml 的全局 use_udp 开关打开（只开不关）；同监听地址的 TCP＋UDP 路由只写一段，不会抢绑定。',
    ],
  },
  'route-enabled': {
    title: '启用',
    body: () => [
      '填什么：这条路由现在转不转。',
      '必填，默认启用。',
      '建议：关掉后下次下发就把这段从中转配置里撤掉、realm 重启；想临时停一条路由就关它，不用删。',
    ],
  },
  // 套餐档位字段（v1.4.27，订阅体系统一方案 B）与订阅用户字段：与入站
  // 表单共用同一套 ! 机制（document 级委托，弹窗里同样生效）。
  'plan-name': {
    title: '档位名字',
    body: () => [
      '填什么：档位显示名，如 默认、V1、元婴，建用户时下拉选的就是它。',
      '必填：不能为空。',
      '建议：按套餐档位起，如 V1–V5；“默认”是兜底档位，至少留一条。',
    ],
  },
  'plan-group': {
    title: '关联分组',
    body: () => [
      '填什么：这个档位的用户默认进哪个权限组，节点范围跟着分组走。',
      '选填：选“不关联”就是不绑分组，用户建完再单独分组也行。',
      '建议：先在下面“分组”卡片里建好组再来关联；分组里没配后端节点时，组级指派的用户上不了后端节点。',
    ],
  },
  'plan-traffic': {
    title: '流量上限',
    body: () => [
      '填什么：这个档位一个用户能用多少流量，单位 GB。',
      '必填：填 0 = 不限流。',
      '建议：按套餐填，如 100GB 填 100；建用户时按这个值填好，可再改。',
    ],
  },
  'plan-traffic-mode': {
    title: '算法',
    body: () => [
      '填什么：流量上限怎么算：累计是整个生命周期只给这么多，按月是每月重置。',
      '必填，默认累计。',
      '建议：包月套餐选按月，流量包选累计；选了按月才用得上“重置”。',
    ],
  },
  'plan-reset': {
    title: '重置',
    body: () => [
      '填什么：按月算时每月哪天清零重算：每月 1 号、跟随生成日、自定义每月几号。',
      '选填：算法选累计时不用填；选按月时默认每月 1 号。',
      '建议：自定义几号时在“几号”里填 1–31；超量停用后等下个周期自动恢复。',
    ],
  },
  'plan-expires': {
    title: '到期天数',
    body: () => [
      '填什么：用这个档位建的用户多少天后到期。',
      '必填：填 0 = 永久。',
      '建议：包月填 30、包季填 90、包年填 365；建用户时按这个值算出到期日，可再改。',
    ],
  },
  'plan-content': {
    title: '订阅出哪些节点',
    body: () => [
      '填什么：这个档位的订阅里要哪些节点：全部、中转、直连。',
      '必填，默认全部。',
      '建议：一般选全部；只想给中转用户时选仅中转，只想给直连用户时选仅直连。',
    ],
  },
  'plan-note': {
    title: '备注',
    body: () => [
      '填什么：给档位写一句备注，如价格、适用人群。',
      '选填：空着也行。',
      '建议：写清套餐说明，列表里一眼分清各档位。',
    ],
  },
  'user-plan': {
    title: '套餐档位',
    body: () => [
      '填什么：这个人用哪个档位，流量、到期与分组按档位的默认值填好。',
      '选填：不选＝用默认档位兜底（默认档位由面板保证存在）。',
      '建议：选了档位后下面流量、到期、分组会自动按档位填好，还能再改；选档位切了分组时，分组旁边会有一行提示；改档位不会改链接。',
    ],
  },
  'user-username': {
    title: '登录账号',
    body: () => [
      '填什么：这个人在客户端登录用的账号。',
      '选填：新建时空着自动生成（格式 u-＋12 位随机十六进制，如 u-a1b2c3d4e5f6）；编辑时空着保持不变。',
      '建议：给人一眼认得出的账号，如手机号或名字拼音；账号改了要告诉用户用新账号登录。生成后在新建成功区显示，事后在用户列表名字列小字里看。',
    ],
  },
  'user-password': {
    title: '登录密码',
    body: () => [
      '填什么：这个人在客户端登录用的密码。',
      '新建时选填：不填＝这个账号还不能登录（以后在编辑里设密码）；填了最少 6 位。编辑时留空 = 不改，填了 = 重设。',
      '建议：发给用户后让他自己改；重置密码会吊销该用户已登录的客户端会话，须重新登录。',
    ],
  },
  'user-backend': {
    title: '后端指派',
    body: () => [
      '填什么：这个人上哪些后端节点：跟档位分组走、全部、指定节点、指定入站。',
      '必填，默认跟档位分组走。',
      '建议：一般不用改；选“指定节点／入站”时，保存后去列表点“发到节点”勾具体节点／入站；口径与“发到节点”弹窗的四级一致。',
    ],
  },
  'user-link-mode': {
    title: '链接走直连还是中转',
    body: () => [
      '填什么：这个人的订阅出几条链接：跟随节点、仅 A 直连、仅 B 中转、A 和 B 都出。',
      '选填，默认“跟随节点”。',
      '建议：一般不用改；显式选了就按这个订阅的来，覆盖节点上的模式；选“跟随节点”时按节点模式出，和以前一样。',
    ],
  },
  // 上游 SOCKS5 代理（v1.4.46）：节点详情弹窗里配，配上后该节点全部
  // 出站流量（TCP＋UDP）经该代理出去。
  'node-upstream': {
    title: '上游 SOCKS5 代理',
    body: () => [
      '填什么：这台后端节点出站要走的上游 SOCKS5 代理：地址（IP 或域名）、端口、用户名、密码。',
      '选填：地址留空＝停用上游，节点直连；地址填了端口必填（1–65535），用户名／密码没账号就空着。',
      '建议：配上后 TCP 和 UDP 都走该代理；HY2／TUIC 的 UDP 要商家那台代理支持才通，不支持就不通。只改端口时密码留空＝不改；换了地址后用户名／密码留空表示新上游无账号／无密码，旧凭证不带过去；同地址下想去掉密码，先把地址清空停用、保存，再重新填地址（不填密码）。改完节点 60 秒内应用。',
    ],
  },
  // 入站SOCKS5上游出口（v1.4.51）：每个入站一个上游选择，三档。
  'inbound-upstream': {
    title: '入站SOCKS5上游出口',
    body: () => [
      '填什么：这条入站出站走哪个上游：跟随节点、自定义上游、直连，三选一。',
      '必填，默认“跟随节点”。',
      '建议：跟随节点＝走节点上配的那个上游，节点没配上游时就是直连；自定义上游＝这入站自己填一套地址／端口／用户名／密码（地址必填、端口 1–65535、用户名／密码没账号就空着），与节点上配的上游无关；直连＝这入站永远不走代理。代理挂了这入站就全断，不自动回直连。改完节点 60 秒内应用。',
    ],
  },
  // 公告字段（v1.4.29）：与登录页公告同款纯文本校验（标题 1–60 字、
  // 内容 1–2000 字，控制字符只认换行/回车/制表）。
  'announcement-title': {
    title: '公告标题',
    body: () => [
      '填什么：公告的标题，客户端公告栏里显示在正文上面。',
      '必填：1–60 字，不能为空。',
      '建议：写清是什么事，如“维护通知”“节点扩容”，别只写“公告”。',
    ],
  },
  'announcement-body': {
    title: '公告内容',
    body: () => [
      '填什么：公告的正文，纯文本，可写多行（如维护时间、影响范围）。',
      '必填：1–2000 字，不能为空；只认换行、回车、制表这三个控制字符，其余控制字符保存会被拒绝。',
      '建议：第一行写最关键的信息，客户端列表里先看到的就是它；不解析 HTML，写链接也只是纯文本。',
    ],
  },
  // 客户端远程配置（v1.4.29）：粘贴已签名的信封原文，面板只原样下发。
  'client-config-text': {
    title: '客户端远程配置',
    body: () => [
      '填什么：客户端仓根目录 client-config.json 里已签名的全文，从头到尾原样复制粘贴进来。',
      '必填：保存时必须是合法的 JSON 对象（以 {"config_version": …} 开头），格式不对不发请求。',
      '建议：只贴签好名的正式文件，别贴手改过的草稿；面板只原样下发、不改内容、不验签，签错了客户端那边会拒绝。未发布时客户端走 Worker/Raw 备用地址，撤下就是清空、回到未发布。',
    ],
  },
};
let ibHelpOpenKey = null;
let ibHelpOpenBtn = null;
let ibHelpWired = false;
function ibHelpProto() { const s = $('#nodes-ib-protocol'); return s ? s.value : ''; }
function ibHelpPopEl() {
  let pop = document.getElementById('ib-help-pop');
  if (pop) return pop;
  pop = document.createElement('div');
  pop.id = 'ib-help-pop';
  pop.className = 'ib-help-pop';
  pop.setAttribute('role', 'dialog');
  pop.setAttribute('aria-label', '填写说明');
  pop.hidden = true;
  const x = document.createElement('button');
  x.type = 'button';
  x.className = 'ib-help-x';
  x.setAttribute('aria-label', '关闭提示');
  x.textContent = '×';
  x.addEventListener('click', (e) => { e.stopPropagation(); ibHelpHide(); });
  pop.appendChild(x);
  const t = document.createElement('h4');
  t.className = 'ib-help-title';
  pop.appendChild(t);
  const b = document.createElement('div');
  b.className = 'ib-help-body';
  pop.appendChild(b);
  document.body.appendChild(pop);
  return pop;
}
function ibHelpRender(key) {
  const entry = IB_HELP[key];
  const pop = ibHelpPopEl();
  if (!entry) return;
  pop.querySelector('.ib-help-title').textContent = entry.title;
  const body = pop.querySelector('.ib-help-body');
  body.textContent = '';
  entry.body(ibHelpProto()).forEach((line) => {
    const p = document.createElement('p');
    p.textContent = line;
    body.appendChild(p);
  });
}
function ibHelpPlace(btn) {
  const pop = ibHelpPopEl();
  pop.hidden = false;
  const r = btn.getBoundingClientRect();
  const w = Math.min(340, window.innerWidth - 16);
  let left = r.left;
  if (left + w > window.innerWidth - 8) left = Math.max(8, window.innerWidth - 8 - w);
  let top = r.bottom + 6;
  const h = pop.offsetHeight;
  if (top + h > window.innerHeight - 8 && r.top - 6 - h > 8) top = r.top - 6 - h;
  pop.style.left = left + 'px';
  pop.style.top = top + 'px';
}
function ibHelpShow(key, btn) {
  // v1.4.31（P0-3）：查不到条目直接不打开弹窗（以前仍会去掉 hidden，
  // 第一次是空白框，之后显示上一次看过的旧内容）。
  if (!IB_HELP[key]) { ibHelpHide(); return; }
  ibHelpRender(key);
  ibHelpPlace(btn);
  ibHelpOpenKey = key;
  ibHelpOpenBtn = btn;
  document.querySelectorAll('[data-ib-help]').forEach((b) => b.setAttribute('aria-expanded', b === btn ? 'true' : 'false'));
}
function ibHelpHide() {
  const pop = document.getElementById('ib-help-pop');
  if (pop) pop.hidden = true;
  ibHelpOpenKey = null;
  ibHelpOpenBtn = null;
  document.querySelectorAll('[data-ib-help]').forEach((b) => b.setAttribute('aria-expanded', 'false'));
}
function ibHelpRefresh() {
  if (ibHelpOpenKey && ibHelpOpenBtn) ibHelpShow(ibHelpOpenKey, ibHelpOpenBtn);
}
function ibHelpWire() {
  if (ibHelpWired) return;
  ibHelpWired = true;
  document.addEventListener('click', (e) => {
    const t = e.target;
    const btn = t && t.closest ? t.closest('[data-ib-help]') : null;
    if (btn) {
      // ! 在 label 里：preventDefault 拦住 label 把焦点抢到输入框上。
      e.preventDefault();
      const key = btn.getAttribute('data-ib-help');
      if (ibHelpOpenKey === key) ibHelpHide();
      else ibHelpShow(key, btn);
      return;
    }
    if (!ibHelpOpenKey) return;
    // 点提示框里、协议下拉框上不关：前者是框内操作，后者是换协议看
    // 联动内容（change 时由 ibHelpRefresh 刷新）；其余点别处都关。
    if (t && t.closest && (t.closest('#ib-help-pop') || t.closest('#nodes-ib-protocol'))) return;
    ibHelpHide();
  });
  document.addEventListener('keydown', (e) => {
    // v1.4.12：提示框开着时 Esc 只关提示框，不关弹窗——入站模板表单搬进
    // 弹窗后，全局 Esc 处理（关弹窗）也在 document 上，注册在本处理之后；
    // 这里拦住事件，免得关了提示框又顺手把弹窗也关了（表单里填了一半的值会丢）。
    if (e.key === 'Escape' && ibHelpOpenKey) { ibHelpHide(); e.stopImmediatePropagation(); }
  });
  window.addEventListener('scroll', () => { if (ibHelpOpenKey) ibHelpHide(); }, true);
  window.addEventListener('resize', () => { if (ibHelpOpenKey) ibHelpHide(); });
}
// ---------- “!”说明弹窗（v1.4.78） ----------
// 全站字段 hint 与卡片级长说明统一收进“!”按钮：点开 openInfoNote 看说明
// （v1.4.98：单独一层 #info-note-root，不顶掉底下弹窗），不点不显示；
// 文案与知识库同一段，弹窗底挂“去教程页看完整版”。
// INFO_NOTES 由 ~/workspace/convert-hints-1478.py 从 hint 文案生成
// （id -> {title, body, tut}；body 是 hint 原文的 HTML，tut 是教程页子选项卡）。
const INFO_NOTES = {
  "h1": {"title": "验证码", "body": "验证器里的 6 位数字，备用码也能用", "tut": null},
  "h2": {"title": "落地 IP 或域名", "body": "必填，如 203.0.113.1", "tut": null},
  "h3": {"title": "名称 / 备注", "body": "选填，显示名，如 香港-01；空着显示落地地址", "tut": null},
  "h4": {"title": "原始节点链接", "body": "选填，落地机上生成的节点链接（vless:// 等开头）；填了卡片上直接出中转链接与二维码，不填以后也能在管理里补粘贴", "tut": null},
  "h5": {"title": "节点名称", "body": "选填，生成链接时的备注名；空着用原始链接自己的备注名", "tut": null},
  "h6": {"title": "预设", "body": "落地机装的节点类型", "tut": null},
  "h7": {"title": "模式", "body": "任意门：节点域名永远指落地，中转只做端口转发", "tut": null},
  "h8": {"title": "中转地址", "body": "任意门链接用这个地址生成", "tut": null},
  "h9": {"title": "自定义端口", "body": "必填，逗号分隔，如 443,8388；可写 监听:落地，如 10443:443", "tut": null},
  "h10": {"title": "证书域名", "body": "用于签证书，如 example.com", "tut": null},
  "h11": {"title": "证书签发方式", "body": "决定证书怎么签、怎么续签；要和落地机装节点时选的方式一致", "tut": null},
  "h12": {"title": "流量上限（GB）", "body": "0 = 不限", "tut": null},
  "h13": {"title": "流量倍率", "body": "实际流量 × 倍率计入订阅用量，默认 1；贵的线路调高", "tut": null},
  "h14": {"title": "限速（Mbps）", "body": "0 = 不限速", "tut": null},
  "h15": {"title": "节点名称", "body": "必填，最多 64 个字，如 新落地-01", "tut": "nodes"},
  "h16": {"title": "节点地址", "body": "必填，落地机的 IP 或域名", "tut": "nodes"},
  "h17": {"title": "一键安装命令", "body": "在新落地机上以 root 跑这一行", "tut": "nodes"},
  "h18": {"title": "目标节点", "body": "选填，选了自动填落地地址", "tut": "nodes"},
  "h19": {"title": "监听地址", "body": "必填，中转机上收流量的地址", "tut": "nodes"},
  "h20": {"title": "落地地址", "body": "不选节点时必填，选了节点可空", "tut": "nodes"},
  "h21": {"title": "落地端口", "body": "必填，1–65535", "tut": "nodes"},
  "h22": {"title": "协议", "body": "TCP 或 UDP", "tut": "nodes"},
  "h23": {"title": "启用", "body": "关掉后中转不再转这条路由", "tut": "nodes"},
  "h24": {"title": "HY2 域名", "body": "选填；不填只生成 REALITY＋XHTTP 两条", "tut": "nodes"},
  "h25": {"title": "入站 tag/名称", "body": "必填，节点内唯一，如 ss-8388", "tut": "nodes"},
  "h26": {"title": "协议", "body": "选一个；默认三件套以外按需添加", "tut": "nodes"},
  "h27": {"title": "端口", "body": "SS 默认 8388、SOCKS5 默认 1080（留空用默认）；其他协议必填，1–65535；TCP 443 与 UDP 443 各只能一个入站占", "tut": "nodes"},
  "h28": {"title": "监听地址", "body": "留空 = 0.0.0.0，监听全部网卡；多 IP 机器可填指定 IP", "tut": "nodes"},
  "h29": {"title": "SNI / 域名", "body": "REALITY、TLS、HY2、TUIC、AnyTLS、Trojan 必填；REALITY 不填用占位值 www.example.com；点下拉选常用大站，选“自定义”可手填", "tut": "nodes"},
  "h30": {"title": "REALITY 指纹", "body": "点下拉选预设，选“自定义”可手填；只对 REALITY 入站有效", "tut": "nodes"},
  "h31": {"title": "SS 密码", "body": "留空自动生成：SS 是 16 位随机密码，SS2022 是 base64 密钥", "tut": "nodes"},
  "h32": {"title": "SOCKS5 密码", "body": "留空自动生成 16 位随机密码", "tut": "nodes"},
  "h33": {"title": "端口跳跃段", "body": "只对 HY2/TUIC 有效；留空用全局默认（设置页“端口跳跃”卡，默认 21000-30000）；段内不能含本节点其他入站的端口", "tut": "nodes"},
  "h34": {"title": "流量倍率", "body": "默认 1，0.1–100", "tut": "nodes"},
  "h35": {"title": "SOCKS5上游出口", "body": "跟随节点＝走节点上配的上游（没配就是直连）；自定义＝这入站自己填一套代理；直连＝永远不走代理。设了上游（自定义，或跟随节点且节点配了上游）会另建一条上游孪生入站，出 C 链接；原入站回到直连，只出 A 链接。", "tut": "nodes"},
  "h36": {"title": "自定义上游地址", "body": "必填，IP 或域名", "tut": "nodes"},
  "h37": {"title": "自定义上游端口", "body": "必填，1–65535", "tut": "nodes"},
  "h38": {"title": "自定义上游用户名", "body": "选填，无账号就空着", "tut": "nodes"},
  "h39": {"title": "自定义上游密码", "body": "选填，无密码就空着", "tut": "nodes"},
  "h40": {"title": "证书域名", "body": "必填；单个子域名如 hy2ceshi.example.com，或泛域名如 *.example.com；须先 A 记录解析到节点", "tut": "nodes"},
  "h41": {"title": "DNS 服务商", "body": "写 TXT 记录验证域名归属；手动模式走两步签发", "tut": "nodes"},
  "h42": {"title": "节点链接", "body": "vless:// / trojan:// / ss:// / vmess:// 开头", "tut": null},
  "h43": {"title": "落地 IP", "body": "必填", "tut": null},
  "h44": {"title": "SNI / 域名", "body": "可空，自动推断", "tut": null},
  "h45": {"title": "节点名称", "body": "选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”，<span style=\"white-space:nowrap\">空着用原链接备注名</span>", "tut": null},
  "h46": {"title": "面板名称", "body": "1–24 个字，默认 哲学系面板", "tut": "start"},
  "h47": {"title": "签名", "body": "最多 60 字，留空 = 恢复默认", "tut": "start"},
  "h48": {"title": "公告内容", "body": "最多 500 字，留空 = 不显示", "tut": "start"},
  "h49": {"title": "已签名配置全文", "body": "必填：已签名的 client-config.json 全文", "tut": "start"},
  "h50": {"title": "面板端口", "body": "1–65535，默认 11111", "tut": "start"},
  "h51": {"title": "中转地址", "body": "IP 或域名，留空 = 清除", "tut": "start"},
  "h52": {"title": "新密码", "body": "至少 8 位", "tut": "nodes"},
  "h53": {"title": "验证码", "body": "验证器里显示的 6 位数字", "tut": "nodes"},
  "h54": {"title": "验证码", "body": "验证器里的 6 位数字，或一个没用过的备用码", "tut": "nodes"},
  "h55": {"title": "允许的 IP", "body": "每行一个，如 203.0.113.5", "tut": "nodes"},
  "h56": {"title": "域名", "body": "可空，留空 = 自签证书", "tut": "nodes"},
  "h57": {"title": "DNS 服务商", "body": "绑域名签真证书时用它写 TXT 记录", "tut": "nodes"},
  "h58": {"title": "API Token", "body": "只保存，不回显", "tut": "nodes"},
  "h59": {"title": "AccessKey Secret", "body": "只保存，不回显", "tut": "nodes"},
  "h60": {"title": "Token", "body": "只保存，不回显", "tut": "nodes"},
  "h61": {"title": "Secret Access Key", "body": "只保存，不回显", "tut": "nodes"},
  "h62": {"title": "Personal Access Token", "body": "只保存，不回显", "tut": "nodes"},
  "h63": {"title": "API Key", "body": "只保存，不回显", "tut": "nodes"},
  "h64": {"title": "Client IP", "body": "本机公网 IPv4", "tut": "nodes"},
  "h65": {"title": "Personal Access Token", "body": "只保存，不回显", "tut": "nodes"},
  "h66": {"title": "Personal Access Token", "body": "只保存，不回显", "tut": "nodes"},
  "h67": {"title": "API Key", "body": "只保存，不回显", "tut": "nodes"},
  "h68": {"title": "API Key", "body": "只保存，不回显", "tut": "nodes"},
  "h69": {"title": "API Token", "body": "只保存，不回显", "tut": "nodes"},
  "h70": {"title": "API Secret", "body": "只保存，不回显", "tut": "nodes"},
  "h71": {"title": "Personal Access Token", "body": "只保存，不回显", "tut": "nodes"},
  "h72": {"title": "API Key", "body": "只保存，不回显", "tut": "nodes"},
  "h73": {"title": "Token", "body": "只保存，不回显", "tut": "nodes"},
  "h74": {"title": "API Key", "body": "pk1_ 开头", "tut": "nodes"},
  "h75": {"title": "Secret", "body": "只保存，不回显；sk1_ 开头", "tut": "nodes"},
  "h76": {"title": "Auth Password", "body": "只保存，不回显", "tut": "nodes"},
  "h77": {"title": "Sub-auth user", "body": "可选；子账号才填", "tut": "nodes"},
  "h78": {"title": "Bot Token", "body": "只保存，不回显", "tut": "monitor"},
  "h79": {"title": "警告阈值（%）", "body": "默认 85", "tut": "monitor"},
  "h80": {"title": "严重阈值（%）", "body": "默认 95", "tut": "monitor"},
  "h81": {"title": "警告阈值（%）", "body": "默认 80", "tut": "monitor"},
  "h82": {"title": "严重阈值（%）", "body": "默认 90", "tut": "monitor"},
  "h83": {"title": "警告阈值（%）", "body": "默认 80", "tut": "monitor"},
  "h84": {"title": "严重阈值（%）", "body": "默认 95", "tut": "monitor"},
  "h85": {"title": "采样间隔（分钟）", "body": "默认 5，可填 1–60", "tut": "monitor"},
  "h86": {"title": "探测间隔（分钟）", "body": "默认 5，可填 1–60", "tut": "monitor"},
  "h87": {"title": "口令", "body": "至少 8 位", "tut": "backup"},
  "h88": {"title": "旧口令", "body": "换口令时填", "tut": "backup"},
  "h89": {"title": "端点覆盖", "body": "选填，留空 = https://&lt;账号 ID&gt;.r2.cloudflarestorage.com", "tut": "backup"},
  "h90": {"title": "端点覆盖", "body": "选填，留空 = https://s3.&lt;区域&gt;.qiniucs.com", "tut": "backup"},
  "h91": {"title": "全局默认端口段", "body": "填 起始-结束，如 21000-30000；起止 1–65535、起始 &lt; 结束、跨度不超过 10000 个端口", "tut": "traffic"},
  "h92": {"title": "更新域名", "body": "同步源，留空 = 默认更新域名", "tut": "traffic"},
  "h93": {"title": "端口", "body": "1–65535", "tut": "relay"},
  "h94": {"title": "流量上限（GB）", "body": "0 = 不限", "tut": "traffic"},
  "h95": {"title": "限速（Mbps）", "body": "0 = 不限速", "tut": "traffic"},
  "h96": {"title": "名称", "body": "可空，默认用地址", "tut": "subscription"},
  "h97": {"title": "远程面板地址", "body": "必填，如 http://203.0.113.1:11111", "tut": "subscription"},
  "h98": {"title": "远程管理令牌", "body": "必填，以 rpt_ 开头，不回显", "tut": "subscription"},
  "h99": {"title": "高位监听端口", "body": "方式 1 需要：把被占端口改到高位端口，如 80→10080、443→10443", "tut": null},
  "h100": {"title": "上游地址", "body": "选填，IP 或域名", "tut": "nodes"},
  "h101": {"title": "上游端口", "body": "配了地址时必填，1–65535", "tut": "nodes"},
  "h102": {"title": "上游用户名", "body": "选填，无账号就空着", "tut": "nodes"},
  "h103": {"title": "上游密码", "body": "选填，留空＝不改", "tut": "nodes"},
  "h104": {"title": "节点链接模式", "body": "决定后端订阅里这台节点每条入站出几条链接", "tut": null},
  "h105": {"title": "入站 tag/名称", "body": "必填，节点内唯一；改名即换 tag", "tut": "nodes"},
  "h106": {"title": "端口", "body": "必填，1–65535", "tut": "nodes"},
  "h107": {"title": "监听地址", "body": "0.0.0.0 = 全部网卡", "tut": "nodes"},
  "h108": {"title": "SNI / 域名", "body": "点下拉选常用大站，选“自定义”可手填", "tut": "nodes"},
  "h109": {"title": "SS 密码", "body": "留空不改；SS2022 密码须是 base64 定长密钥", "tut": "nodes"},
  "h110": {"title": "SOCKS5 密码", "body": "留空不改", "tut": "nodes"},
  "h111": {"title": "VLESS flow", "body": "Vision 入站填 xtls-rprx-vision，空着不填也行", "tut": "nodes"},
  "h112": {"title": "REALITY 回落目标", "body": "默认跟着 SNI 走（SNI:443），一般不用改", "tut": "nodes"},
  "h113": {"title": "REALITY serverNames", "body": "默认跟着 SNI 走，一般不用改", "tut": "nodes"},
  "h114": {"title": "REALITY 指纹", "body": "点下拉选预设，选“自定义”可手填", "tut": "nodes"},
  "h115": {"title": "流量倍率", "body": "默认 1，0.1–100", "tut": "nodes"},
  "h116": {"title": "端口跳跃段", "body": "只对 HY2/TUIC 有效；留空用全局默认（设置页“端口跳跃”卡，默认 21000-30000）；段内不能含本节点其他入站的端口", "tut": "nodes"},
  "h117": {"title": "SOCKS5上游出口", "body": "跟随节点＝走节点上配的上游（没配就是直连）；自定义＝这入站自己填一套代理；直连＝永远不走代理。设了上游（自定义，或跟随节点且节点配了上游）会另建一条上游孪生入站，出 C 链接；原入站回到直连，只出 A 链接。", "tut": "nodes"},
  "h118": {"title": "自定义上游地址", "body": "必填，IP 或域名", "tut": "nodes"},
  "h119": {"title": "自定义上游端口", "body": "必填，1–65535", "tut": "nodes"},
  "h120": {"title": "自定义上游用户名", "body": "留空不改（换地址后留空＝无账号）", "tut": "nodes"},
  "h121": {"title": "自定义上游密码", "body": "已设置，留空不改；换地址后留空＝无密码／选填，无密码就空着", "tut": "nodes"},
  "h122": {"title": "启用", "body": "关掉后节点 60 秒内下线该入站", "tut": "nodes"},
  "h123": {"title": "自定义天数", "body": "填了就用自定义（1–3650 天），不填用上面的快捷天数", "tut": "landing"},
  "h124": {"title": "名称 / 备注", "body": "显示名，空着显示落地地址；改名只改显示，不动转发配置", "tut": "landing"},
  "h125": {"title": "中转地址", "body": "任意门链接用这个地址生成，空着用当前设置", "tut": "landing"},
  "h126": {"title": "自定义端口", "body": "逗号分隔，如 443,8388；可写 监听:落地，如 10443:443", "tut": null},
  "h127": {"title": "证书签发方式", "body": "决定续签方式怎么判；DNS 验证的落地续签不走 80，判自动", "tut": null},
  "h128": {"title": "流量倍率", "body": "实际流量 × 倍率计入订阅用量，默认 1；贵的线路调高", "tut": null},
  "h129": {"title": "原始节点链接", "body": "选填；有它卡片上才出中转链接，改地址/端口后链接自动跟着重算", "tut": null},
  "h130": {"title": "节点名称", "body": "选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”", "tut": null},
  "h131": {"title": "原始节点链接", "body": "vless:// / trojan:// / ss:// / vmess:// / anytls:// 开头", "tut": "landing"},
  "h132": {"title": "节点名称", "body": "选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”，空着用原链接备注名", "tut": "landing"},
  "h133": {"title": "新子域名", "body": "如 node2.example.com", "tut": "landing"},
  "h134": {"title": "粘贴新节点链接", "body": "落地机跑完命令后生成的那条链接", "tut": "landing"},
  "h135": {"title": "标题", "body": "必填，1–60 字", "tut": "subscription"},
  "h136": {"title": "内容", "body": "必填，1–2000 字", "tut": "subscription"},
  "h137": {"title": "名字", "body": "必填，用来认人", "tut": "subscription"},
  "h138": {"title": "备注", "body": "选填", "tut": "subscription"},
  "h139": {"title": "套餐档位", "body": "选填，不选＝用默认档位兜底", "tut": "subscription"},
  "h140": {"title": "所属分组", "body": "选填", "tut": "subscription"},
  "h141": {"title": "登录账号", "body": "选填，空着自动生成（格式 u-＋12 位随机字符）；生成后在下面成功区显示，事后在用户列表名字列小字里看", "tut": "subscription"},
  "h142": {"title": "登录密码", "body": "选填，不填＝不能登录（以后在编辑里设密码）；填了最少 6 位", "tut": "subscription"},
  "h143": {"title": "链接走直连还是中转", "body": "选填，默认“跟随节点”", "tut": "subscription"},
  "h144": {"title": "新密码", "body": "必填，最少 6 位", "tut": null},
  "h145": {"title": "名字", "body": "必填", "tut": "subscription"},
  "h146": {"title": "关联分组", "body": "选填", "tut": "subscription"},
  "h147": {"title": "流量上限（GB）", "body": "必填，0 = 不限流", "tut": "subscription"},
  "h148": {"title": "算法", "body": "必填", "tut": "subscription"},
  "h149": {"title": "重置", "body": "按月时有效", "tut": "subscription"},
  "h150": {"title": "几号", "body": "自定义时填 1–31", "tut": "subscription"},
  "h151": {"title": "到期天数", "body": "必填，0 = 永久", "tut": "subscription"},
  "h152": {"title": "订阅出哪些节点", "body": "必填", "tut": "subscription"},
  "h153": {"title": "备注", "body": "选填", "tut": "subscription"},
  "h154": {"title": "落地 IP 或域名", "body": "必填，如 203.0.113.1", "tut": "subscription"},
  "h155": {"title": "名称 / 备注", "body": "选填，显示名，如 香港-01；空着显示落地地址", "tut": "landing"},
  "h156": {"title": "原始节点链接", "body": "选填，落地机上生成的节点链接（vless:// 等开头）；填了卡片上直接出中转链接与二维码，不填以后也能在管理里补粘贴", "tut": "subscription"},
  "h157": {"title": "节点名称", "body": "选填，生成链接时的备注名；空着用原始链接自己的备注名", "tut": "subscription"},
  "h158": {"title": "预设", "body": "落地机装的节点类型", "tut": "subscription"},
  "h159": {"title": "自定义端口", "body": "必填，逗号分隔，如 443,8388；可写 监听:落地，如 10443:443", "tut": "subscription"},
  "h160": {"title": "模式", "body": "任意门：节点域名永远指落地，中转只做端口转发", "tut": "subscription"},
  "h161": {"title": "中转地址", "body": "任意门链接用这个地址生成", "tut": "subscription"},
  "h162": {"title": "证书域名", "body": "用于签证书，如 example.com", "tut": "subscription"},
  "h163": {"title": "证书签发方式", "body": "决定证书怎么签、怎么续签；要和落地机装节点时选的方式一致", "tut": "subscription"},
  "h164": {"title": "流量上限（GB）", "body": "0 = 不限", "tut": "subscription"},
  "h165": {"title": "流量倍率", "body": "实际流量 × 倍率计入订阅用量，默认 1；贵的线路调高", "tut": "subscription"},
  "h166": {"title": "限速（Mbps）", "body": "0 = 不限速", "tut": "subscription"},
  "h167": {"title": "新子域名", "body": "如 node2.example.com", "tut": "subscription"},
  "h168": {"title": "粘贴新节点链接", "body": "落地机跑完命令后生成的那条链接", "tut": "landing"},
  "h169": {"title": "名称 / 备注", "body": "显示名，空着显示落地地址；改名只改显示，不动转发配置", "tut": "landing"},
  "h170": {"title": "中转地址", "body": "任意门链接用这个地址生成，空着用当前设置", "tut": "subscription"},
  "h171": {"title": "自定义端口", "body": "逗号分隔，如 443,8388；可写 监听:落地，如 10443:443", "tut": "subscription"},
  "h172": {"title": "证书签发方式", "body": "决定续签方式怎么判；DNS 验证的落地续签不走 80，判自动", "tut": "subscription"},
  "h173": {"title": "流量倍率", "body": "实际流量 × 倍率计入订阅用量，默认 1；贵的线路调高", "tut": "subscription"},
  "h174": {"title": "原始节点链接", "body": "选填；有它卡片上才出中转链接，改地址/端口后链接自动跟着重算", "tut": "subscription"},
  "h175": {"title": "节点名称", "body": "选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”", "tut": "subscription"},
  "h176": {"title": "自定义天数", "body": "填了就用自定义（1–3650 天），不填用上面的快捷天数", "tut": "subscription"},
  "h177": {"title": "原始节点链接", "body": "vless:// / trojan:// / ss:// / vmess:// / anytls:// 开头", "tut": "subscription"},
  "h178": {"title": "节点名称", "body": "选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”，空着用原链接备注名", "tut": "subscription"},
  "h179": {"title": "新令牌", "body": "必填，以 rpt_ 开头，不回显", "tut": "subscription"},
  "h180": {"title": "名称", "body": "必填，最多 64 个字", "tut": "subscription"},
  "h181": {"title": "地址", "body": "必填，写到端口为止，如 https://域名:11111", "tut": "subscription"},
  "h182": {"title": "限流端口与倍率", "body": "开了限流的订阅，每人每台中转机上占一个独立监听端口（从这个段里分配）。默认 30000–39999。本台中转机的流量倍率与单落地的倍率相乘：实际流量 × 落地倍率 × 中转倍率计入订阅用量（userinfo 与 80%/100% 限流都按折算后的用量算）。默认 1。", "bodyManager": "开了限流的订阅，每人每台中转机上占一个独立监听端口（从这个段里分配）。默认 30000–39999。各中转面板的流量倍率与单落地的倍率相乘：实际流量 × 落地倍率 × 中转倍率计入订阅用量（userinfo 与 80%/100% 限流都按折算后的用量算）。默认 1。", "tut": "traffic"},
  "h183": {"title": "远程备份（异地备份）", "body": "每天 03:00 定时备份完（点“立即备份”也一样），加密后各传一份到开启的目的地，多个目的地互为备份；本地备份不动。下面列出的是远程存储里的备份，恢复要输口令。远程只留最近 7 份，传完自动删最旧的。", "tut": "backup"},
  "h184": {"title": "机器监控告警", "body": "每 5 分钟采样一次磁盘、内存与 CPU，超阈值时总览页标红（严重）/标黄（警告），并走上面配好的 Telegram 提醒；没配 Telegram 就只在面板里标色，不报错。同一指标越过阈值只提醒一次，持续超标每小时最多再提醒一次，回落到阈值以下后恢复，下次再越过重新提醒。", "tut": "monitor"},
  "h185": {"title": "延迟探测", "body": "后台定时对每个落地做 TCP 连接测延迟：只做 TCP 握手，不发任何应用层数据，不会干扰 TLS / Xray。探测目标是落地地址:落地端口（中转配置里的转发目标），不是中转机本地监听端口，所以能真实反映落地在线与否；任意门模式的落地同样探测。离线时总览卡片标红，并走上面配好的 Telegram 提醒（同一落地离线只提醒一次，持续离线每小时最多一次，恢复后报恢复）；没配 Telegram 就只在面板里标红。延迟只显示毫秒数，不做高低判定，避免误判。", "tut": "monitor"},
  "h186": {"title": "备份", "body": "每次备份都先存本机；开启的目的地（R2/七牛云/更新服务器）开了才另外加密传一份，没开就不传。备份内容包括落地、设置、订阅用户、流量库；设了异地备份口令后，备份还含订阅令牌与一个加密的迁移信封（登录密码、TOTP、令牌密钥等），换机恢复后旧链接继续可用；没设口令的备份换机要逐个轮换令牌。保留份数到了就删最旧的，不会把盘写满。", "tut": "backup"},
  "h187": {"title": "订阅网关", "body": "订阅、公告、远程配置三条路挂在一个域名下（订阅含自定义路径、/sub/、/m/、/sc/ 四条路径）。选一种部署方式，面板按当前值生成代码，复制后部署；部署完点“检测网关”，看三条路通不通。", "tut": "gateway"},
  "h188": {"title": "IPv6 开关", "body": "这台节点有没有 IPv6 走订阅。默认开：有 IPv6 的节点订阅里会多一条 -v6 链接；关掉后只出 v4 链接，-v6 链接不再出。只影响订阅拼链接，入站本身照样双栈监听，agent 不用动，改完下次拉订阅生效。没 IPv6 的机器开关点不动。行旁的状态每 15 分钟探一次：通＝域名有 AAAA 记录、解析地址与节点上报的一致、握手也通；不通会写明是哪项不过；未检测＝还没探到。", "tut": "nodes"},
  "h189": {"title": "今日", "body": "今天 0 点到现在的用量。今日的数在面板里按天存一桶，每天 0 点滚到昨天，每天早上第一眼看到的数就是从 0 点开始算的。", "tut": null},
  "h190": {"title": "近7天", "body": "最近 7 天的用量（含今天）。7 天数据是从这版看板上线那天开始攒的，刚上线头 7 天不完整——比如上线第 3 天，近 7 天只有 3 天的数据，第 8 天起才完整。", "tut": null},
  "h191": {"title": "本期", "body": "本期是每个订阅用户当前重置周期内的用量，不是统一的自然月。每个用户的重置周期按他自己的重置模式算：自然月是每月 1 号起、跟随生成日是按他的生成日、自定义是按他设的每月几号。不同用户的本期起止不一样，汇总的本期就是各用户本期的加总。节点和入站的本期是各用户在本期里走这条节点／入站的用量之和，从这版上线起开始攒，刚升级后从 0 攒起、会小于真实值。", "tut": null},
  "h192": {"title": "累计", "body": "从用户开通到现在全部时间的总用量。周期翻转只清本期，累计一直保留，永远不归零。", "tut": null},
  "h193": {"title": "近 7 天趋势", "body": "这张图始终画近 7 天，不随上面的范围开关变。蓝线是上行、青线是下行；点排行里任意一行，图就切到那一行（只看这个用户／节点／入站）；点“回到全部流量”回到全网。", "tut": null},
  "h194": {"title": "排行说明", "body": "默认按所选范围的用量从多到少排，最多的在最前。切范围开关会重新排：比如切到“今日”，排的就是今天用得最多的。", "tut": null},
  "h195": {"title": "按节点", "body": "每个节点一行，直连和中转分开算。直连是节点上报的入站流量；中转是经这台节点中转的流量，只算有中转路由的节点。没有中转路由的节点，中转列显示\"—\"，是因为它没有中转流量。节点和入站的本期是各用户在本期里走这条节点／入站的用量之和（各用户的本期起止不一样，加总后不是同一个自然月）；本期分桶从这版上线起开始攒，刚升级后会小于真实值。中转本期里按路由端口采样的部分按自然月攒（路由端口是全部用户的混合流量，分不到各订阅的周期）。今日／近7天／累计三档是原始字节、不乘流量倍率；本期档是乘过倍率的折算用量，与用户表同口径。", "tut": null},
  "h196": {"title": "导入订阅", "body": "订阅链接由面板服务端代拉回来，浏览器直接拉会被跨域拦住。只接受公开 http(s) 链接，15 秒超时、2MB 上限，不碰内网地址；拉回来是登录页或验证页会报拉取到的不是订阅内容。粘贴内容与导入文件只在浏览器里解析，不上传；内容只在内存里过一遍。", "tut": null},
  "h197": {"title": "订阅信息", "body": "剩余流量与到期时间读自订阅的 subscription-userinfo 头；没有这条头就不显示。节点构成是这次读进来的节点数：可用、重复、失败。", "tut": null},
  "h198": {"title": "节点列表", "body": "重复是指协议、服务器、端口、凭据全相同。连通性检测只证明端口开着、服务器在，不能证明账号密码对。解析失败的行标出来，好的照常用；未解析、原样导出的行导出时按原链接原样发出。", "tut": null},
  "h199": {"title": "导出分发", "body": "节点保持原名导出，组名是订阅链接的域名。生成的订阅链接是现拼的、只含选中的节点；点记录这次分发时链接一并存入记录，删记录时链接跟着删。分出去的节点是别家机场的，可能违反那家机场的规定。", "tut": null},
  "h200": {"title": "分发记录", "body": "补发时点名字旁边的复制图标。删记录时链接跟着删。记录不写节点库、不进订阅。", "tut": null},
  "h201": {"title": "中转专用入站", "body": "勾上后这个入站只出中转链接、不出直连链接：订阅里的 A 链接不含它，B 链接才走它。端口留空自动分配（10000–60000，避开跳跃段与已占端口）。倍率默认 2×同协议普通入站，可改。XHTTP 入站不能勾（XHTTP 只作服务端 fallback）。建好后问要不要把指向同协议普通入站的路由改指过来。", "tut": "nodes"},
  "h202": {"title": "目标入站", "body": "选了自动填落地端口和协议；中转专用入站标出来了。选“手动填端口”就自己填。", "tut": "nodes"},
  "h203": {"title": "出口 IP 版本", "body": "只在走上游的入站上出现。自动＝按能力走：节点与上游都有 IPv6 才走 IPv6（经上游），缺一个就只走 IPv4，绝不回落直连；只用 IPv4＝强制走 IPv4；只用 IPv6＝强制走 IPv6（节点与上游都有 IPv6 才能选，否则置灰并写明原因）。失败就宁可不通，也不回落到直连。", "tut": "nodes"},
  "h204": {"title": "C 链接（上游孪生）", "body": "C 链接＝走上游 SOCKS5 出口的订阅链接（A 是直连，B 是中转）。入站设了上游后，面板另建一条孪生入站（名字带 -C），出 C 链接；原入站回到直连，只出 A 链接。孪生与原入站协议、SNI、证书一致，只端口不同；出口档位孪生自己带，默认自动。原入站上改上游，保存时同步到孪生；撤掉上游，孪生跟着删，C 链接随之消失。孪生上能改的是出口档位与启用状态。", "tut": "nodes"},
};
function showInfoNote(id) {
  const n = INFO_NOTES[id];
  if (!n) return;
  const mgr = (typeof managerOnly !== 'undefined' && managerOnly);
  const body = (mgr && n.bodyManager) ? n.bodyManager : (n.body || '');
  const tut = n.tut || '';
  openInfoNote('<h2>' + esc(n.title || '说明') + '</h2>' +
    '<div>' + body + '</div>' +
    (tut ? '<p style="margin-top:12px"><a href="#" data-goto-tut="' + esc(tut) + '">去教程页看完整版</a></p>' : ''));
}
// “!”按钮与“去教程页看完整版”链接的 document 级委托（弹窗里同样生效；
// 按钮在 label 里时 preventDefault，免得 label 把焦点抢到输入框上）。
function infoWire() {
  document.addEventListener('click', (e) => {
    const b = e.target.closest('[data-info]');
    if (b) { e.preventDefault(); showInfoNote(b.dataset.info); return; }
    const t = e.target.closest('[data-goto-tut]');
    if (t) { e.preventDefault(); closeInfoNote(); closeModal(); goto('tutorial'); showTutorialTab(t.dataset.gotoTut); }
  });
}
function initNodes() {
  on('#nodes-create-form', 'submit', async (e) => {
    e.preventDefault();
    const name = $('#nodes-name').value.trim();
    const address = $('#nodes-address').value.trim();
    if (!name || !address) { toast('名字与地址都要填', 'err'); return; }
    if (name.length > 64) { toast('节点名称不能超过 64 字', 'err'); return; }
    try {
      const r = await apiPost('/api/v1/nodes', { name, address });
      showNodesOnce(r.join_token || '', r.install_command || '');
      toast('节点已建，入网令牌只显示一次', 'ok');
      loadNodes();
    } catch (err) { toast('建节点失败：' + err.message, 'err'); }
  });
  on('#nodes-once-token-copy', 'click', (e) => copyText($('#nodes-once-token').value, e.target));
  on('#nodes-once-cmd-copy', 'click', (e) => copyText($('#nodes-once-cmd').value, e.target));
  ibHelpWire(); // v1.4.11：添加入站表单字段帮助（! 按钮＋提示框，document 级委托，弹窗里同样生效）。
  infoWire(); // v1.4.78：“!”说明弹窗（document 级委托，弹窗里同样生效）。
  dnsTutorialWire(); // v1.4.17：DNS 凭证「怎么获取？」入口（document 级委托，按钮在各家凭证表单里）。
  // 入站模板弹窗的绑定（v1.4.12）：wireNodeInboundsModal 在每次打开入站模板
  // 弹窗时现场绑（三件套＋“手动添加入站”按钮）；手动添加入站是单独的弹窗
  // （v1.4.13）：wireNodeIbAddModal 在每次打开时现场绑（协议联动／提交）；
  // 入站编辑走弹窗（v1.4.2，切片 3）：openInboundEditModal 里绑提交与取消。
  // v1.4.12：节点列表搜索（节点名／地址，前端本地过滤）与每页条数
  // （10／20／50／100，默认 10）：切了立即生效、回到第 1 页重渲染。
  wireListSearch('#nodes-search', (q) => { nodesSearch = q; nodesPage = 1; renderNodesList(); });
  wireListSearch('#nodes-relay-search', (q) => { relayRoutesSearch = q; relayRoutesPage = 1; renderRelayRoutes(); });
  on('#nodes-page-size', 'change', () => {
    const v = Number(($('#nodes-page-size') || {}).value) || 10;
    nodesPageSize = [10, 20, 50, 100].indexOf(v) !== -1 ? v : 10;
    nodesPage = 1; renderNodesList();
  });
  // v1.4.14：节点列表视图切换（卡片↔列表），点一下换视图、记 localStorage、
  // 立即重渲染；按钮文案由 renderNodesList 里的 syncViewToggle 跟着改。
  on('#nodes-view-toggle', 'click', () => {
    nodesView = nodesView === 'list' ? 'card' : 'list';
    saveListView(NODES_VIEW_KEY, nodesView);
    renderNodesList();
  });
  // v1.4.18：中转路由（添加／重新下发），按钮在节点页中转路由卡片里。
  on('#nodes-relay-add', 'click', () => openRelayRouteModal(null));
  on('#nodes-relay-reapply', 'click', async () => {
    // v1.4.35（P2-12）：重新下发加二次确认，文案照 relayApplyToast 的口径写
    // （重下发、realm 重启、已建立连接断开须重连）。
    const ok = await confirmModal('重新下发中转配置', '<p>确定重新下发中转配置吗？重下发并重启 realm，已建立的中转连接会断开，须重连。</p>', '重新下发');
    if (!ok) return;
    try {
      const r = await apiPost('/api/v1/relay-routes/apply', relayPanelId ? { zhexuexi_panel_id: relayPanelId } : {});
      relayApplyToast(r, '已重新下发');
      loadRelayRoutes();
    } catch (e) { toast('重新下发失败：' + e.message, 'err'); }
  });
  syncViewToggle('#nodes-view-toggle', nodesView);
}
/* ---------- 节点证书（v1.4.12，切片 7） ---------- */
// 证书页落在节点页下方：签发（域名＋服务商下拉，六家自动＋手动两步走）、
// 列表（域名／服务商／到期／状态／引用）、立即续签、删除（被引用时拦住）。
// 缓存在 nodeCertsCache 里：入站列表的证书列与添加／编辑表单的置灰都
// 读它；拉不到（旧接口／网络问题）就当作没有证书，不抛错。
let nodeCertsCache = [];
let nodeCertProvidersCache = [];
// v1.4.14：上次见到的手动签发 pending（renderNodeCerts 不带 r 重渲染时
// 沿用它，免得点视图切换就把“继续验证”那块藏起来；loadNodeCerts 每次
// 都带 r，值照常刷新）。
let nodeCertManualPending = null;
let nodeCertsSearch = ''; // v1.4.35（P1-8）：节点证书列表搜索词
let nodeCertsPage = 1; // v1.4.35（P1-8）：节点证书列表当前页
function nodeCertValid(c) {
  if (!c || !c.expires_at) return false;
  const t = new Date(c.expires_at).getTime();
  return !isNaN(t) && t > Date.now();
}
// nodeCertDomainMatches 证书域名是否覆盖查询域名（v1.4.13，双模式）：
// 精确相等算覆盖；泛域名只覆盖一级子域名（*.example.com 覆盖
// hy2ceshi.example.com，不覆盖裸域 example.com，也不覆盖多级
// a.b.example.com）。后端 nodeCertDomainMatches 同口径。
function nodeCertDomainMatches(certDomain, domain) {
  const c = String(certDomain || '').trim().toLowerCase();
  const d = String(domain || '').trim().toLowerCase();
  if (!c || !d) return false;
  if (c === d) return true;
  if (c.slice(0, 2) !== '*.') return false;
  const base = c.slice(2);
  if (d === base || !d.endsWith('.' + base)) return false;
  const rest = d.slice(0, d.length - base.length - 1);
  return rest !== '' && rest.indexOf('.') === -1;
}
function nodeCertForDomain(domain) {
  const d = String(domain || '').trim().toLowerCase();
  if (!d) return null;
  let exact = null, wild = null;
  nodeCertsCache.forEach((c) => {
    if (!nodeCertValid(c)) return;
    const cd = String(c.domain || '').trim().toLowerCase();
    if (cd === d) {
      if (!exact || new Date(c.expires_at) > new Date(exact.expires_at)) exact = c;
      return;
    }
    if (nodeCertDomainMatches(cd, d)) {
      if (!wild || new Date(c.expires_at) > new Date(wild.expires_at)) wild = c;
    }
  });
  return exact || wild; // 精确和泛域名两个都有时精确优先
}
async function loadNodeCerts() {
  const wrap = $('#node-certs-list');
  try {
    const r = await api('/api/v1/node-certs');
    nodeCertsCache = r.certs || [];
    nodeCertProvidersCache = r.providers || [];
    renderNodeCerts(r);
    syncCertGate();
    return r;
  } catch (e) {
    nodeCertsCache = [];
    if (wrap) wrap.innerHTML = '<div class="error-box">加载证书失败：' + esc(e.message) + '</div>';
    syncCertGate();
    return null;
  }
}
// 证书状态徽章（v1.4.14：卡片与列表行共用）：valid 绿“有效”、
// expiring 黄“快到期”、expired 红“已过期”，其余灰“未知”。
function certStatusOf(c) {
  const st = c.status || 'unknown';
  if (st === 'valid') return { badge: 'green', text: '有效' };
  if (st === 'expiring') return { badge: 'yellow', text: '快到期' };
  if (st === 'expired') return { badge: 'red', text: '已过期' };
  return { badge: 'grey', text: '未知' };
}
// 证书三个操作按钮（v1.4.14：卡片与列表行共用同一套）：复制域名、
// 立即续签（手动模式的证书 disabled，须重新走手动签发）、删除。
function certActionButtons(c) {
  return '<button class="btn secondary sm" type="button" data-cert-copy="' + esc(c.domain || '') + '">复制</button>' +
    '<button class="btn secondary sm" type="button" data-cert-renew="' + esc(String(c.ref)) + '"' + (c.provider === 'manual' ? ' disabled title="手动模式的证书不能一键续签，请重新走手动签发"' : '') + '>立即续签</button>' +
    '<button class="btn danger sm" type="button" data-cert-del="' + esc(String(c.ref)) + '" data-cert-domain="' + esc(c.domain || '') + '">删除</button>';
}
// 证书引用分两档（v1.4.18，卡片与列表行共用）：后端 nodeCertUsedBySplit
// 按实际绑定分——nodeCertForDomain（精确优先）落到这张的是“正在使用”
// （used_by_active），只靠泛域名覆盖匹配的是“备用”（used_by_standby）；
// 两档都没有就是没被入站引用。前端不自己算，以后端为准。
function certUsedTiers(c) {
  return { active: c.used_by_active || [], standby: c.used_by_standby || [] };
}
// 证书小卡片（v1.4.14）：复用节点页同款 .mini-card，放在 #node-certs-list
// 的 .nodes-grid 网格里（方形小卡片，min-height 260px、按钮沉底）；
// 旧 .card＋.kv 那版的全部信息都在：域名（ref）、服务商、状态／到期、
// 引用它的入站（v1.4.18 起分“正在使用”与“备用”两档）、上次续签失败、
// 复制／续签／删除。
function certMiniCard(c) {
  const s = certStatusOf(c);
  const t = certUsedTiers(c);
  const usedRows = (t.active.length || t.standby.length)
    ? (t.active.length ? '<div class="mini-row"><span>正在使用</span><b>' + esc(t.active.join('、')) + '</b></div>' : '') +
      (t.standby.length ? '<div class="mini-row"><span>备用</span><b>' + esc(t.standby.join('、')) + '</b></div>' : '')
    : '<div class="mini-row"><span>引用它的入站</span><b>没被入站引用</b></div>';
  return '<div class="mini-card static" data-cert-card="' + esc(String(c.ref)) + '">' +
    '<div class="mini-top"><h3>' + esc(c.domain || '') + '（ref ' + esc(String(c.ref)) + '）</h3><span class="badge ' + s.badge + '">' + s.text + '</span></div>' +
    '<div class="mini-row"><span>服务商</span><b>' + esc(c.provider_name || c.provider || '') + '</b></div>' +
    '<div class="mini-row"><span>状态</span><b>' + esc(c.expires_at ? fmtDate(c.expires_at) + '（剩余 ' + String(c.days_left == null ? '—' : c.days_left) + ' 天）' : '—') + '</b></div>' +
    usedRows +
    (c.last_error ? '<div class="mini-row"><span>上次续签失败</span><b>' + esc(c.last_error) + '</b></div>' : '') +
    '<div class="btn-row">' + certActionButtons(c) + '</div></div>';
}
// 证书列表行（v1.4.14，列表视图）：紧凑行，一行一条；卡片里的信息
// 一个不少（域名、服务商、状态／到期、引用它的入站——v1.4.18 起分
// “正在使用”与“备用”两档、上次续签失败、复制／续签／删除），只是横向排。
function certListRow(c) {
  const s = certStatusOf(c);
  const t = certUsedTiers(c);
  const usedCell = (t.active.length || t.standby.length)
    ? (t.active.length ? '<span class="cell cell-wrap"><span class="muted">正在使用：</span>' + esc(t.active.join('、')) + '</span>' : '') +
      (t.standby.length ? '<span class="cell cell-wrap"><span class="muted">备用：</span>' + esc(t.standby.join('、')) + '</span>' : '')
    : '<span class="cell cell-wrap"><span class="muted">引用：</span>没被入站引用</span>';
  return '<div class="list-row" data-cert-row="' + esc(String(c.ref)) + '">' +
    '<span class="cell cell-name">' + esc(c.domain || '') + '（ref ' + esc(String(c.ref)) + '）</span>' +
    '<span class="cell">' + esc(c.provider_name || c.provider || '') + '</span>' +
    '<span class="cell"><span class="badge ' + s.badge + '">' + s.text + '</span> ' + esc(c.expires_at ? fmtDate(c.expires_at) + '（剩余 ' + String(c.days_left == null ? '—' : c.days_left) + ' 天）' : '—') + '</span>' +
    usedCell +
    (c.last_error ? '<span class="cell cell-wrap"><span class="muted">上次续签失败：</span>' + esc(c.last_error) + '</span>' : '') +
    '<span class="btn-row">' + certActionButtons(c) + '</span></div>';
}
function renderNodeCerts(r) {
  const wrap = $('#node-certs-list');
  if (!wrap) return;
  // v1.4.14：按记住的视图切容器 class 与切换按钮文案（默认卡片视图）。
  applyListViewClass(wrap, certsView);
  syncViewToggle('#node-certs-view-toggle', certsView);
  // v1.4.13：服务商下拉框只列已配置的服务商＋手动模式（手动恒可用）：
  // 未配置的不出现（不是灰掉、不是 disabled，选都选不到才算数），免得
  // 选了点签发报 400。
  // v1.4.16：每次渲染前按当前 providers 列表重建 option（不只是删）：
  // 1.4.13 只删不补，同会话内新配好的服务商要刷新页面才出现；重建后
  // 已配置的出现、未配置的不出现、手动恒保留，顺序与 providers 列表
  // 一致（后端按 dnsProviderIDs 顺序发，即下拉框顺序）。重建前记下当
  // 前选中值，建完能留就留，留不住（刚被取消配置）才退到剩下的第一
  // 个可用项（有已配置的就选第一个已配置的，没有就选 manual）。
  const sel = $('#node-cert-provider');
  if (sel && nodeCertProvidersCache.length) {
    const configuredCount = nodeCertProvidersCache.filter((x) => x.id !== 'manual' && x.configured).length;
    const prev = sel.value;
    sel.innerHTML = '';
    nodeCertProvidersCache.forEach((p) => {
      if (p.id !== 'manual' && !p.configured) return; // 未配置的不出现
      const o = document.createElement('option');
      o.value = p.id;
      o.textContent = p.name || dnsProviderDisplay(p.id) || p.id;
      sel.appendChild(o);
    });
    if (Array.from(sel.options).some((o) => o.value === prev)) sel.value = prev;
    else if (sel.options.length) sel.value = sel.options[0].value;
    // 一个都没配：下拉框只剩手动模式，同时在证书卡片给一句提示。
    const hint = $('#node-cert-provider-hint');
    if (hint) {
      const show = configuredCount === 0;
      hint.classList.toggle('hidden', !show);
      hint.hidden = !show;
    }
  }
  // 手动签发进行中：回填 TXT 名与值，显示继续验证／取消。
  // v1.4.14：不带 r 重渲染（视图切换）时沿用上次的 pending。
  const mp = r ? r.manual_pending : nodeCertManualPending;
  nodeCertManualPending = mp || null;
  const box = $('#node-cert-manual-box');
  if (box) {
    if (mp) {
      $('#node-cert-manual-txt-name').textContent = mp.txt_name || '';
      $('#node-cert-manual-txt-value').textContent = mp.txt_value || '';
      box.dataset.ref = String(mp.ref || '');
      box.dataset.domain = mp.domain || '';
      box.classList.remove('hidden'); box.hidden = false;
    } else { box.classList.add('hidden'); box.hidden = true; }
  }
  // v1.4.35（P1-8）：节点证书列表加搜索（域名／服务商）＋分页（每页条数走全站统一选择）。
  const certs = nodeCertsCache.filter((c) => matchSubText(nodeCertsSearch, [c.domain, c.provider_name, c.provider]));
  if (!certs.length) { wrap.innerHTML = nodeCertsCache.length ? '<div class="empty">没有匹配的节点证书，换个关键词试试。</div>' : '<div class="empty">还没有节点证书。上面填域名、选服务商，签发后 HY2／TUIC／AnyTLS／Trojan／VLESS＋TLS 入站才能用。</div>'; return; }
  const pgCerts = paginateSize(certs, nodeCertsPage, storedPageSize());
  nodeCertsPage = pgCerts.cur;
  wrap.innerHTML = pgCerts.slice.map((c) => certsView === 'list' ? certListRow(c) : certMiniCard(c)).join('') + pagerHtml(pgCerts.total, pgCerts.cur, pgCerts.totalPages, 'nodecerts');
  // v1.4.13：每行一个“复制”按钮，点一下复制该行证书的域名（粘到三件套
  // 的 HY2 域名框或添加／编辑表单的 SNI 框里用；样式与同行的续签／删除
  // 按钮一致，btn secondary sm）。走现成的 copyText，成功自带 toast。
  $$('[data-cert-copy]', wrap).forEach((b) => b.addEventListener('click', () => copyText(b.dataset.certCopy, b)));
  $$('[data-cert-renew]', wrap).forEach((b) => b.addEventListener('click', async () => {
    b.disabled = true;
    try {
      await apiPost('/api/v1/node-certs/' + encodeURIComponent(b.dataset.certRenew) + '/renew', {});
      toast('已续签，节点 60 秒内拉到新证书', 'ok');
      loadNodeCerts();
    } catch (e) { showNodeCertError(e.message); }
    b.disabled = false;
  }));
  $$('[data-cert-del]', wrap).forEach((b) => b.addEventListener('click', async () => {
    const ok = await confirmModal('删除证书', '<p>确定删除域名 <b>' + esc(b.dataset.certDomain || '') + '</b> 的证书吗？</p><p>正在被入站引用的证书删不掉（先删入站或换域名）；删掉后文件与元数据一起清除。</p>', '删除', true);
    if (!ok) return;
    try {
      await api('/api/v1/node-certs/' + encodeURIComponent(b.dataset.certDel), { method: 'DELETE' });
      toast('已删除', 'ok'); loadNodeCerts(); if (currentInboundsNodeId) loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (e) { showNodeCertError(e.message); }
  }));
  if (pgCerts.totalPages > 1 || pgCerts.total > 10) wirePager(wrap, 'nodecerts', pgCerts.cur, pgCerts.totalPages, (p) => { nodeCertsPage = p; renderNodeCerts(); });
}
function showNodeCertError(msg) {
  const box = $('#node-cert-error');
  if (!box) return;
  if (!msg) { box.classList.add('hidden'); box.hidden = true; box.textContent = ''; return; }
  box.textContent = msg; box.classList.remove('hidden'); box.hidden = false;
}
// certGateNeedsCert 某协议值是不是要证书的 TLS 入站（与后端
// inboundNeedsCert 同口径：HY2／TUIC／AnyTLS／Trojan／VLESS＋TLS。
// agent 0.1.8 起 Trojan 也是 Xray TLS 入站，缺证书同样 fail-closed
// 跳过，所以 Trojan 与 HY2／TUIC／AnyTLS／TLS 一样处理）。
function certGateNeedsCert(proto) {
  return proto === 'hysteria2' || proto === 'tuic' || proto === 'anytls' || proto === 'trojan' || proto === 'vless-tls';
}
// syncCertGate 添加入站表单的证书置灰（v1.4.12）：
// ① 一张证书都没有时，HY2／TUIC／AnyTLS／Trojan／VLESS＋TLS 五个协议
//    选项 disabled（点不开），先去下方签发证书；
// ② 有证书但当前 SNI／域名没有可用证书时，同样禁用这五个选项，提示
//    栏写明该域名暂无证书；
// ③ SNI 空着时只看有没有证书（还没选域名，不按域名拦）。
// 注意：disabled 的 option 程序上仍能设值（回归测试编程式选值提交不受
// 影响），拦的是用户点选；真正提交时下面 certGateBlocks 再拦一次。
function syncCertGate() {
  const sel = $('#nodes-ib-protocol');
  if (!sel) return;
  const sni = presetSelectValue($('#nodes-ib-sni'), $('#nodes-ib-sni-custom'));
  const domainCert = sni ? nodeCertForDomain(sni) : null;
  const hasAny = nodeCertsCache.some((c) => nodeCertValid(c));
  const allow = sni ? !!domainCert : hasAny;
  Array.from(sel.options).forEach((o) => {
    if (certGateNeedsCert(o.value)) o.disabled = !allow;
  });
  const hint = $('#nodes-ib-cert-hint');
  if (hint) {
    if (sni && !domainCert) hint.textContent = '域名 ' + sni + ' 暂无证书：' + (hasAny ? '这五个 TLS 协议暂时选不了，先在下方签发该域名的证书。' : 'HY2／TUIC／AnyTLS／Trojan／VLESS＋TLS 需要真证书，当前一张证书都没有，先在下方“节点证书”里签发。');
    else if (!hasAny) hint.textContent = 'HY2／TUIC／AnyTLS／Trojan／VLESS＋TLS 需要真证书：当前一张证书都没有，先在下方“节点证书”里签发。';
    else if (sni && domainCert) hint.textContent = '域名 ' + sni + ' 有可用证书（ref ' + domainCert.ref + '），TLS 入站可以直接用。';
    else hint.textContent = '';
  }
}
// certGateBlocks 提交时再拦一次：TLS 入站＋域名没有可用证书就拦住，
// 并提示先签发；origProto／origDomain 是编辑时原入站的值——
// 原来就是这套协议＋域名（已置灰的老入站）时只改其它字段不拦，
// 免得无证书的老入站连端口都改不了。
function certGateBlocks(proto, domain, origProto, origDomain) {
  if (!certGateNeedsCert(proto)) return '';
  if (origProto === proto && String(origDomain || '') === String(domain || '')) return '';
  if (!nodeCertForDomain(domain)) return '域名 ' + (domain || '（空）') + ' 还没有可用证书：请先在下方“节点证书”里签发，签发后 60 秒内节点换上';
  return '';
}
function initNodeCerts() {
  // v1.4.14：证书列表视图切换（卡片↔列表），点一下换视图、记 localStorage、
  // 用缓存重渲染（不重新拉接口；手动 pending 由 nodeCertManualPending 保住）。
  on('#node-certs-view-toggle', 'click', () => {
    certsView = certsView === 'list' ? 'card' : 'list';
    saveListView(CERTS_VIEW_KEY, certsView);
    renderNodeCerts();
  });
  syncViewToggle('#node-certs-view-toggle', certsView);
  wireListSearch('#node-certs-search', (q) => { nodeCertsSearch = q; nodeCertsPage = 1; renderNodeCerts(); });
  on('#node-cert-issue-form', 'submit', async (e) => {
    e.preventDefault();
    showNodeCertError('');
    // v1.4.13：域名 trim＋小写化（泛域名 `*.` 前缀原样保留发给后端）。
    const domain = $('#node-cert-domain').value.trim().toLowerCase();
    const provider = $('#node-cert-provider').value;
    if (!domain) { toast('证书域名要填', 'err'); return; }
    // v1.4.25：点下后立即禁用＋「签发中…」，防重复点、给进行中反馈；
    // 成功／失败都在 finally 里恢复按钮（登录／添加落地同款写法）。
    const btn = $('#node-cert-issue-btn');
    if (btn) { btn.disabled = true; btn.textContent = '签发中…'; }
    try {
      if (provider === 'manual') {
        try {
          const r = await apiPost('/api/v1/node-certs/manual/start', { domain });
          toast('手动签发已下单：去 DNS 后台加 TXT 记录，再点“继续验证”', 'ok');
          if (r.warning) toast(r.warning, 'ok'); // v1.4.13：覆盖关系只警告、不拦截
          loadNodeCerts();
        } catch (err) { showNodeCertError(err.message); }
        return;
      }
      try {
        const r = await apiPost('/api/v1/node-certs', { domain, provider });
        toast('证书已签发，节点 60 秒内拉到', 'ok');
        if (r.warning) toast(r.warning, 'ok'); // v1.4.13：覆盖关系只警告、不拦截
        $('#node-cert-issue-form').reset();
        loadNodeCerts();
        if (currentInboundsNodeId) loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
      } catch (err) { showNodeCertError(err.message); }
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = '签发证书'; }
    }
  });
  on('#node-cert-manual-confirm', 'click', async () => {
    const box = $('#node-cert-manual-box');
    const ref = box ? Number(box.dataset.ref || 0) : 0;
    const domain = box ? box.dataset.domain || '' : '';
    if (!ref || !domain) { toast('没有进行中的手动签发', 'err'); return; }
    try {
      await apiPost('/api/v1/node-certs/manual/confirm', { ref, domain });
      toast('证书已签发，节点 60 秒内拉到', 'ok');
      loadNodeCerts();
      if (currentInboundsNodeId) loadNodeInbounds(currentInboundsNodeId, currentInboundsNodeName);
    } catch (err) { showNodeCertError(err.message); }
  });
  on('#node-cert-manual-cancel', 'click', async () => {
    try {
      await apiPost('/api/v1/node-certs/manual/cancel', {});
      toast('已取消手动签发', 'ok');
      loadNodeCerts();
    } catch (err) { showNodeCertError(err.message); }
  });
}
async function deleteLanding(index) {
  const l = landingsCache.find((x) => x.index === index);
  const ok = await confirmModal('删除落地', '<p>确定删除落地 <b>' + esc(l ? displayNameOf(l) : index) + '</b> 吗？</p><p>删除是软删除：先进入回收站保留 7 天，期间可以一键恢复；7 天后才真正清除。转发规则会立即撤掉。</p>', '删除（进回收站）', true);
  if (!ok) return;
  try { await api('/api/v1/landings/' + index, { method: 'DELETE' }); toast('已移入回收站', 'ok'); refreshCurrentPage(); }
  catch (e) { toast('删除失败：' + e.message, 'err'); }
}
async function renewLanding(index) {
  const m = openModal('<h2>续期</h2><p>续期只延长时限；如果是因为流量用完被停用，请另外「续量」。</p>' +
    '<label>快捷天数</label><select id="renew-days"><option value="30">30 天</option><option value="90" selected>90 天</option><option value="180">180 天</option><option value="365">365 天</option></select>' +
    '<label>自定义天数 <button type="button" class="info-btn" data-info="h123" aria-label="查看说明">!</button><span class="hint" hidden>填了就用自定义（1–3650 天），不填用上面的快捷天数</span></label><input id="renew-days-custom" type="number" min="1" max="3650" placeholder="如 45">' +
    '<div class="error-box hidden" id="renew-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="renew-ok" type="button">确认续期</button><button class="btn secondary" id="renew-cancel" type="button">取消</button></div>');
  const showErr = (msg) => { const eb = $('#renew-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#renew-cancel', 'click', closeModal);
  onIn(m, '#renew-ok', 'click', async () => {
    const custom = $('#renew-days-custom', m).value.trim();
    let days;
    if (custom !== '') {
      days = Number(custom);
      if (!days || days < 1 || days > 3650) { showErr('自定义天数请填 1–3650'); return; }
    } else days = Number($('#renew-days', m).value);
    try { await apiPost('/api/v1/landings/' + index + '/renew', { days }); closeModal(); toast('续期成功，已延长 ' + days + ' 天', 'ok'); refreshCurrentPage(); }
    catch (e) { showErr('续期失败：' + e.message); }
  });
}
// 编辑落地：表单预填当前值，校验规则与添加落地一致；保存前二次确认
// （写明重启 realm 会瞬断）。时长默认“保持不变”，改了才重算到期。
function editLanding(index) {
  const l = landingsCache.find((x) => x.index === index);
  if (!l) { toast('找不到这个落地，请刷新页面再试', 'err'); return; }
  const t = l.traffic || {};
  const customPorts = l.custom_ports || '';
  const sbMode = l.sb_mode || '';
  const relayAddr = (statusCache && statusCache.relay_addr) || '';
  const m = openModal('<h2>编辑落地：' + esc(displayNameOf(l)) + '</h2>' +
    '<p class="muted">改地址、端口、模式后会重写转发配置并重启 realm，正在用的节点会瞬断几秒；到期与流量状态会跟着新地址走，不会丢。</p>' +
    '<label>落地 IP 或域名</label><input id="edit-landing" value="' + esc(l.landing) + '">' +
    '<label>名称 / 备注 <button type="button" class="info-btn" data-info="h124" aria-label="查看说明">!</button><span class="hint" hidden>显示名，空着显示落地地址；改名只改显示，不动转发配置</span></label><input id="edit-name" value="' + esc(l.name && l.name !== l.landing ? l.name : '') + '" placeholder="' + esc(l.landing) + '" maxlength="64">' +
    '<label>预设</label><select id="edit-preset">' +
    '<option value="1"' + (l.preset === '1' ? ' selected' : '') + '>预设 1：landing-node（Xray 核心）</option>' +
    '<option value="2"' + (l.preset === '2' ? ' selected' : '') + '>预设 2：landing-node（sing-box 核心）</option>' +
    '<option value="3"' + (l.preset === '3' ? ' selected' : '') + '>预设 3：自定义端口</option></select>' +
    '<label>模式</label><select id="edit-mode">' +
    '<option value="standard"' + (l.mode !== 'door' ? ' selected' : '') + '>标准模式</option>' +
    '<option value="door"' + (l.mode === 'door' ? ' selected' : '') + '>任意门模式</option></select>' +
    '<div id="edit-relay-addr-wrap"' + (l.mode === 'door' ? '' : ' class="hidden"') + '><label>中转地址 <button type="button" class="info-btn" data-info="h125" aria-label="查看说明">!</button><span class="hint" hidden>任意门链接用这个地址生成，空着用当前设置</span></label>' +
    '<input id="edit-relay-addr" value="' + esc(relayAddr) + '" placeholder="留空 = 自动用中转机公网 IP"></div>' +
    '<div id="edit-sb-mode-wrap"' + (l.preset === '2' ? '' : ' class="hidden"') + '><label>sing-box 模式</label><select id="edit-sb-mode">' +
    '<option value="1"' + (sbMode !== '2' ? ' selected' : '') + '>TLS（443）</option>' +
    '<option value="2"' + (sbMode === '2' ? ' selected' : '') + '>明文（8080）</option></select></div>' +
    '<div id="edit-custom-ports-wrap"' + (l.preset === '3' ? '' : ' class="hidden"') + '><label>自定义端口 <button type="button" class="info-btn" data-info="h126" aria-label="查看说明">!</button><span class="hint" hidden>逗号分隔，如 443,8388；可写 监听:落地，如 10443:443</span></label>' +
    '<input id="edit-custom-ports" value="' + esc(customPorts) + '" placeholder="443,8388"></div>' +
    '<label>证书域名</label><input id="edit-cert-domain" value="' + esc(l.cert_domain || '') + '" placeholder="example.com">' +
    '<label>证书签发方式 <button type="button" class="info-btn" data-info="h127" aria-label="查看说明">!</button><span class="hint" hidden>决定续签方式怎么判；DNS 验证的落地续签不走 80，判自动</span></label><select id="edit-cert-mode">' +
    '<option value=""' + (!l.cert_mode ? ' selected' : '') + '>未设置（按旧逻辑判断）</option>' +
    '<option value="http01"' + (l.cert_mode === 'http01' ? ' selected' : '') + '>默认走 80（HTTP-01）</option>' +
    '<option value="dns01"' + (l.cert_mode === 'dns01' ? ' selected' : '') + '>DNS 验证 Cloudflare（DNS-01）</option></select>' +
    '<p class="small">默认走 80：落地机用 80 端口验证域名签证书，80 改了监听端口时续签要手动。DNS 验证：落地机用 Cloudflare 令牌在 DNS 里加验证记录签证书，续签全自动，不用 80；前提是装节点时选了 DNS 验证并配好令牌，没配令牌的落地别选这个。</p>' +
    '<label>节点时长</label><select id="edit-duration">' +
    '<option value="-1" selected>保持不变</option><option value="0">改为永久</option><option value="30">从现在起 30 天</option>' +
    '<option value="90">从现在起 90 天</option><option value="180">从现在起 180 天</option><option value="365">从现在起 365 天</option>' +
    '<option value="custom">自定义天数</option></select>' +
    '<div id="edit-duration-custom-wrap" class="hidden"><label>自定义天数</label><input id="edit-duration-custom" type="number" min="1" max="3650" placeholder="如 60"></div>' +
    '<label>流量上限（GB，0 = 不限）</label><input id="edit-traffic" type="number" min="0" step="1" value="' + Math.round((t.limit_bytes || 0) / 1073741824) + '">' +
    '<label>流量上限算法</label><select id="edit-traffic-mode"><option value="total"' + (t.limit_mode !== 'monthly' ? ' selected' : '') + '>总量（整个生命周期）</option><option value="monthly"' + (t.limit_mode === 'monthly' ? ' selected' : '') + '>按月（每月重置）</option></select>' +
    '<label>流量倍率 <button type="button" class="info-btn" data-info="h128" aria-label="查看说明">!</button><span class="hint" hidden>实际流量 × 倍率计入订阅用量，默认 1；贵的线路调高</span></label><input id="edit-traffic-multiplier" type="number" min="0.1" max="100" step="0.1" value="' + (l.traffic_multiplier || 1) + '">' +
    '<label>限速（Mbps，0 = 不限速）</label><input id="edit-speed" type="number" min="0" step="1" value="' + (l.speed_limit_mbps || 0) + '">' +
    '<label class="checkbox-row"><input type="checkbox" id="edit-want-udp"' + (l.want_udp ? ' checked' : '') + '><span style="font-weight:400">同时转发 UDP（HY2 / TUIC 需要）</span></label>' +
    '<label>原始节点链接 <button type="button" class="info-btn" data-info="h129" aria-label="查看说明">!</button><span class="hint" hidden>选填；有它卡片上才出中转链接，改地址/端口后链接自动跟着重算</span></label><input id="edit-orig-link" value="' + esc(l.orig_link || '') + '" placeholder="vless://…">' +
    '<label>节点名称 <button type="button" class="info-btn" data-info="h130" aria-label="查看说明">!</button><span class="hint" hidden>选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”</span></label><input id="edit-link-name" value="' + esc(l.orig_link_name || '') + '" placeholder="如 香港-01" maxlength="64">' +
    '<div class="btn-row"><button class="btn" id="edit-ok" type="button">保存（重启 realm 生效）</button><button class="btn secondary" id="edit-cancel" type="button">取消</button></div>');
  onIn(m, '#edit-cancel', 'click', closeModal);
  const syncEdit = () => {
    const pv = $('#edit-preset', m).value;
    const sbw = $('#edit-sb-mode-wrap', m); if (sbw) sbw.classList.toggle('hidden', pv !== '2');
    const cpw = $('#edit-custom-ports-wrap', m); if (cpw) cpw.classList.toggle('hidden', pv !== '3');
    const raw = $('#edit-relay-addr-wrap', m); if (raw) raw.classList.toggle('hidden', $('#edit-mode', m).value !== 'door');
  };
  onIn(m, '#edit-preset', 'change', syncEdit);
  onIn(m, '#edit-mode', 'change', syncEdit);
  onIn(m, '#edit-duration', 'change', () => {
    const w = $('#edit-duration-custom-wrap', m);
    if (w) w.classList.toggle('hidden', $('#edit-duration', m).value !== 'custom');
  });
  onIn(m, '#edit-ok', 'click', async () => {
    const payload = buildEditPayload(m);
    if (!payload) return;
    const ok = await confirmModal('保存编辑', '<p>保存后会重写转发配置并<b>重启 realm，正在用的节点会瞬断几秒</b>。确定保存吗？</p>', '保存并重启 realm');
    if (!ok) return;
    const btn = $('#edit-ok', m); if (btn) { btn.disabled = true; btn.textContent = '保存中…'; }
    try {
      const d = await api('/api/v1/landings/' + index, { method: 'PUT', body: JSON.stringify(payload) });
      if (d && d.ok === false && d.need_choice) {
        if (btn) { btn.disabled = false; btn.textContent = '保存（重启 realm 生效）'; }
        await showShareChoice(d, payload, async (choice) => {
          try {
            const d2 = await api('/api/v1/landings/' + index, { method: 'PUT', body: JSON.stringify(Object.assign({}, payload, { share_mode: choice.mode, listen_overrides: choice.overrides })) });
            if (d2 && d2.ok === false) { toast(d2.error || '保存失败', 'err'); return; }
            closeModal();
            toast('落地已更新，realm 已重启', 'ok');
            refreshCurrentPage();
          } catch (e) { toast('保存失败：' + e.message, 'err'); }
        });
        return;
      }
      if (d && d.ok === false) {
        if (btn) { btn.disabled = false; btn.textContent = '保存（重启 realm 生效）'; }
        toast(d.error || '保存失败', 'err'); return;
      }
      closeModal();
      toast('落地已更新，realm 已重启', 'ok');
      refreshCurrentPage();
    } catch (e) {
      if (btn) { btn.disabled = false; btn.textContent = '保存（重启 realm 生效）'; }
      toast('保存失败：' + e.message, 'err');
    }
  });
}
// 编辑表单取值：与 buildAddPayload 同一套校验（落地、证书域名、自定义端口、
// 自定义天数、流量/限速非负、原始链接格式、名称长度）
function buildEditPayload(m) {
  const landing = $('#edit-landing', m).value.trim();
  const certDomain = $('#edit-cert-domain', m).value.trim();
  if (!landing) { toast('请填写落地 IP 或域名', 'err'); return null; }
  if (!/^[A-Za-z0-9.-]+$/.test(landing)) { toast('落地 IP 或域名格式不正确', 'err'); return null; }
  if (certDomain && !/^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/.test(certDomain)) { toast('证书域名格式不正确，如 example.com', 'err'); return null; }
  const preset = $('#edit-preset', m).value;
  let customPorts = '';
  if (preset === '3') {
    customPorts = $('#edit-custom-ports', m).value.trim();
    if (!customPorts) { toast('自定义端口必填，如 443,8388', 'err'); return null; }
    if (!/^[\d,: ]+$/.test(customPorts)) { toast('自定义端口格式不正确，只能是数字、逗号和冒号', 'err'); return null; }
  }
  let duration = Number($('#edit-duration', m).value);
  if ($('#edit-duration', m).value === 'custom') {
    duration = Number($('#edit-duration-custom', m).value) || 0;
    if (duration < 1 || duration > 3650) { toast('自定义天数请填 1–3650', 'err'); return null; }
  }
  const trafficGb = Number($('#edit-traffic', m).value) || 0;
  if (trafficGb < 0) { toast('流量上限不能为负', 'err'); return null; }
  const speed = Number($('#edit-speed', m).value) || 0;
  if (speed < 0) { toast('限速不能为负', 'err'); return null; }
  const mult = parseTrafficMultiplier($('#edit-traffic-multiplier', m));
  if (mult == null) return null;
  const mode = $('#edit-mode', m).value;
  const relayAddr = (mode === 'door' && $('#edit-relay-addr', m)) ? $('#edit-relay-addr', m).value.trim() : '';
  const name = $('#edit-name', m).value.trim();
  if (name && name.length > 64) { toast('名称不能超过 64 字', 'err'); return null; }
  const origLink = $('#edit-orig-link', m).value.trim();
  if (origLink && !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(origLink)) { toast('原始节点链接格式不正确，需以 vless://、trojan://、ss://、vmess://、hysteria2://、anytls:// 或 tuic:// 开头', 'err'); return null; }
  const linkName = $('#edit-link-name', m).value.trim();
  if (linkName && linkName.length > 64) { toast('节点名称不能超过 64 字', 'err'); return null; }
  return {
    landing, preset, mode,
    name: name || undefined,
    orig_link: origLink || undefined,
    link_name: linkName || undefined,
    relay_addr: relayAddr || undefined,
    sb_mode: preset === '2' ? $('#edit-sb-mode', m).value : undefined,
    custom_ports: customPorts || undefined,
    want_udp: $('#edit-want-udp', m).checked,
    cert_domain: certDomain || undefined,
    cert_mode: $('#edit-cert-mode', m).value || undefined,
    duration_days: duration,
    traffic_limit_bytes: Math.round(trafficGb * 1073741824),
    traffic_limit_mode: trafficGb > 0 ? $('#edit-traffic-mode', m).value : undefined,
    traffic_multiplier: mult,
    speed_limit_mbps: speed,
  };
}
// 补粘贴原始链接：给已加的落地补一个原始链接（+节点名称），卡片上立刻出中转链接
async function pasteOrigLink(index) {
  const l = landingsCache.find((x) => x.index === index);
  const m = openModal('<h2>补粘贴原始链接' + (l ? '：' + esc(displayNameOf(l)) : '') + '</h2>' +
    '<p class="muted">把落地机上生成的节点链接粘贴进来，面板会算出中转 + 直连链接，卡片上直接显示，历史记录里也会记一笔。原始链接只存在面板自己的状态文件里，不会进日志与审计。</p>' +
    '<label>原始节点链接 <button type="button" class="info-btn" data-info="h131" aria-label="查看说明">!</button><span class="hint" hidden>vless:// / trojan:// / ss:// / vmess:// / anytls:// 开头</span></label><input id="paste-orig-link" placeholder="vless://…">' +
    '<label>节点名称 <button type="button" class="info-btn" data-info="h132" aria-label="查看说明">!</button><span class="hint" hidden>选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”，空着用原链接备注名</span></label><input id="paste-link-name" placeholder="如 香港-01" maxlength="64">' +
    '<div class="error-box hidden" id="paste-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="paste-ok" type="button">生成中转链接</button><button class="btn secondary" id="paste-cancel" type="button">取消</button></div>');
  const showPasteErr = (msg) => { const eb = $('#paste-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#paste-cancel', 'click', closeModal);
  onIn(m, '#paste-ok', 'click', async () => {
    const origLink = $('#paste-orig-link', m).value.trim();
    const linkName = $('#paste-link-name', m).value.trim();
    if (!origLink || !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(origLink)) { showPasteErr('请粘贴正确的节点链接（vless:// 等开头）'); return; }
    if (linkName && linkName.length > 64) { showPasteErr('节点名称不能超过 64 字'); return; }
    try {
      const r = await apiPost('/api/v1/landings/' + index + '/orig-link', { orig_link: origLink, link_name: linkName || undefined });
      openModal('<h2>✅ 中转链接已生成</h2>' + linksHtml(r.links, r.qr) +
        '<div class="btn-row"><button class="btn" id="paste-done" type="button">完成</button></div>');
      on('#paste-done', 'click', () => { closeModal(); refreshCurrentPage(); });
    } catch (e) { showPasteErr('生成失败：' + e.message); }
  });
}

async function addTraffic(index) {
  const m = openModal('<h2>续量</h2><p>给流量上限增加额度。续完仍有余额且之前因流量停用的，会自动恢复转发。</p>' +
    '<label>增加多少 GB</label><input id="addtraffic-gb" type="number" min="1" step="1" value="50">' +
    '<div class="error-box hidden" id="at-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="at-ok" type="button">确认续量</button><button class="btn secondary" id="at-cancel" type="button">取消</button></div>');
  const showErr = (msg) => { const eb = $('#at-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#at-cancel', 'click', closeModal);
  onIn(m, '#at-ok', 'click', async () => {
    const gb = Number($('#addtraffic-gb', m).value);
    if (!gb || gb < 1) { showErr('请填大于 0 的 GB 数'); return; }
    try { await apiPost('/api/v1/landings/' + index + '/add-traffic', { bytes: Math.round(gb * 1073741824) }); closeModal(); toast('续量成功，已增加 ' + gb + ' GB', 'ok'); refreshCurrentPage(); }
    catch (e) { showErr('续量失败：' + e.message); }
  });
}
async function trafficSettings(index) {
  const l = landingsCache.find((x) => x.index === index);
  const t = (l && l.traffic) || {};
  const m = openModal('<h2>流量限制</h2>' +
    '<label>流量上限（GB，0 = 不限）</label><input id="ts-gb" type="number" min="0" step="1" value="' + Math.round((t.limit_bytes || 0) / 1073741824) + '">' +
    '<label>算法</label><select id="ts-mode"><option value="total"' + (t.limit_mode !== 'monthly' ? ' selected' : '') + '>总量</option><option value="monthly"' + (t.limit_mode === 'monthly' ? ' selected' : '') + '>按月</option></select>' +
    '<label>限速（Mbps，0 = 不限速）</label><input id="ts-speed" type="number" min="0" step="1" value="' + (l ? (l.speed_limit_mbps || 0) : 0) + '">' +
    '<div class="error-box hidden" id="ts-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="ts-ok" type="button">保存</button><button class="btn secondary" id="ts-cancel" type="button">取消</button></div>');
  const showErr = (msg) => { const eb = $('#ts-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#ts-cancel', 'click', closeModal);
  onIn(m, '#ts-ok', 'click', async () => {
    const gb = Number($('#ts-gb', m).value) || 0;
    if (gb < 0) { showErr('流量上限不能为负'); return; }
    try {
      await apiPost('/api/v1/landings/' + index + '/traffic', {
        limit_bytes: Math.round(gb * 1073741824),
        limit_mode: gb > 0 ? $('#ts-mode', m).value : 'total',
        speed_limit_mbps: Number($('#ts-speed', m).value) || 0,
      });
      closeModal();
      toast('流量限制已保存', 'ok'); refreshCurrentPage();
    } catch (e) { showErr('保存失败：' + e.message); }
  });
}
async function deleteSubnode(index, domain) {
  const ok = await confirmModal('删除子节点', '<p>确定删除子节点 <b>' + esc(domain) + '</b> 吗？</p><p>只删面板里的登记，不影响该落地的转发和其他节点。落地机上的对应节点请另外到落地机上删除。</p>', '删除该节点', true);
  if (!ok) return;
  try {
    await api('/api/v1/landings/' + index + '/subnodes/' + encodeURIComponent(domain), { method: 'DELETE' });
    toast('子节点已删除', 'ok'); refreshCurrentPage();
  } catch (e) { toast('删除失败：' + e.message + '（若接口未提供，请到落地机手动处理）', 'err'); }
}

/* ---------- 给落地加节点：两步向导 ---------- */
async function addNodeWizard(index) {
  const l = landingsCache.find((x) => x.index === index);
  const m = openModal('<h2>给落地加节点（第 1 步，共 2 步）</h2>' +
    '<p>面板在中转机上，够不着落地机，所以分两步走：先填新子域名，拿到落地机命令；到落地机跑完命令，再把新链接粘贴回来登记。</p>' +
    '<p class="small">落地：' + esc(l ? displayNameOf(l) : index) + '</p>' +
    '<label>新子域名 <button type="button" class="info-btn" data-info="h133" aria-label="查看说明">!</button><span class="hint" hidden>如 node2.example.com</span></label><input id="wizard-sub" placeholder="node2.example.com">' +
    '<div class="btn-row"><button class="btn" id="wz-next" type="button">生成落地机命令</button><button class="btn secondary" id="wz-cancel" type="button">取消</button></div>');
  onIn(m, '#wz-cancel', 'click', closeModal);
  onIn(m, '#wz-next', 'click', async () => {
    const sub = $('#wizard-sub', m).value.trim();
    if (!sub || !/^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/.test(sub)) { toast('请填写正确的子域名，如 node2.example.com', 'err'); return; }
    try {
      const r = await apiPost('/api/v1/landings/' + index + '/add-node', { subdomain: sub });
      const cmd = (r.wizard && r.wizard.landing_cmd) || r.landing_cmd || '';
      const m2 = openModal('<h2>给落地加节点（第 2 步，共 2 步）</h2>' +
        '<p>到落地机上执行下面这条命令，跑完会生成新节点链接：</p>' +
        (cmd ? '<pre class="cmd">' + esc(cmd) + '</pre><div class="btn-row"><button class="btn secondary sm" type="button" data-copy="' + esc(cmd) + '">复制命令</button></div>' : '<p class="muted">后端未返回命令，请联系管理员确认命令模板。</p>') +
        '<label>粘贴新节点链接 <button type="button" class="info-btn" data-info="h134" aria-label="查看说明">!</button><span class="hint" hidden>落地机跑完命令后生成的那条链接</span></label><input id="wz-link" placeholder="vless://…@' + esc(sub) + ':443?…">' +
        '<div class="btn-row"><button class="btn" id="wz-done" type="button">登记并生成 twin</button><button class="btn secondary" id="wz-back" type="button">上一步</button></div>');
      onIn(m2, '#wz-back', 'click', () => addNodeWizard(index));
      onIn(m2, '#wz-done', 'click', async () => {
        const link = $('#wz-link', m2).value.trim();
        if (!link || !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(link)) { toast('请粘贴正确的节点链接（vless:// 等开头）', 'err'); return; }
        try {
          const r2 = await apiPost('/api/v1/landings/' + index + '/add-node', { subdomain: sub, new_link: link });
          closeModal();
          openModal('<h2>✅ 子节点已登记</h2>' + linksHtml(r2.links, r2.qr) +
            '<div class="btn-row"><button class="btn" id="wz-close" type="button">完成</button></div>');
          on('#wz-close', 'click', () => { closeModal(); refreshCurrentPage(); });
        } catch (e) { toast('登记失败：' + e.message, 'err'); }
      });
    } catch (e) { toast('生成命令失败：' + e.message, 'err'); }
  });
}

// 节点链接页选项卡（v1.4.35，P1-13）：历史记录／生成 twin 两个选项卡，复用
// 服务与日志页选项卡模式（原生 button＋aria-selected＋方向键，localStorage 记住上次）。
const LINKS_TABS = ['history', 'twin'];
const LINKS_TAB_KEY = 'zhexuexi-panel-links-tab';
function linksTabValid(id) { return LINKS_TABS.indexOf(id) >= 0; }
function showLinksTab(id) {
  if (!linksTabValid(id)) id = 'history';
  LINKS_TABS.forEach((t) => {
    const btn = document.getElementById('links-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('links-panel-' + t), t === id);
  });
  try { localStorage.setItem(LINKS_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回历史记录 */ }
}
function initLinksTabs() {
  let saved = null;
  try { saved = localStorage.getItem(LINKS_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showLinksTab(linksTabValid(saved) ? saved : 'history');
  if (initLinksTabs.bound) return;
  initLinksTabs.bound = true;
  LINKS_TABS.forEach((t) => {
    on('#links-tab-' + t, 'click', () => showLinksTab(t));
  });
  const bar = document.querySelector('.links-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.linksTab : null;
    if (!cur || !linksTabValid(cur)) return;
    let idx = LINKS_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % LINKS_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + LINKS_TABS.length) % LINKS_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = LINKS_TABS.length - 1;
    else return;
    e.preventDefault();
    showLinksTab(LINKS_TABS[idx]);
    const btn = document.getElementById('links-tab-' + LINKS_TABS[idx]);
    if (btn) btn.focus();
  });
}
/* ---------- 订阅工作区子选项卡（v1.4.39） ---------- */
// 命名注意：旧设置页订阅二级选项卡的 id 与函数名被 Go 测试断言已删，
// 这里改用 subws-* 前缀，不撞旧名（旧名见 panel_1436_batch6_test.go 的 gone 清单）。
const SUBWS_TABS = ['plans', 'groups', 'users', 'settings'];
const SUBWS_TAB_KEY = 'zhexuexi-panel-subscription-tab';
function subwsTabValid(id) { return SUBWS_TABS.indexOf(id) >= 0; }
function showSubwsTab(id) {
  if (!subwsTabValid(id)) id = 'plans';
  SUBWS_TABS.forEach((t) => {
    const btn = document.getElementById('subws-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('subws-panel-' + t), t === id);
  });
  try { localStorage.setItem(SUBWS_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回档位 */ }
}
function initSubwsTabs() {
  let saved = null;
  try { saved = localStorage.getItem(SUBWS_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showSubwsTab(subwsTabValid(saved) ? saved : 'plans');
  if (initSubwsTabs.bound) return;
  initSubwsTabs.bound = true;
  SUBWS_TABS.forEach((t) => {
    on('#subws-tab-' + t, 'click', () => showSubwsTab(t));
  });
  const bar = document.querySelector('.sub-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.subwsTab : null;
    if (!cur || !subwsTabValid(cur)) return;
    let idx = SUBWS_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % SUBWS_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + SUBWS_TABS.length) % SUBWS_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = SUBWS_TABS.length - 1;
    else return;
    e.preventDefault();
    showSubwsTab(SUBWS_TABS[idx]);
    const btn = document.getElementById('subws-tab-' + SUBWS_TABS[idx]);
    if (btn) btn.focus();
  });
}
/* ---------- 教程页子选项卡（v1.4.49） ---------- */
// 与 1.4.39 的订阅工作区子选项卡同一套做法：按钮＋面板一一对应，
// 上次点的记 localStorage。管理面板模式下只显示相关主题：部署与
// 落地两个选项卡隐藏（data-manager="0"），停在被隐藏的选项卡上时回
// 快速上手；键盘方向键只在可见的选项卡之间移动。
const TUT_TABS = ['start', 'deploy', 'landing', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];
const TUT_MANAGER_TABS = ['start', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];
const TUT_TAB_KEY = 'zhexuexi-panel-tutorial-tab';
function tutTabValid(id) { return TUT_TABS.indexOf(id) >= 0; }
function tutTabVisible(id) { return !managerOnly || TUT_MANAGER_TABS.indexOf(id) >= 0; }
function tutVisibleTabs() { return TUT_TABS.filter((t) => tutTabVisible(t)); }
function showTutorialTab(id) {
  if (!tutTabValid(id) || !tutTabVisible(id)) id = 'start';
  TUT_TABS.forEach((t) => {
    const btn = document.getElementById('tut-tab-' + t);
    if (btn) {
      btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
      setVisible(btn, tutTabVisible(t));
    }
    setVisible(document.getElementById('tut-panel-' + t), t === id);
  });
  try { localStorage.setItem(TUT_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回快速上手 */ }
}
function loadTutorialPage() {
  let saved = null;
  try { saved = localStorage.getItem(TUT_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showTutorialTab(tutTabValid(saved) ? saved : 'start');
  return Promise.resolve();
}
function initTutorialTabs() {
  let saved = null;
  try { saved = localStorage.getItem(TUT_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showTutorialTab(tutTabValid(saved) ? saved : 'start');
  if (initTutorialTabs.bound) return;
  initTutorialTabs.bound = true;
  TUT_TABS.forEach((t) => {
    on('#tut-tab-' + t, 'click', () => showTutorialTab(t));
  });
  const bar = document.querySelector('#page-tutorial .sub-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.tutTab : null;
    if (!cur || !tutTabValid(cur)) return;
    const vis = tutVisibleTabs();
    let idx = vis.indexOf(cur);
    if (idx < 0) return;
    if (e.key === 'ArrowRight') idx = (idx + 1) % vis.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + vis.length) % vis.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = vis.length - 1;
    else return;
    e.preventDefault();
    showTutorialTab(vis[idx]);
    const btn = document.getElementById('tut-tab-' + vis[idx]);
    if (btn) btn.focus();
  });
}
/* ---------- 节点页子选项卡（v1.4.39；v1.4.59 加“节点统计”） ---------- */
const NODES_TABS = ['backend', 'relay', 'certs', 'stats'];
const NODES_TAB_KEY = 'zhexuexi-panel-nodes-tab';
let nodesTabCurrent = 'backend'; // 当前切在哪个子选项卡上（节点列表刷新时统计页要不要跟着刷新就读它）
function nodesTabValid(id) { return NODES_TABS.indexOf(id) >= 0; }
function showNodesTab(id) {
  if (!nodesTabValid(id)) id = 'backend';
  nodesTabCurrent = id;
  NODES_TABS.forEach((t) => {
    const btn = document.getElementById('nodes-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('nodes-panel-' + t), t === id);
  });
  try { localStorage.setItem(NODES_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回后端节点 */ }
  // v1.4.59：切到节点统计时现拉一次入站（不新加接口、不轮询）；切样式
  // 不重拉，只重渲染。
  if (id === 'stats') loadNodeStats();
}
function initNodesTabs() {
  let saved = null;
  try { saved = localStorage.getItem(NODES_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showNodesTab(nodesTabValid(saved) ? saved : 'backend');
  if (initNodesTabs.bound) return;
  initNodesTabs.bound = true;
  NODES_TABS.forEach((t) => {
    on('#nodes-tab-' + t, 'click', () => showNodesTab(t));
  });
  const bar = document.querySelector('.nodes-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.nodesTab : null;
    if (!cur || !nodesTabValid(cur)) return;
    let idx = NODES_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % NODES_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + NODES_TABS.length) % NODES_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = NODES_TABS.length - 1;
    else return;
    e.preventDefault();
    showNodesTab(NODES_TABS[idx]);
    const btn = document.getElementById('nodes-tab-' + NODES_TABS[idx]);
    if (btn) btn.focus();
  });
  // 节点统计搜索（v1.4.76）：搜索框在静态 toolbar 里（只绑一次，见
  // wireListSearch 的 dataset.wired 防重绑）；输入即过滤并回第 1 页，
  // 只重渲染统计卡片、不重拉数据，搜索框焦点不丢。
  wireListSearch('#node-stats-search', (q) => { nodeStatsSearch = q; nodeStatsPage = 1; nodeStatsDetailPage = 1; renderNodeStats(); });
}
/* ---------- 节点页“节点统计”子选项卡（v1.4.59） ---------- */
// 三层：总数（后端节点 N 个、入站 M 个）→ 每个节点（入站数、按协议分解）
// → 每个入站明细（名称／协议／端口／启用状态）。数据只读已有加载链：
// 节点列表（loadNodes 的 nodesCache）＋每台节点的入站（已有的
// GET /api/v1/nodes/{id}/inbounds，入站模板弹窗同一条）；不新加接口、
// 不新加轮询——点开这个选项卡时现拉一次，切样式不重拉。样式与集中管理
// 那处同一套（A 卡片／B 表格／C 图表，右上角切换，默认卡片，选择各记
// 各的 localStorage 键）；标签口径分清：这里数的是后端节点，集中管理
// 那处只数中转／落地节点。
let nodeStatsData = null; // {nodes:[{id,name,address,inbounds:[]}]}，null＝还没拉到
// 节点统计搜索与分页状态（v1.4.76）：搜索框在静态 toolbar 里（index.html，
// 不随卡片重渲染，焦点不丢）；节点层与明细表层各一套页码；切换样式
// 重渲染时页码保留，切回选项卡重拉（loadNodeStats）时页码回 1。
let nodeStatsSearch = '';
let nodeStatsPage = 1;
let nodeStatsDetailPage = 1;
function nodeStatsProtoGroup(inb) {
  switch (inb.protocol) {
    case 'vless': return 'VLESS';
    case 'hysteria2': return 'HY2';
    case 'tuic': return 'TUIC';
    case 'trojan': return 'Trojan';
    case 'shadowsocks': return 'SS';
    case 'anytls': return 'AnyTLS';
    case 'socks': return 'SOCKS5';
    default: return inb.protocol || '其它';
  }
}
const NODE_STATS_PROTO_ORDER = ['VLESS', 'HY2', 'TUIC', 'Trojan', 'SS', 'AnyTLS', 'SOCKS5'];
const NODE_STATS_PROTO_COLORS = ['#2563EB', '#16A34A', '#D97706', '#7C3AED', '#DB2777', '#0891B2', '#65A30D', '#DC2626'];
function nodeStatsGroupColor(g, groupNames) {
  const i = groupNames.indexOf(g);
  return NODE_STATS_PROTO_COLORS[(i < 0 ? 0 : i) % NODE_STATS_PROTO_COLORS.length];
}
// 汇总：总数、各协议计数（按固定顺序排、其余协议按名字排在后面）、
// 每节点明细、全部入站明细行（按节点顺序、节点内按接口返回顺序）。
function nodeStatsSummarize(nodes) {
  const groups = {};
  const perNode = [];
  const detail = [];
  let totalInbounds = 0, enabledInbounds = 0;
  (nodes || []).forEach((n) => {
    const inbs = n.inbounds || [];
    const byGroup = {};
    let enabled = 0;
    const shortList = [];
    inbs.forEach((inb) => {
      const g = nodeStatsProtoGroup(inb);
      groups[g] = (groups[g] || 0) + 1;
      byGroup[g] = (byGroup[g] || 0) + 1;
      if (inb.enabled) enabled++;
      shortList.push(g + ' ' + (inb.port == null ? '—' : inb.port));
      detail.push({ node: n.name || '', tag: inb.inbound_tag || '', proto: ibProtocolLabel(inb), port: inb.port, enabled: !!inb.enabled });
    });
    totalInbounds += inbs.length;
    enabledInbounds += enabled;
    perNode.push({ id: n.id, name: n.name || '', address: n.address || '', total: inbs.length, enabled, byGroup, short: shortList.join(' · ') });
  });
  const groupNames = Object.keys(groups).sort((a, b) => {
    const ia = NODE_STATS_PROTO_ORDER.indexOf(a), ib = NODE_STATS_PROTO_ORDER.indexOf(b);
    if (ia >= 0 && ib >= 0) return ia - ib;
    if (ia >= 0) return -1;
    if (ib >= 0) return 1;
    return a.localeCompare(b);
  });
  return { nodes: nodes || [], nodeCount: (nodes || []).length, totalInbounds, enabledInbounds, groups, groupNames, perNode, detail };
}
function nodeStatsGroupBreak(byGroup, groupNames) {
  return groupNames.filter((g) => byGroup[g]).map((g) => '<i class="stats-dot" style="background:' + nodeStatsGroupColor(g, groupNames) + '"></i>' + esc(g) + ' ' + byGroup[g]).join('');
}
function nodeStatsTilesHtml(s) {
  const names = s.perNode.map((n) => n.name).join(' · ') || '—';
  const totalTiles = '<div class="stats-tile"><div class="t-label">后端节点</div><div class="t-num hot">' + s.nodeCount + '<small>个</small></div><div class="t-break">' + esc(names) + '</div></div>' +
    '<div class="stats-tile"><div class="t-label">入站总数</div><div class="t-num">' + s.totalInbounds + '<small>个</small></div><div class="t-break">' + (nodeStatsGroupBreak(s.groups, s.groupNames) || '暂无入站') + '</div></div>' +
    '<div class="stats-tile"><div class="t-label">启用入站</div><div class="t-num">' + s.enabledInbounds + '<small>个</small></div><div class="t-break">停用 ' + (s.totalInbounds - s.enabledInbounds) + ' 个</div></div>' +
    '<div class="stats-tile"><div class="t-label">协议种数</div><div class="t-num">' + s.groupNames.length + '<small>种</small></div><div class="t-break">' + esc(s.groupNames.join(' · ') || '—') + '</div></div>';
  const nodeTiles = s.perNode.map((n) => '<div class="stats-tile"><div class="t-label">' + esc(n.name) + '</div>' +
    '<div class="t-num">' + n.total + '<small>个入站</small></div>' +
    '<div class="t-break">' + (esc(n.short) || '暂无入站') + '</div></div>').join('');
  return '<div class="stats-tiles">' + totalTiles + '</div>' +
    (nodeTiles ? '<div style="height:12px"></div><div class="stats-tiles">' + nodeTiles + '</div>' : '');
}
function nodeStatsTableHtml(s) {
  const head = '<tr><th>节点</th><th>入站</th>' + s.groupNames.map((g) => '<th>' + esc(g) + '</th>').join('') + '<th>启用</th></tr>';
  const rowHtml = (name, total, byGroup, enabled, isTotal) => '<tr' + (isTotal ? ' class="total"' : '') + '><td><span class="panel-name">' + esc(name) + '</span></td>' +
    '<td>' + total + '</td>' + s.groupNames.map((g) => '<td>' + (byGroup[g] || 0) + '</td>').join('') + '<td>' + enabled + '</td></tr>';
  // v1.4.71：stats-table 外包一层 .stats-table-wrap——手机上表走卡片内横滑、
  // 不再硬挤断字；这层 div 在桌面上无任何样式、零变化（CSS 只在 ≤640px 写）。
  return '<div class="stats-table-wrap"><table class="stats-table">' + head +
    rowHtml('全部', s.totalInbounds, s.groups, s.enabledInbounds, true) +
    s.perNode.map((n) => rowHtml(n.name, n.total, n.byGroup, n.enabled, false)).join('') + '</table></div>';
}
function nodeStatsChartHtml(s) {
  const donut = statsDonutHtml(s.groupNames.map((g) => ({ label: g, value: s.groups[g], color: nodeStatsGroupColor(g, s.groupNames) })), s.totalInbounds, '入站总数');
  const max = Math.max.apply(null, s.perNode.map((n) => n.total).concat([0]));
  const list = s.perNode.map((n) => {
    const pct = max ? Math.round(100 * n.total / max) : 0;
    return '<div class="stats-row"><div class="r-name" title="' + esc(n.name) + '">' + esc(n.name) + '</div>' +
      '<div class="r-bar"><i style="width:' + pct + '%"></i></div>' +
      '<div class="r-num">' + n.total + ' <span>个入站</span></div></div>';
  }).join('');
  return '<div class="stats-dash">' + donut + '<div class="stats-rows">' + (list || '<p class="muted small">还没有后端节点。</p>') + '</div></div>';
}
// 入站明细表：三种样式下面都放同一张（总数／每节点两层只有汇总，
// 每条入站的名称／协议／端口／启用状态只在这里看全）。
function nodeStatsDetailTableHtml(s) {
  if (!s.detail.length) return '<p class="muted small" style="margin:16px 2px 0">还没有入站。</p>';
  // v1.4.71：同上，入站明细表也包一层 .stats-table-wrap（手机横滑、桌面无变化）。
  return '<div class="stats-detail-title">入站明细</div><div class="stats-table-wrap"><table class="stats-table">' +
    '<tr><th>节点</th><th>入站</th><th>协议</th><th>端口</th><th>状态</th></tr>' +
    s.detail.map((d) => '<tr><td>' + esc(d.node) + '</td><td>' + esc(d.tag) + '</td><td>' + esc(d.proto) + '</td><td>' + esc(d.port == null ? '—' : String(d.port)) + '</td><td>' + (d.enabled ? '启用' : '停用') + '</td></tr>').join('') + '</table></div>';
}
function renderNodeStats() {
  const box = $('#nodes-stats-body');
  if (!box) return;
  const s = nodeStatsData;
  if (!s || !s.nodes.length) {
    box.innerHTML = '<div class="card"><div class="empty">还没有后端节点。上面填名字与地址，生成入网令牌后去新落地机上跑安装命令。</div></div>';
    return;
  }
  // 搜索（v1.4.76）：按节点名／地址／入站 tag／协议／端口过滤；搜到的
  // 节点整组保留（含它全部入站），明细表只留匹配的行。汇总 tile 与
  // donut 按过滤后的结果算（不是全量）。
  const q = (nodeStatsSearch || '').trim().toLowerCase();
  let nodes = s.nodes;
  if (q) {
    nodes = s.nodes.filter((n) => {
      if ((n.name || '').toLowerCase().includes(q) || (n.address || '').toLowerCase().includes(q)) return true;
      return (n.inbounds || []).some((ib) => (ib.inbound_tag || '').toLowerCase().includes(q) ||
        (ibProtocolLabel(ib) || '').toLowerCase().includes(q) || String(ib.port == null ? '' : ib.port).includes(q));
    });
  }
  const sum = nodeStatsSummarize(nodes);
  if (!sum.nodeCount) {
    box.innerHTML = '<div class="card"><div class="empty">没有匹配的节点或入站，换个关键词试试。</div></div>';
    return;
  }
  // 节点层分页（v1.4.76）：三视图共用；汇总 tile 与 donut 不分页
  // （只切每节点那一层：卡片视图的节点卡片、表格视图的节点行、
  // 图表视图的节点条）。每页条数走全站共用的 storedPageSize（默认 20）。
  const pgNodes = paginate(sum.perNode, nodeStatsPage);
  const pageSum = Object.assign({}, sum, { perNode: pgNodes.slice });
  const view = loadStatsView(NODES_STATS_VIEW_KEY);
  const body = view === 'table' ? nodeStatsTableHtml(pageSum) : view === 'chart' ? nodeStatsChartHtml(pageSum) : nodeStatsTilesHtml(pageSum);
  // 入站明细表分页（v1.4.76）：与节点层各一套页码（命名空间不同）。
  const pgDetail = paginate(sum.detail, nodeStatsDetailPage);
  const detailSum = Object.assign({}, sum, { detail: pgDetail.slice });
  box.innerHTML = '<div class="card" style="margin-bottom:12px"><div class="stats-head"><div><h3>节点统计</h3>' +
    '<p class="muted small" style="margin:2px 0 0">后端节点与入站 · 只计数，不标在线／离线</p></div>' +
    statsSwitcherHtml(NODES_STATS_VIEW_KEY, view) + '</div>' + body +
    pagerHtml(sum.perNode.length, pgNodes.cur, pgNodes.totalPages, 'nodestats') +
    nodeStatsDetailTableHtml(detailSum) +
    pagerHtml(sum.detail.length, pgDetail.cur, pgDetail.totalPages, 'nodestatsdetail') +
    '<p class="small muted" style="margin:12px 0 0">数字跟着节点与入站走，增删改后切回这个选项卡就刷新。</p></div>';
  wireStatsSwitcher(box, () => renderNodeStats());
  wirePager(box, 'nodestats', pgNodes.cur, pgNodes.totalPages, (p) => { nodeStatsPage = p; renderNodeStats(); });
  wirePager(box, 'nodestatsdetail', pgDetail.cur, pgDetail.totalPages, (p) => { nodeStatsDetailPage = p; renderNodeStats(); });
}
async function loadNodeStats() {
  const box = $('#nodes-stats-body');
  if (!box) return;
  // v1.4.76：重拉时页码回 1（数据变了，旧页码可能越界；paginate 会钳制，
  // 但搜索后切回也应从头看）。
  nodeStatsPage = 1; nodeStatsDetailPage = 1;
  if (!nodesCache.length) {
    nodeStatsData = { nodes: [] };
    renderNodeStats();
    return;
  }
  nodeStatsData = null;
  box.innerHTML = '<p class="muted">加载中…</p>';
  const nodes = [];
  for (const n of nodesCache) {
    let inbs = [];
    try {
      const r = await api('/api/v1/nodes/' + encodeURIComponent(n.id) + '/inbounds');
      inbs = r.inbounds || [];
    } catch (e) { inbs = []; }
    nodes.push({ id: n.id, name: n.name, address: n.address, inbounds: inbs });
  }
  nodeStatsData = { nodes };
  renderNodeStats();
}
/* ---------- 落地证书页子选项卡（v1.4.39） ---------- */
const CERTS_TABS = ['list', 'guide'];
const CERTS_TAB_KEY = 'zhexuexi-panel-certs-tab';
function certsTabValid(id) { return CERTS_TABS.indexOf(id) >= 0; }
function showCertsTab(id) {
  if (!certsTabValid(id)) id = 'list';
  CERTS_TABS.forEach((t) => {
    const btn = document.getElementById('certs-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('certs-panel-' + t), t === id);
  });
  try { localStorage.setItem(CERTS_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回证书列表 */ }
}
function initCertsTabs() {
  let saved = null;
  try { saved = localStorage.getItem(CERTS_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showCertsTab(certsTabValid(saved) ? saved : 'list');
  if (initCertsTabs.bound) return;
  initCertsTabs.bound = true;
  CERTS_TABS.forEach((t) => {
    on('#certs-tab-' + t, 'click', () => showCertsTab(t));
  });
  const bar = document.querySelector('.certs-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.certsTab : null;
    if (!cur || !certsTabValid(cur)) return;
    let idx = CERTS_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % CERTS_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + CERTS_TABS.length) % CERTS_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = CERTS_TABS.length - 1;
    else return;
    e.preventDefault();
    showCertsTab(CERTS_TABS[idx]);
    const btn = document.getElementById('certs-tab-' + CERTS_TABS[idx]);
    if (btn) btn.focus();
  });
}
/* ---------- 落地管理页子选项卡（v1.4.39） ---------- */
const MANAGE_TABS = ['list', 'recycle'];
const MANAGE_TAB_KEY = 'zhexuexi-panel-manage-tab';
function manageTabValid(id) { return MANAGE_TABS.indexOf(id) >= 0; }
function showManageTab(id) {
  if (!manageTabValid(id)) id = 'list';
  MANAGE_TABS.forEach((t) => {
    const btn = document.getElementById('manage-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('manage-panel-' + t), t === id);
  });
  try { localStorage.setItem(MANAGE_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回落地列表 */ }
}
function initManageTabs() {
  let saved = null;
  try { saved = localStorage.getItem(MANAGE_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showManageTab(manageTabValid(saved) ? saved : 'list');
  if (initManageTabs.bound) return;
  initManageTabs.bound = true;
  MANAGE_TABS.forEach((t) => {
    on('#manage-tab-' + t, 'click', () => showManageTab(t));
  });
  const bar = document.querySelector('.manage-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.manageTab : null;
    if (!cur || !manageTabValid(cur)) return;
    let idx = MANAGE_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % MANAGE_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + MANAGE_TABS.length) % MANAGE_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = MANAGE_TABS.length - 1;
    else return;
    e.preventDefault();
    showManageTab(MANAGE_TABS[idx]);
    const btn = document.getElementById('manage-tab-' + MANAGE_TABS[idx]);
    if (btn) btn.focus();
  });
}
/* ---------- 流量页时间范围选项卡（v1.4.39） ---------- */
// 与上面四套不同：这里没有面板，选项卡只切时间范围（trafficRange）并重拉数据。
const TRAFFIC_TABS = ['day', 'month', 'total'];
const TRAFFIC_TAB_KEY = 'zhexuexi-panel-traffic-tab';
function trafficTabValid(id) { return TRAFFIC_TABS.indexOf(id) >= 0; }
function showTrafficTab(id, opts) {
  if (!trafficTabValid(id)) id = 'day';
  trafficRange = id;
  TRAFFIC_TABS.forEach((t) => {
    const btn = document.getElementById('traffic-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
  });
  try { localStorage.setItem(TRAFFIC_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回按天 */ }
  if (!opts || opts.load !== false) loadTrafficData();
}
function initTrafficTabs() {
  let saved = null;
  try { saved = localStorage.getItem(TRAFFIC_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  // 启动时只恢复选中态与 trafficRange，不拉数据（数据由 loadTrafficPage 在进页时拉）。
  showTrafficTab(trafficTabValid(saved) ? saved : 'day', { load: false });
  if (initTrafficTabs.bound) return;
  initTrafficTabs.bound = true;
  TRAFFIC_TABS.forEach((t) => {
    on('#traffic-tab-' + t, 'click', () => showTrafficTab(t));
  });
  const bar = document.querySelector('.traffic-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.range : null;
    if (!cur || !trafficTabValid(cur)) return;
    let idx = TRAFFIC_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % TRAFFIC_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + TRAFFIC_TABS.length) % TRAFFIC_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = TRAFFIC_TABS.length - 1;
    else return;
    e.preventDefault();
    showTrafficTab(TRAFFIC_TABS[idx]);
    const btn = document.getElementById('traffic-tab-' + TRAFFIC_TABS[idx]);
    if (btn) btn.focus();
  });
}
/* ---------- 节点链接 ---------- */
let linksPage = 1;
let linksGroupsCache = []; // 本页接口返回的全部历史分组（按文件顺序）
let linksSearch = ''; // v1.4.35（P1-8）：链接历史搜索词
// 勾选的分组：存全局序号（0 起，按文件顺序），翻页也不丢
let linksSelected = new Set();
function groupTagsHtml(g) {
  const labels = (g.links || []).map((lk) => lk.label);
  let h = '';
  if (labels.indexOf('中转') >= 0) h += '<span class="tag relay">中转</span>';
  if (labels.indexOf('任意门') >= 0) h += '<span class="tag relay">任意门</span>';
  if (labels.indexOf('直连') >= 0) h += '<span class="tag direct">直连</span>';
  return h;
}
function renderLinksToolbar() {
  const bar = $('#links-toolbar');
  if (!bar) return;
  const n = linksSelected.size;
  bar.innerHTML = '<div class="links-toolbar">' +
    '<label class="check-inline"><input type="checkbox" id="links-select-all"> 全选（本页）</label>' +
    '<span class="small" id="links-selected-count">' + (n ? '已选 ' + n + ' 组' : '未选中') + '</span>' +
    '<button class="btn secondary sm" type="button" id="links-batch-export" ' + (n ? '' : 'disabled') + '>批量导出</button>' +
    '<button class="btn danger sm" type="button" id="links-batch-delete" ' + (n ? '' : 'disabled') + '>批量删除</button></div>';
  onIn(bar, '#links-select-all', 'change', (e) => {
    const boxes = $$('[data-group-check]', $('#links-history'));
    boxes.forEach((cb) => {
      cb.checked = e.target.checked;
      const ord = Number(cb.dataset.groupCheck);
      if (e.target.checked) linksSelected.add(ord); else linksSelected.delete(ord);
    });
    renderLinksToolbar();
  });
  onIn(bar, '#links-batch-export', 'click', () => {
    const groups = linksGroupsCache.filter((g, i) => linksSelected.has(i));
    const text = linksExportText(groups);
    if (!text) { toast('选中的组里没有链接', 'err'); return; }
    downloadTextFile(linksExportFileName(), text);
  });
  onIn(bar, '#links-batch-delete', 'click', async () => {
    const ords = Array.from(linksSelected).sort((a, b) => a - b);
    const ok = await confirmModal('批量删除历史记录', '<p>确定删除选中的 <b>' + ords.length + ' 组</b>历史记录吗？</p><p>只删历史记录（nodes.txt 里的这几组），不影响落地转发与节点本身。</p>', '删除 ' + ords.length + ' 组', true);
    if (!ok) return;
    try {
      await apiPost('/api/v1/links/delete', { indices: ords });
      linksSelected.clear();
      toast('已删除 ' + ords.length + ' 组历史记录', 'ok');
      loadLinks();
    } catch (e) { toast('删除失败：' + e.message, 'err'); }
  });
}
async function loadLinks(page) {
  if (page) linksPage = page;
  const wrap = $('#links-history');
  wireListSearch('#links-search', (q) => { linksSearch = q; linksPage = 1; loadLinks(); });
  try {
    const r = await api('/api/v1/links');
    const groups = r.groups || [];
    linksGroupsCache = groups;
    if (!groups.length) {
      wrap.innerHTML = '<div class="empty">暂无历史记录（nodes.txt 为空）。</div>';
      const bar = $('#links-toolbar'); if (bar) bar.innerHTML = '';
      return;
    }
    // v1.4.35（P1-8）：历史记录改紧凑行＋搜索（名字／落地／编号）；ord 是在全部
    // groups 里的全局序号，搜索过滤后仍按原序号取组（导出／删除按原序号调接口）。
    const indexed = groups.map((g, i) => ({ g, ord: i })).filter(({ g }) => matchSubText(linksSearch, [g.name, g.landing, String(g.landing_index)]));
    if (!indexed.length) { wrap.innerHTML = '<div class="empty">没有匹配的历史记录，换个关键词试试。</div>'; renderLinksToolbar(); return; }
    const pg = paginate(indexed, linksPage);
    linksPage = pg.cur;
    wrap.innerHTML = pg.slice.map(({ g, ord }) => {
      const checked = linksSelected.has(ord) ? ' checked' : '';
      return '<div class="list-row" data-group-head="' + ord + '">' +
        '<input type="checkbox" data-group-check="' + ord + '"' + checked + ' aria-label="选中该组历史记录">' +
        '<span class="cell cell-name">' + esc(g.name || g.landing || '') + ' <span class="small">#' + esc(g.landing_index) + ' · ' + esc(g.landing || '') + '</span></span>' +
        groupTagsHtml(g) +
        (g.mode === 'door' ? ' <span class="badge blue">任意门模式</span>' : '') +
        '<span class="btn-row"><button class="btn secondary sm" type="button" data-group-export="' + ord + '">导出</button>' +
        '<button class="btn danger sm" type="button" data-group-del="' + ord + '">删除</button>' +
        '<button class="btn secondary sm" type="button" data-group-toggle="' + ord + '">查看</button></span></div>';
    }).join('') + pagerHtml(pg.total, pg.cur, pg.totalPages, 'links');
    renderLinksToolbar();
    // 全选框状态：本页全勾才勾上
    const all = $('#links-select-all');
    if (all) {
      const boxes = $$('[data-group-check]', wrap);
      all.checked = boxes.length > 0 && boxes.every((cb) => cb.checked);
    }
    // 勾选框：只改选中集，不触发折叠
    $$('[data-group-check]', wrap).forEach((cb) => cb.addEventListener('change', () => {
      const ord = Number(cb.dataset.groupCheck);
      if (cb.checked) linksSelected.add(ord); else linksSelected.delete(ord);
      renderLinksToolbar();
      const all2 = $('#links-select-all');
      if (all2) {
        const boxes = $$('[data-group-check]', wrap);
        all2.checked = boxes.length > 0 && boxes.every((b) => b.checked);
      }
    }));
    // 点行（除勾选框与按钮外）弹出该组详情弹窗
    $$('[data-group-head]', wrap).forEach((head) => head.addEventListener('click', (e) => {
      if (e.target.closest('input[type="checkbox"]') || e.target.closest('button')) return;
      showLinksGroupModal(Number(head.dataset.groupHead));
    }));
    $$('[data-group-toggle]', wrap).forEach((b) => b.addEventListener('click', (e) => { e.stopPropagation(); showLinksGroupModal(Number(b.dataset.groupToggle)); }));
    $$('[data-group-export]', wrap).forEach((b) => b.addEventListener('click', (e) => {
      e.stopPropagation();
      const g = linksGroupsCache[Number(b.dataset.groupExport)];
      const text = linksExportText([g]);
      if (!text) { toast('该组没有链接可导出', 'err'); return; }
      downloadTextFile(linksExportFileName(), text);
    }));
    $$('[data-group-del]', wrap).forEach((b) => b.addEventListener('click', async (e) => {
      e.stopPropagation();
      const ord = Number(b.dataset.groupDel);
      const g = linksGroupsCache[ord];
      const ok = await confirmModal('删除历史记录', '<p>确定删除 <b>' + esc(g ? (g.name || g.landing || '') : ord) + '</b> 这一组历史记录吗？</p><p>只删历史记录，不影响落地转发与节点本身。</p>', '删除该组', true);
      if (!ok) return;
      try {
        await apiPost('/api/v1/links/delete', { indices: [ord] });
        linksSelected.delete(ord);
        toast('该组历史记录已删除', 'ok');
        loadLinks();
      } catch (err) { toast('删除失败：' + err.message, 'err'); }
    }));
    if (pg.totalPages > 1 || pg.total > 10) wirePager(wrap, 'links', pg.cur, pg.totalPages, (p) => loadLinks(p));
  } catch (e) {
    wrap.innerHTML = '<div class="card"><div class="error-box">加载失败：' + esc(e.message) + '</div></div>';
  }
}
// 展开/收起一组历史记录（默认折叠）
// 历史记录组详情弹窗（v1.3.21）：以前点行是行内展开，现在统一走弹窗。
function showLinksGroupModal(ord) {
  const g = linksGroupsCache[ord];
  if (!g) return;
  openModal('<h2>' + esc(g.name || g.landing || '') + '</h2>' + linksHtml(g.links, g.qr));
}
// v1.3.16：节点链接生成方式（三选一），上次的选择记在 localStorage，默认全部。
const TWIN_MODE_KEY = 'zhexuexi-panel-twin-mode';
function twinMode() {
  const s = document.querySelector('select[name="twin-mode"]');
  const v = s ? s.value : 'both';
  return (v === 'relay' || v === 'direct' || v === 'both') ? v : 'both';
}
function initTwin() {
  // 恢复上次的生成方式（非法值回落到全部）
  const sel = document.querySelector('select[name="twin-mode"]');
  try {
    const saved = localStorage.getItem(TWIN_MODE_KEY);
    if (sel && (saved === 'relay' || saved === 'direct' || saved === 'both')) sel.value = saved;
  } catch (e) { /* 隐私模式等存不了就每次回默认 */ }
  if (sel) sel.addEventListener('change', () => {
    try { localStorage.setItem(TWIN_MODE_KEY, twinMode()); } catch (e) {}
  });
  on('#twin-form', 'submit', async (e) => {
    e.preventDefault();
    const link = $('#twin-link').value.trim();
    const landingIp = $('#twin-landing').value.trim();
    const sni = $('#twin-sni').value.trim();
    const name = $('#twin-name') ? $('#twin-name').value.trim() : '';
    if (name && name.length > 64) { toast('节点名称不能超过 64 字', 'err'); return; }
    if (!/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(link)) { toast('链接格式不正确，需以 vless://、trojan://、ss://、vmess://、hysteria2://、anytls:// 或 tuic:// 开头', 'err'); return; }
    if (!landingIp) { toast('请填写落地 IP', 'err'); return; }
    try {
      const r = await apiPost('/api/v1/links/twin', { link, landing_ip: landingIp, sni, name: name || undefined, mode: twinMode() });
      const relayLabel = r.relay_label || '中转';
      const links = [];
      if (r.relay_link) links.push({ label: relayLabel, link: r.relay_link });
      if (r.direct_link) links.push({ label: '直连', link: r.direct_link });
      openModal('<h2>生成结果</h2>' +
        (r.manual ? '<div class="warn-box">' + esc(r.manual) + '</div>' : '') +
        (r.persist_error ? '<div class="warn-box">' + esc(r.persist_error) + '</div>' : '') +
        ((r.qr && Object.keys(r.qr).length) ? '' : '<p class="muted">二维码生成失败，仅显示链接。</p>') +
        linksHtml(links, r.qr));
      toast('twin 生成成功', 'ok');
      // v1.4.31（P0-7）：成功后清空链接输入框（落地 IP／SNI／名称留着，
      // 下一条 twin 还能接着用，不用重填）。
      const twinLink = $('#twin-link');
      if (twinLink) twinLink.value = '';
    } catch (err) { toast('生成失败：' + err.message, 'err'); }
  });
}

/* ---------- 证书 ---------- */
let certsPage = 1;
let certsSearch = ''; // v1.4.35（P1-8）：落地证书列表搜索词
async function loadCerts(page) {
  if (page) certsPage = page;
  const wrap = $('#cert-list');
  wireListSearch('#cert-search', (q) => { certsSearch = q; certsPage = 1; loadCerts(); });
  try {
    const r = await api('/api/v1/certs');
    const certs = r.certs || [];
    // 证书到期提醒需要 Telegram：没配时证书页提示去设置里配（v1.3.6）。
    const tgHint = $('#cert-tg-hint');
    if (tgHint) tgHint.innerHTML = r.telegram_configured === false ? '<div class="warn-box">证书到期提醒需要配置 Telegram：到设置页 → Telegram 填好 Bot Token 与 Chat ID，否则证书快到期时只在面板里标红，不会发消息提醒。</div>' : '';
    if (!certs.length) { wrap.innerHTML = '<div class="empty">暂无证书信息。</div>'; }
    else {
      // v1.4.35（P1-8）：落地证书列表改紧凑行＋搜索（域名／落地／续签方式）。
      const filtered = certs.filter((c) => matchSubText(certsSearch, [c.domain, c.landing, c.renew_mode]));
      if (!filtered.length) { wrap.innerHTML = '<div class="empty">没有匹配的证书，换个关键词试试。</div>'; }
      else {
      const pg = paginate(filtered, certsPage);
      certsPage = pg.cur;
      wrap.innerHTML = pg.slice.map((c) => {
        const days = c.days_left;
        // 续签方式本身已含“自动/手动”，后缀只在没写明时补一个“（自动）”；
        // 以前这里无条件补，自动的会叠成“自动（走 80）（自动）”，明文的会错写成“（自动）”。
        const rm = c.renew_mode || '';
        const renewSuffix = c.need_manual ? '（需手动续签，见下方六步引导）' : (rm.indexOf('自动') === 0 || rm.indexOf('无证书') === 0 ? '' : '（自动）');
        // v1.4.35（P2-11）：去掉按 90 天有效期算的进度条（长期证书永远满格），
        // 只留天数徽章（certBadge）。
        return '<div class="list-row"><span class="cell cell-name">' + esc(c.domain || '') + '</span>' +
          '<span class="cell">' + certBadge(days) + '</span>' +
          '<span class="cell"><span class="muted">落地：</span>' + esc(c.landing || '') + '</span>' +
          '<span class="cell"><span class="muted">到期：</span>' + esc(c.expiry || '—') + '</span>' +
          '<span class="cell cell-wrap"><span class="muted">续签：</span>' + esc(rm) + renewSuffix + '</span></div>';
      }).join('') + pagerHtml(pg.total, pg.cur, pg.totalPages, 'certs');
      if (pg.totalPages > 1 || pg.total > 10) wirePager(wrap, 'certs', pg.cur, pg.totalPages, (p) => loadCerts(p));
      }
    }
    // 续签引导的落地选择
    const sel = $('#renew-landing');
    const opts = (landingsCache.length ? landingsCache : certs.map((c) => ({ index: c.landing_index, cert_domain: c.domain, landing: c.landing })));
    sel.innerHTML = opts.map((l) => '<option value="' + l.index + '">' + esc(l.name || l.cert_domain || l.domain || l.landing) + '</option>').join('');
    if (opts.length) loadRenewGuide(Number(sel.value));
    sel.onchange = () => loadRenewGuide(Number(sel.value));
  } catch (e) {
    wrap.innerHTML = '<div class="card"><div class="error-box">加载失败：' + esc(e.message) + '</div></div>';
    $('#renew-steps').innerHTML = '<li>续签引导加载失败：' + esc(e.message) + '</li>';
  }
}
async function loadRenewGuide(landingIndex) {
  const list = $('#renew-steps');
  try {
    const r = await api('/api/v1/certs/renew-guide');
    const steps = r.steps || [];
    if (!steps.length) { list.innerHTML = '<li>暂无续签引导。</li>'; return; }
    const doneKey = 'zhexuexi-panel-renew-' + landingIndex;
    let done = [];
    try { done = JSON.parse(localStorage.getItem(doneKey) || '[]'); } catch (e) { done = []; }
    list.innerHTML = steps.map((s, i) =>
      '<li class="' + (done.indexOf(s.n) >= 0 ? 'done' : '') + '"><button class="step-check" type="button" data-step="' + s.n + '" aria-label="标记第 ' + s.n + ' 步完成">' + (done.indexOf(s.n) >= 0 ? '✓' : '') + '</button>' +
      '<div style="flex:1"><div class="step-title">第 ' + s.n + ' 步：' + esc(s.title || '') + '</div>' +
      '<div class="step-detail">' + esc(s.detail || '') + '</div>' +
      (s.cmd ? '<pre class="cmd">' + esc(s.cmd) + '</pre><div class="btn-row"><button class="btn secondary sm" type="button" data-copy="' + esc(s.cmd) + '">复制命令</button></div>' : '') +
      '</div></li>').join('');
    $$('[data-step]', list).forEach((b) => b.addEventListener('click', async () => {
      const n = Number(b.dataset.step);
      const idx = done.indexOf(n);
      if (idx >= 0) done.splice(idx, 1); else done.push(n);
      localStorage.setItem(doneKey, JSON.stringify(done));
      try { await apiPost('/api/v1/certs/renew-guide/progress', { landing_index: landingIndex, step: Math.max.apply(null, done.concat([0])) }); } catch (e) { /* 进度保存失败不阻塞 */ }
      loadRenewGuide(landingIndex);
    }));
  } catch (e) {
    list.innerHTML = '<li>续签引导加载失败：' + esc(e.message) + '</li>';
  }
}

/* ---------- 服务与日志 ---------- */
async function loadService() {
  try {
    const s = await api('/api/v1/status');
    const r = s.realm || {};
    $('#service-status').innerHTML =
      '<div class="kv"><span>状态</span><b>' + (r.running ? '<span class="dot green"></span>运行中' : '<span class="dot red"></span>未运行') + '</b></div>' +
      '<div class="kv"><span>版本</span><b>' + esc(r.version || '—') + '</b></div>' +
      '<div class="kv"><span>已运行</span><b>' + fmtDur(r.uptime_seconds || 0) + '</b></div>';
  } catch (e) { $('#service-status').innerHTML = '<div class="error-box">状态加载失败：' + esc(e.message) + '</div>'; }
  loadLogs(); loadPortsTable();
  logsTimer = setInterval(() => { if ($('#logs-auto').checked) loadLogs(); }, 10000);
}
async function loadLogs() {
  const box = $('#log-box');
  try {
    const r = await api('/api/v1/logs?lines=200');
    // 后端可能返回空字符串行（如空日志文件切出来的 [""]）：先过滤再渲染，
    // 否则 lines.length=1 会被判为有内容，日志框只剩空白。
    const lines = (r.lines || []).filter((l) => String(l).trim() !== '');
    box.textContent = lines.length ? lines.join('\n') : (r.note || '暂无日志（日志文件不存在或为空）。');
    box.scrollTop = box.scrollHeight;
  } catch (e) { box.textContent = '日志加载失败：' + e.message; }
}
let portsPage = 1;
async function loadPortsTable(page) {
  if (page) portsPage = page;
  const wrap = $('#ports-table');
  try {
    const r = await api('/api/v1/ports');
    const list = r.listening || [];
    if (!list.length) { wrap.innerHTML = '<div class="empty">暂无监听端口。</div>'; return; }
    const pg = paginate(list, portsPage);
    portsPage = pg.cur;
    let html = '<div class="table-wrap"><table><thead><tr><th>协议</th><th>端口</th><th>进程</th></tr></thead><tbody>' +
      pg.slice.map((p) => '<tr><td>' + esc(p.proto) + '</td><td>' + esc(p.port) + '</td><td>' + esc(p.process || '—') + '</td></tr>').join('') + '</tbody></table></div>';
    html += pagerHtml(pg.total, pg.cur, pg.totalPages, 'ports');
    wrap.innerHTML = html;
    if (pg.totalPages > 1 || pg.total > 10) wirePager(wrap, 'ports', pg.cur, pg.totalPages, (p) => loadPortsTable(p));
  } catch (e) { wrap.innerHTML = '<div class="error-box">端口表加载失败：' + esc(e.message) + '</div>'; }
}
function initService() {
  $$('[data-service]').forEach((b) => b.addEventListener('click', async () => {
    const act = b.dataset.service;
    if (act === 'restart') {
      // v1.4.31（P0-8）：重启加二次确认，文案照抄编辑落地的口径（重启 realm、
      // 正在用的节点瞬断几秒、转发配置本身不受影响）。
      const ok = await confirmModal('重启 realm', '<p>确定重启 realm 吗？重启后正在用的节点会瞬断几秒，转发配置本身不受影响。</p>', '重启 realm');
      if (!ok) return;
    }
    if (act === 'stop') {
      const ok = await confirmModal('停止 realm', '<p>停止后所有中转都会断开，节点不可用。确定停止吗？</p>', '停止', true);
      if (!ok) return;
    }
    try {
      await apiPost('/api/v1/service/' + act, {});
      // v1.4.31（P0-8）：toast 改中文动作名，不用英文动作名（以前是“已执行：restart”）。
      toast(act === 'start' ? '已启动 realm' : act === 'restart' ? '已重启 realm' : act === 'stop' ? '已停止 realm' : '操作成功', 'ok'); loadService();
    } catch (e) { toast('操作失败：' + e.message, 'err'); }
  }));
  on('#logs-refresh', 'click', loadLogs);
}

/* ---------- 设置 ---------- */
// 登录安全卡片渲染（v1.3.8，顶层函数：不能写进 initSettings 里，
// 否则 loadSettingsPage 调用时找不到——1.1.8 白页就是这么来的）。
// 密钥与二维码不经设置接口返回：中途刷新页面后扫码区是空的，
// 点“重新生成密钥”拿新的；备用码也只在确认开启那一刻显示。
function renderSecurityCard(sec) {
  sec = sec || {};
  const st = $('#totp-status');
  if (st) {
    st.textContent = sec.totp_enabled
      ? '二次验证已开启（剩余备用码 ' + (sec.backup_codes_remaining || 0) + ' 个）。登录时除了密码，还要输验证器里的 6 位验证码。'
      : (sec.totp_has_secret ? '二次验证还没确认开启：密钥已生成过，刷新后二维码不保留，点“重新生成密钥”拿新的。' : '二次验证未开启：登录只用账号密码。');
    // 服务器当前时间（v1.3.9）：扫码/输验证码前核对手机时间，时钟差是验证码对不上的最常见原因。
    if (sec.server_time) st.textContent += ' 服务器当前时间：' + sec.server_time + '。';
  }
  setVisible($('#totp-setup-area'), false);
  setVisible($('#totp-backup-area'), false);
  setVisible($('#totp-disable-area'), !!sec.totp_enabled);
  const setupBtn = $('#totp-setup-btn');
  if (setupBtn) {
    setupBtn.style.display = sec.totp_enabled ? 'none' : '';
    setupBtn.textContent = sec.totp_has_secret ? '重新生成密钥' : '开启二次验证';
  }
}
// 设置页选项卡（v1.3.12）：一个卡片外壳＋顶部选项卡栏，点哪个只显示哪个的内容，
// 其他面板隐藏；上次点的选项卡记在 localStorage，刷新、重启面板、检查更新回来
// 后仍停在那里。选项卡是原生 button：Tab 能走到，回车/空格切换；方向键在
// 选项卡之间移动并切换，Home/End 跳到两端。
const SETTINGS_TABS = ['basic', 'security', 'audit', 'domain', 'alerts', 'backup', 'system'];
// 管理面板模式下设置页只留与集中管理相关的选项卡（v1.4.36，P1-2／§3.8）：
// “域名与反代”只剩一张指向订阅页的指针卡，订阅页本身就在管理面板导航里，
// 指针没有用，藏掉；其余 6 个选项卡（基础／安全／审计／提醒／备份／系统）
// 都是本面板自己的配置，管理面板也要用，保留。本机专属卡片（任意门地址、
// 延迟探测、中转倍率）仍按卡片隐藏，见 loadSettingsPage。中转倍率那一节在
// 管理面板下不显示输入框，改显示一句说明（v1.4.65，card-relay-multiplier-note）。
const MANAGER_SETTINGS_TABS = ['basic', 'security', 'audit', 'alerts', 'backup', 'system'];
function settingsTabsVisible() { return managerOnly ? MANAGER_SETTINGS_TABS : SETTINGS_TABS; }
// 管理面板模式下设置页选项卡可见性（v1.4.36）：藏掉“域名与反代”按钮；
// 正停在它上面时回基础选项卡。完整模式下恢复按钮显示。
function applyManagerSettingsTabs() {
  const btn = document.getElementById('settings-tab-domain');
  if (btn) btn.style.display = managerOnly ? 'none' : '';
  if (!managerOnly) return;
  const domainPanel = document.getElementById('settings-panel-domain');
  if (domainPanel && !domainPanel.hidden) showSettingsTab('basic');
}
const SETTINGS_TAB_KEY = 'zhexuexi-panel-settings-tab';
function settingsTabValid(id) { return SETTINGS_TABS.indexOf(id) >= 0; }
function showSettingsTab(id) {
  const visible = settingsTabsVisible();
  if (visible.indexOf(id) < 0) id = 'basic';
  SETTINGS_TABS.forEach((t) => {
    const btn = document.getElementById('settings-tab-' + t);
    if (btn) { btn.setAttribute('aria-selected', t === id ? 'true' : 'false'); btn.style.display = visible.indexOf(t) >= 0 ? '' : 'none'; }
    setVisible(document.getElementById('settings-panel-' + t), t === id);
  });
  try { localStorage.setItem(SETTINGS_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回基础 */ }
}
function initSettingsTabs() {
  let saved = null;
  try { saved = localStorage.getItem(SETTINGS_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showSettingsTab(settingsTabValid(saved) ? saved : 'basic');
  // 绑定只做一次：重复调用 initSettingsTabs（例如重跑初始化恢复选项卡）时
  // 不能再叠加监听，否则一次按键会连跳多个选项卡。
  if (initSettingsTabs.bound) return;
  initSettingsTabs.bound = true;
  SETTINGS_TABS.forEach((t) => {
    on('#settings-tab-' + t, 'click', () => showSettingsTab(t));
  });
  const bar = document.querySelector('.settings-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.settingsTab : null;
    if (!cur || !settingsTabValid(cur)) return;
    const tabs = settingsTabsVisible();
    let idx = tabs.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % tabs.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + tabs.length) % tabs.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = tabs.length - 1;
    else return;
    e.preventDefault();
    showSettingsTab(tabs[idx]);
    const btn = document.getElementById('settings-tab-' + tabs[idx]);
    if (btn) btn.focus();
  });
}
// 异地备份卡片内子选项卡（v1.3.13）：口令设置 / R2 / 七牛云，复用设置页选项卡模式
//（原生 button＋aria-selected＋方向键，localStorage 记住上次，键与设置页分开）。
const RB_TABS = ['passphrase', 'r2', 'qiniu', 'update'];
const RB_TAB_KEY = 'zhexuexi-panel-remote-backup-tab';
function rbTabValid(id) { return RB_TABS.indexOf(id) >= 0; }
function showRemoteBackupTab(id) {
  if (!rbTabValid(id)) id = 'passphrase';
  RB_TABS.forEach((t) => {
    const btn = document.getElementById('rb-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('rb-panel-' + t), t === id);
  });
  try { localStorage.setItem(RB_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回口令 */ }
}
function initRemoteBackupTabs() {
  let saved = null;
  try { saved = localStorage.getItem(RB_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showRemoteBackupTab(rbTabValid(saved) ? saved : 'passphrase');
  // 绑定只做一次：重复调用不能再叠加监听，否则一次按键会连跳多个选项卡。
  if (initRemoteBackupTabs.bound) return;
  initRemoteBackupTabs.bound = true;
  RB_TABS.forEach((t) => {
    on('#rb-tab-' + t, 'click', () => showRemoteBackupTab(t));
  });
  const bar = document.querySelector('.rb-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.rbTab : null;
    if (!cur || !rbTabValid(cur)) return;
    let idx = RB_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % RB_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + RB_TABS.length) % RB_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = RB_TABS.length - 1;
    else return;
    e.preventDefault();
    showRemoteBackupTab(RB_TABS[idx]);
    const btn = document.getElementById('rb-tab-' + RB_TABS[idx]);
    if (btn) btn.focus();
  });
}
// 添加落地表单选项卡（v1.3.41）：基本 / 证书 / 流量与限速，复用设置页选项卡模式
//（原生 button＋aria-selected＋方向键，localStorage 记住上次，键与设置页分开）。
// 提交按钮在选项卡之外、一直可见；切选项卡只是显隐，不影响表单取值与提交。
const ADD_TABS = ['basic', 'cert', 'traffic'];
const ADD_TAB_KEY = 'zhexuexi-panel-add-tab';
function addTabValid(id) { return ADD_TABS.indexOf(id) >= 0; }
function showAddTab(id) {
  if (!addTabValid(id)) id = 'basic';
  ADD_TABS.forEach((t) => {
    const btn = document.getElementById('add-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('add-panel-' + t), t === id);
  });
  try { localStorage.setItem(ADD_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回基本 */ }
}
function initAddTabs() {
  let saved = null;
  try { saved = localStorage.getItem(ADD_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showAddTab(addTabValid(saved) ? saved : 'basic');
  if (initAddTabs.bound) return;
  initAddTabs.bound = true;
  ADD_TABS.forEach((t) => {
    on('#add-tab-' + t, 'click', () => showAddTab(t));
  });
  const bar = document.querySelector('.add-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.addTab : null;
    if (!cur || !addTabValid(cur)) return;
    let idx = ADD_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % ADD_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + ADD_TABS.length) % ADD_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = ADD_TABS.length - 1;
    else return;
    e.preventDefault();
    showAddTab(ADD_TABS[idx]);
    const btn = document.getElementById('add-tab-' + ADD_TABS[idx]);
    if (btn) btn.focus();
  });
}
// 服务与日志页选项卡（v1.3.41）：服务 / 实时日志 / 端口占用，复用设置页选项卡模式。
const SERVICE_TABS = ['service', 'logs', 'ports'];
const SERVICE_TAB_KEY = 'zhexuexi-panel-service-tab';
function serviceTabValid(id) { return SERVICE_TABS.indexOf(id) >= 0; }
function showServiceTab(id) {
  if (!serviceTabValid(id)) id = 'service';
  SERVICE_TABS.forEach((t) => {
    const btn = document.getElementById('service-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('service-panel-' + t), t === id);
  });
  try { localStorage.setItem(SERVICE_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回服务 */ }
}
function initServiceTabs() {
  let saved = null;
  try { saved = localStorage.getItem(SERVICE_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showServiceTab(serviceTabValid(saved) ? saved : 'service');
  if (initServiceTabs.bound) return;
  initServiceTabs.bound = true;
  SERVICE_TABS.forEach((t) => {
    on('#service-tab-' + t, 'click', () => showServiceTab(t));
  });
  const bar = document.querySelector('.service-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.serviceTab : null;
    if (!cur || !serviceTabValid(cur)) return;
    let idx = SERVICE_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % SERVICE_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + SERVICE_TABS.length) % SERVICE_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = SERVICE_TABS.length - 1;
    else return;
    e.preventDefault();
    showServiceTab(SERVICE_TABS[idx]);
    const btn = document.getElementById('service-tab-' + SERVICE_TABS[idx]);
    if (btn) btn.focus();
  });
}
// 端口管理页选项卡（v1.3.41）：开放端口 / 已开放的端口，复用设置页选项卡模式。
const FW_TABS = ['open', 'rules'];
const FW_TAB_KEY = 'zhexuexi-panel-firewall-tab';
function fwTabValid(id) { return FW_TABS.indexOf(id) >= 0; }
function showFwTab(id) {
  if (!fwTabValid(id)) id = 'open';
  FW_TABS.forEach((t) => {
    const btn = document.getElementById('fw-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('fw-panel-' + t), t === id);
  });
  try { localStorage.setItem(FW_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回开放端口 */ }
}
function initFirewallTabs() {
  let saved = null;
  try { saved = localStorage.getItem(FW_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showFwTab(fwTabValid(saved) ? saved : 'open');
  if (initFirewallTabs.bound) return;
  initFirewallTabs.bound = true;
  FW_TABS.forEach((t) => {
    on('#fw-tab-' + t, 'click', () => showFwTab(t));
  });
  const bar = document.querySelector('.fw-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.fwTab : null;
    if (!cur || !fwTabValid(cur)) return;
    let idx = FW_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % FW_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + FW_TABS.length) % FW_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = FW_TABS.length - 1;
    else return;
    e.preventDefault();
    showFwTab(FW_TABS[idx]);
    const btn = document.getElementById('fw-tab-' + FW_TABS[idx]);
    if (btn) btn.focus();
  });
}
// 订阅工作区顶级页（v1.4.33）：档位／分组／订阅用户四子选项卡同页（①套餐档位
// ②分组 ③订阅用户）＋订阅设置选项卡；三套列表的渲染函数（loadSubPlans／
// loadSubGroups／loadSubUsers）与弹窗复用，只换了容器位置。管理面板模式
// 下也可见（MANAGER_PAGES 含 subscription）。
async function loadSubscriptionPage() {
  loadSubPlans();
  loadSubGroups();
  loadSubUsers();
  // 订阅设置区（订阅对外域名／路径／网关）的值随设置接口回填：设置页
  // 没打开过时这里先拉一次，免得订阅页上三个框一直是空的。
  try {
    if (!settingsCache) settingsCache = await api('/api/v1/settings');
    fillSubPublicFields((settingsCache || {}).subscription || {});
  } catch (e) { /* 拉不到就留空，保存时仍能写 */ }
}
// 订阅设置区回填（v1.4.33）：订阅对外域名／订阅路径／网关当前值。
// loadSettingsPage 与 loadSubscriptionPage 共用：两页共用同一套输入框
// （只在订阅页有一份，设置页对应位置是指针卡）。
function fillSubPublicFields(sub) {
  sub = sub || {};
  const d = $('#sub-public-domain'); if (d) d.value = sub.public_domain || '';
  const p = $('#sub-path'); if (p) p.value = sub.sub_path || 'sub';
  const ex = $('#sub-path-example'); if (ex) ex.textContent = sub.sub_path || 'sub';
  const gdn = $('#gateway-domain-now'); if (gdn) gdn.textContent = sub.public_domain || '未配置';
  // 最近一次网关检查（v1.4.74）：设置接口下发的最近结果（自动或手动）。
  renderGatewayLastCheck(sub.gateway_last_check);
}

async function loadSettingsPage(opts) {
  try {
    const st = await api('/api/v1/settings');
    settingsCache = st;
    // 面板模式（v1.2.8）：管理面板模式下隐藏本机中转专属设置卡
    //（任意门地址、延迟探测、中转倍率都是本机中转的配置，管理面板本机没有中转）。
    // Cloudflare Token 与机器监控在管理面板下也可见：前者是面板自身 HTTPS
    // 签证书要用的（v1.3.14，管理面板没有它就签不到真证书），后者是面板本机
    // 的磁盘/内存/CPU 监控，后台循环在管理面板下照常跑。
    const modeOn = !!st.manager_only;
    const modeStatus = $('#mode-status');
    if (modeStatus) modeStatus.textContent = modeOn ? '当前：管理面板（只做集中管理，本地页已隐藏）' : '当前：完整面板';
    ['card-door', 'card-latency', 'card-relay-multiplier'].forEach((cid) => {
      const c = document.getElementById(cid);
      if (c) c.classList.toggle('hidden', modeOn);
    });
    // OSS 更新同步（v1.4.73）：只在管理面板上显示（更新通道是全局配置，
    // 由管理面板统一管；中转面板不同步）。
    const uoc = document.getElementById('card-update-oss');
    if (uoc) uoc.classList.toggle('hidden', !modeOn);
    // 中转倍率说明（v1.4.65）：管理面板模式下倍率那一节不显示输入框，改显示
    // 一句说明（倍率由各中转面板自己设，本机没有倍率可设）；完整面板下这句
    // 说明不显示（那里有输入框，说明写在输入框下面的 hint 里）。
    const rmn = document.getElementById('card-relay-multiplier-note');
    if (rmn) rmn.classList.toggle('hidden', !modeOn);
    // 公式句主语（v1.4.65）：卡片开头的公式句在管理模式下“本台中转机”
    // 不准确（本机不是中转机，倍率是流量经过的那台中转面板的），与下面
    // 的倍率说明并排看会打架；两段文案按模式显隐，只换主语、公式与数字
    // 不动（完整面板上“本台中转机”保持原样），与倍率说明块同一做法。
    // v1.4.78：限流公式两段常驻 hidden，文案收进“!”（h182，body/bodyManager 按模式取）。
    // v1.4.36：managerOnly 与设置接口下发的保持同步，并应用管理面板模式
    // 下设置页选项卡可见性（藏“域名与反代”，正停在它上面时回基础）。
    managerOnly = modeOn;
    applyManagerSettingsTabs();
    const toMgr = $('#mode-to-manager'), toFull = $('#mode-to-full');
    if (toMgr) toMgr.disabled = modeOn;
    if (toFull) toFull.disabled = !modeOn;
    $('#panel-port').value = st.port || 11111;
    // 每用户端口段（v1.3.25）：没设过 = 默认 30000–39999。
    const up = st.user_ports || {};
    $('#user-port-start').value = up.start || 30000;
    $('#user-port-end').value = up.end || 39999;
    // 中转倍率（v1.3.43）：没设过 = 1，输入框留空；设过就预填。
    const rm = st.relay_multiplier || 1;
    $('#relay-multiplier').value = rm === 1 ? '' : rm;
    $('#whitelist-input').value = (st.ip_whitelist || []).join('\n');
    $('#https-domain').value = st.https_domain || '';
    $('#https-status').textContent = st.https_enabled ? 'HTTPS 已开启' + (st.https_domain ? '（域名：' + st.https_domain + '）' : '（自签证书）') : '当前为 HTTP，未开启 HTTPS。';
    // DNS 服务商（v1.3.49）：下拉框回填 + 只显示所选服务商的凭证表单 + 已配置状态。
    renderDNSProvider(st);
    // 面板自身证书状态（v1.3.14）：证书信息、无凭证提示、上次失败原因常驻显示。
    const pc = st.panel_cert || {};
    const provider = dnsCurrentProvider(st);
    const certInfo = $('#https-cert-info');
    if (certInfo) {
      if (!st.https_enabled) certInfo.textContent = '';
      else if (!pc.exists) certInfo.textContent = '证书：未生成，重启面板后会自动生成。';
      else if (pc.self_signed) certInfo.textContent = '证书：自签证书（浏览器会报不安全），真证书没签下来。';
      else certInfo.textContent = '证书：真证书，剩余 ' + (pc.days_left ?? '?') + ' 天（到期 ' + (pc.expires || '?') + '）' + (provider === 'manual' ? '，手动模式不自动续签，到期前请手动重新签发。' : '，剩余 ≤30 天自动续签。');
    }
    const tokenHint = $('#https-token-hint');
    if (tokenHint) {
      let hint = '';
      if (st.https_domain && provider === 'manual') {
        hint = '手动模式：点开启后按提示加 TXT 记录再继续验证（不自动续签，到期前手动重新签发）。';
      } else if (st.https_domain && !dnsIsConfigured(st, provider)) {
        hint = provider === 'cloudflare'
          ? '未填 Cloudflare Token，真证书签不下来：在上方选 Cloudflare 并填写 Token，填好后点“重试签发”。'
          : '未填 ' + dnsProviderDisplay(provider) + ' 凭证，真证书签不下来：在上方填写凭证，填好后点“重试签发”。';
      }
      tokenHint.textContent = hint;
      setVisible(tokenHint, !!hint);
    }
    const certErr = $('#https-cert-error');
    const retryRow = $('#https-retry-row');
    const lastErr = pc.last_error || '';
    if (certErr) {
      certErr.textContent = lastErr ? '上次签发/续签失败：' + lastErr : '';
      setVisible(certErr, !!lastErr);
    }
    if (retryRow) setVisible(retryRow, !!(lastErr && st.https_domain));
    // 手动签发进行中的订单（v1.3.49）：回填 TXT 名与值 + 继续/取消按钮。
    renderManualPending(st);
    $('#door-addr').value = st.relay_addr || '';
    $('#door-status').textContent = st.relay_addr ? '当前任意门地址：' + st.relay_addr : '未设置：下次加任意门落地时自动探测中转机公网 IP';
    const tg = st.telegram || {};
    $('#tg-enabled').checked = !!tg.enabled;
    $('#tg-chat').value = tg.chat_id || '';
    const mon = st.monitor || {};
    $('#mon-disk-warn').value = mon.disk_warn || 85;
    $('#mon-disk-crit').value = mon.disk_crit || 95;
    $('#mon-mem-warn').value = mon.mem_warn || 80;
    $('#mon-mem-crit').value = mon.mem_crit || 90;
    $('#mon-cpu-warn').value = mon.cpu_warn || 80;
    $('#mon-cpu-crit').value = mon.cpu_crit || 95;
    $('#mon-interval').value = mon.interval_min || 5;
    const lat = st.latency || {};
    $('#lat-enabled').checked = lat.enabled !== false;
    $('#lat-interval').value = lat.interval_min || 5;
    const ct = st.central_token || {};
    $('#central-token-status').textContent = ct.has_token ? '已生成令牌' + (ct.created_at ? '（生成于 ' + fmtDate(ct.created_at) + '）' : '') + '：主面板登记时用它；轮换后旧令牌立即失效，撤销后任何主面板都连不进来。' : '未生成令牌：没生成就等于没开集中管理，别人连不进来。';
    const sub = st.subscription || {};
    fillSubPublicFields(sub);
    // 订阅文件名称（v1.3.22）：存过就回填；留空就是回落面板名。
    const sfn = $('#sub-file-name');
    if (sfn) sfn.value = sub.file_name || '';
    // 自动定时备份（v1.3.6）：设置接口下发的排程填进表单。
    const bk = st.backup || {};
    const bke = $('#bk-enabled'); if (bke) bke.checked = bk.enabled !== false;
    const bkt = $('#bk-time'); if (bkt) bkt.value = bk.time || '03:00';
    const bkk = $('#bk-keep'); if (bkk) bkk.value = bk.keep || 7;
    // 异地备份（v1.3.11）：设置接口下发的脱敏状态填进表单。
    renderRemoteBackupCard(st.remote_backup || {});
    // OSS 更新同步（v1.4.73）：设置接口下发的桶配置填进表单（密钥只回有没有）。
    const uo = st.update_oss || {};
    const uoe = $('#up-oss-enabled'); if (uoe) uoe.checked = !!uo.enabled;
    const uor = $('#up-oss-region'); if (uor) uor.value = uo.region || 'oss-cn-guangzhou';
    const uob = $('#up-oss-bucket'); if (uob) uob.value = uo.bucket || '';
    const uoa = $('#up-oss-access'); if (uoa) uoa.value = uo.access_key || '';
    const uos = $('#up-oss-secret'); if (uos) uos.value = '';
    const uosrc = $('#up-oss-source'); if (uosrc) uosrc.value = uo.source_url || '';
    const uost = $('#up-oss-status');
    if (uost) {
      let t = '';
      if (uo.base_url) t += '桶地址：' + uo.base_url;
      if (uo.last_sync) t += (t ? '；' : '') + '上次同步：' + uo.last_sync + (uo.last_status ? '（' + uo.last_status + '）' : '');
      if (!uo.enabled) t += (t ? '；' : '') + '未启用：先填好配置并保存。';
      uost.textContent = t;
    }
    // 面板名称（v1.3.4）：设置接口下发的当前名填进输入框。
    const pn = $('#panel-name');
    if (pn) pn.value = st.panel_name || '哲学系面板';
    // 登录页公告与签名（v1.3.21）：设置接口下发的当前值填进输入框。
    const ln = $('#login-notice-text');
    if (ln) ln.value = st.login_notice || '';
    const ls = $('#login-signature');
    if (ls) ls.value = st.login_signature || '';
    // 登录安全（v1.3.8）：登录告警开关（没配 Telegram 时置灰）、二次验证状态。
    const sec = st.security || {};
    const laEnabled = $('#login-alert-enabled');
    if (laEnabled) {
      laEnabled.checked = !!sec.login_alert;
      laEnabled.disabled = !sec.telegram_configured;
    }
    const laStatus = $('#login-alert-status');
    if (laStatus) {
      laStatus.textContent = sec.telegram_configured
        ? '已配好 Telegram：开启后，连续输错 5 次触发锁定时、或新 IP 第一次成功登录时，都会发一条 Telegram 提醒。'
        : '未配置 Telegram：先在“Telegram 提醒”卡片里配好 Bot Token 和 Chat ID，再回来开这个开关。';
    }
    renderSecurityCard(sec);
    // 面板 Logo（v1.3.20）：登录页、侧边栏与设置页预览按有没有 Logo 显示。
    refreshLogoViews(!!(st.logo && st.logo.has_logo));
    $('#update-box').innerHTML = '<div class="kv"><span>当前版本</span><b>' + esc(st.version || '—') + '</b></div>' +
      '<div class="kv"><span>最新版本</span><b>' + esc(st.latest_version || '—') + '</b></div>' +
      '<div class="kv"><span>状态</span><b>' + (st.update_available ? '<span class="badge yellow">有更新</span>' : '<span class="badge green">已是最新</span>') + '</b></div>' +
      '<div class="kv"><span>仓库</span><b><a href="https://github.com/nbbk/zhexuexi-panel" target="_blank" rel="noopener">zhexuexi-panel</a></b></div>';
    // 目标 agent 版本（v1.4.53）：输入框按 settings 回显填值，留空＝不升级。
    const atv = $('#agent-target-version');
    if (atv) atv.value = st.target_agent_version || '';
    // 目标 agent 版本（v1.4.66）：最新版本从 settings 回显；拉不到时显示
    // “拉取失败，点链接查看”，发布页链接常驻在 HTML 里；输入框的值不动。
    const alv = $('#agent-latest-version');
    if (alv) alv.textContent = st.latest_agent_version || '拉取失败，点链接查看';
    // 内存看门狗（v1.4.75）：设置卡回填；开关关了数字框置灰（值保留）。
    const wd = st.watchdog || {};
    const wde = $('#wd-enabled');
    if (wde) wde.checked = wd.enabled !== false;
    const wdt = $('#wd-threshold');
    if (wdt) wdt.value = wd.threshold_percent || 35;
    const wdc = $('#wd-consecutive');
    if (wdc) wdc.value = wd.consecutive || 3;
    syncWatchdogInputs();
    // 端口跳跃（v1.4.76，②）：全局默认段回填（没填过 = 21000-30000）。
    const hpr = $('#hp-range');
    if (hpr) hpr.value = st.hop_ports || '21000-30000';
  } catch (e) { toast('设置加载失败：' + e.message, 'err'); }
  // v1.4.36（P2-7）：7 个列表只在进设置页时全量拉一次；保存路径走
  // reloadSettingsForm()（opts.lists === false），只重填设置表单、不重拉列表，
  // 选项卡与列表滚动位置、搜索词不被重绘打断。
  if (!opts || opts.lists !== false) { loadAudit(); loadSubUsers(); loadSubGroups(); loadSubPlans(); loadSchedBackups(); loadAnnouncements(); loadClientConfig(); } // v1.4.29：公告卡片列表 + 客户端远程配置状态
}
// 保存后只刷新设置表单、不重拉 7 个列表（v1.4.36，P2-7）：只在需要服务端
// 派生状态时用（TOTP／HTTPS／DNS／令牌／更新检查）；状态行已在本地更新的
// 保存（任意门地址、端口段、中转倍率、订阅对外域名）不调它。
async function reloadSettingsForm() { return loadSettingsPage({ lists: false }); }
// 切换面板模式（v1.2.8）：只改 manager_only 开关，数据保留；切完刷新页面重建导航。
async function switchPanelMode(toManager) {
  const ok = await confirmModal(toManager ? '切到管理面板' : '切回完整面板',
    toManager ? '<p>切过去后本地落地、服务、端口管理全部隐藏，只留集中管理、订阅、节点与设置；数据保留，切回来即恢复。确定吗？</p>' : '<p>切回来后本地落地、服务、端口管理全部恢复。确定吗？</p>',
    toManager ? '切到管理面板' : '切回完整面板');
  if (!ok) return;
  try {
    await apiPost('/api/v1/settings/manager-only', { manager_only: toManager });
    toast(toManager ? '已切到管理面板，页面刷新后生效' : '已切回完整面板，页面刷新后生效', 'ok');
    setTimeout(() => location.reload(), 600);
  } catch (e) { toast('切换失败：' + e.message, 'err'); }
}
/* ---------- HTTPS 开关后跳协议（v1.3.48） ---------- */
// 根因：api() 用的全是相对路径，请求都发往页面当前 origin；开关成功后
// 只调 loadSettingsPage()、从来不跳协议，页面就还停在旧协议上，之后所有
// 请求都握手失败报 Failed to fetch（面板本身没事）。所以开关成功后必须
// 跳到新协议。目标地址：新协议 + location.host（端口不变）+ 当前
// path+query，回到设置页。
// 测试可覆盖的定时（默认：每 1 秒探测一次、最多等 30 秒；关闭成功后旧
// origin 断开再多等 1.5 秒才跳，等新进程起来）。
var httpsJumpPollMs = 1000;
var httpsJumpTimeoutMs = 30000;
var httpsJumpGraceMs = 1500;
function httpsTargetURL(enable) {
  return (enable ? 'https:' : 'http:') + '//' + location.host + location.pathname + location.search;
}
function httpsProbeURL(enable) {
  return (enable ? 'https:' : 'http:') + '//' + location.host + '/api/v1/me';
}
// 跳转入口（包一层只为测试能 stub 掉真导航：jsdom 不实现 location 跳转）。
function jumpToURL(url) { location.href = url; }
// ---------- DNS 服务商（v1.3.49） ----------
// id 到中文名的映射（与后端 dnsProviderNames 一致）。
const DNS_PROVIDER_NAMES = {
  cloudflare: 'Cloudflare', aliyun: '阿里云 DNS', dnspod: '腾讯云 DNSPod',
  route53: 'AWS Route 53', godaddy: 'GoDaddy', namecheap: 'Namecheap',
  digitalocean: 'DigitalOcean', linode: 'Linode', vultr: 'Vultr', bunny: 'Bunny DNS',
  hetzner: 'Hetzner', spaceship: 'Spaceship', gandi: 'Gandi', namesilo: 'NameSilo',
  desec: 'deSEC', porkbun: 'Porkbun', cloudns: 'CloudNS', manual: '手动模式',
};
function dnsProviderDisplay(id) { return DNS_PROVIDER_NAMES[id] || id; }

// v1.4.17：DNS 服务商凭证获取教程——设置页每家凭证表单旁的「怎么获取？」
// 入口点开 openModal 显示对应内容；内容与
// ~/workspace/goals/goal-6/dns-provider-tutorials.md 一字不差（结构与
// 步骤数以文案文件为准），只有单独成行的网址渲染成新标签页链接；
// Namecheap 第 6 步的 curl 命令放代码块里，不渲染成链接。
const DNS_TUTORIALS = {
  cloudflare: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://dash.cloudflare.com/profile/api-tokens" target="_blank" rel="noopener">https://dash.cloudflare.com/profile/api-tokens</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Cloudflare 后台，确认你的域名已经添加，且域名的 NS 已改成 Cloudflare 给的那两个。</li><li>打开上面的 API Tokens 页（右上角头像 → My Profile → API Tokens 也能到）。</li><li>点 Create Token。</li><li>找到 "Edit zone DNS" 那一行，点 Use template。</li><li>权限只留 Zone | DNS | Edit 和 Zone | Zone | Read 两条，多了删掉、少了补上。</li><li>Zone Resources 选 Include → Specific zone → 下拉选你的域名，不要选 All zones。</li><li>点 Continue to summary 核对一遍（权限是上面两条、zone 是你的域名），点 Create Token，立刻复制令牌。</li></ol>' +
    '<p><b>要开什么权限：</b>Zone:DNS:Edit（改 DNS 记录）+ Zone:Zone:Read（读 zone 信息），且只限定到这一个 zone。</p>' +
    '<p><b>拿到的是什么：</b>API Token 一串，以 <code>cfut_xxxx</code> 开头；面板里填到「API Token」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>令牌只显示一次，关掉页面就再也看不到，复制后立即贴到面板里。</li><li>绝不要用 Global API Key，那等于账号密码。</li><li>域名 DNS 必须托管在 Cloudflare，NS 不在 Cloudflare 时令牌写了记录也不生效。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://developers.cloudflare.com/fundamentals/api/get-started/create-token/" target="_blank" rel="noopener">https://developers.cloudflare.com/fundamentals/api/get-started/create-token/</a></p>',
  aliyun: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://ram.console.aliyun.com/users" target="_blank" rel="noopener">https://ram.console.aliyun.com/users</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录阿里云控制台，打开访问控制 RAM（顶部搜索「访问控制」也能进）。</li><li>左侧点 身份管理 → 用户 → 创建用户，登录名填一个好认的名字，如 <code>acme-dns</code>。</li><li>访问方式只勾「使用永久 AccessKey 访问」，不要勾「控制台访问」（这个用户只调 API，不登网页）。</li><li>创建成功后，在用户列表点这个用户名进详情页，点 权限管理 → 新增授权。</li><li>搜索并勾选系统策略 AliyunDNSFullAccess，确认授权（授权范围默认账号级别即可）。</li><li>回到用户详情页，点 凭证管理 → 创建 AccessKey，按提示确认创建。</li><li>立刻复制 AccessKey ID 和 AccessKey Secret，也可以点下载 CSV 存一份。</li></ol>' +
    '<p><b>要开什么权限：</b>AliyunDNSFullAccess（只能管理云解析 DNS，碰不到账号里其他云资源）。</p>' +
    '<p><b>拿到的是什么：</b>AccessKey ID（<code>LTAIxxxx</code> 开头）+ AccessKey Secret；面板里分别填到「AccessKey ID」和「AccessKey Secret」两栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>不要用主账号的 AccessKey，那把钥匙能动账号里的一切。</li><li>Secret 只显示一次，关掉页面就再也看不到；丢了只能删掉旧密钥重新创建。</li><li>授权后等约 1 分钟让权限生效再签发，否则会报无权限。</li><li>域名要先在阿里云云解析 DNS 里添加。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://www.alibabacloud.com/help/en/ram/user-guide/create-an-accesskey-pair" target="_blank" rel="noopener">https://www.alibabacloud.com/help/en/ram/user-guide/create-an-accesskey-pair</a></p>',
  dnspod: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://console.dnspod.cn" target="_blank" rel="noopener">https://console.dnspod.cn</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 DNSPod 控制台。</li><li>确认你的域名已经添加（没加先点添加域名，再把域名 NS 改成 DNSPod 的）。</li><li>点右上角头像 → 我的账号。</li><li>在账号页找到 API Token（经典版），点创建 Token（可能要短信验证，按提示完成）。</li><li>复制生成的 ID 和 Token，立即保存好（Token 只显示一次）。</li></ol>' +
    '<p><b>要开什么权限：</b>经典版 API Token 不分 scope；注意面板要的是 DNSPod 经典版 Token，不是腾讯云 CAM 的 SecretId / SecretKey。</p>' +
    '<p><b>拿到的是什么：</b>Token ID（一串数字）+ Token；面板里分别填到「Token ID」和「Token」两栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>Token 只显示一次，关掉页面就再也看不到。</li><li>域名必须先在 DNSPod 添加并把 NS 指到 DNSPod，否则 API 写了记录也不生效。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://docs.dnspod.com/" target="_blank" rel="noopener">https://docs.dnspod.com/</a></p>',
  route53: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://console.aws.amazon.com/iam/" target="_blank" rel="noopener">https://console.aws.amazon.com/iam/</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 AWS 控制台，打开 IAM → 用户。</li><li>点创建用户，用户名填一个好认的名字，如 <code>acme-dns</code>。</li><li>这个用户只调 API，不勾控制台登录。</li><li>权限选「直接附加策略」，搜索并勾选 AmazonRoute53FullAccess，点下一步。</li><li>核对一遍，点创建用户。</li><li>进用户详情页 → 安全凭证 → 创建访问密钥。</li><li>用例选「其他」，点下一步，再点创建访问密钥，点显示并复制 Access key ID 和 Secret access key（也可以下载 CSV 存一份）。</li></ol>' +
    '<p><b>要开什么权限：</b>AmazonRoute53FullAccess（只管 Route 53）。</p>' +
    '<p><b>拿到的是什么：</b>AccessKey ID（<code>AKIAxxxx</code> 开头）+ Secret Access Key；面板里分别填到「AccessKey ID」和「Secret Access Key」两栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>不要用根账号的访问密钥。</li><li>Secret 只显示一次，关掉对话框就再也看不到；丢了只能删掉重建。</li><li>域名要先在 Route 53 建一个公有 Hosted Zone，并把域名 NS 改成 Route 53 给的 4 个 NS。</li><li>一个用户最多 2 个访问密钥，满了要先删旧的才能建新的。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://docs.aws.amazon.com/IAM/latest/UserGuide/access-key-self-managed.html" target="_blank" rel="noopener">https://docs.aws.amazon.com/IAM/latest/UserGuide/access-key-self-managed.html</a></p>',
  godaddy: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://developer.godaddy.com/keys" target="_blank" rel="noopener">https://developer.godaddy.com/keys</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>用持有域名的 GoDaddy 账号登录开发者后台。</li><li>打开 Personal Access Token 页（API Keys 页里找）。</li><li>点 Generate Token。</li><li>起个名字，选有效期（最长 1 年，建议选 1 年）。</li><li>权限展开 Domains &amp; DNS，只勾 domains.domain:read 和 domains.dns:update，不要整包全勾。</li><li>点 Create Token / Generate Token。</li><li>立刻复制令牌，只显示一次。</li></ol>' +
    '<p><b>要开什么权限：</b>domains.domain:read（读域名与记录）+ domains.dns:update（创建和删除 TXT 记录）。</p>' +
    '<p><b>拿到的是什么：</b>Personal Access Token（一长串字符）；面板里填到「Personal Access Token」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>PAT 最长有效 1 年，到期后面板签发会报 401，须重新生成并换进面板。</li><li>别用旧的 Key + Secret（sso-key）方式，那是已废弃的 v1 接口。</li><li>别选 OTE（测试环境）的密钥，生产要用 Production 环境的。</li><li>域名必须注册在 GoDaddy 且用 GoDaddy 的 DNS 托管。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://developer.godaddy.com/en/docs/api-users/auth" target="_blank" rel="noopener">https://developer.godaddy.com/en/docs/api-users/auth</a></p>',
  namecheap: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://ap.www.namecheap.com/settings/tools/apiaccess/" target="_blank" rel="noopener">https://ap.www.namecheap.com/settings/tools/apiaccess/</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Namecheap，先确认账号符合 API 开通条件：域名 20 个以上，或账户余额 50 美元以上，或近 2 年消费 50 美元以上，满足一条即可。</li><li>打开上面的 API Access 页（或 Profile → Tools → Business &amp; Dev Tools → Namecheap API Access，点 MANAGE）。</li><li>把 API Access 开关打开，阅读条款，输入账号密码确认。</li><li>复制页面上显示的 API Key（API User 就是你的 Namecheap 用户名）。</li><li>在同一页的 Whitelisted IPs 点 Edit → Add IP，填面板服务器的公网 IPv4 地址，保存。</li><li>查面板服务器公网 IP：在面板服务器上执行下面这条命令，输出的那串 IPv4 就是要填的地址：<pre class="cmd"><code>curl https://api.ipify.org</code></pre></li></ol>' +
    '<p><b>要开什么权限：</b>无 scope 可选；API 开通本身有账号门槛（见第 1 步）。</p>' +
    '<p><b>拿到的是什么：</b>API User（你的用户名）+ API Key（一长串十六进制）+ Client IP（面板服务器公网 IPv4）；面板里分别填到「API User」「API Key」「Client IP」三栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>IP 不加白名单 API 直接拒绝；只支持 IPv4，不支持 IPv6。</li><li>只支持用 BasicDNS（Namecheap 免费 DNS）的域名。</li><li>面板服务器换 IP 后，要同步改白名单和面板里的 Client IP。</li><li>重置 API Key 会让旧 Key 立即失效，用旧 Key 的地方都要换。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://www.namecheap.com/support/api/intro/" target="_blank" rel="noopener">https://www.namecheap.com/support/api/intro/</a></p>',
  digitalocean: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://cloud.digitalocean.com/account/api/tokens" target="_blank" rel="noopener">https://cloud.digitalocean.com/account/api/tokens</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 DigitalOcean 控制台，打开 API → Tokens 页。</li><li>在 Personal Access Tokens 下面点 Generate New Token。</li><li>填 Token name，如 <code>acme-dns</code>。</li><li>Expiration 选 No expiry（或足够长的有效期）。</li><li>Scopes 选 Custom：域名（domain）勾 Read 和 Write，其他资源保持 No Access。</li><li>点 Generate Token。</li><li>立刻复制令牌，只显示一次。</li></ol>' +
    '<p><b>要开什么权限：</b>domain 的 Read + Write（读和改域名记录）；想省事也可直接选 Full Access，但权限更大。</p>' +
    '<p><b>拿到的是什么：</b>Personal Access Token，以 <code>dop_v1_xxxx</code> 开头；面板里填到「Personal Access Token」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>令牌只显示一次，关掉页面就再也看不到。</li><li>域名要先在 DigitalOcean 的 Networking → Domains 里添加。</li><li>选 Full Access 的令牌能动账号里一切资源，优先用自定义 scope。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://docs.digitalocean.com/reference/api/create-personal-access-token/" target="_blank" rel="noopener">https://docs.digitalocean.com/reference/api/create-personal-access-token/</a></p>',
  linode: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://cloud.linode.com/profile/tokens" target="_blank" rel="noopener">https://cloud.linode.com/profile/tokens</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Linode Cloud Manager。</li><li>点右上角用户名 → API Tokens（或直接打开上面的地址）。</li><li>点 Create a Personal Access Token。</li><li>填 Label，如 <code>acme-dns</code>。</li><li>Expiry 选一个足够长的有效期（或 Never）。</li><li>权限只给 Domains 选 Read/Write，其他保持 No Access。</li><li>点 Create Token。</li><li>立刻复制令牌，只显示一次。</li></ol>' +
    '<p><b>要开什么权限：</b>domains:read_write（其余 No Access）。</p>' +
    '<p><b>拿到的是什么：</b>Personal Access Token；面板里填到「Personal Access Token」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>令牌只显示一次，关掉弹窗就看不到。</li><li>权限不够会报 403；缺了 scope 只能新建一个令牌（不能给已有令牌加 scope）。</li><li>域名要先在 Linode 的 Domains 里添加。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://techdocs.akamai.com/cloud-computing/docs/manage-personal-access-tokens" target="_blank" rel="noopener">https://techdocs.akamai.com/cloud-computing/docs/manage-personal-access-tokens</a></p>',
  vultr: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://my.vultr.com/settings/#settingsapi" target="_blank" rel="noopener">https://my.vultr.com/settings/#settingsapi</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Vultr 客户后台，打开 Account → API（上面的地址）。</li><li>如果 API 还没启用，先点 Enable API。</li><li>在 User Access Tokens 区填名字、选有效期，点 Add Key。</li><li>立刻复制 API Key，只显示一次。</li><li>如果开了 Access Control，把面板服务器的公网 IP 加进允许列表再保存。</li></ol>' +
    '<p><b>要开什么权限：</b>无 scope；每账号一把，可用 IP 允许列表限制来源。</p>' +
    '<p><b>拿到的是什么：</b>API Key；面板里填到「API Key」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>Key 只显示一次，关掉页面就再也看不到。</li><li>域名要先在 Vultr 的 DNS 里添加。</li><li>开了 Access Control 又没加面板服务器 IP，调用会直接被拒绝。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://docs.vultr.com/" target="_blank" rel="noopener">https://docs.vultr.com/</a></p>',
  bunny: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://dash.bunny.net/account/api-key" target="_blank" rel="noopener">https://dash.bunny.net/account/api-key</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 bunny.net 后台。</li><li>打开 Account → API（或直接打开上面的地址）。</li><li>找到 Account API Key，点眼睛图标显示出来。</li><li>点复制图标复制 Key。</li><li>确认你要填的是 Account API Key，不是 Storage Zone 或 Stream 的 Key。</li></ol>' +
    '<p><b>要开什么权限：</b>无 scope 可选；这把 Key 有账号全部权限。</p>' +
    '<p><b>拿到的是什么：</b>Account API Key（一长串字符）；面板里填到「API Key」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>这把 Key 能动 CDN、存储、账单，不只是 DNS，泄露了立即在同一页点刷新图标重新生成（旧 Key 立即失效）。</li><li>账号自带一把，不用生成；别拿 Storage Zone 或 Stream 的 Key 来填。</li><li>域名要先在 Bunny 添加 DNS Zone。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://bunny.net/docs/api-reference/authentication" target="_blank" rel="noopener">https://bunny.net/docs/api-reference/authentication</a></p>',
  hetzner: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://console.hetzner.com" target="_blank" rel="noopener">https://console.hetzner.com</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Hetzner Cloud Console。</li><li>选你的项目（没有先建一个；令牌只属于这一个项目）。</li><li>左侧点 Security，上方点 API Tokens。</li><li>点 Generate API Token。</li><li>填描述（如 <code>acme-dns</code>），权限选 Read &amp; Write。</li><li>点生成，立刻复制令牌，只显示一次。</li></ol>' +
    '<p><b>要开什么权限：</b>Read &amp; Write（项目级）。</p>' +
    '<p><b>拿到的是什么：</b>Cloud API Token；面板里填到「API Token」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>令牌只显示一次，关掉窗口就再也看不到。</li><li>不要用旧 DNS Console（dns.hetzner.com）的令牌，旧 DNS API 已于 2026 年 5 月下线，那把令牌在新 API 上不可用。</li><li>一个令牌只管一个项目，换项目要另外开一把。</li><li>域名要先在 Hetzner Console 的这个项目里添加 DNS Zone。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://docs.hetzner.com/cloud/api/getting-started/generating-api-token/" target="_blank" rel="noopener">https://docs.hetzner.com/cloud/api/getting-started/generating-api-token/</a></p>',
  spaceship: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://www.spaceship.com/application/api-manager/" target="_blank" rel="noopener">https://www.spaceship.com/application/api-manager/</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Spaceship。</li><li>打开上面的 API Manager 页。</li><li>点创建 Key。</li><li>起个名字，权限只勾 dnsrecords:read 和 dnsrecords:write。</li><li>保存后复制 API Key 和 API Secret。</li><li>确认域名已在 Spaceship 注册且用它的 DNS。</li></ol>' +
    '<p><b>要开什么权限：</b>dnsrecords:read（读记录）+ dnsrecords:write（写记录）。</p>' +
    '<p><b>拿到的是什么：</b>API Key + API Secret；面板里分别填到「API Key」和「API Secret」两栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>Secret 只显示一次，关掉页面就再也看不到。</li><li>域名必须在 Spaceship 注册且用 Spaceship 的 DNS，否则 API 写了记录也不生效。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://docs.spaceship.dev/" target="_blank" rel="noopener">https://docs.spaceship.dev/</a></p>',
  gandi: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://admin.gandi.net/organizations/account/pat" target="_blank" rel="noopener">https://admin.gandi.net/organizations/account/pat</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Gandi 后台。</li><li>打开上面的 Personal Access Token 页（或 Organizations → 选你的组织 → Sharing → Personal Access Token）。</li><li>点 Create a token。</li><li>选域名所属的组织，填名字，选有效期（7 天–1 年）。</li><li>权限勾 "Manage domain name technical configurations"（管理域名技术配置），并把范围限定到要用的域名。</li><li>点 Create，立刻复制令牌，只显示一次。</li></ol>' +
    '<p><b>要开什么权限：</b>Manage domain name technical configurations（建议同时勾 See and renew domain names，方便核对域名）。</p>' +
    '<p><b>拿到的是什么：</b>Personal Access Token；面板里填到「Personal Access Token」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>令牌有有效期（最长 1 年），到期前须重新生成并换进面板，Gandi 不会提醒。</li><li>不要用旧的 API Key（已废弃、不能限范围）。</li><li>域名必须用 LiveDNS 域名服务器（NS 是 <code>ns-*.gandi.net</code>）；经典 DNS（<code>*.dns.gandi.net</code>）不兼容，须先迁到 LiveDNS。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://docs.gandi.net/en/managing_an_organization/organizations/personal_access_token.html" target="_blank" rel="noopener">https://docs.gandi.net/en/managing_an_organization/organizations/personal_access_token.html</a></p>',
  namesilo: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://www.namesilo.com/account/api-manager" target="_blank" rel="noopener">https://www.namesilo.com/account/api-manager</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 NameSilo。</li><li>打开上面的 API Manager 页。</li><li>生成 API Key。</li><li>复制 API Key，保存好。</li><li>确认域名已在 NameSilo 注册。</li></ol>' +
    '<p><b>要开什么权限：</b>无 scope 可选。</p>' +
    '<p><b>拿到的是什么：</b>API Key；面板里填到「API Key」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>域名要先在 NameSilo 注册。</li><li>API Key 会放在请求地址的查询串里传输，不要把它贴到群里或公开日志里。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://www.namesilo.com/blog/en/api/how-to-set-up-the-namesilo-reseller-api-in-2026" target="_blank" rel="noopener">https://www.namesilo.com/blog/en/api/how-to-set-up-the-namesilo-reseller-api-in-2026</a></p>',
  desec: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://desec.io" target="_blank" rel="noopener">https://desec.io</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>在 deSEC 注册账号，按确认邮件里的链接激活（邮件里会带一个初始 token，也可以直接用它）。</li><li>登录 deSEC，打开 Token Management。</li><li>点创建新 token。</li><li>给 token 起个名字，策略可以限到 <code>_acme-challenge*</code>（只让它改验证记录）。</li><li>复制 token，只显示一次。</li></ol>' +
    '<p><b>要开什么权限：</b>建议把 token 策略限到 <code>_acme-challenge*</code>（最小权限）。</p>' +
    '<p><b>拿到的是什么：</b>API Token；面板里填到「Token」那一栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>token 只显示一次，关掉页面就再也看不到。</li><li>域名要先在 deSEC 添加。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://desec.readthedocs.io/en/latest/" target="_blank" rel="noopener">https://desec.readthedocs.io/en/latest/</a></p>',
  porkbun: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://porkbun.com/account/api" target="_blank" rel="noopener">https://porkbun.com/account/api</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 Porkbun，右上角点 ACCOUNT → API Access（或直接打开上面的地址）。</li><li>填标题，权限建议选 "Manage, but no purchases"（或自定义只给 DNS），可再限域名或 IP，点 Create API Key。</li><li>弹出的框里同时复制 API Key 和 Secret Key，Secret 只显示一次，关掉页面就看不到。</li><li>再给域名开 API Access：ACCOUNT → Domain Management → 找到域名点 Details → 把 API Access 开关打开。</li><li>想一次全开的话，在 API Access 页打开 Opt In All Domains（含以后新加的域名）。</li></ol>' +
    '<p><b>要开什么权限：</b>建议 Manage, but no purchases（或自定义 DNS 权限）。</p>' +
    '<p><b>拿到的是什么：</b>API Key（<code>pk1_xxxx</code> 开头）+ Secret Key（<code>sk1_xxxx</code> 开头）；面板里分别填到「API Key」和「Secret」两栏。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>光有 Key 不够，域名没开 API Access 会报 API_ACCESS_DISABLED。</li><li>Secret 只显示一次，丢了只能删掉重建。</li><li>域名必须用 Porkbun 的 NS。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://kb.porkbun.com/article/190-getting-started-with-the-porkbun-dns-api" target="_blank" rel="noopener">https://kb.porkbun.com/article/190-getting-started-with-the-porkbun-dns-api</a></p>',
  cloudns: '<p><b>去哪里：</b></p>' +
    '<p><a href="https://www.cloudns.net/api-settings/" target="_blank" rel="noopener">https://www.cloudns.net/api-settings/</a></p>' +
    '<p><b>步骤：</b></p>' +
    '<ol><li>登录 ClouDNS 控制台。</li><li>顶部导航点 API &amp; Resellers（或直接打开上面的地址）。</li><li>在 API Users 区点 Add new user。</li><li>设一个 API 密码，IP 地址留空（表示不限制来源 IP）。</li><li>点 Save，表格里会生成 auth-id，记下来。</li><li>子账号用法：在 API Sub-Users 区点 Add new sub-user，填好权限与密码，拿到 sub-auth-id 或 sub-auth-user，面板里填 Sub-auth user 那栏（主账号不用填）。</li></ol>' +
    '<p><b>要开什么权限：</b>API 用户默认有账号全部权限；子账号可限范围。</p>' +
    '<p><b>拿到的是什么：</b>auth-id（数字 ID）+ auth-password（你自己设的密码）；面板里分别填到「Auth ID」和「Auth Password」两栏，子账号另填「Sub-auth user」。</p>' +
    '<p><b>注意：</b></p>' +
    '<ul><li>HTTP API 只在 Premium DNS 和 DDoS Protected DNS 套餐里有，免费套餐看不到 API &amp; Resellers 入口。</li><li>IP 白名单填了面板服务器 IP 才能调，面板服务器换 IP 会断（留空最省事）。</li><li>错误也回 HTTP 200，看面板报错提示为准，不要只看状态码。</li></ul>' +
    '<p><b>相关链接：</b></p>' +
    '<p><a href="https://www.cloudns.net/wiki/article/42/" target="_blank" rel="noopener">https://www.cloudns.net/wiki/article/42/</a></p>',
  manual: '<p>不用填凭证：点「开启 HTTPS」后，面板先下单并在下方给出 TXT 记录名与值，你去任意 DNS 后台加上，再点「已添加，继续验证」；订单 1 小时内有效，面板重启后仍可继续；不自动续签，到期前手动重新签发。</p>',
};
// v1.4.17：点开指定服务商的凭证获取教程（宽弹窗；手动模式只显示一句话）。
function showDNSTutorial(provider) {
  const html = DNS_TUTORIALS[provider];
  if (!html) return;
  const title = provider === 'manual' ? '手动模式' : dnsProviderDisplay(provider) + ' 凭证获取教程';
  openModal('<h2>' + esc(title) + '</h2><div class="dns-tutorial">' + html + '</div>', true);
}
// v1.4.17：document 级委托（按钮在各家凭证表单里，随下拉框显隐；
// 只绑一次，重复调用直接返回，与 ibHelpWire 同款做法）。
let dnsTutorialWired = false;
function dnsTutorialWire() {
  if (dnsTutorialWired) return;
  dnsTutorialWired = true;
  document.addEventListener('click', (e) => {
    const t = e.target;
    const btn = t && t.closest ? t.closest('[data-dns-tutorial]') : null;
    if (!btn) return;
    showDNSTutorial(btn.getAttribute('data-dns-tutorial'));
  });
}
// 当前选中的服务商（后端没给或给了空值时默认 cloudflare，老 payload 兼容）。
function dnsCurrentProvider(st) {
  const p = (st && st.dns_provider) || '';
  return DNS_PROVIDER_NAMES[p] ? p : 'cloudflare';
}
// 某服务商凭证是否配齐（后端没给 dns_configured 时，老 payload 只认 cloudflare 的 has_token）。
function dnsIsConfigured(st, provider) {
  if (provider === 'manual') return true;
  const m = (st && st.dns_configured) || {};
  if (m[provider] !== undefined) return !!m[provider];
  if (provider === 'cloudflare') return !!((st && st.cloudflare) || {}).has_token;
  return false;
}
// 渲染服务商下拉框与凭证表单：选哪个显示哪个，状态行写已配置/未配置。
function renderDNSProvider(st) {
  const provider = dnsCurrentProvider(st);
  const sel = $('#dns-provider');
  if (sel) sel.value = provider;
  document.querySelectorAll('.dns-form').forEach((f) => {
    setVisible(f, f.id === 'dns-form-' + provider);
  });
  const status = $('#dns-cred-status');
  if (status) {
    status.textContent = provider === 'manual'
      ? '手动模式，无需凭证'
      : (dnsIsConfigured(st, provider) ? '已配置 ' + dnsProviderDisplay(provider) + ' 凭证（绑域名开 HTTPS 可用）' : '未配置 ' + dnsProviderDisplay(provider) + ' 凭证（绑域名开 HTTPS 前要先填）');
  }
}
// 渲染手动签发进行中的订单（有 pending 才显示 TXT 名与值）。
function renderManualPending(st) {
  const box = $('#manual-pending-box');
  if (!box) return;
  const p = (st && st.manual_pending) || null;
  if (!p) { setVisible(box, false); return; }
  const d = $('#manual-pending-domain'); if (d) d.textContent = p.domain || '';
  const e = $('#manual-pending-expires'); if (e) e.textContent = p.expires_at ? String(p.expires_at).replace('T', ' ').slice(0, 16) : '';
  const n = $('#manual-pending-name'); if (n) n.textContent = p.txt_name || '';
  const v = $('#manual-pending-value'); if (v) v.textContent = p.txt_value || '';
  setVisible(box, true);
}
// 探测新地址通了再跳。开启（→https）时从 http 页探 https 可行；关闭
// （→http）时从 https 页探 http 会被浏览器当混合内容拦掉，所以改探旧
// origin：旧 origin 一断（面板已重启）再等一个 grace 就跳。
async function waitAndJumpHTTPS(enable) {
  const target = httpsTargetURL(enable);
  const scheme = enable ? 'https://' : 'http://';
  const status = $('#https-status');
  if (status) status.textContent = '面板正在重启并切换到 ' + scheme + '…，稍后自动跳转';
  toast('面板正在重启并切换到 ' + scheme + '…，稍后自动跳转', 'ok');
  const deadline = Date.now() + httpsJumpTimeoutMs;
  if (enable) {
    // 探新 origin：no-cors 下只要服务器有响应（哪怕 401/404）就算通，
    // 握手/联网失败才会 reject。
    while (Date.now() < deadline) {
      try { await fetch(httpsProbeURL(true), { mode: 'no-cors' }); jumpToURL(target); return; }
      catch (e) { /* 还没起来，继续等 */ }
      await new Promise((r) => setTimeout(r, httpsJumpPollMs));
    }
  } else {
    // 探旧 origin：还通说明面板没重启；一断说明已重启，再等 grace 才跳。
    while (Date.now() < deadline) {
      try { await fetch('/api/v1/me'); }
      catch (e) { await new Promise((r) => setTimeout(r, httpsJumpGraceMs)); jumpToURL(target); return; }
      await new Promise((r) => setTimeout(r, httpsJumpPollMs));
    }
  }
  // 超时：给手动打开的链接（弹窗里可点）。
  const m = openModal('<h2>面板还没起来</h2><div><p>等了 ' + Math.round(httpsJumpTimeoutMs / 1000) + ' 秒还没探测到 ' + scheme + ' 的面板，请稍后手动打开：</p>' +
    '<p><a href="' + esc(target) + '" target="_blank" rel="noopener">' + esc(target) + '</a></p></div>' +
    '<div class="btn-row"><button class="btn" id="https-jump-ok" type="button">知道了</button></div>');
  onIn(m, '#https-jump-ok', 'click', () => closeModal());
}
// 内存看门狗（v1.4.75，1.4.76 提顶层）：开关切一次就联动置灰数字框
// （值保留）。必须放顶层——loadSettingsPage 在回填后直接调它；
// 1.4.75 时它定义在 initSettings() 内层，loadSettingsPage 够不着，
// 进设置页弹红条“Can't find variable: syncWatchdogInputs”（真机确认）。
function syncWatchdogInputs() {
  const off = !(($('#wd-enabled') || {}).checked);
  ['#wd-threshold', '#wd-consecutive'].forEach((sel) => { const el = $(sel); if (el) el.disabled = off; });
}
function initSettings() {
  initSettingsTabs(); // v1.3.12：选项卡栏绑定 + 恢复上次选项卡
  initRemoteBackupTabs(); // v1.3.13：异地备份卡片内子选项卡绑定 + 恢复上次子选项卡
  on('#mode-to-manager', 'click', () => switchPanelMode(true));
  on('#mode-to-full', 'click', () => switchPanelMode(false));
  // 面板名称（v1.3.4）：保存后刷新页面，登录页标题/品牌与订阅配置名跟着变。
  on('#panel-name-form', 'submit', async (e) => {
    e.preventDefault();
    const name = $('#panel-name').value.trim();
    if (!name) { toast('面板名称不能为空', 'err'); return; }
    try {
      await apiPost('/api/v1/settings/panel-name', { name });
      toast('面板名称已保存，页面刷新后登录页标题、品牌和订阅配置名都会跟着变', 'ok');
      setTimeout(() => location.reload(), 600);
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  on('#pw-form', 'submit', async (e) => {
    e.preventDefault();
    const oldPw = $('#pw-old').value, nw = $('#pw-new').value, nw2 = $('#pw-new2').value;
    if (nw.length < 8) { toast('新密码至少 8 位', 'err'); return; }
    if (nw !== nw2) { toast('两次输入的新密码不一致', 'err'); return; }
    try {
      await apiPost('/api/v1/settings/password', { old_password: oldPw, new_password: nw });
      toast('密码已修改', 'ok'); e.target.reset();
    } catch (err) { toast('修改失败：' + err.message, 'err'); }
  });
  // 登录安全（v1.3.8）
  on('#login-alert-save', 'click', async () => {
    try {
      await apiPost('/api/v1/settings/login-alert', { enabled: $('#login-alert-enabled').checked });
      toast('登录告警已保存', 'ok');
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  on('#totp-setup-btn', 'click', async () => {
    try {
      const r = await apiPost('/api/v1/settings/totp/setup', {});
      const qr = $('#totp-qr'); if (qr) qr.src = r.qr || '';
      const sc = $('#totp-secret'); if (sc) sc.textContent = r.secret || '';
      const st2 = $('#totp-server-time'); if (st2) st2.textContent = r.server_time || '';
      setVisible($('#totp-setup-area'), true);
      setVisible($('#totp-backup-area'), false);
      const cc = $('#totp-confirm-code'); if (cc) cc.value = '';
      toast('密钥已生成，扫码后输一次验证码确认', 'ok');
    } catch (err) { toast('生成失败：' + err.message, 'err'); }
  });
  on('#totp-copy-secret', 'click', async () => {
    const sc = $('#totp-secret');
    if (sc && sc.textContent) {
      try { await navigator.clipboard.writeText(sc.textContent); toast('密钥已复制', 'ok'); }
      catch (e) { toast('复制失败，请手动选中复制', 'err'); }
    }
  });
  on('#totp-confirm-form', 'submit', async (e) => {
    e.preventDefault();
    const code = $('#totp-confirm-code').value.trim();
    if (code.length !== 6) { toast('验证码是 6 位数字', 'err'); return; }
    try {
      const r = await apiPost('/api/v1/settings/totp/confirm', { code });
      const codes = r.backup_codes || [];
      $('#totp-backup-codes').textContent = codes.join('  ');
      await reloadSettingsForm();
      setVisible($('#totp-backup-area'), codes.length > 0);
      toast('二次验证已开启，备用码只显示一次，请抄下来收好', 'ok');
    } catch (err) { toast('确认失败：' + err.message, 'err'); }
  });
  // 一键复制备用码（v1.3.10）：显示区里的 8 个码按两空格分隔，复制时改成
  // 一行一个，方便粘进备忘录/密码管理器；走 copyText（clipboard 不可用时
  // 自动走 textarea 兜底，成功/失败都有 toast 反馈）。
  on('#totp-copy-backup', 'click', (e) => {
    const txt = ($('#totp-backup-codes').textContent || '').trim();
    if (!txt) { toast('没有可复制的备用码', 'err'); return; }
    copyText(txt.split(/\s+/).join('\n'), e.target);
  });
  on('#totp-disable-form', 'submit', async (e) => {
    e.preventDefault();
    const ok = await confirmModal('关闭二次验证', '<p>关闭后登录只用账号密码。确定吗？</p>', '关闭二次验证', true);
    if (!ok) return;
    try {
      await apiPost('/api/v1/settings/totp/disable', { password: $('#totp-disable-pass').value, code: $('#totp-disable-code').value.trim() });
      e.target.reset();
      await reloadSettingsForm();
      toast('二次验证已关闭', 'ok');
    } catch (err) { toast('关闭失败：' + err.message, 'err'); }
  });
  on('#port-form', 'submit', async (e) => {
    e.preventDefault();
    const port = Number($('#panel-port').value);
    if (!port || port < 1 || port > 65535) { toast('端口请填 1–65535', 'err'); return; }
    const ok = await confirmModal('改面板端口', '<p>改成端口 <b>' + port + '</b> 后，面板会重启自身，当前页面会断开，请用新端口重新打开。</p>', '保存并重启');
    if (!ok) return;
    try { await apiPost('/api/v1/settings/port', { port }); toast('面板正在重启，请用新端口重新打开', 'ok'); }
    catch (err) { toast('操作失败：' + err.message, 'err'); }
  });
  on('#whitelist-form', 'submit', async (e) => {
    e.preventDefault();
    const list = $('#whitelist-input').value.split('\n').map((s) => s.trim()).filter(Boolean);
    const bad = list.find((ip) => !/^\d{1,3}(\.\d{1,3}){3}$/.test(ip));
    if (bad) { toast('IP 格式不正确：' + bad, 'err'); return; }
    try { await apiPost('/api/v1/settings/ip-whitelist', { whitelist: list }); toast('白名单已保存', 'ok'); }
    catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  on('#https-enable', 'click', async () => {
    const domain = $('#https-domain').value.trim();
    if (domain && !/^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/.test(domain)) { toast('域名格式不正确', 'err'); return; }
    const btn = $('#https-enable');
    const oldText = btn ? btn.textContent : '';
    const provider = ($('#dns-provider') || {}).value || 'cloudflare';
    // 手动模式 + 有域名：走两步走（先切到 manual 再下单拿 TXT 值，不重启面板；
    // TXT 值显示在下方卡片里，用户去 DNS 后台加上再点“已添加，继续验证”）。
    if (domain && provider === 'manual') {
      if (btn) { btn.disabled = true; btn.textContent = '正在下单…'; }
      try {
        await apiPost('/api/v1/settings/dns-provider', { provider: 'manual' });
        await apiPost('/api/v1/settings/https/manual/start', { domain });
        toast('订单已下：去 DNS 后台加 TXT 记录，再点“已添加，继续验证”', 'ok');
        await reloadSettingsForm();
      } catch (err) {
        toast('下单失败：' + err.message, 'err');
      } finally {
        if (btn) { btn.disabled = false; btn.textContent = oldText; }
      }
      return;
    }
    // 带域名开启会同步跑 ACME DNS-01（DNS 传播 10 秒＋两轮最多各 150 秒轮询），
    // 请求可能挂几分钟：先禁用按钮并给等待提示，别让用户以为卡死而重复点。
    if (btn) { btn.disabled = true; if (domain) btn.textContent = '正在申请证书…'; }
    if (domain) toast('正在申请证书，请稍等（可能需要几分钟），不要重复点击', 'ok');
    try {
      const r = await apiPost('/api/v1/settings/https', { enable: true, domain });
      // v1.3.14：真证书申请失败时后端回 warning（以前前端只读 r.msg，警告被吞了，
      // 用户只看到“HTTPS 已开启”，不知道证书是自签的）。警告要当场报出来，
      // 失败原因还会常驻显示在 HTTPS 卡片上。
      if (r.warning) toast(r.warning, 'err');
      else toast('HTTPS 已开启' + (r.msg ? '：' + r.msg : ''), 'ok');
      await waitAndJumpHTTPS(true);
    } catch (err) {
      if (btn) { btn.disabled = false; btn.textContent = oldText; }
      toast('开启失败：' + err.message + '（已保留原有方式，面板未中断）', 'err');
    }
  });
  // v1.3.14：重试签发就是再调一次开启接口（域名取输入框当前值）。
  on('#https-retry', 'click', async () => {
    const b = $('#https-enable');
    if (b) b.click();
  });
  on('#https-disable', 'click', async () => {
    const ok = await confirmModal('关闭 HTTPS', '<p>关闭后回到 HTTP 明文访问。确定吗？</p>', '关闭 HTTPS');
    if (!ok) return;
    try { await apiPost('/api/v1/settings/https', { enable: false, domain: '' }); toast('已关闭 HTTPS', 'ok'); await waitAndJumpHTTPS(false); }
    catch (err) { toast('操作失败：' + err.message, 'err'); }
  });
  on('#tg-form', 'submit', async (e) => {
    e.preventDefault();
    const token = $('#tg-token').value.trim();
    const chatId = $('#tg-chat').value.trim();
    if ($('#tg-enabled').checked && !chatId) { toast('启用提醒需要填写 Chat ID', 'err'); return; }
    try {
      await apiPost('/api/v1/settings/telegram', { enabled: $('#tg-enabled').checked, bot_token: token || undefined, chat_id: chatId });
      toast('Telegram 设置已保存', 'ok'); $('#tg-token').value = '';
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  // DNS 服务商（v1.3.49）：下拉框只切 UI（显示对应凭证表单），真正保存
  // 靠提交凭证表单（服务商 + 凭证一起存）；手动模式点开启时先调接口切到 manual。
  on('#dns-provider', 'change', () => {
    const sel = $('#dns-provider');
    if (!sel) return;
    const st = Object.assign({}, settingsCache || {}, { dns_provider: sel.value });
    renderDNSProvider(st);
  });
  // 凭证表单通用绑定：收集填了的字段（密码留空 = 保持原值），连同服务商一起存。
  function bindDNSForm(formSel, provider, fieldMap) {
    on(formSel, 'submit', async (e) => {
      e.preventDefault();
      const body = { provider };
      for (const [inputId, key] of Object.entries(fieldMap)) {
        const el = $(inputId);
        const v = el ? el.value.trim() : '';
        if (v) body[key] = v;
      }
      try {
        const r = await apiPost('/api/v1/settings/dns-provider', body);
        toast(dnsProviderDisplay(provider) + ' 凭证已保存' + (r.warning ? '：' + r.warning : ''), 'ok');
        for (const inputId of Object.keys(fieldMap)) { const el = $(inputId); if (el) el.value = ''; }
        await reloadSettingsForm();
      } catch (err) { toast('保存失败：' + err.message, 'err'); }
    });
  }
  bindDNSForm('#dns-form-cloudflare', 'cloudflare', { '#dns-cf-token': 'token' });
  bindDNSForm('#dns-form-aliyun', 'aliyun', { '#dns-aliyun-id': 'access_key_id', '#dns-aliyun-secret': 'access_key_secret' });
  bindDNSForm('#dns-form-dnspod', 'dnspod', { '#dns-dnspod-id': 'token_id', '#dns-dnspod-token': 'token' });
  bindDNSForm('#dns-form-route53', 'route53', { '#dns-route53-id': 'access_key_id', '#dns-route53-secret': 'secret_access_key' });
  bindDNSForm('#dns-form-godaddy', 'godaddy', { '#dns-godaddy-pat': 'pat' });
  bindDNSForm('#dns-form-namecheap', 'namecheap', { '#dns-namecheap-user': 'api_user', '#dns-namecheap-key': 'api_key', '#dns-namecheap-ip': 'client_ip' });
  // v1.4.15：第一批 11 家（简报 §5.1 的顺序）。
  bindDNSForm('#dns-form-digitalocean', 'digitalocean', { '#dns-do-token': 'token' });
  bindDNSForm('#dns-form-linode', 'linode', { '#dns-linode-token': 'token' });
  bindDNSForm('#dns-form-vultr', 'vultr', { '#dns-vultr-key': 'token' });
  bindDNSForm('#dns-form-bunny', 'bunny', { '#dns-bunny-key': 'token' });
  bindDNSForm('#dns-form-hetzner', 'hetzner', { '#dns-hetzner-token': 'token' });
  bindDNSForm('#dns-form-spaceship', 'spaceship', { '#dns-spaceship-key': 'api_key', '#dns-spaceship-secret': 'api_secret' });
  bindDNSForm('#dns-form-gandi', 'gandi', { '#dns-gandi-token': 'token' });
  bindDNSForm('#dns-form-namesilo', 'namesilo', { '#dns-namesilo-key': 'token' });
  bindDNSForm('#dns-form-desec', 'desec', { '#dns-desec-token': 'token' });
  bindDNSForm('#dns-form-porkbun', 'porkbun', { '#dns-porkbun-key': 'api_key', '#dns-porkbun-secret': 'api_secret' });
  bindDNSForm('#dns-form-cloudns', 'cloudns', { '#dns-cloudns-id': 'auth_id', '#dns-cloudns-password': 'auth_password', '#dns-cloudns-subuser': 'sub_auth_user' });
  // 手动签发第二步：已添加，继续验证（长请求，带等待状态；成功后跳新协议）。
  on('#manual-continue', 'click', async () => {
    const domain = $('#https-domain').value.trim();
    const btn = $('#manual-continue');
    const oldText = btn ? btn.textContent : '';
    if (btn) { btn.disabled = true; btn.textContent = '正在验证证书…'; }
    toast('正在验证证书，请稍等（可能需要几分钟），不要重复点击', 'ok');
    try {
      const r = await apiPost('/api/v1/settings/https/manual/confirm', { domain });
      if (r.warning) toast(r.warning, 'err');
      else toast('HTTPS 已开启' + (r.msg ? '：' + r.msg : ''), 'ok');
      await waitAndJumpHTTPS(true);
    } catch (err) {
      toast('验证失败：' + err.message, 'err');
      await reloadSettingsForm();
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = oldText; }
    }
  });
  on('#manual-cancel', 'click', async () => {
    try { await apiPost('/api/v1/settings/https/manual/cancel', {}); toast('已取消本次签发', 'ok'); await reloadSettingsForm(); }
    catch (err) { toast('取消失败：' + err.message, 'err'); }
  });
  on('#door-form', 'submit', async (e) => {
    e.preventDefault();
    const addr = $('#door-addr').value.trim();
    if (addr && !/^[A-Za-z0-9.-]+$/.test(addr)) { toast('任意门地址格式不正确，填 IP 或域名', 'err'); return; }
    try {
      await apiPost('/api/v1/settings/relay-addr', { relay_addr: addr });
      toast(addr ? '任意门地址已保存' : '任意门地址已清除', 'ok');
      const ds = $('#door-status'); if (ds) ds.textContent = addr ? '当前任意门地址：' + addr : '未设置：下次加任意门落地时自动探测中转机公网 IP';
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  on('#tg-test', 'click', async () => {
    try { await apiPost('/api/v1/settings/telegram/test', {}); toast('测试消息已发送，请查看 Telegram', 'ok'); }
    catch (err) { toast('发送失败：' + err.message, 'err'); }
  });
  on('#central-token-generate', 'click', async () => { await centralTokenGenerate(false); });
  on('#central-token-rotate', 'click', async () => {
    const ok = await confirmModal('轮换令牌', '<p>轮换后旧令牌立即失效，已登记这台面板的主面板都要重新登记。确定吗？</p>', '轮换令牌', true);
    if (!ok) return;
    await centralTokenGenerate(true);
  });
  on('#central-token-revoke', 'click', async () => {
    const ok = await confirmModal('撤销令牌', '<p>撤销后任何主面板都连不进来，集中管理立即断开。确定吗？</p>', '撤销令牌', true);
    if (!ok) return;
    try { await apiPost('/api/v1/settings/central-token/revoke', {}); toast('令牌已撤销', 'ok'); reloadSettingsForm(); }
    catch (err) { toast('撤销失败：' + err.message, 'err'); }
  });
  on('#central-token-copy', 'click', (e) => { copyText($('#central-token-value').textContent, e.target); });
  // v1.4.27：通用订阅已退场，通用订阅卡片已撤（生成/轮换/撤销/到期/
  // 文件名按钮与三选一下拉都不在了），相关绑定一并撤掉；订阅对外域名
  // 与订阅路径在域名选项卡里，还在。
  on('#sub-public-domain-save', 'click', async () => { await saveSubPublicDomain(); });
  on('#sub-path-save', 'click', async () => { await saveSubPath(); });
  // 每用户端口段（v1.3.25）：限流订阅的独立转发从这里分配。
  on('#user-port-save', 'click', async () => {
    const start = Number($('#user-port-start').value) || 0;
    const end = Number($('#user-port-end').value) || 0;
    try {
      const r = await apiPost('/api/v1/settings/user-ports', { start, end });
      toast('已保存：' + (r.start || '') + '–' + (r.end || '') + '（已分配的转发不受影响，新分配才用新段）', 'ok');
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  // 中转倍率（v1.3.43）：与单落地倍率相乘，空着 = 1。
  on('#relay-multiplier-save', 'click', async () => {
    const mult = parseTrafficMultiplier($('#relay-multiplier'));
    if (mult == null) return;
    try {
      const r = await apiPost('/api/v1/settings/relay-multiplier', { multiplier: mult });
      toast('中转倍率已保存：×' + (r.relay_multiplier != null ? r.relay_multiplier : mult) + '（改完才按新倍率算，之前已记的用量不追溯）', 'ok');
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  // v1.4.27：新建订阅用户走弹窗（openSubUserModal），限流联动与“永久”
  // 勾选都在弹窗里现场绑；静态表单已撤，这里不再绑。
  // 面板 Logo（v1.3.20）
  on('#btn-logo-upload', 'click', async () => { await uploadLogo(); });
  on('#btn-logo-delete', 'click', async () => { await deleteLogo(); });
  // 登录页公告与签名（v1.3.21）
  on('#login-notice-save', 'click', async () => { await saveLoginNotice(); });
  on('#login-signature-save', 'click', async () => { await saveLoginSignature(); });
  // 列表搜索（v1.3.20）：订阅用户、审计日志、备份（落地列表在总览页接线，
  // 合并订阅在集中管理页接线）。
  wireListSearch('#sub-user-search', (q) => { subUserSearch = q; subUserPage = 1; loadSubUsers(); });
  wireListSearch('#audit-search', (q) => { auditSearch = q; auditPage = 1; loadAudit(); });
  wireListSearch('#sched-backup-search', (q) => { schedBackupSearch = q; schedBackupPage = 1; loadSchedBackups(); });
  // v1.4.27：通用订阅卡片已撤，通用订阅的复制/二维码/模式绑定一并撤掉；
  // 订阅用户的复制/二维码还在（#sub-user-once 保留）。
  on('#sub-user-create', 'click', async () => { await openSubUserModal(); });
  on('#sub-user-copy', 'click', (e) => { copyText(subLinkWithMode($('#sub-user-url-value').textContent, ''), e.target); });
  on('#sub-user-copy-clash', 'click', (e) => { copyText(subLinkWithMode($('#sub-user-url-value').textContent, 'clash'), e.target); });
  on('#sub-user-copy-plain', 'click', (e) => { copyText(subLinkWithMode($('#sub-user-url-value').textContent, 'plain'), e.target); });
  on('#sub-user-qr', 'click', async () => { await showSubQrModal('user'); });
  document.querySelectorAll('[data-gateway-type]').forEach((b) => b.addEventListener('click', async () => { await loadGatewayCode(b.dataset.gatewayType); }));
  // v1.4.78：复制/检测按钮只在网关弹窗里存在，打开弹窗后现场绑（见 loadGatewayCode）。
  on('#update-check', 'click', async () => {
    try {
      const r = await api('/api/v1/update/check');
      await reloadSettingsForm();
      toast(r.update_available ? '发现新版本 ' + (r.latest_version || '') : '已是最新版本', r.update_available ? undefined : 'ok');
    } catch (err) { toast('检查失败：' + err.message, 'err'); }
  });
  // 目标 agent 版本（v1.4.53）：保存时服务端当场去 GitHub 验 SHA，不通或
  // 版本不存在时 400、不存；成功后重填设置表单（输入框回显新值）。
  on('#agent-target-save', 'click', async () => {
    const v = ($('#agent-target-version').value || '').trim();
    try {
      const r = await apiPost('/api/v1/settings/target-agent-version', { version: v });
      toast(r.msg || '已保存', 'ok');
      await reloadSettingsForm();
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  // 内存看门狗（v1.4.75）：开关切一次就联动置灰数字框（值保留）；
  // 保存走新端点，越界（阈值 10–90 外、次数 1–10 外）后端回 400。
  // syncWatchdogInputs 在顶层（见 initSettings 上方），别再挪回内层。
  on('#wd-enabled', 'change', () => { syncWatchdogInputs(); });
  on('#wd-save', 'click', async () => {
    const st2 = $('#wd-status');
    try {
      const r = await apiPost('/api/v1/settings/watchdog', {
        enabled: !!($('#wd-enabled') || {}).checked,
        threshold_percent: parseInt(($('#wd-threshold').value || '35'), 10),
        consecutive: parseInt(($('#wd-consecutive').value || '3'), 10),
      });
      if (st2) st2.textContent = r.msg || '已保存';
      toast(r.msg || '已保存', 'ok');
      await reloadSettingsForm();
    } catch (err) {
      if (st2) st2.textContent = '保存失败：' + err.message;
      toast('保存失败：' + err.message, 'err');
    }
  });
  // 端口跳跃（v1.4.76，②）：全局默认段保存；格式不对（不是 起始-结束、
  // 越界、跨度 >10000）后端回 400，文案直接显示。
  on('#hp-save', 'click', async () => {
    const st2 = $('#hp-status');
    try {
      const r = await apiPost('/api/v1/settings/hop-ports', {
        hop_ports: (($('#hp-range') || {}).value || '').trim(),
      });
      if (st2) st2.textContent = r.msg || '已保存';
      toast(r.msg || '已保存', 'ok');
      await reloadSettingsForm();
    } catch (err) {
      if (st2) st2.textContent = '保存失败：' + err.message;
      toast('保存失败：' + err.message, 'err');
    }
  });
  // OSS 更新同步（v1.4.73）：保存配置（SecretKey 留空 = 不变）；同步是
  // 同步请求（先下后传约 170MB），成功后重填设置表单看上次同步时间。
  on('#up-oss-save', 'click', async () => {
    try {
      await apiPost('/api/v1/settings/update-oss', {
        enabled: $('#up-oss-enabled').checked,
        region: $('#up-oss-region').value,
        bucket: $('#up-oss-bucket').value.trim(),
        access_key: $('#up-oss-access').value.trim(),
        secret_key: $('#up-oss-secret').value,
        source_url: $('#up-oss-source').value.trim(),
      });
      $('#up-oss-secret').value = '';
      toast('OSS 同步设置已保存', 'ok');
      await reloadSettingsForm();
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  on('#up-oss-sync', 'click', async () => {
    try {
      const r = await apiPost('/api/v1/settings/update-oss/sync', {});
      toast(r.msg || '已同步到 OSS', 'ok');
      await reloadSettingsForm();
    } catch (err) { toast('同步失败：' + err.message, 'err'); }
  });
  // 自动定时备份设置（v1.3.6）
  on('#bk-save', 'click', async () => {
    try {
      await apiPost('/api/v1/settings/backup', { enabled: $('#bk-enabled').checked, time: $('#bk-time').value, keep: Number($('#bk-keep').value) });
      toast('自动备份设置已保存', 'ok'); loadSchedBackups();
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  on('#bk-now', 'click', async () => {
    try { await apiPost('/api/v1/scheduled-backups/now', {}); toast('备份已创建', 'ok'); loadSchedBackups(); }
    catch (err) { toast('备份失败：' + err.message, 'err'); }
  });
  // 异地备份（v1.3.11）
  on('#rb-pass-set', 'click', async () => {
    const np = $('#rb-passphrase').value;
    if (!np || np.length < 8) { toast('口令至少 8 位', 'err'); return; }
    try {
      const r = await apiPost('/api/v1/settings/remote-backup/passphrase', { old_passphrase: $('#rb-old-passphrase').value, new_passphrase: np });
      $('#rb-passphrase').value = ''; $('#rb-old-passphrase').value = '';
      toast(r.warn ? r.warn : '口令已设置', 'ok');
      renderRemoteBackupCard(r.remote_backup || {});
    } catch (err) { toast('设置失败：' + err.message, 'err'); }
  });
  on('#rb-pass-clear', 'click', async () => {
    const ok = await confirmModal('清除异地备份口令', '<p>清除后三个上传开关同时关闭，面板不再上传新备份。之前传上去的备份只要还记得口令，恢复时输口令照样解得开。确定清除吗？</p>', '清除口令', true);
    if (!ok) return;
    try { const r = await apiPost('/api/v1/settings/remote-backup/passphrase/clear', {}); toast('口令已清除', 'ok'); renderRemoteBackupCard(r.remote_backup || {}); }
    catch (err) { toast('清除失败：' + err.message, 'err'); }
  });
  on('#rb-save', 'click', async () => {
    try {
      const r = await apiPost('/api/v1/settings/remote-backup', {
        r2: { enabled: $('#rb-r2-enabled').checked, account_id: $('#rb-r2-account').value.trim(), bucket: $('#rb-r2-bucket').value.trim(), access_key: $('#rb-r2-access').value.trim(), secret_key: $('#rb-r2-secret').value, endpoint: $('#rb-r2-endpoint').value.trim() },
        qiniu: { enabled: $('#rb-qn-enabled').checked, region: $('#rb-qn-region').value, endpoint: $('#rb-qn-endpoint').value.trim(), bucket: $('#rb-qn-bucket').value.trim(), access_key: $('#rb-qn-access').value.trim(), secret_key: $('#rb-qn-secret').value },
        update: { enabled: $('#rb-up-enabled').checked, host: $('#rb-up-host').value.trim(), port: parseInt($('#rb-up-port').value, 10) || 0, username: $('#rb-up-username').value.trim(), directory: $('#rb-up-directory').value.trim() },
      });
      $('#rb-r2-secret').value = ''; $('#rb-qn-secret').value = '';
      toast('异地备份设置已保存', 'ok'); renderRemoteBackupCard(r.remote_backup || {});
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  on('#rb-r2-test', 'click', async () => {
    try { const r = await apiPost('/api/v1/remote-backup/test/r2', {}); toast(r.detail || '测试通过', 'ok'); }
    catch (err) { toast('测试失败：' + err.message, 'err'); }
  });
  on('#rb-qn-test', 'click', async () => {
    try { const r = await apiPost('/api/v1/remote-backup/test/qiniu', {}); toast(r.detail || '测试通过', 'ok'); }
    catch (err) { toast('测试失败：' + err.message, 'err'); }
  });
  on('#rb-up-keygen', 'click', async () => {
    const ok = await confirmModal('生成密钥对', '<p>面板会生成一对新的 Ed25519 密钥，私钥只存本机、绝不传出去。重新生成会让旧公钥同时失效，须把新公钥重新加到更新服务器 panel-backup 用户的 authorized_keys，再点“测试上传”。确定生成吗？</p>', '生成密钥对', true);
    if (!ok) return;
    try {
      const r = await apiPost('/api/v1/settings/remote-backup/update-server/keygen', {});
      renderUpdateServerKey(r.public_key || '', '');
      toast(r.warning || '密钥对已生成', 'ok');
    } catch (err) { toast('生成失败：' + err.message, 'err'); }
  });
  on('#rb-up-test', 'click', async () => {
    try {
      const r = await apiPost('/api/v1/remote-backup/test/update', {});
      toast(r.detail || '测试通过', 'ok');
      if (r.remote_backup) renderRemoteBackupCard(r.remote_backup);
    } catch (err) { toast('测试失败：' + err.message, 'err'); }
  });
  on('#export-btn', 'click', async () => {
    try {
      const res = await fetch('/api/v1/export');
      if (!res.ok) throw new Error('导出失败（HTTP ' + res.status + '）');
      const text = await res.text();
      downloadFile('zhexuexi-panel-export-' + new Date().toISOString().slice(0, 10) + '.json', text);
      toast('导出完成', 'ok');
    } catch (err) { toast(err.message, 'err'); }
  });
  on('#import-file', 'change', async (e) => {
    const file = e.target.files[0];
    if (!file) return;
    const text = await file.text();
    let data;
    try { data = JSON.parse(text); } catch (err) { $('#import-result').innerHTML = '<div class="error-box">文件不是合法的 JSON：' + esc(err.message) + '</div>'; e.target.value = ''; return; }
    if (!data.relay_conf && !data.config_toml && !data.state) {
      $('#import-result').innerHTML = '<div class="error-box">文件格式不正确：缺少 relay_conf / config_toml / state，不是面板导出的文件。</div>';
      e.target.value = ''; return;
    }
    const hasMig = !!data.migration_enc;
    const ok = await confirmModal('导入配置', '<p>导入会覆盖当前全部落地与设置（导入前会自动备份当前配置）。' + (hasMig ? '这份文件含迁移信封，订阅令牌、到期与限流随导入恢复，旧链接继续可用；导入时要输异地备份口令。' : '这份文件没设迁移口令，导入后旧订阅链接失效，要逐个轮换后重新发链接；密码与 Telegram Token 保持本机原值，不随导入走。') + '确定导入 <b>' + esc(file.name) + '</b> 吗？</p>', '确认导入', true);
    if (!ok) { e.target.value = ''; return; }
    if (hasMig) {
      const pass = await promptMigrationPassphrase();
      if (pass == null) { e.target.value = ''; return; }
      data.passphrase = pass;
    }
    try {
      const r = await apiPost('/api/v1/import', data);
      // v1.4.70：warn 只进展示（配置已写入生效），不翻 ok——审计缺口 10。
      $('#import-result').innerHTML = '<div class="ok-box">导入成功，realm 已重启并验过端口。' + ((r && r.notes && r.notes.length) ? esc(r.notes.join('；')) : '') + ((r && r.warn) ? '<br>注意：' + esc(r.warn) : '') + '</div>';
      toast('导入成功', 'ok'); loadOverview();
    } catch (err) { $('#import-result').innerHTML = '<div class="error-box">导入失败：' + esc(err.message) + '</div>'; }
    e.target.value = '';
  });
}
/* ---------- 更新面板：轮询等重启，完成后自动跳登录页 ---------- */
let updatePollTimer = null;
function stopUpdatePoll() { if (updatePollTimer) { clearInterval(updatePollTimer); updatePollTimer = null; } }
function pollUpdateDone(btn) {
  // 每 3 秒调一次 /api/v1/me（noAuthRedirect 豁免，自己判断状态）：
  // 200 = 旧面板还在跑，继续等；连不上（重启中）继续等；401 = 新面板已起来、旧会话失效，跳登录页。
  const started = Date.now();
  stopUpdatePoll();
  updatePollTimer = setInterval(async () => {
    if (Date.now() - started > 5 * 60 * 1000) {
      stopUpdatePoll();
      btn.disabled = false; btn.textContent = '更新面板';
      $('#update-box').innerHTML = '<div class="warn-box">更新超时，请手动刷新页面。<button class="btn sm" type="button" onclick="location.reload()">刷新页面</button></div>';
      return;
    }
    try {
      await api('/api/v1/me', {}, true);
    } catch (err) {
      const msg = String(err.message || '');
      if (msg.indexOf('401') >= 0 || msg.indexOf('未登录') >= 0) {
        stopUpdatePoll();
        btn.disabled = false; btn.textContent = '更新面板';
        showLogin();
        toast('更新完成，请重新登录', 'ok');
      }
      // 其他失败（连不上、面板重启中）继续等
    }
  }, 3000);
}
/* ---------- 机器监控告警设置（顶层 init：绝不写在别的函数里面） ---------- */
function initMonitorSettings() {
  on('#monitor-form', 'submit', async (e) => {
    e.preventDefault();
    const num = (id, def) => { const v = Number($(id).value); return v ? v : def; };
    const body = {
      disk_warn: num('#mon-disk-warn', 85), disk_crit: num('#mon-disk-crit', 95),
      mem_warn: num('#mon-mem-warn', 80), mem_crit: num('#mon-mem-crit', 90),
      cpu_warn: num('#mon-cpu-warn', 80), cpu_crit: num('#mon-cpu-crit', 95),
      interval_min: num('#mon-interval', 5),
    };
    if (body.disk_warn >= body.disk_crit || body.mem_warn >= body.mem_crit || body.cpu_warn >= body.cpu_crit) {
      toast('警告阈值必须小于严重阈值，请检查后重填', 'err'); return;
    }
    try {
      await apiPost('/api/v1/settings/monitor', body);
      toast('监控设置已保存，立即生效', 'ok');
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
}
/* ---------- 延迟探测设置（顶层 init：绝不写在别的函数里面） ---------- */
function initLatencySettings() {
  on('#latency-form', 'submit', async (e) => {
    e.preventDefault();
    const interval = Number($('#lat-interval').value) || 5;
    if (interval < 1 || interval > 60) { toast('探测间隔请填 1–60 分钟', 'err'); return; }
    try {
      await apiPost('/api/v1/settings/latency', { enabled: $('#lat-enabled').checked, interval_min: interval });
      toast('延迟探测设置已保存，立即生效', 'ok');
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
}
function initUpdatePoll() {
  on('#update-apply', 'click', async () => {
    const ok = await confirmModal('更新面板', '<p>更新只重启面板自己，不动 realm，正在用的节点不断线。更新完自动跳到登录页重新登录。确定更新吗？</p>', '开始更新');
    if (!ok) return;
    const btn = $('#update-apply');
    btn.disabled = true; btn.textContent = '正在更新…';
    $('#update-box').innerHTML = '<div class="info-box">正在更新，面板重启后会自动跳到登录页，请稍候…</div>';
    try {
      await apiPost('/api/v1/update/apply', {});
      pollUpdateDone(btn);
    } catch (err) {
      btn.disabled = false; btn.textContent = '更新面板';
      $('#update-box').innerHTML = '';
      toast('更新失败：' + err.message, 'err');
    }
  });
}
// 自动定时备份列表（v1.3.6）：恢复/删除/下载，恢复前弹确认（会覆盖当前配置并重启 realm）。
// v1.4.70：每行加“下载”按钮（审计缺口 1：之前完整备份离不开本机）。
let schedBackupPage = 1, schedBackupSearch = ''; // v1.3.20：备份列表分页与搜索
async function loadSchedBackups() {
  const wrap = $('#sched-backup-list');
  if (!wrap) return;
  try {
    const r = await api('/api/v1/scheduled-backups');
    const list = r.backups || [];
    const last = $('#bk-last');
    if (last) last.textContent = r.last_backup ? '上次备份：' + fmtDate(r.last_backup.ts) + '（' + (r.last_backup.label || '') + '）' : '还没有定时备份。';
    if (!list.length) { wrap.innerHTML = '<div class="empty">暂无定时备份。</div>'; return; }
    // v1.3.20：备份列表搜索（时间/类型/编号，分页前先过滤）+ 分页（每页 20 条）。
    const filtered = list.filter((b) => matchSubText(schedBackupSearch, [fmtDate(b.ts), b.label, b.id]));
    if (!filtered.length) { wrap.innerHTML = '<div class="empty">没有匹配的备份，换个关键词试试。</div>'; return; }
    const pg = paginate(filtered, schedBackupPage);
    schedBackupPage = pg.cur;
    wrap.innerHTML = pg.slice.map((b) =>
      '<div class="kv"><span>' + esc(fmtDate(b.ts)) + '<br><span class="small">' + esc(b.label || '') + ' · ' + (b.size != null ? (b.size / 1024).toFixed(1) + ' KB' : '') + (b.has_migration_enc ? ' · 可整机迁移' : (b.migration_enc_missing ? ' · 未设迁移口令，换机需重发链接' : '')) + '</span></span>' +
      '<span><button class="btn secondary sm" type="button" data-restore-sbk="' + esc(b.id) + '" data-mig-enc="' + (b.has_migration_enc ? '1' : '') + '">恢复</button> ' +
      '<button class="btn secondary sm" type="button" data-dl-sbk="' + esc(b.id) + '">下载</button> ' +
      '<button class="btn secondary sm" type="button" data-del-sbk="' + esc(b.id) + '">删除</button></span></div>').join('') +
      pagerHtml(pg.total, pg.cur, pg.totalPages, 'schedbackup');
    if (pg.totalPages > 1 || pg.total > 10) wirePager(wrap, 'schedbackup', pg.cur, pg.totalPages, (p) => { schedBackupPage = p; loadSchedBackups(); });
    $$('[data-restore-sbk]', wrap).forEach((btn) => btn.addEventListener('click', async () => {
      // v1.3.29：含迁移信封的备份恢复前先弹口令框；口令错整单失败、当前配置不动。
      const hasMig = btn.dataset.migEnc === '1';
      const ok = await confirmModal('恢复定时备份', '<p>恢复会用这份备份覆盖当前配置并重启 realm；恢复后不在备份里的订阅用户会被移除。' + (hasMig ? '这份备份含迁移信封，订阅令牌、到期与限流随备份恢复，旧链接继续可用。' : '这份备份没设迁移口令，恢复后旧订阅链接失效，要逐个轮换后重新发链接。') + '确定恢复吗？</p>', '恢复备份', true);
      if (!ok) return;
      let pass = '';
      if (hasMig) {
        pass = await promptMigrationPassphrase();
        if (pass == null) return;
      }
      try {
        const r = await apiPost('/api/v1/scheduled-backups/' + encodeURIComponent(btn.dataset.restoreSbk) + '/restore', { passphrase: pass });
        // v1.4.70：warn 只进展示（配置已写入生效），不翻 ok——审计缺口 10。
        toast('备份已恢复' + (r && r.notes && r.notes.length ? '：' + r.notes.join('；') : '') + (r && r.warn ? '；注意：' + r.warn : ''), 'ok'); loadOverview();
      }
      catch (e) { toast('恢复失败：' + e.message, 'err'); }
    }));
    $$('[data-dl-sbk]', wrap).forEach((btn) => btn.addEventListener('click', async () => {
      // v1.4.70：下载定时备份（审计缺口 1）。fetch 走同源 cookie 鉴权，
      // 下来的就是备份 JSON 原文，文件名与本机备份文件同名，导入时可直接选它。
      try {
        const res = await fetch('/api/v1/scheduled-backups/' + encodeURIComponent(btn.dataset.dlSbk) + '/download');
        if (!res.ok) throw new Error('下载失败（HTTP ' + res.status + '）');
        const text = await res.text();
        downloadFile(btn.dataset.dlSbk + '.json', text);
        toast('已下载 ' + btn.dataset.dlSbk + '.json', 'ok');
      } catch (e) { toast(e.message, 'err'); }
    }));
    $$('[data-del-sbk]', wrap).forEach((btn) => btn.addEventListener('click', async () => {
      const ok = await confirmModal('删除定时备份', '<p>确定删除这份定时备份吗？删了找不回来。</p>', '删除', true);
      if (!ok) return;
      try { await api('/api/v1/scheduled-backups/' + encodeURIComponent(btn.dataset.delSbk), { method: 'DELETE' }); toast('已删除', 'ok'); loadSchedBackups(); }
      catch (e) { toast('删除失败：' + e.message, 'err'); }
    }));
  } catch (e) { wrap.innerHTML = '<div class="empty">定时备份列表不可用：' + esc(e.message) + '</div>'; }
}
/* ---------- 异地备份（v1.3.11） ---------- */
// renderRemoteBackupCard 设置页回填：口令状态、三个目的地的开关与字段、
// 上次上传状态；开启的目的地拉远程列表。SecretKey 与更新服务器私钥从不回填（留空 = 不变）。
function renderRemoteBackupCard(rb) {
  rb = rb || {};
  const ps = $('#rb-pass-status');
  if (ps) ps.textContent = rb.passphrase_set ? '口令已设置。这个口令同时是迁移口令：设了口令后备份才含订阅令牌与迁移信封，换机恢复不用重发链接。换口令在上面填新口令与旧口令；清除口令会同时关闭三个上传开关，旧备份仍可用旧口令恢复。' : '还没设置异地备份口令。设了口令后备份才能整机迁移（换机不用重发链接）；没设口令的备份换机要逐个轮换令牌。';
  const r2 = rb.r2 || {}, qn = rb.qiniu || {}, up = rb.update || {};
  const set = (id, v) => { const el = $(id); if (el) el.value = v || ''; };
  const chk = (id, v) => { const el = $(id); if (el) el.checked = !!v; };
  chk('#rb-r2-enabled', r2.enabled); set('#rb-r2-account', r2.account_id); set('#rb-r2-bucket', r2.bucket);
  set('#rb-r2-access', r2.access_key); set('#rb-r2-endpoint', r2.endpoint_override);
  chk('#rb-qn-enabled', qn.enabled); set('#rb-qn-bucket', qn.bucket); set('#rb-qn-access', qn.access_key);
  set('#rb-qn-endpoint', qn.endpoint_override);
  const qnr = $('#rb-qn-region'); if (qnr) qnr.value = qn.region || 'cn-east-1';
  const st2 = $('#rb-r2-status'); if (st2) st2.textContent = r2.last_status ? '上次上传：' + r2.last_status : '';
  const stq = $('#rb-qn-status'); if (stq) stq.textContent = qn.last_status ? '上次上传：' + qn.last_status : '';
  if (r2.enabled) loadRemoteList('r2'); else { const w = $('#rb-r2-list'); if (w) w.innerHTML = ''; }
  if (qn.enabled) loadRemoteList('qiniu'); else { const w = $('#rb-qn-list'); if (w) w.innerHTML = ''; }
  chk('#rb-up-enabled', up.enabled); set('#rb-up-host', up.host); set('#rb-up-port', up.port || ''); set('#rb-up-username', up.username); set('#rb-up-directory', up.directory);
  renderUpdateServerKey(up.public_key || '', up.host_key_fingerprint || '');
  const stu = $('#rb-up-status'); if (stu) stu.textContent = up.last_status ? '上次上传：' + up.last_status : '';
  if (up.enabled) loadRemoteList('update'); else { const w = $('#rb-up-list'); if (w) w.innerHTML = ''; }
}
// renderUpdateServerKey 更新服务器密钥回显：公钥（带复制按钮）＋服务器
// 主机密钥指纹。私钥绝不回显——它只存本机 config.json。
function renderUpdateServerKey(pub, fingerprint) {
  const w = $('#rb-up-key');
  if (!w) return;
  if (!pub) { w.textContent = '还没生成密钥对，先点“生成密钥对”。'; return; }
  w.innerHTML = '公钥（加到更新服务器 panel-backup 用户的 authorized_keys）：<br><code>' + esc(pub) + '</code> <button class="btn secondary sm" type="button" id="rb-up-copy-key">复制公钥</button>' +
    (fingerprint ? '<br>服务器主机密钥指纹：' + esc(fingerprint) : '<br>服务器主机密钥：还没确认，点“测试上传”后记录。');
  on('#rb-up-copy-key', 'click', async () => {
    try { await navigator.clipboard.writeText(pub); toast('公钥已复制', 'ok'); }
    catch (e) { toast('复制失败，请手动选中复制', 'err'); }
  });
}
// loadRemoteList 远程备份列表：每行恢复（弹口令框）与下载（原样下 .enc）。
// v1.3.13：每行标出来源（R2/七牛云/更新服务器），和本机备份列表区分开。
let remoteListPage = { r2: 1, qiniu: 1, update: 1 }; // v1.4.35（P1-8）：远程备份列表各源当前页
async function loadRemoteList(kind) {
  const wrap = $(kind === 'r2' ? '#rb-r2-list' : kind === 'update' ? '#rb-up-list' : '#rb-qn-list');
  if (!wrap) return;
  const srcTag = kind === 'r2' ? 'R2' : kind === 'update' ? '更新服务器' : '七牛云';
  try {
    const r = await api('/api/v1/remote-backup/list/' + kind);
    const list = r.objects || [];
    if (!list.length) { wrap.innerHTML = '<div class="empty">远程没有备份。</div>'; return; }
    // v1.4.35（P1-8）：远程备份列表超过 20 条时分页（每页条数走全站统一选择）。
    const pgRemote = paginateSize(list, remoteListPage[kind] || 1, storedPageSize());
    remoteListPage[kind] = pgRemote.cur;
    wrap.innerHTML = pgRemote.slice.map((o) =>
      '<div class="kv"><span><span class="tag">' + srcTag + '</span> ' + esc(o.key) + '<br><span class="small">' + (o.last_modified ? esc(fmtDate(o.last_modified)) + ' · ' : '') + (o.size != null ? (o.size / 1024).toFixed(1) + ' KB' : '') + '</span></span>' +
      '<span><button class="btn secondary sm" type="button" data-rb-restore="' + esc(o.key) + '" data-rb-dest="' + kind + '">恢复</button> ' +
      '<button class="btn secondary sm" type="button" data-rb-download="' + esc(o.key) + '" data-rb-dest="' + kind + '">下载</button></span></div>').join('') + pagerHtml(pgRemote.total, pgRemote.cur, pgRemote.totalPages, kind === 'r2' ? 'rbr2' : kind === 'update' ? 'rbup' : 'rbqn');
    $$('[data-rb-restore]', wrap).forEach((btn) => btn.addEventListener('click', async () => {
      const pass = await promptRemotePassphrase();
      if (pass == null) return;
      try {
        await apiPost('/api/v1/remote-backup/restore/' + btn.dataset.rbDest + '/' + encodeURIComponent(btn.dataset.rbRestore), { passphrase: pass });
        toast('备份已恢复', 'ok'); loadOverview();
      } catch (e) { toast('恢复失败：' + e.message, 'err'); }
    }));
    $$('[data-rb-download]', wrap).forEach((btn) => btn.addEventListener('click', async () => {
      try {
        const res = await fetch('/api/v1/remote-backup/download/' + btn.dataset.rbDest + '/' + encodeURIComponent(btn.dataset.rbDownload));
        if (!res.ok) throw new Error('下载失败（HTTP ' + res.status + '）');
        const blob = await res.blob();
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob); a.download = btn.dataset.rbDownload; a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 5000);
        toast('已下载 ' + btn.dataset.rbDownload, 'ok');
      } catch (e) { toast(e.message, 'err'); }
    }));
    if (pgRemote.totalPages > 1 || pgRemote.total > 10) wirePager(wrap, kind === 'r2' ? 'rbr2' : kind === 'update' ? 'rbup' : 'rbqn', pgRemote.cur, pgRemote.totalPages, (p) => { remoteListPage[kind] = p; loadRemoteList(kind); });
  } catch (e) { wrap.innerHTML = '<div class="empty">远程列表不可用：' + esc(e.message) + '</div>'; }
}
// promptRemotePassphrase 恢复远程备份时弹口令框：确认返回口令，取消返回 null。
// v1.3.29：标题与提示可覆盖，迁移信封恢复复用同一口令框。
function promptRemotePassphrase(title, hint) {
  return new Promise((resolve) => {
    const m = openModal('<h2>' + esc(title || '恢复远程备份') + '</h2><div><p>' + esc(hint || '这份备份是加密的，恢复要输口令。如果是换口令之前传的，请输旧口令。') + '</p>' +
      '<label for="rb-restore-pass">口令</label><input id="rb-restore-pass" type="password" autocomplete="new-password" placeholder="异地备份口令"></div>' +
      '<div class="btn-row"><button class="btn danger" id="rb-restore-ok" type="button">恢复备份</button>' +
      '<button class="btn secondary" id="rb-restore-cancel" type="button">取消</button></div>');
    if (!m) { resolve(null); return; }
    const input = $('#rb-restore-pass', m);
    if (input) input.focus();
    onIn(m, '#rb-restore-ok', 'click', () => { const v = input ? input.value : ''; closeModal(); resolve(v); });
    onIn(m, '#rb-restore-cancel', 'click', () => { closeModal(); resolve(null); });
  });
}
// promptMigrationPassphrase 恢复含迁移信封的备份时弹口令框：确认返回口令，取消返回 null。
function promptMigrationPassphrase() {
  return promptRemotePassphrase('恢复备份：输入迁移口令', '这份备份含迁移信封（登录密码、TOTP、令牌密钥等），恢复要输异地备份口令。口令错了整单失败，当前配置不动。');
}
/* ---------- 通用前端分页（审计/端口表/各列表共用） ---------- */
const PAGE_SIZE = 20;
// 每页条数选择（v1.4.35，P1-8）：10/20/50/100，全站列表共用一个 localStorage 键记住；
// paginate() 默认就用这个值，节点列表与落地卡片各有自己的条数（不走它）。
const PAGE_SIZE_KEY = 'zhexuexi-panel-page-size';
const PAGE_SIZE_OPTIONS = [10, 20, 50, 100];
function storedPageSize() {
  try { const v = Number(localStorage.getItem(PAGE_SIZE_KEY)); return PAGE_SIZE_OPTIONS.indexOf(v) !== -1 ? v : 20; } catch (e) { return 20; }
}
function savePageSize(v) {
  if (PAGE_SIZE_OPTIONS.indexOf(v) === -1) return;
  try { localStorage.setItem(PAGE_SIZE_KEY, String(v)); } catch (e) { /* 存不了就每次回 20 */ }
}
// 跳页输入钳制：非数字返回 null（调用方给轻提示），小于 1 取 1，大于总页数取总页数
function clampPage(v, totalPages) {
  const p = parseInt(v, 10);
  if (isNaN(p)) return null;
  if (p < 1) return 1;
  if (p > totalPages) return totalPages;
  return p;
}
// 对前端列表切页：返回当前页切片 + 总数/总页数/钳制后的当前页（总页数变少、当前页越界时自动落到最后一页）
function paginate(list, page, size) {
  const total = list.length;
  const per = Math.max(1, Number(size) || storedPageSize());
  const totalPages = Math.max(1, Math.ceil(total / per));
  const cur = Math.min(Math.max(page || 1, 1), totalPages);
  return { slice: list.slice((cur - 1) * per, cur * per), total, totalPages, cur, per };
}
// 分页条 HTML：总页数 ≤1 时返回空串（不显示）。ns 是命名空间（audit/ports/overview…），
// 区分同一页里多个分页条的 data-<ns>-page 与 <ns>-jump。
function pagerHtml(total, cur, totalPages, ns, opts) {
  const showSize = !(opts && opts.suppressSize);
  const size = (opts && opts.size) || storedPageSize();
  if (totalPages <= 1 && !(showSize && total > 10)) return '';
  // 最多显示 5 个页码，当前页前后各留 2 个
  let start = Math.max(1, Math.min(cur - 2, totalPages - 4)), end = Math.min(totalPages, start + 4);
  if (end - start < 4) start = Math.max(1, end - 4);
  let nums = '';
  for (let p = start; p <= end; p++) nums += '<button class="btn sm' + (p === cur ? ' active' : '') + '" type="button" data-' + ns + '-page="' + p + '"' + (p === cur ? ' disabled' : '') + '>' + p + '</button>';
  // v1.4.35（P1-8）：每页条数选择（10/20/50/100），存在 localStorage 里；节点列表与
  // 落地卡片各有自己的条数控制，调 pagerHtml 时传 { suppressSize: true } 不重复画。
  const sizeHtml = showSize ? '<label class="pager-size">每页 <select id="' + ns + '-size" data-' + ns + '-size aria-label="每页条数">' + PAGE_SIZE_OPTIONS.map((v) => '<option value="' + v + '"' + (v === size ? ' selected' : '') + '>' + v + '</option>').join('') + '</select> 条</label>' : '';
  return '<div class="pager"><span class="pager-info">共 ' + total + ' 条，第 ' + cur + ' / ' + totalPages + ' 页</span>' + sizeHtml +
    '<button class="btn sm" type="button" data-' + ns + '-page="prev"' + (cur <= 1 ? ' disabled' : '') + '>上一页</button>' + nums +
    '<button class="btn sm" type="button" data-' + ns + '-page="next"' + (cur >= totalPages ? ' disabled' : '') + '>下一页</button>' +
    '<span class="pager-jump">跳至 <input id="' + ns + '-jump" class="pager-input" type="number" min="1" max="' + totalPages + '" value="' + cur + '" aria-label="页码"> 页 <button class="btn sm" type="button" id="' + ns + '-jump-btn">跳转</button></span></div>';
}
// 绑定分页条事件：onPage(页码) 由调用方接（通常是重新渲染该列表）。只在 totalPages > 1 时调用。
function wirePager(wrap, ns, cur, totalPages, onPage, onSize) {
  $$('[data-' + ns + '-page]', wrap).forEach((b) => b.addEventListener('click', () => {
    const v = b.dataset[ns + 'Page'];
    onPage(v === 'prev' ? cur - 1 : v === 'next' ? cur + 1 : Number(v));
  }));
  const doJump = () => {
    const inp = $('#' + ns + '-jump', wrap);
    const p = clampPage(inp.value, totalPages);
    if (p === null) { toast('请输入有效页码', 'err'); inp.value = cur; return; }
    if (p === cur) { inp.value = cur; return; }
    onPage(p);
  };
  onIn(wrap, '#' + ns + '-jump-btn', 'click', doJump);
  onIn(wrap, '#' + ns + '-jump', 'keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); doJump(); } });
  // v1.4.35（P1-8）：每页条数选择——没给 onSize 的列表用默认行为（记住条数、回第 1 页重渲染，
  // 重渲染时 paginate() 会读到新条数）；审计等服务端分页的列表自己传 onSize。
  const sizeSel = wrap.querySelector('[data-' + ns + '-size]');
  if (sizeSel) sizeSel.addEventListener('change', () => {
    const v = Number(sizeSel.value);
    if (onSize) { onSize(v); return; }
    savePageSize(v);
    onPage(1);
  });
}
let auditPage = 1;
let auditPageSize = storedPageSize(); // v1.4.35（P1-8）：审计统一成 20 条（与其它列表同一档）；条数选择改了就记到全站 localStorage
let auditSearch = ''; // v1.3.20：审计日志搜索关键词（服务端按 q 过滤）
async function loadAudit(page) {
  if (page) auditPage = page;
  const wrap = $('#audit-list');
  try {
    const q = auditSearch || '';
    const r = await api('/api/v1/audit?page=' + auditPage + '&page_size=' + auditPageSize + (q ? '&q=' + encodeURIComponent(q) : ''));
    const entries = r.entries || [];
    const total = r.total || 0, totalPages = r.total_pages || 0, cur = r.page || auditPage;
    if (!total) { wrap.innerHTML = '<div class="empty">暂无审计记录。</div>'; return; }
    let html = '<div class="table-wrap"><table><thead><tr><th>时间</th><th>用户</th><th>操作</th><th>对象</th><th>结果</th></tr></thead><tbody>' +
      entries.map((en) => '<tr><td>' + esc(fmtDate(en.ts)) + '</td><td>' + esc(en.user || '') + '</td><td>' + esc(en.action || '') + '</td><td>' + esc(en.target || '') + '</td><td>' + esc(en.result || '') + (en.detail ? '<br><span class="small">' + esc(en.detail) + '</span>' : '') + '</td></tr>').join('') + '</tbody></table></div>';
    html += pagerHtml(total, cur, totalPages, 'audit');
    wrap.innerHTML = html;
    if (totalPages > 1 || total > 10) wirePager(wrap, 'audit', cur, totalPages, (p) => loadAudit(p), (v) => { auditPageSize = v; savePageSize(v); auditPage = 1; loadAudit(); });
  } catch (e) { wrap.innerHTML = '<div class="empty">审计日志不可用：' + esc(e.message) + '</div>'; }
}

/* ---------- 端口管理 ---------- */
let firewallPage = 1;
async function loadFirewall(page) {
  if (page) firewallPage = page;
  const st = $('#firewall-status'), rules = $('#firewall-rules');
  try {
    const r = await api('/api/v1/firewall');
    if (!r.available) {
      st.innerHTML = '<div class="warn-box">防火墙不可用：' + esc(r.note || '本机未安装或未启用 ufw，端口管理不可用。请先在服务器上安装并启用 ufw。') + '</div>';
      rules.innerHTML = '<div class="empty">ufw 不可用，无法列出已开放端口。</div>';
      return;
    }
    st.innerHTML = '<div class="info-box">ufw 状态：' + (r.active ? '已启用' : '未启用') + '。' + esc(r.note || '只管本机防火墙（ufw），云厂商安全组还得去控制台开。') + '</div>';
    const list = r.rules || [];
    if (!list.length) rules.innerHTML = '<div class="empty">当前没有已开放的端口规则。</div>';
    else {
      const pg = paginate(list, firewallPage);
      firewallPage = pg.cur;
      rules.innerHTML = '<div class="table-wrap"><table><thead><tr><th>端口</th><th>协议</th><th>动作</th><th></th></tr></thead><tbody>' +
        pg.slice.map((ru) => '<tr><td>' + esc(ru.port) + '</td><td>' + esc(ru.proto || 'tcp') + '</td><td>' + esc(ru.action || 'allow') + '</td>' +
          '<td><button class="btn danger sm" type="button" data-close-fw="' + esc(ru.port) + '" data-proto="' + esc(ru.proto || 'tcp') + '">关闭</button></td></tr>').join('') + '</tbody></table></div>' +
        pagerHtml(pg.total, pg.cur, pg.totalPages, 'firewall');
      $$('[data-close-fw]', rules).forEach((b) => b.addEventListener('click', async () => {
        const ok = await confirmModal('关闭端口', '<p>确定关闭端口 <b>' + esc(b.dataset.closeFw) + '/' + esc(b.dataset.proto) + '</b> 吗？关闭后该端口的入站访问会被拦截。</p>', '关闭端口', true);
        if (!ok) return;
        try { await apiPost('/api/v1/firewall', { action: 'close', port: Number(b.dataset.closeFw), proto: b.dataset.proto }); toast('端口已关闭', 'ok'); loadFirewall(); }
        catch (e) { toast('关闭失败：' + e.message, 'err'); }
      }));
      if (pg.totalPages > 1 || pg.total > 10) wirePager(rules, 'firewall', pg.cur, pg.totalPages, (p) => loadFirewall(p));
    }
  } catch (e) {
    st.innerHTML = '<div class="error-box">端口管理加载失败：' + esc(e.message) + '</div>';
  }
}
function initFirewall() {
  // v1.4.35（§3.8／§4.6）：端口管理页与服务页“端口占用”互指——点这里跳服务页并打开端口占用选项卡。
  on('#fw-goto-ports', 'click', () => { goto('service'); showServiceTab('ports'); });
  on('#fw-one-form', 'submit', async (e) => {
    e.preventDefault();
    const port = Number($('#fw-port').value);
    if (!port || port < 1 || port > 65535) { toast('端口请填 1–65535', 'err'); return; }
    try { await apiPost('/api/v1/firewall', { action: 'allow', port, proto: $('#fw-proto').value }); toast('端口 ' + port + ' 已放行', 'ok'); loadFirewall(); }
    catch (err) { toast('放行失败：' + err.message, 'err'); }
  });
  on('#fw-range-form', 'submit', async (e) => {
    e.preventDefault();
    const from = Number($('#fw-from').value), to = Number($('#fw-to').value);
    if (!from || !to || from < 1 || to > 65535 || from > to) { toast('请填写正确的端口范围（起始 ≤ 结束，1–65535）', 'err'); return; }
    if (to - from > 1000) { toast('范围过大（超过 1000 个端口），请缩小范围', 'err'); return; }
    try { await apiPost('/api/v1/firewall', { action: 'allow-range', from, to, proto: $('#fw-range-proto').value }); toast('端口范围 ' + from + '–' + to + ' 已放行', 'ok'); loadFirewall(); }
    catch (err) { toast('放行失败：' + err.message, 'err'); }
  });
  on('#fw-open-all', 'click', async () => {
    const ok = await confirmModal('一键开放全部端口', '<p><b>⚠️ 高风险操作：</b>将放行全部入站端口，所有端口都会暴露，包括 SSH 等服务端口，可能被扫描攻击。</p><p>建议只在需要时使用，用完立即「一键恢复只开必要端口」。确定继续吗？</p>', '我明白，全部开放', true);
    if (!ok) return;
    try { await apiPost('/api/v1/firewall', { action: 'open-all', confirm: true }); toast('已开放全部端口，请用完尽快恢复', 'ok'); loadFirewall(); }
    catch (err) { toast('操作失败：' + err.message, 'err'); }
  });
  on('#fw-restore', 'click', async () => {
    const ok = await confirmModal('恢复只开必要端口', '<p>将只保留必要端口：面板端口 + 各落地监听端口 + 22（SSH），其余全部关闭。确定吗？</p>', '恢复');
    if (!ok) return;
    try { await apiPost('/api/v1/firewall', { action: 'restore-default' }); toast('已恢复只开必要端口', 'ok'); loadFirewall(); }
    catch (err) { toast('操作失败：' + err.message, 'err'); }
  });
}

/* ---------- 流量（纯 Canvas 折线图） ---------- */
let trafficRange = 'day';
let trafficLanding = null;
let trafficChartState = null; // v1.4.35（P2-9）：最近一次画出的折线图点列与几何（悬停取点用）
async function loadTrafficPage() {
  try {
    const s = await api('/api/v1/status');
    landingsCache = s.landings || [];
    const sel = $('#traffic-landing');
    if (!landingsCache.length) {
      sel.innerHTML = '';
      $('#traffic-summary').innerHTML = '<div class="empty">还没有落地节点，无法统计流量。</div>';
      drawChart([], '暂无数据');
      return;
    }
    // v1.4.35（P1-8）：落地多（>10 个）时选择器上方出现搜索框，按名称／地址过滤选项；
    // 当前选中的落地即使被过滤掉也保留在选项里，不丢选择。
    const searchWrap = $('#traffic-landing-search-wrap');
    const showSearch = landingsCache.length > 10;
    if (searchWrap) { searchWrap.classList.toggle('hidden', !showSearch); searchWrap.hidden = !showSearch; }
    const renderLandingOptions = (q) => {
      const filtered = landingsCache.filter((l) => matchSubText(q, [displayNameOf(l), l.landing]));
      let opts = filtered;
      if (trafficLanding && !filtered.some((l) => l.index === trafficLanding)) {
        const cur = landingsCache.find((l) => l.index === trafficLanding);
        if (cur) opts = [cur].concat(filtered);
      }
      sel.innerHTML = opts.map((l) => '<option value="' + l.index + '">' + esc(displayNameOf(l)) + '</option>').join('');
      sel.value = String(trafficLanding);
    };
    if (!trafficLanding || !landingsCache.some((l) => l.index === trafficLanding)) trafficLanding = landingsCache[0].index;
    renderLandingOptions('');
    wireListSearch('#traffic-landing-search', (q) => renderLandingOptions(q));
    sel.onchange = () => { trafficLanding = Number(sel.value); loadTrafficData(); };
    // 填充限制表单默认值
    const l = landingsCache.find((x) => x.index === trafficLanding);
    if (l && l.traffic) {
      $('#limit-bytes-gb').value = Math.round((l.traffic.limit_bytes || 0) / 1073741824);
      $('#limit-mode').value = l.traffic.limit_mode || 'total';
      $('#limit-speed').value = l.speed_limit_mbps || 0;
      syncTrafficLimitForm();
    }
    loadTrafficData();
  } catch (e) {
    $('#traffic-summary').innerHTML = '<div class="error-box">流量页加载失败：' + esc(e.message) + '</div>';
  }
}
async function loadTrafficData() {
  const box = $('#traffic-summary'), warn = $('#traffic-unavailable');
  warn.classList.add('hidden');
  try {
    const r = await api('/api/v1/traffic?landing_index=' + trafficLanding + '&range=' + trafficRange);
    if (r.available === false) {
      warn.textContent = '流量统计不可用：本机无 iptables / nftables，无法统计流量。请在服务器上安装 iptables 或 nftables 后再试。';
      warn.classList.remove('hidden');
      drawChart([], '流量统计不可用');
      const sum = r.summary || {};
      box.innerHTML = trafficSummaryHtml(sum, trafficLanding);
      return;
    }
    const series = r.series || [];
    drawChart(series, trafficRange === 'day' ? '最近 24 小时（按小时）' : trafficRange === 'month' ? '最近 30 天（按天）' : '累计');
    box.innerHTML = trafficSummaryHtml(r.summary || {}, trafficLanding);
  } catch (e) {
    // v1.4.35（P2-9，第 3 批遗留）：catch 里不再调 drawChart——jsdom 没 canvas 时
    // 第一次抛错、catch 里第二次抛错会变成未处理 rejection；失败时只留错误提示，
    // 图上保留上一次的数据。
    box.innerHTML = '<div class="error-box">流量加载失败：' + esc(e.message) + '</div>';
  }
}
function trafficSummaryHtml(sum, landingIndex) {
  const l = landingsCache.find((x) => x.index === landingIndex);
  const pct = Number(sum.pct) || 0;
  const cls = pct >= 100 ? 'bad' : pct >= 80 ? 'warn' : '';
  let h = '<div class="grid cols-4">' +
    statCard('今日上行', fmtBytes(sum.today_up), '今日下行 ' + fmtBytes(sum.today_down)) +
    statCard('本月上行', fmtBytes(sum.month_up), '本月下行 ' + fmtBytes(sum.month_down)) +
    statCard('累计上行', fmtBytes(sum.total_up), '累计下行 ' + fmtBytes(sum.total_down)) +
    statCard('已用 / 上限', (sum.limit_bytes ? pct + '%' : '不限'), sum.limit_bytes ? fmtBytes(sum.used_bytes || 0) + ' / ' + fmtBytes(sum.limit_bytes) : fmtBytes(sum.used_bytes || 0) + ' 已用') +
    '</div>';
  if (sum.limit_bytes) {
    h += '<div style="margin-top:12px"><div class="bar-row"><span>用量（' + (sum.limit_mode === 'monthly' ? '按月' : '总量') + '）</span><span>' + pct + '%</span></div><div class="bar"><i class="' + cls + '" style="width:' + Math.min(100, pct) + '%"></i></div></div>';
    if (pct >= 100) h += '<div class="error-box">流量已用完，节点已停用（停用原因：流量用完）。请「续量」恢复。</div>';
    else if (pct >= 80) h += '<div class="warn-box">流量已用 ' + pct + '%，接近上限，请留意续量。</div>';
  }
  if (l && l.disabled && l.disabled_reason) h += '<div class="error-box">当前已停用，原因：' + esc(disabledReasonText(l.disabled_reason)) + '。' + (l.disabled_reason.indexOf('traffic') >= 0 ? '请续量；' : '') + (l.disabled_reason.indexOf('expired') >= 0 ? '请续期；' : '') + '两者都到了就两个都要续。</div>';
  else if (l && l.expiry) { const d = daysLeftText(l.expiry); h += '<div class="info-box">到期：' + esc(d.text) + (l.expiry ? '（' + esc(fmtDate(l.expiry)) + '）' : '') + '。到期与流量是“或”的关系，哪个先到节点就停用。</div>'; }
  return h;
}
/* ---------- 流量看板（v1.4.84，管理面板） ---------- */
// 范围开关管整页：四张卡的高亮、三张排行的排序与数值都跟着切换；
// 趋势图始终画近 7 天，不随范围开关变（h193）。
let dashData = null;
let dashRange = 'week'; // today | week | period | total（默认近7天，样图同款）
let dashChartTarget = { kind: 'all', key: '', label: '全部流量' };
let dashUserPage = 1, dashNodePage = 1, dashInboundPage = 1;

async function loadTrafficDash() {
  const wrap = $('#trafficdash-body');
  if (!wrap) return;
  try {
    dashData = await api('/api/v1/traffic/dashboard');
    // 目标行没了（比如用户删了）就回全部流量。
    if (dashChartTarget.kind !== 'all' && !dashFindTargetRow(dashChartTarget)) {
      dashChartTarget = { kind: 'all', key: '', label: '全部流量' };
    }
    renderTrafficDash();
  } catch (e) {
    wrap.innerHTML = '<div class="error-box">流量看板加载失败：' + esc(e.message || String(e)) + '</div>';
  }
}

function dashFindTargetRow(t) {
  if (!dashData) return null;
  if (t.kind === 'user') return (dashData.users || []).find((r) => r.key === t.key) || null;
  if (t.kind === 'node') return (dashData.nodes || []).find((r) => String(r.id) === String(t.key)) || null;
  if (t.kind === 'inbound') return (dashData.inbounds || []).find((r) => (r.node_id + ':' + r.tag) === t.key) || null;
  return null;
}

// 排行值：所选范围的上下行合计；本期档节点／入站按本期分桶（各用户
// 本期用量之和）排。
function dashRangeVal(r, range, kind) {
  if (kind === 'node') {
    if (range === 'today') return r.direct_today + r.relay_today;
    if (range === 'week') return r.direct_week + r.relay_week;
    if (range === 'period') return (r.direct_period || 0) + (r.relay_period || 0);
    return r.direct_total + r.relay_total;
  }
  if (kind === 'inbound') {
    if (range === 'today') return r.up_today + r.down_today;
    if (range === 'week') return r.up_week + r.down_week;
    if (range === 'period') return (r.up_period || 0) + (r.down_period || 0);
    return r.up_total + r.down_total;
  }
  if (range === 'today') return r.up_today + r.down_today;
  if (range === 'week') return r.up_week + r.down_week;
  if (range === 'period') return (r.up_period || 0) + (r.down_period || 0);
  return r.up_total + r.down_total;
}
function dashSortRows(rows, range, kind) {
  return rows.slice().sort((a, b) => {
    const d = dashRangeVal(b, range, kind) - dashRangeVal(a, range, kind);
    if (d !== 0) return d;
    return String(a.name || a.tag || '').localeCompare(String(b.name || b.tag || ''), 'zh');
  });
}

// 看板汇总卡（一点就切范围；infoBtn 按调用处写字面量，见 renderTrafficDash）。
function dashCardHtml(k, label, infoBtn, v, range) {
  const up = v ? v.up || 0 : 0, down = v ? v.down || 0 : 0;
  return '<div class="card dash-card' + (range === k ? ' sel' : '') + '" role="button" tabindex="0" data-dash-range="' + k + '" aria-pressed="' + (range === k) + '">' +
    '<div class="stat-label">' + esc(label) + ' ' + infoBtn + '</div>' +
    '<div class="stat-num" style="font-size:22px">' + esc(fmtBytes(up + down)) + '</div>' +
    '<div class="small">上行 ' + esc(fmtBytes(up)) + ' · 下行 ' + esc(fmtBytes(down)) + '</div></div>';
}
function renderTrafficDash() {
  const wrap = $('#trafficdash-body');
  if (!wrap || !dashData) return;
  const d = dashData;
  const st = d.status || {};
  // ---------- 状态条 ----------
  let statusHtml = '<div class="info-box">节点在线 ' + (st.nodes_online || 0) + '/' + (st.nodes_total || 0) +
    ' · 远程面板在线 ' + (st.remotes_online || 0) + '/' + (st.remotes_total || 0);
  if (st.update_available) {
    statusHtml += ' · 发现新版本 v' + esc(String(st.latest_version || '')) +
      ' <button type="button" class="btn sm" data-dash-goto-settings>去设置页检查更新</button>';
  }
  statusHtml += '</div>';
  // ---------- 范围开关 ----------
  const ranges = [['today', '今日'], ['week', '近7天'], ['period', '本期'], ['total', '累计']];
  let rangeHtml = '<div class="traffic-tabs" role="tablist" aria-label="时间范围">' +
    ranges.map(([k, label]) => '<button type="button" class="traffic-tab" role="tab" aria-selected="' + (dashRange === k) + '" data-dash-range="' + k + '">' + label + '</button>').join('') +
    '</div>';
  // ---------- 四张卡 ----------
  // “!”按钮按卡片逐个写字面量（1478 测试按字面量数按钮、按字面量
  // data-info 覆盖 INFO_NOTES；循环里拼变量会被静态计数漏掉）。
  const c = d.cards || {};
  let cardsHtml = '<div class="grid cols-4" style="margin-top:12px">' +
    dashCardHtml('today', '今日', '<button type="button" class="info-btn" data-info="h189" aria-label="查看说明">!</button>', c.today, dashRange) +
    dashCardHtml('week', '近7天', '<button type="button" class="info-btn" data-info="h190" aria-label="查看说明">!</button>', c.week, dashRange) +
    dashCardHtml('period', '本期', '<button type="button" class="info-btn" data-info="h191" aria-label="查看说明">!</button>', c.period, dashRange) +
    dashCardHtml('total', '累计', '<button type="button" class="info-btn" data-info="h192" aria-label="查看说明">!</button>', c.total, dashRange) +
    '</div>';
  // ---------- 趋势图 ----------
  const tRow = dashFindTargetRow(dashChartTarget);
  let dates = (d.trend && d.trend.dates) || [], ups = (d.trend && d.trend.up) || [], downs = (d.trend && d.trend.down) || [];
  if (tRow) { ups = tRow.daily_up || ups; downs = tRow.daily_down || downs; }
  const sumUp = ups.reduce((a, b) => a + b, 0), sumDown = downs.reduce((a, b) => a + b, 0);
  let chartHtml = '<div class="card" style="margin-top:12px"><div class="card-title">近 7 天趋势 · ' + esc(dashChartTarget.label) +
    ' <button type="button" class="info-btn" data-info="h193" aria-label="查看说明">!</button>' +
    (dashChartTarget.kind !== 'all' ? ' <button type="button" class="btn sm" data-dash-back-all>回到全部流量</button>' : '') + '</div>' +
    '<div class="small" style="margin-bottom:8px"><span style="color:#2B7FFF">— 上行</span>　<span style="color:#14b8a6">— 下行</span>　近 7 天合计 ' + esc(fmtBytes(sumUp + sumDown)) + '（上行 ' + esc(fmtBytes(sumUp)) + ' · 下行 ' + esc(fmtBytes(sumDown)) + '）</div>' +
    dashChartSVG(dates, ups, downs) + '</div>';
  // ---------- 三张排行 ----------
  const users = dashSortRows(d.users || [], dashRange, 'user');
  const nodes = dashSortRows(d.nodes || [], dashRange, 'node');
  const inbounds = dashSortRows(d.inbounds || [], dashRange, 'inbound');
  let h = statusHtml + rangeHtml + cardsHtml + chartHtml;
  h += '<div class="card" style="margin-top:12px"><div class="card-title">按用户 <button type="button" class="info-btn" data-info="h194" aria-label="查看说明">!</button></div>' +
    '<div class="table-wrap"><table><thead><tr><th>#</th><th>用户</th><th>档位</th><th>上行</th><th>下行</th><th>合计</th><th class="dash-share">占比</th></tr></thead><tbody>';
  const uPage = paginate(users, dashUserPage, subTreeStoredPageSize());
  dashUserPage = uPage.cur;
  const uTotal = users.reduce((a, r) => a + dashRangeVal(r, dashRange, 'user'), 0);
  uPage.slice.forEach((r, i) => {
    const idx = (uPage.cur - 1) * uPage.per + i + 1;
    const val = dashRangeVal(r, dashRange, 'user');
    const pct = uTotal > 0 ? (100 * val / uTotal) : 0;
    let up, down;
    if (dashRange === 'today') { up = r.up_today; down = r.down_today; }
    else if (dashRange === 'week') { up = r.up_week; down = r.down_week; }
    else if (dashRange === 'period') { up = r.up_period; down = r.down_period; }
    else { up = r.up_total; down = r.down_total; }
    h += '<tr class="dash-row' + (dashChartTarget.kind === 'user' && dashChartTarget.key === r.key ? ' sel' : '') + '" data-dash-target="user:' + esc(r.key) + '" style="cursor:pointer"><td>' + idx + '</td><td>' + esc(r.name || r.key) +
      (r.key.indexOf('ims:') === 0 ? ' <span class="small">合并订阅</span>' : '') + '</td><td>' + esc(r.plan || '—') + '</td>' +
      '<td>' + esc(fmtBytes(up || 0)) + '</td><td>' + esc(fmtBytes(down || 0)) + '</td><td>' + esc(fmtBytes(val)) + '</td>' +
      '<td class="dash-share"><div class="bar" style="display:inline-block;vertical-align:middle;width:80px;height:8px;margin:0"><i style="width:' + Math.min(100, pct).toFixed(1) + '%;background:var(--accent)"></i></div> ' + pct.toFixed(1) + '%</td></tr>';
  });
  h += '</tbody></table></div>' + pagerHtml(uPage.total, uPage.cur, uPage.totalPages, 'dashuser', { size: subTreeStoredPageSize() }) + '</div>';
  h += '<div class="card" style="margin-top:12px"><div class="card-title">按节点 <button type="button" class="info-btn" data-info="h195" aria-label="查看说明">!</button></div>' +
    '<div class="table-wrap"><table><thead><tr><th>#</th><th>节点</th><th>直连</th><th>中转</th><th>合计</th></tr></thead><tbody>';
  const nPage = paginate(nodes, dashNodePage, subTreeStoredPageSize());
  dashNodePage = nPage.cur;
  nPage.slice.forEach((r, i) => {
    const idx = (nPage.cur - 1) * nPage.per + i + 1;
    const val = dashRangeVal(r, dashRange, 'node');
    let direct, relay;
    if (dashRange === 'today') { direct = r.direct_today; relay = r.relay_today; }
    else if (dashRange === 'week') { direct = r.direct_week; relay = r.relay_week; }
    else if (dashRange === 'period') { direct = r.direct_period; relay = r.relay_period; }
    else { direct = r.direct_total; relay = r.relay_total; }
    const relayText = (r.has_relay && r.relay_known) ? fmtBytes(relay || 0) : '—';
    h += '<tr class="dash-row' + (dashChartTarget.kind === 'node' && String(dashChartTarget.key) === String(r.id) ? ' sel' : '') + '" data-dash-target="node:' + esc(String(r.id)) + '" style="cursor:pointer"><td>' + idx + '</td><td>' + esc(r.name || '') + '<div class="small">' + esc(r.sub || '') + '</div></td>' +
      '<td>' + esc(fmtBytes(direct || 0)) + '</td><td>' + esc(relayText) + '</td><td>' + esc(fmtBytes(val)) + '</td></tr>';
  });
  h += '</tbody></table></div>' + pagerHtml(nPage.total, nPage.cur, nPage.totalPages, 'dashnode', { size: subTreeStoredPageSize() }) + '</div>';
  h += '<div class="card" style="margin-top:12px"><div class="card-title">按入站 <button type="button" class="info-btn" data-info="h194" aria-label="查看说明">!</button></div>' +
    '<div class="table-wrap"><table><thead><tr><th>#</th><th>入站</th><th>所属节点</th><th>上行</th><th>下行</th><th>合计</th></tr></thead><tbody>';
  const bPage = paginate(inbounds, dashInboundPage, subTreeStoredPageSize());
  dashInboundPage = bPage.cur;
  bPage.slice.forEach((r, i) => {
    const idx = (bPage.cur - 1) * bPage.per + i + 1;
    const val = dashRangeVal(r, dashRange, 'inbound');
    let up, down;
    if (dashRange === 'today') { up = r.up_today; down = r.down_today; }
    else if (dashRange === 'week') { up = r.up_week; down = r.down_week; }
    else if (dashRange === 'period') { up = r.up_period; down = r.down_period; }
    else { up = r.up_total; down = r.down_total; }
    h += '<tr class="dash-row' + (dashChartTarget.kind === 'inbound' && dashChartTarget.key === (r.node_id + ':' + r.tag) ? ' sel' : '') + '" data-dash-target="inbound:' + esc(r.node_id + ':' + r.tag) + '" style="cursor:pointer"><td>' + idx + '</td><td>' + esc(r.tag) + '<div class="small">' + esc(r.proto || '') + (r.detail ? ' · ' + esc(r.detail) : '') + '</div></td><td>' + esc(r.node_name || '') + '</td>' +
      '<td>' + esc(fmtBytes(up || 0)) + '</td><td>' + esc(fmtBytes(down || 0)) + '</td><td>' + esc(fmtBytes(val)) + '</td></tr>';
  });
  h += '</tbody></table></div>' + pagerHtml(bPage.total, bPage.cur, bPage.totalPages, 'dashinbound', { size: subTreeStoredPageSize() }) + '</div>';
  h += '<p class="small" style="margin-top:12px">7 天数据自 ' + esc(d.history_started || d.today || '') + ' 起记录，未满 7 天时不完整；“今日”与“近7天”在上线初期会小于真实用量；节点与入站的本期自本版上线起开始攒，刚升级后会小于真实值；用户表的本期与累计不受影响。</p>';
  wrap.innerHTML = h;
  // ---------- 接线 ----------
  // 注意：onIn 只绑第一个匹配的元素（on 是单元素绑定，不是委托），
  // 范围开关（4 个 tab＋4 张卡）与排行行（多行）必须逐个绑，不能用 onIn。
  $$('[data-dash-range]', wrap).forEach((el) => el.addEventListener('click', (e) => {
    if (e.target.closest('.info-btn')) return; // 点“!”只看说明，不切范围
    const k = el.dataset.dashRange;
    if (k === dashRange) return;
    dashRange = k; dashUserPage = 1; dashNodePage = 1; dashInboundPage = 1;
    renderTrafficDash();
  }));
  $$('.dash-card[data-dash-range]', wrap).forEach((el) => el.addEventListener('keydown', (e) => {
    if ((e.key === 'Enter' || e.key === ' ') && !e.target.closest('.info-btn')) {
      e.preventDefault();
      const k = el.dataset.dashRange;
      if (k !== dashRange) { dashRange = k; dashUserPage = 1; dashNodePage = 1; dashInboundPage = 1; renderTrafficDash(); }
    }
  }));
  $$('[data-dash-target]', wrap).forEach((el) => el.addEventListener('click', (e) => {
    if (e.target.closest('.info-btn')) return;
    const v = el.dataset.dashTarget;
    const [kind, ...rest] = v.split(':');
    const key = rest.join(':');
    const row = dashFindTargetRow({ kind, key });
    if (!row) return;
    const label = kind === 'user' ? (row.name || row.key) : kind === 'node' ? (row.name || '') : (row.tag + '（' + (row.node_name || '') + '）');
    dashChartTarget = { kind, key, label };
    renderTrafficDash();
  }));
  onIn(wrap, '[data-dash-back-all]', 'click', () => {
    dashChartTarget = { kind: 'all', key: '', label: '全部流量' };
    renderTrafficDash();
  });
  onIn(wrap, '[data-dash-goto-settings]', 'click', () => goto('settings'));
  wirePager(wrap, 'dashuser', uPage.cur, uPage.totalPages, (p) => { dashUserPage = p; renderTrafficDash(); });
  wirePager(wrap, 'dashnode', nPage.cur, nPage.totalPages, (p) => { dashNodePage = p; renderTrafficDash(); });
  wirePager(wrap, 'dashinbound', bPage.cur, bPage.totalPages, (p) => { dashInboundPage = p; renderTrafficDash(); });
}

// 内联 SVG 双线趋势图（上行蓝、下行青绿，样图同款配色；画布老流量页
// 用 canvas，新看板用 SVG，免得再写一套悬停取点）。
function dashChartSVG(dates, ups, downs) {
  const W = 720, H = 260, PL = 52, PR = 14, PT = 16, PB = 30;
  const n = Math.max(dates.length, 1);
  const max = Math.max(1, ...ups, ...downs);
  const x = (i) => PL + (W - PL - PR) * (n <= 1 ? 0.5 : i / (n - 1));
  const y = (v) => PT + (H - PT - PB) * (1 - v / max);
  const pts = (arr) => arr.map((v, i) => x(i).toFixed(1) + ',' + y(v).toFixed(1)).join(' ');
  let g = '';
  for (let k = 0; k <= 3; k++) {
    const gv = max * k / 3, gy = y(gv);
    g += '<line x1="' + PL + '" y1="' + gy.toFixed(1) + '" x2="' + (W - PR) + '" y2="' + gy.toFixed(1) + '" style="stroke:var(--border)"/>' +
      '<text x="' + (PL - 6) + '" y="' + (gy + 4).toFixed(1) + '" text-anchor="end" font-size="11" style="fill:var(--muted)">' + esc(fmtBytes(gv)) + '</text>';
  }
  let xl = '';
  dates.forEach((d, i) => {
    xl += '<text x="' + x(i).toFixed(1) + '" y="' + (H - 8) + '" text-anchor="middle" font-size="11" style="fill:var(--muted)">' + esc(d) + '</text>';
  });
  const area = (arr, color) => '<polygon points="' + x(0).toFixed(1) + ',' + (H - PB) + ' ' + pts(arr) + ' ' + x(n - 1).toFixed(1) + ',' + (H - PB) + '" fill="' + color + '" fill-opacity="0.08"/>';
  const line = (arr, color) => '<polyline points="' + pts(arr) + '" fill="none" stroke="' + color + '" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>';
  const dots = (arr, color, name) => arr.map((v, i) => '<circle cx="' + x(i).toFixed(1) + '" cy="' + y(v).toFixed(1) + '" r="3.5" fill="' + color + '"><title>' + esc(dates[i] || '') + ' ' + name + ' ' + esc(fmtBytes(v)) + '</title></circle>').join('');
  return '<svg viewBox="0 0 ' + W + ' ' + H + '" style="width:100%;height:auto;display:block" role="img" aria-label="近 7 天流量趋势">' +
    g + area(ups, '#2B7FFF') + area(downs, '#14b8a6') + line(ups, '#2B7FFF') + line(downs, '#14b8a6') +
    dots(ups, '#2B7FFF', '上行') + dots(downs, '#14b8a6', '下行') + xl + '</svg>';
}
/* ---------- 订阅转换（v1.4.85，独立工具页） ---------- */
// 解析只在浏览器里做：粘贴内容与导入文件从不上传——文件只在页面里
// 用 FileReader 读、就地解析；订阅链接由服务端代拉（浏览器直接拉会
// 被跨域拦住），内容只在内存里过一遍、服务端原样交回浏览器再解析。
// 三种格式按客户端 subscription_parser.dart 同款顺序嗅探：
// sing-box JSON → base64/明文链接列表 → Clash YAML。

// 宽松 base64 解码：补齐 =、同时接受标准与 url-safe 两种字母表。
// TextDecoder/TextEncoder 在 jsdom 里没有（真实浏览器里有），
// 没有时用 escape/unescape 退路做 UTF-8 编解码。
function scUtf8ToBytes(s) {
  if (typeof TextEncoder !== 'undefined') return new TextEncoder().encode(String(s || ''));
  const bin = unescape(encodeURIComponent(String(s || '')));
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return bytes;
}
function scBytesToUtf8(bytes) {
  if (typeof TextDecoder !== 'undefined') {
    try { return new TextDecoder('utf-8', { fatal: true }).decode(bytes); } catch (e) { return null; }
  }
  let bin = '';
  bytes.forEach((b) => { bin += String.fromCharCode(b); });
  try { return decodeURIComponent(escape(bin)); } catch (e) { return null; }
}
function scB64decodeLoose(s) {
  const t = String(s || '').trim().replace(/\s+/g, '');
  if (!t) return null;
  const norm = t.replace(/-/g, '+').replace(/_/g, '/');
  const pad = norm.length % 4;
  let bin;
  try { bin = window.atob(pad ? norm + '='.repeat(4 - pad) : norm); } catch (e) { return null; }
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return scBytesToUtf8(bytes);
}
function scB64encode(s) {
  const bytes = scUtf8ToBytes(s);
  let bin = '';
  bytes.forEach((b) => { bin += String.fromCharCode(b); });
  return window.btoa(bin);
}
function scIsHtml(content) {
  const t = String(content || '').trim().toLowerCase();
  return t.startsWith('<!doctype') || t.startsWith('<html');
}
function scDetectFormat(content) {
  const t = String(content || '').trim();
  if (t.startsWith('{')) return 'singbox';
  if (t.indexOf('proxies:') !== -1) return 'clash';
  return 'linklist';
}
function scUriDecode(s) { try { return decodeURIComponent(s || ''); } catch (e) { return s || ''; } }

// 解析单条节点链接（只取展示、去重、检测要的字段；导出时链接列表
// 的行用原链接改名、Clash/sing-box 的行用字段重拼，见 scFinalLink；
// VMess 例外：改名改 JSON 里 ps，不拼 #）。
// 成功 {node}；格式不对 {error}；不认识的协议 {passthrough, proto}。
function scParseLink(line) {
  const raw = String(line || '').trim();
  const m = raw.match(/^([a-zA-Z0-9]+):\/\/(.*)$/);
  if (!m) return { error: '不是节点链接' };
  const scheme = m[1].toLowerCase();
  const KNOWN = ['vless', 'trojan', 'ss', 'vmess', 'hysteria2', 'hy2', 'tuic', 'anytls', 'socks5', 'socks'];
  if (KNOWN.indexOf(scheme) === -1) return { passthrough: true, proto: scheme };
  try {
    if (scheme === 'vmess') return scParseVmessLink(raw);
    if (scheme === 'ss') return scParseSsLink(raw);
    const u = new URL(raw);
    const host = u.hostname;
    const port = Number(u.port) || 0;
    if (!host || !port) return { error: '链接里没有地址或端口' };
    const node = {
      name: scUriDecode(u.hash.slice(1)), proto: scheme === 'hy2' ? 'hysteria2' : scheme === 'socks' ? 'socks5' : scheme,
      host, port, cred: scUriDecode(u.username || ''), user: scUriDecode(u.password ? '' : ''),
    };
    if (scheme === 'tuic') {
      if (!u.username || !u.password) return { error: 'tuic 链接里没有 uuid 或密码' };
      node.cred = scUriDecode(u.username) + ':' + scUriDecode(u.password);
    }
    if ((scheme === 'vless' || scheme === 'trojan' || scheme === 'anytls' || scheme === 'hysteria2' || scheme === 'hy2') && !node.cred) {
      return { error: '链接里没有凭证' };
    }
    if (scheme === 'socks5' || scheme === 'socks') node.user = scUriDecode(u.username || '');
    return { node };
  } catch (e) {
    return { error: '链接格式不对' };
  }
}
function scParseVmessLink(raw) {
  const b64 = raw.slice('vmess://'.length).split('#')[0].split('?')[0].trim();
  const frag = raw.indexOf('#') !== -1 ? scUriDecode(raw.slice(raw.indexOf('#') + 1)) : '';
  const json = scB64decodeLoose(b64);
  if (!json) return { error: 'vmess 链接解码失败' };
  let j;
  try { j = JSON.parse(json); } catch (e) { return { error: 'vmess 链接解码失败' }; }
  const host = j.add || '', port = Number(j.port) || 0;
  if (!host || !port) return { error: '链接里没有地址或端口' };
  return { node: { name: j.ps || frag, proto: 'vmess', host, port, cred: j.id || '', user: '' } };
}
function scParseSsLink(raw) {
  // 三种写法：ss://base64(method:password)@host:port#name、
  // ss://base64(method:password@host:port)#name、ss:base64(method:password@host:port)。
  const frag = raw.indexOf('#') !== -1 ? scUriDecode(raw.slice(raw.indexOf('#') + 1)) : '';
  const noFrag = raw.indexOf('#') !== -1 ? raw.slice(0, raw.indexOf('#')) : raw;
  let host = '', port = 0, cred = '', method = '';
  const splitMP = (mp) => {
    const c = mp.indexOf(':');
    if (c > 0) { method = mp.slice(0, c); cred = mp.slice(c + 1); } else cred = mp;
  };
  if (noFrag.startsWith('ss://')) {
    let u;
    try { u = new URL(noFrag); } catch (e) { return { error: '链接格式不对' }; }
    if (u.username) {
      // SIP002：userinfo 可能是 base64 的 method:password
      splitMP(scB64decodeLoose(u.username) || scUriDecode(u.username));
      host = u.hostname; port = Number(u.port) || 0;
    } else if (u.host) {
      // 传统形式：host 位置是整段 base64
      const decoded = scB64decodeLoose(u.host.replace(/=+$/, ''));
      if (decoded) {
        const at = decoded.lastIndexOf('@');
        if (at >= 0) {
          splitMP(decoded.slice(0, at));
          const hp = decoded.slice(at + 1).split(':');
          host = hp[0] || ''; port = Number(hp[1]) || 0;
        }
      }
      if (!port) { host = u.hostname; port = Number(u.port) || 0; }
    }
  } else {
    // Opaque 形式 ss:base64(method:password@host:port)
    const decoded = scB64decodeLoose(noFrag.slice(3).replace(/=+$/, ''));
    if (!decoded) return { error: 'ss 链接解码失败' };
    const at = decoded.lastIndexOf('@');
    if (at < 0) return { error: 'ss 链接格式不对' };
    splitMP(decoded.slice(0, at));
    const hp = decoded.slice(at + 1).split(':');
    host = hp[0] || ''; port = Number(hp[1]) || 0;
  }
  if (!host || !port) return { error: '链接里没有地址或端口' };
  return { node: { name: frag, proto: 'ss', host, port, cred, user: '', method } };
}

// 去重：协议／服务器／端口／凭据全相同才算重复（样图 h198 同款口径）。
function scDupKey(n) {
  return (n.proto || '') + '|' + String(n.host || '').toLowerCase() + '|' + (n.port || 0) + '|' + (n.cred || '') + (n.user ? '|' + n.user : '');
}
function scMarkDup(node, seen) {
  const k = node.dupKey || scDupKey(node);
  node.dupKey = k;
  if (seen.has(k)) node.duplicate = true;
  else { seen.add(k); node.duplicate = false; }
  return node;
}

// 解析 base64／明文链接列表：正文不含 :// 时先当 base64 解一次，
// 解不开就按明文行解析（与客户端 parseLinkList 同款）。
function scParseLinkList(text) {
  let body = String(text);
  if (body.indexOf('://') === -1) {
    const decoded = scB64decodeLoose(body);
    if (decoded) body = decoded;
  }
  const nodes = [];
  let failed = 0;
  const seen = new Set();
  body.split(/\r?\n/).forEach((line) => {
    const raw = line.trim();
    if (!raw) return;
    const r = scParseLink(raw);
    if (r.passthrough) {
      nodes.push(scMarkDup({ name: raw, proto: (r.proto || 'unknown').toUpperCase(), host: '', port: 0, link: raw, parsed: false, fail: '未解析、原样导出', dupKey: 'raw|' + raw }, seen));
      return;
    }
    if (r.error) { failed++; return; }
    const node = r.node;
    node.link = raw; node.parsed = true; node.fail = '';
    nodes.push(scMarkDup(node, seen));
  });
  return { format: 'linklist', nodes, failed };
}

// YAML 子集解析（只够读 Clash proxies 列表）：缩进定层级，key: value
// 平铺映射，- 开头的列表，嵌套块只读映射；引号、行内注释、flow 列表
// [a, b] 都处理；锚点、块标量、复杂流式写法不支持，遇上就抛错。
function scYamlScalar(v) {
  let s = String(v == null ? '' : v).trim();
  if (s === '') return '';
  if (s.startsWith('[') && s.endsWith(']')) {
    return s.slice(1, -1).split(',').map((x) => scYamlScalar(x.trim())).filter((x) => x !== '');
  }
  if (s.length >= 2 && s[0] === '"' && s[s.length - 1] === '"') {
    try { return JSON.parse(s); } catch (e) { return s.slice(1, -1); }
  }
  if (s.length >= 2 && s[0] === "'" && s[s.length - 1] === "'") return s.slice(1, -1).replace(/''/g, "'");
  const hash = s.indexOf(' #');
  if (hash !== -1) s = s.slice(0, hash).trim();
  if (s === 'true') return true;
  if (s === 'false') return false;
  if (s === 'null' || s === '~') return null;
  if (/^-?\d+$/.test(s) || /^-?\d+\.\d+$/.test(s)) return Number(s);
  return s;
}
function scYamlSplitKey(text) {
  const m = String(text).match(/^([A-Za-z0-9_.-]+):\s*(.*)$/);
  return m ? { key: m[1], value: m[2] } : null;
}
function scYamlParse(text) {
  const lines = [];
  String(text).split(/\r?\n/).forEach((ln) => {
    if (!ln.trim() || ln.trim().startsWith('#')) return;
    lines.push({ indent: ln.length - ln.replace(/^\s+/, '').length, text: ln.trim() });
  });
  let pos = 0;
  function parseBlock(minIndent) {
    if (pos >= lines.length) return null;
    const ind = lines[pos].indent;
    if (ind < minIndent) return null;
    if (lines[pos].text.startsWith('- ') || lines[pos].text === '-') return parseList(ind);
    return parseMap(ind);
  }
  function parseList(indent) {
    const out = [];
    while (pos < lines.length && lines[pos].indent === indent && (lines[pos].text.startsWith('- ') || lines[pos].text === '-')) {
      const itemText = lines[pos].text === '-' ? '' : lines[pos].text.slice(2);
      pos++;
      if (!itemText) { out.push(parseBlock(indent + 1)); continue; }
      const kv = scYamlSplitKey(itemText);
      if (kv) {
        const obj = {};
        obj[kv.key] = scYamlScalarOrBlock(kv.value, indent + 1);
        if (pos < lines.length && lines[pos].indent > indent && !lines[pos].text.startsWith('- ')) {
          const rest = parseMap(lines[pos].indent);
          if (rest) Object.assign(obj, rest);
        }
        out.push(obj);
      } else {
        out.push(scYamlScalar(itemText));
      }
    }
    return out;
  }
  function parseMap(indent) {
    const out = {};
    while (pos < lines.length && lines[pos].indent === indent && !lines[pos].text.startsWith('- ')) {
      const kv = scYamlSplitKey(lines[pos].text);
      if (!kv) throw new Error('YAML 格式不对：' + lines[pos].text.slice(0, 40));
      pos++;
      out[kv.key] = scYamlScalarOrBlock(kv.value, indent + 1);
    }
    return out;
  }
  function scYamlScalarOrBlock(value, childIndent) {
    if (value !== '') return scYamlScalar(value);
    const v = parseBlock(childIndent);
    return v === null ? '' : v;
  }
  const doc = parseBlock(0);
  if (doc === null || typeof doc !== 'object' || Array.isArray(doc)) throw new Error('YAML 顶层不是映射');
  return doc;
}
function scFirst(v) {
  if (Array.isArray(v)) { for (let i = 0; i < v.length; i++) { if (v[i] !== '' && v[i] != null) return String(v[i]); } return ''; }
  return v == null ? '' : String(v);
}
// Clash proxy → 节点字段（字段口径与客户端 _nodeFromClashProxy 同款）。
function scNodeFromClashProxy(p) {
  const type = String(p.type || '').toLowerCase();
  const proto = { vless: 'vless', vmess: 'vmess', trojan: 'trojan', ss: 'ss', socks5: 'socks5', hysteria2: 'hysteria2', tuic: 'tuic', anytls: 'anytls' }[type];
  if (!proto) return null;
  const name = p.name, server = p.server, port = Number(p.port);
  if (!name || !server || !port) return null;
  let cred = '';
  if (proto === 'vless' || proto === 'vmess') cred = p.uuid || '';
  else if (proto === 'tuic') cred = (p.uuid && p.password) ? p.uuid + ':' + p.password : '';
  else cred = p.password || '';
  if (!cred) return null;
  const tls = proto === 'anytls' || proto === 'hysteria2' || proto === 'tuic' || proto === 'trojan' || p.tls === true;
  let sni = p.servername || '';
  if (!sni && (proto === 'anytls' || proto === 'hysteria2' || proto === 'tuic' || proto === 'trojan')) sni = p.sni || '';
  const wsOpts = (p['ws-opts'] && typeof p['ws-opts'] === 'object') ? p['ws-opts'] : {};
  const headers = (wsOpts.headers && typeof wsOpts.headers === 'object') ? wsOpts.headers : {};
  const grpcOpts = (p['grpc-opts'] && typeof p['grpc-opts'] === 'object') ? p['grpc-opts'] : {};
  const realityOpts = (p['reality-opts'] && typeof p['reality-opts'] === 'object') ? p['reality-opts'] : null;
  // REALITY 块不完整（有 reality-opts 但没 public-key）按失败计，不静默降级。
  if (realityOpts && !realityOpts['public-key']) return null;
  return {
    name: String(name), proto, host: String(server), port, cred: String(cred),
    user: p.username ? String(p.username) : '', tls, sni: String(sni || ''),
    network: String(p.network || 'tcp'), wsPath: String(wsOpts.path || ''),
    wsHost: String(headers.Host || headers.host || ''), method: String(p.cipher || ''),
    flow: String(p.flow || ''), fp: String(p.fingerprint || ''),
    reality: !!(realityOpts && realityOpts['public-key']),
    pbk: String((realityOpts && realityOpts['public-key']) || ''),
    sid: String((realityOpts && realityOpts['short-id']) || ''),
    alpn: scFirst(p.alpn), cc: String(p['congestion-controller'] || p.congestion_control || ''),
    hop: (proto === 'hysteria2' || proto === 'tuic') ? String(p.hop_ports || '') : '',
    obfs: String(p.obfs || ''), obfsPassword: String(p['obfs-password'] || ''),
    grpc: String(grpcOpts['grpc-service-name'] || ''),
  };
}
function scParseClash(text) {
  let doc;
  try { doc = scYamlParse(text); } catch (e) { return { error: 'Clash YAML 解析失败：' + (e.message || String(e)) }; }
  const proxies = doc && doc.proxies;
  if (!Array.isArray(proxies)) return { error: 'Clash YAML 没有 proxies 数组' };
  const nodes = [];
  let failed = 0;
  const seen = new Set();
  proxies.forEach((p) => {
    if (!p || typeof p !== 'object' || Array.isArray(p)) { failed++; return; }
    const n = scNodeFromClashProxy(p);
    if (!n) {
      failed++;
      nodes.push({ name: (p.name ? String(p.name) : '(未知节点)'), proto: (p.type ? String(p.type).toUpperCase() : 'UNKNOWN'), host: p.server ? String(p.server) : '', port: Number(p.port) || 0, link: '', parsed: false, fail: '解析失败', duplicate: false });
      return;
    }
    n.built = true; n.parsed = true; n.fail = '';
    n.link = scBuildLink(n);
    nodes.push(scMarkDup(n, seen));
  });
  return { format: 'clash', nodes, failed };
}
// sing-box 出站 → 节点字段（字段口径与客户端 _nodeFromSingboxOutbound 同款）。
function scNodeFromSingboxOutbound(ob) {
  const type = String(ob.type || '').toLowerCase();
  if (['selector', 'urltest', 'direct', 'block', 'dns'].indexOf(type) !== -1) return 'skip';
  const proto = { vless: 'vless', vmess: 'vmess', trojan: 'trojan', shadowsocks: 'ss', socks: 'socks5', hysteria2: 'hysteria2', tuic: 'tuic', anytls: 'anytls' }[type];
  if (!proto) return null;
  const tag = ob.tag, server = ob.server, port = Number(ob.server_port);
  if (!tag || !server || !port) return null;
  let cred = '';
  if (proto === 'vless' || proto === 'vmess') cred = ob.uuid || '';
  else if (proto === 'tuic') cred = (ob.uuid && ob.password) ? ob.uuid + ':' + ob.password : '';
  else cred = ob.password || '';
  if (!cred) return null;
  const tls = (ob.tls && typeof ob.tls === 'object') ? ob.tls : null;
  const tlsEnabled = !!(tls && tls.enabled === true);
  const reality = (tls && tls.reality && typeof tls.reality === 'object') ? tls.reality : null;
  if (reality && reality.enabled === true && !reality.public_key) return null;
  const utls = (tls && tls.utls && typeof tls.utls === 'object') ? tls.utls : null;
  const transport = (ob.transport && typeof ob.transport === 'object') ? ob.transport : {};
  const tHeaders = (transport.headers && typeof transport.headers === 'object') ? transport.headers : {};
  return {
    name: String(tag), proto, host: String(server), port, cred: String(cred),
    user: ob.username ? String(ob.username) : '',
    tls: proto === 'anytls' || proto === 'hysteria2' || proto === 'tuic' || proto === 'trojan' || tlsEnabled,
    sni: String((tls && tls.server_name) || ''),
    network: String(transport.type || 'tcp'), wsPath: String(transport.path || ''),
    wsHost: String(tHeaders.Host || tHeaders.host || ''), method: String(ob.method || ''),
    flow: String(ob.flow || ''), fp: String((utls && utls.fingerprint) || ''),
    reality: !!(reality && reality.enabled === true && reality.public_key),
    pbk: String((reality && reality.public_key) || ''),
    sid: String((reality && reality.short_id) || ''),
    alpn: scFirst(tls && tls.alpn), cc: String(ob.congestion_control || ''),
    hop: (proto === 'hysteria2' || proto === 'tuic') ? String(ob.hop_ports || '') : '',
    obfs: '', obfsPassword: '', grpc: String(transport.service_name || ''),
  };
}
function scParseSingbox(text) {
  let doc;
  try { doc = JSON.parse(text); } catch (e) { return { error: 'sing-box JSON 解析失败' }; }
  if (!doc || typeof doc !== 'object' || Array.isArray(doc)) return { error: 'sing-box JSON 顶层不是对象' };
  const outbounds = doc.outbounds;
  if (!Array.isArray(outbounds)) return { error: 'sing-box JSON 没有 outbounds 数组' };
  const nodes = [];
  let failed = 0;
  const seen = new Set();
  outbounds.forEach((ob) => {
    if (!ob || typeof ob !== 'object' || Array.isArray(ob)) { failed++; return; }
    const n = scNodeFromSingboxOutbound(ob);
    if (n === 'skip') return; // selector/urltest/direct/block/dns 组出站不是节点，不计失败
    if (!n) {
      failed++;
      nodes.push({ name: (ob.tag ? String(ob.tag) : '(未知节点)'), proto: (ob.type ? String(ob.type).toUpperCase() : 'UNKNOWN'), host: ob.server ? String(ob.server) : '', port: Number(ob.server_port) || 0, link: '', parsed: false, fail: '解析失败', duplicate: false });
      return;
    }
    n.built = true; n.parsed = true; n.fail = '';
    n.link = scBuildLink(n);
    nodes.push(scMarkDup(n, seen));
  });
  return { format: 'singbox', nodes, failed };
}
// 解析入口：HTML（登录页／验证页）明报错，不静默失败。
function scParseContent(content) {
  const text = String(content == null ? '' : content);
  if (!text.trim()) return { error: '内容是空的' };
  if (scIsHtml(text)) return { error: '拉取到的不是订阅内容' };
  const format = scDetectFormat(text);
  if (format === 'singbox') return scParseSingbox(text);
  if (format === 'clash') return scParseClash(text);
  return scParseLinkList(text);
}
// 字段 → 链接（与面板 backendInboundLinkHost 的模板同款参数顺序与口径）。
function scBuildLink(n) {
  const frag = '#' + encodeURIComponent(n.name || '');
  const hostPort = (String(n.host).indexOf(':') !== -1 ? '[' + n.host + ']' : n.host) + ':' + n.port;
  const q = (pairs) => pairs.filter((p) => p[1] !== '' && p[1] != null).map((p) => p[0] + '=' + encodeURIComponent(String(p[1]))).join('&');
  const enc = (s) => { try { return encodeURIComponent(s); } catch (e) { return s; } };
  if (n.proto === 'vless') {
    const cred = enc(n.cred);
    if (n.reality) return 'vless://' + cred + '@' + hostPort + '?' + q([['encryption', 'none'], ['security', 'reality'], ['pbk', n.pbk], ['sid', n.sid], ['sni', n.sni], ['fp', n.fp || 'chrome'], ['type', 'tcp'], ['flow', n.flow || 'xtls-rprx-vision']]) + frag;
    if (n.tls) {
      if ((n.network || 'tcp') === 'ws') return 'vless://' + cred + '@' + hostPort + '?' + q([['encryption', 'none'], ['security', 'tls'], ['sni', n.sni], ['type', 'ws'], ['path', n.wsPath], ['host', n.wsHost], ['fp', n.fp]]) + frag;
      if ((n.network || 'tcp') === 'grpc') return 'vless://' + cred + '@' + hostPort + '?' + q([['encryption', 'none'], ['security', 'tls'], ['sni', n.sni], ['type', 'grpc'], ['serviceName', n.grpc], ['fp', n.fp]]) + frag;
      return 'vless://' + cred + '@' + hostPort + '?' + q([['encryption', 'none'], ['security', 'tls'], ['sni', n.sni], ['type', 'tcp']]) + frag;
    }
    if ((n.network || 'tcp') === 'ws') return 'vless://' + cred + '@' + hostPort + '?' + q([['encryption', 'none'], ['type', 'ws'], ['path', n.wsPath], ['host', n.wsHost]]) + frag;
    return 'vless://' + cred + '@' + hostPort + '?encryption=none&type=tcp' + frag;
  }
  if (n.proto === 'vmess') {
    const j = { v: '2', ps: n.name, add: n.host, port: String(n.port), id: n.cred, aid: '0', net: n.network || 'tcp', type: 'none', host: n.wsHost || '', path: n.wsPath || '', tls: n.tls ? 'tls' : '', sni: n.sni || '' };
    if (n.fp) j.fp = n.fp;
    if (n.alpn) j.alpn = n.alpn;
    // VMess 的名字在 base64 的 JSON（ps）里，不拼 # 片段：1.4.85–1.4.87
    // 拼了 #名字，客户端解 base64 时把 # 也算进去、整行失败（1.4.88，
    // 真数据：34 条 VMess 全带 #、带 # 解码成功 0/34，去掉 # 后 34/34）。
    return 'vmess://' + scB64encode(JSON.stringify(j)).replace(/=+$/, '');
  }
  if (n.proto === 'trojan') return 'trojan://' + enc(n.cred) + '@' + hostPort + '?' + q([['security', 'tls'], ['sni', n.sni], ['type', 'tcp'], ['alpn', n.alpn]]) + frag;
  if (n.proto === 'ss') {
    const up = scB64encode((n.method || 'none') + ':' + n.cred).replace(/=+$/, '');
    return 'ss://' + up + '@' + hostPort + frag;
  }
  if (n.proto === 'hysteria2') return 'hysteria2://' + enc(n.cred) + '@' + hostPort + '?' + q([['sni', n.sni], ['alpn', n.alpn || 'h3'], ['hop_ports', n.hop], ['obfs', n.obfs], ['obfs-password', n.obfsPassword]]) + frag;
  if (n.proto === 'tuic') {
    const parts = String(n.cred).split(':');
    const uuid = parts.shift(), pw = parts.join(':');
    return 'tuic://' + enc(uuid) + ':' + enc(pw) + '@' + hostPort + '?' + q([['congestion_control', n.cc || 'bbr'], ['alpn', n.alpn || 'h3'], ['sni', n.sni], ['hop_ports', n.hop]]) + frag;
  }
  if (n.proto === 'anytls') return 'anytls://' + enc(n.cred) + '@' + hostPort + '?' + q([['sni', n.sni]]) + frag;
  if (n.proto === 'socks5') {
    const userinfo = n.user ? enc(n.user) + ':' + enc(n.cred) + '@' : '';
    return 'socks5://' + userinfo + hostPort + frag;
  }
  return '';
}
// 改名：链接列表的行改 # 片段（原链接不动）；Clash/sing-box 的行用字段重拼。
// VMess 例外：名字在 base64 的 JSON（ps）里，改名改 ps、不拼 #（见下）。
function scRenameFragment(link, name) {
  const s = String(link);
  const i = s.indexOf('#');
  return (i === -1 ? s : s.slice(0, i)) + '#' + encodeURIComponent(name || '');
}
// VMess 改名：解 base64 的 JSON、改 ps、重编码，链接后不拼 #。往链接后
// 拼 #名字 会让客户端解 base64 时把 # 也算进去、整行失败（1.4.88，
// scBuildLink 同款）；解不出来就原样发出，不造新错。
function scRenameVmessLink(link, name) {
  const raw = String(link || '');
  const b64 = raw.slice('vmess://'.length).split('#')[0].split('?')[0].trim();
  const json = scB64decodeLoose(b64);
  if (!json) return raw;
  let j;
  try { j = JSON.parse(json); } catch (e) { return raw; }
  j.ps = name || '';
  return 'vmess://' + scB64encode(JSON.stringify(j)).replace(/=+$/, '');
}
// 导出链接：节点一律用原名，不拼前缀（1.4.88：组名是订阅链接的域名，
// 客户端导订阅时组名就是域名，节点名上不需要再加前缀）。
function scFinalLink(n) {
  const name = n.name || '';
  if (n.built) return scBuildLink(Object.assign({}, n, { name }));
  if (!n.parsed) return n.link; // 透传行：原样发出，不改名
  if ((n.proto || '') === 'vmess') return scRenameVmessLink(n.link, name);
  return scRenameFragment(n.link, name);
}
// ---------- 订阅转换工具页 ----------
const scState = {
  tab: 'url', nodes: [], selected: new Set(), info: null, source: '', format: '',
  failed: 0, to: '', expires: '', generated: null, records: [],
  nodePage: 1, nodeSearch: '', checking: false, checkResults: {}, checkDone: 0, checkTotal: 0, busy: false,
  importError: '', pasteText: '', urlText: '', linkText: '',
};
function scResetForNewSource(source) {
  scState.nodes = []; scState.selected = new Set(); scState.info = null;
  scState.source = source || ''; scState.format = ''; scState.failed = 0;
  scState.generated = null;
  scState.nodePage = 1; scState.nodeSearch = ''; scState.checkResults = {};
  scState.importError = '';
}
function scApplyParseResult(r, source) {
  scResetForNewSource(source);
  if (r.error) { scState.importError = r.error; renderSubConvert(); return; }
  scState.nodes = r.nodes || []; scState.format = r.format || ''; scState.failed = r.failed || 0;
  const total = scState.nodes.length;
  const usable = scState.nodes.filter((n) => n.parsed && !n.duplicate).length;
  const dup = scState.nodes.filter((n) => n.duplicate).length;
  // 失败＝标了 fail 的行（解析失败／未解析、原样导出）＋链接列表里
  // 没成行的垃圾行；Clash/sing-box 的 failed 行已在 nodes 里，不再加。
  const fail = scState.nodes.filter((n) => n.fail).length + (r.format === 'linklist' ? (r.failed || 0) : 0);
  scState.info = { total, usable, dup, fail };
  scState.nodes.forEach((n, i) => { if ((n.parsed || n.link) && !n.duplicate) scState.selected.add(i); });
  renderSubConvert();
}
function scImportFromText(text, source) {
  scApplyParseResult(scParseContent(text), source);
}
function scFetchUrl() {
  const url = (scState.urlText || '').trim();
  if (!url) { scState.importError = '先填一个订阅链接'; renderSubConvert(); return; }
  scState.busy = true; renderSubConvert();
  apiPost('/api/v1/subconvert/fetch', { url })
    .then((r) => {
      scState.busy = false;
      let host = '';
      try { host = new URL(url).hostname; } catch (e) { host = url; }
      scState.userinfo = r && r.userinfo ? r.userinfo : null;
      scApplyParseResult(scParseContent(r && r.content ? r.content : ''), host);
    })
    .catch((e) => { scState.busy = false; scState.importError = (e && e.message ? e.message : '拉取失败'); renderSubConvert(); });
}
function scReadFile(file) {
  if (!file) return;
  if (!/\.(yaml|yml|json|txt)$/i.test(file.name)) { scState.importError = '只支持 .yaml / .yml / .json / .txt 文件'; renderSubConvert(); return; }
  const rd = new FileReader();
  rd.onload = () => { scImportFromText(String(rd.result || ''), '导入的文件'); };
  rd.onerror = () => { scState.importError = '读文件失败'; renderSubConvert(); };
  rd.readAsText(file);
}
function scSelectedNodes() {
  return scState.nodes.filter((n, i) => scState.selected.has(i) && (n.parsed || n.link));
}
function scExportLinks() {
  return scSelectedNodes().map((n) => scFinalLink(n)).join('\n');
}
function scCopyText(t, okMsg) {
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(t).then(() => toast(okMsg || '已复制'), () => toast('复制失败'));
  } else {
    const ta = document.createElement('textarea');
    ta.value = t; document.body.appendChild(ta); ta.select();
    try { document.execCommand('copy'); toast(okMsg || '已复制'); } catch (e) { toast('复制失败'); }
    document.body.removeChild(ta);
  }
}
function scDownloadTxt() {
  const links = scExportLinks();
  if (!links) { toast('先勾选要导出的节点'); return; }
  const blob = new Blob([links + '\n'], { type: 'text/plain;charset=utf-8' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = 'subconvert-nodes.txt';
  document.body.appendChild(a); a.click();
  setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 500);
}
// 批量连通性检测：后端一次最多接 50 个（handleSubConvertCheck），勾选多了
// 就按 50 个一批顺序发、结果逐批合并（1.4.87：74 个一次发过去会被 400 打
// 回来，整批全灭）。
const SC_CHECK_BATCH = 50;
async function scCheckSelected() {
  const targets = [];
  scState.nodes.forEach((n, i) => {
    if (scState.selected.has(i) && n.parsed && n.host && n.port) targets.push({ index: i, host: n.host, port: n.port });
  });
  if (!targets.length) { toast('先勾选要检测的节点'); return; }
  // 新一轮先清旧结果（1.4.88：不清的话，旧徽标会在新结果出来前继续显示）。
  scState.checking = true; scState.checkResults = {}; scState.checkDone = 0; scState.checkTotal = targets.length;
  renderSubConvert();
  try {
    for (let off = 0; off < targets.length; off += SC_CHECK_BATCH) {
      const batch = targets.slice(off, off + SC_CHECK_BATCH);
      const r = await apiPost('/api/v1/subconvert/check', { nodes: batch.map((t) => ({ host: t.host, port: t.port })) });
      const results = (r && r.results) || [];
      results.forEach((res, k) => { if (batch[k]) scState.checkResults[batch[k].index] = !!res.ok; });
      scState.checkDone = off + batch.length;
      renderSubConvert(); // 逐批出结果，行上徽标逐步亮起，即是进度
    }
  } catch (e) {
    // 某批失败就停在这一批，已出的结果保留；报错弹服务端原文（1.4.85 把
    // 原文吞掉、只弹“检测失败”，用户看不出是超 50 个被拒）。
    toast('检测失败：' + ((e && e.message) || '未知错误'));
  } finally {
    scState.checking = false; scState.checkDone = 0; scState.checkTotal = 0; renderSubConvert();
  }
}
function scGenerate() {
  // 后端要的是 links 数组（[]string）；scExportLinks 返回的是换行拼起来的
  // 整串，直接发过去解码失败、永远报“请求格式不对”（1.4.87）。这里从勾选
  // 节点直接拼数组；复制链接与下载 .txt 仍用 scExportLinks 的字符串。
  const links = scSelectedNodes().map((n) => scFinalLink(n));
  if (!links.length) { toast('先勾选要导出的节点'); return; }
  scState.busy = true; renderSubConvert();
  apiPost('/api/v1/subconvert/generate', { links })
    .then((r) => {
      scState.busy = false;
      scState.generated = r;
      renderSubConvert();
    })
    .catch((e) => { scState.busy = false; toast((e && e.message) || '生成失败'); renderSubConvert(); });
}
function scLoadRecords() {
  api('/api/v1/subconvert/records')
    .then((r) => { scState.records = (r && r.records) || []; renderSubConvert(); })
    .catch(() => { scState.records = []; });
}
function scSaveRecord() {
  const to = (scState.to || '').trim();
  if (!to) { toast('先填分发给谁'); return; }
  if (!scState.generated || !scState.generated.token) { toast('先点生成订阅链接'); return; }
  const nodes = scSelectedNodes().map((n) => ({ name: n.name || '', proto: n.proto, host: n.host, port: n.port, link: scFinalLink(n) }));
  if (!nodes.length) { toast('先勾选要分发的节点'); return; }
  apiPost('/api/v1/subconvert/records', {
    token: scState.generated.token, to, source: scState.source, expires_at: (scState.expires || '').trim(), nodes,
  })
    .then(() => {
      toast('已记录这次分发');
      scLoadRecords();
    })
    .catch((e) => toast((e && e.message) || '记录失败'));
}
function scDeleteRecord(id) {
  confirmModal('删掉这条分发记录？', '<p>记录里的订阅链接跟着删掉，之前发出去的链接就打不开了。</p>', '删除', true).then((ok) => {
    if (!ok) return;
    api('/api/v1/subconvert/records/' + encodeURIComponent(id), { method: 'DELETE' })
      .then(() => scLoadRecords())
      .catch((e) => toast((e && e.message) || '删除失败'));
  });
}
function scClearRecords() {
  confirmModal('清空全部记录？', '<p>所有分发记录和生成的订阅链接都会删掉，之前发出去的链接就都打不开了。</p>', '清空', true).then((ok) => {
    if (!ok) return;
    apiPost('/api/v1/subconvert/records/clear', {})
      .then(() => scLoadRecords())
      .catch((e) => toast((e && e.message) || '清空失败'));
  });
}
// 二维码弹窗（1.4.90：单条节点与分发记录共用）：图片＋复制图片／下载 PNG／关闭。
function scShowQrModal(title, link, qr, filename) {
  openModal(
    '<div class="modal-title">' + esc(title || '') + '</div>' +
    '<div style="text-align:center;padding:12px 0"><img src="' + esc(qr) + '" alt="二维码" style="width:220px;height:220px;max-width:100%"></div>' +
    '<div class="hint" style="word-break:break-all">' + esc(link) + '</div>' +
    '<div style="display:flex;gap:8px;justify-content:flex-end;margin-top:12px">' +
    '<button type="button" class="btn" data-sc-copy-img>复制图片</button>' +
    '<button type="button" class="btn" data-sc-dl-img>下载 PNG</button>' +
    '<button type="button" class="btn" data-modal-close>关闭</button></div>'
  );
  const modal = document.querySelector('.modal');
  if (!modal) return;
  const copyBtn = modal.querySelector('[data-sc-copy-img]');
  if (copyBtn) copyBtn.addEventListener('click', () => {
    if (navigator.clipboard && window.ClipboardItem) {
      fetch(qr).then((res) => res.blob()).then((b) => navigator.clipboard.write([new ClipboardItem({ 'image/png': b })])).then(() => toast('已复制图片'), () => toast('复制图片失败'));
    } else toast('当前浏览器不支持复制图片');
  });
  const dlBtn = modal.querySelector('[data-sc-dl-img]');
  if (dlBtn) dlBtn.addEventListener('click', () => {
    const a = document.createElement('a');
    a.href = qr; a.download = filename || 'qr.png';
    document.body.appendChild(a); a.click(); a.remove();
  });
}
function scNodeQr(index) {
  const n = scState.nodes[index];
  if (!n || !n.link) return;
  const link = scFinalLink(n);
  apiPost('/api/v1/subconvert/qr', { url: link })
    .then((r) => {
      if (!r || !r.qr) { toast('二维码生成失败'); return; }
      scShowQrModal(n.name || '', link, r.qr, 'node-qr.png');
    })
    .catch(() => toast('二维码生成失败'));
}
// 分发记录的二维码（1.4.90）：调现成的 /api/v1/subconvert/qr，
// 编的是这条记录的订阅链接，弹窗与单条节点共用 scShowQrModal。
function scRecordQr(id) {
  const rec = (scState.records || []).find((x) => x.id === id);
  if (!rec || !rec.sub_link) return;
  apiPost('/api/v1/subconvert/qr', { url: rec.sub_link })
    .then((r) => {
      if (!r || !r.qr) { toast('二维码生成失败'); return; }
      scShowQrModal(rec.to || '订阅', rec.sub_link, r.qr, 'sub-qr.png');
    })
    .catch(() => toast('二维码生成失败'));
}
// 修改分发记录的到期时间（1.4.90）：只改日期，节点/链接/token 不动；
// 空着表示永不过期。成功关弹窗回列表，失败留在弹窗里、保留已填内容与报错。
function scEditExpiry(id) {
  const rec = (scState.records || []).find((x) => x.id === id);
  if (!rec) return;
  openModal(
    '<div class="modal-title">修改到期时间</div>' +
    '<div class="kv"><div>收件人</div><div>' + esc(rec.to || '') + '</div></div>' +
    '<div class="form-row" style="margin-top:10px"><label>到期时间</label><input type="date" class="input" value="' + esc(rec.expires_at || '') + '" data-sc-exp-edit></div>' +
    '<div class="hint">空着表示永不过期；到期日当天仍可用，次日失效。</div>' +
    '<div class="error-box hidden" data-sc-exp-err></div>' +
    '<div style="display:flex;gap:8px;justify-content:flex-end;margin-top:12px">' +
    '<button type="button" class="btn" data-sc-exp-save>保存</button>' +
    '<button type="button" class="btn" data-modal-close>取消</button></div>'
  );
  const modal = document.querySelector('.modal');
  if (!modal) return;
  const saveBtn = modal.querySelector('[data-sc-exp-save]');
  const errBox = modal.querySelector('[data-sc-exp-err]');
  if (!saveBtn) return;
  saveBtn.addEventListener('click', () => {
    const v = (modal.querySelector('[data-sc-exp-edit]').value || '').trim();
    saveBtn.disabled = true;
    apiPost('/api/v1/subconvert/records/' + encodeURIComponent(id), { expires_at: v })
      .then(() => { closeModal(); toast('到期时间已修改', 'ok'); scLoadRecords(); })
      .catch((e) => {
        saveBtn.disabled = false;
        if (errBox) { errBox.textContent = (e && e.message) || '保存失败'; errBox.classList.remove('hidden'); }
      });
  });
}
// 分发记录时间：本地友好格式 YYYY-MM-DD HH:MM（1.4.88，样图口径；
// 以前直接贴后端存的 RFC3339 原文，如 2026-12-07T20:13:53-05:00）。
function scFmtDateTime(s) {
  const d = new Date(s);
  if (!s || isNaN(d)) return String(s || '—');
  const p2 = (n) => String(n).padStart(2, '0');
  return d.getFullYear() + '-' + p2(d.getMonth() + 1) + '-' + p2(d.getDate()) + ' ' + p2(d.getHours()) + ':' + p2(d.getMinutes());
}
// 到期药丸颜色（1.4.88，样图口径）：到期日在 20 天内（含）变黄，其余蓝。
// 样图源码是 exp <= '2026-12-27'（以写死的 2026-12-07 起算 20 天），
// 这里按当前日期动态算 20 天；没填不显示药丸（由调用方判断）。
function scExpireSoon(exp) {
  const d = new Date(exp);
  if (isNaN(d)) return false;
  return (d.getTime() - Date.now()) <= 20 * 86400000;
}
function scRecordDetail(id) {
  const rec = (scState.records || []).find((x) => x.id === id);
  if (!rec) return;
  const rows = (rec.nodes || []).map((n, i) => '<tr><td>' + (i + 1) + '</td><td>' + esc(n.name || '') + '</td><td>' + esc(n.proto || '') + '</td><td>' + esc(n.host || '') + ':' + esc(String(n.port || '')) + '</td></tr>').join('');
  openModal(
    '<div class="modal-title">分发详情</div>' +
    '<div class="kv"><div>收件人</div><div>' + esc(rec.to || '') + '</div></div>' +
    '<div class="kv"><div>机场</div><div>' + esc(rec.source || '') + '</div></div>' +
    '<div class="kv"><div>到期时间</div><div>' + esc(rec.expires_at || '未填') + '</div></div>' +
    '<div class="kv"><div>分发时间</div><div>' + esc(scFmtDateTime(rec.created_at)) + '</div></div>' +
    '<div class="table-wrap" style="margin-top:10px"><table><thead><tr><th>#</th><th>节点</th><th>协议</th><th>服务器</th></tr></thead><tbody>' + rows + '</tbody></table></div>' +
    '<div style="display:flex;gap:8px;justify-content:flex-end;margin-top:12px">' +
    '<button type="button" class="btn" data-sc-copy-link>复制订阅链接</button>' +
    '<button type="button" class="btn" data-modal-close>关闭</button></div>'
  );
  const modal = document.querySelector('.modal');
  if (!modal) return;
  const cb = modal.querySelector('[data-sc-copy-link]');
  if (cb) cb.addEventListener('click', () => { if (rec.sub_link) scCopyText(rec.sub_link, '订阅链接已复制'); });
}
function scNodeRow(n, i) {
  const checked = scState.selected.has(i) ? ' checked' : '';
  const disabled = n.link ? '' : ' disabled';
  // 检测中：正在测的已勾选行显示“检测中”（1.4.88；以前只有通／不通／未测，
  // checking 只在代码里记、页面上从来没画出来，点完只看到行直接翻成通）。
  const checkingRow = scState.checking && scState.selected.has(i) && n.parsed && n.host && n.port;
  const status = scState.checkResults[i] === true ? '<span class="badge ok">通</span>' : (scState.checkResults[i] === false ? '<span class="badge bad">不通</span>' : (checkingRow ? '<span class="badge blue">检测中</span>' : '<span class="muted">未测</span>'));
  const badges = [];
  if (n.duplicate) badges.push('<span class="badge warn">重复</span>');
  if (n.fail) badges.push('<span class="badge bad">' + esc(n.fail) + '</span>');
  return '<tr><td><input type="checkbox" data-sc-check="' + i + '"' + checked + disabled + '></td>' +
    '<td>' + esc(n.name || '') + '</td><td>' + esc(String(n.proto || '').toUpperCase()) + '</td>' +
    '<td>' + esc(n.host || '') + '</td><td>' + esc(String(n.port || '')) + '</td>' +
    '<td>' + badges.join(' ') + '</td><td>' + status + '</td>' +
    '<td><button type="button" class="icon-btn" data-sc-copy="' + i + '" title="复制链接"' + (n.link ? '' : ' disabled') + '>⧉</button> ' +
    '<button type="button" class="icon-btn" data-sc-qr="' + i + '" title="二维码"' + (n.link ? '' : ' disabled') + '>▦</button></td></tr>';
}
// 只重渲染节点列表容器（搜索框在容器外面，不会被销毁重建——
// 1.4.82 同款教训：搜索框自己在重渲染容器里时，拼音组词会被打断）。
function scRenderNodeList() {
  const wrap = document.getElementById('sc-nodes-wrap');
  if (!wrap) return;
  const s = scState;
  const q = (s.nodeSearch || '').trim().toLowerCase();
  const filtered = s.nodes.map((n, i) => ({ n, i })).filter((x) => !q || (x.n.name || '').toLowerCase().indexOf(q) !== -1 || (x.n.host || '').toLowerCase().indexOf(q) !== -1 || String(x.n.proto || '').toLowerCase().indexOf(q) !== -1);
  const pg = paginate(filtered, s.nodePage, subTreeStoredPageSize());
  if (s.nodePage > pg.totalPages) s.nodePage = pg.totalPages;
  s.nodeTotalPages = pg.totalPages;
  wrap.innerHTML = '<div class="muted" style="margin:8px 0">已选 ' + s.selected.size + ' 个 · 共 ' + s.nodes.length + ' 个节点</div>' +
    '<div id="sc-nodes-body"><div class="table-wrap"><table><thead><tr><th></th><th>名称</th><th>协议</th><th>服务器</th><th>端口</th><th>状态</th><th>连通</th><th>操作</th></tr></thead><tbody>' +
    pg.slice.map((x) => scNodeRow(x.n, x.i)).join('') + '</tbody></table></div></div>' +
    pagerHtml(filtered.length, s.nodePage, pg.totalPages, 'scnodes', { size: subTreeStoredPageSize() });
  $$('#sc-nodes-wrap [data-sc-check]').forEach((c) => c.addEventListener('change', () => {
    const i = Number(c.getAttribute('data-sc-check'));
    if (c.checked) scState.selected.add(i); else scState.selected.delete(i);
    scRenderNodeList();
  }));
  $$('#sc-nodes-wrap [data-sc-copy]').forEach((b) => b.addEventListener('click', () => {
    const i = Number(b.getAttribute('data-sc-copy'));
    if (scState.nodes[i]) scCopyText(scFinalLink(scState.nodes[i]), '链接已复制');
  }));
  $$('#sc-nodes-wrap [data-sc-qr]').forEach((b) => b.addEventListener('click', () => scNodeQr(Number(b.getAttribute('data-sc-qr')))));
  wirePager(wrap, 'scnodes', s.nodePage, pg.totalPages, (p) => { s.nodePage = p; scRenderNodeList(); });
}
function renderSubConvert() {
  const body = document.getElementById('subconvert-body');
  if (!body) return;
  const s = scState;
  let h = '<div class="sc-cols"><div>';
  // 1 导入订阅
  h += '<div class="card"><div class="card-title">1 · 导入订阅 <button type="button" class="info-btn" data-info="h196" aria-label="查看说明">!</button></div>';
  h += '<div class="sub-tabs" role="tablist">' +
    '<button type="button" class="sub-tab' + (s.tab === 'url' ? ' active' : '') + '" data-sc-tab="url">订阅链接</button>' +
    '<button type="button" class="sub-tab' + (s.tab === 'paste' ? ' active' : '') + '" data-sc-tab="paste">粘贴内容</button>' +
    '<button type="button" class="sub-tab' + (s.tab === 'file' ? ' active' : '') + '" data-sc-tab="file">导入文件</button>' +
    '<button type="button" class="sub-tab' + (s.tab === 'links' ? ' active' : '') + '" data-sc-tab="links">节点链接</button></div>';
  if (s.tab === 'url') {
    h += '<div class="form-row"><input type="url" class="input" placeholder="https:// 机场订阅链接" value="' + esc(s.urlText || '') + '" data-sc-url></div>' +
      '<div style="margin-top:8px"><button type="button" class="btn primary" data-sc-fetch' + (s.busy ? ' disabled' : '') + '>拉取并解析</button></div>';
  } else if (s.tab === 'paste') {
    h += '<div class="form-row"><textarea class="input" rows="6" placeholder="粘贴订阅内容（base64 / 链接列表 / Clash YAML / sing-box JSON 都可以）" data-sc-paste>' + esc(s.pasteText || '') + '</textarea></div>' +
      '<div style="margin-top:8px"><button type="button" class="btn primary" data-sc-parse-paste>解析</button></div>';
  } else if (s.tab === 'file') {
    h += '<div class="drop-zone" data-sc-drop>把 .yaml / .yml / .json / .txt 文件拖到这里，或 <label class="linklike">点这里选择<input type="file" accept=".yaml,.yml,.json,.txt" data-sc-file hidden></label></div>' +
      '<div class="hint">文件只在浏览器里读、不上传；完整 Clash / sing-box 配置也能读。</div>';
  } else {
    h += '<div class="form-row"><textarea class="input" rows="6" placeholder="粘贴单条或多条节点链接，一行一条" data-sc-links>' + esc(s.linkText || '') + '</textarea></div>' +
      '<div style="margin-top:8px"><button type="button" class="btn primary" data-sc-parse-links>解析</button></div>';
  }
  if (s.importError) h += '<div class="hint warn" style="margin-top:8px">' + esc(s.importError) + '</div>';
  h += '</div>';
  // 订阅信息卡
  if (s.info) {
    h += '<div class="card"><div class="card-title">订阅信息 <button type="button" class="info-btn" data-info="h197" aria-label="查看说明">!</button></div>';
    const u = s.userinfo;
    if (u && (u.total || u.expire)) {
      const remain = (u.total && u.total > 0) ? (u.total - (u.upload || 0) - (u.download || 0)) : null;
      const usedPct = (u.total && u.total > 0) ? Math.min(100, Math.round(((u.upload || 0) + (u.download || 0)) / u.total * 100)) : 0;
      h += '<div class="kv"><div>剩余流量</div><div>' + esc(remain != null ? fmtBytes(remain) : '—') + '</div></div>' +
        '<div class="kv"><div>总流量</div><div>' + esc(u.total ? fmtBytes(u.total) : '—') + '</div></div>' +
        '<div class="kv"><div>到期时间</div><div>' + esc(u.expire ? new Date(u.expire * 1000).toISOString().slice(0, 10) : '—') + '</div></div>' +
        '<div class="progress"><div class="progress-bar" style="width:' + usedPct + '%"></div></div>';
    }
    h += '<div class="kv"><div>节点构成</div><div>共 ' + s.info.total + ' · 可用 ' + s.info.usable + ' · 重复 ' + s.info.dup + ' · 失败 ' + s.info.fail + '</div></div>' +
      '<div class="kv"><div>来源</div><div>' + esc(s.source || '') + '</div></div></div>';
  }
  // 2 节点列表
  h += '<div class="card"><div class="card-title">2 · 节点列表 <button type="button" class="info-btn" data-info="h198" aria-label="查看说明">!</button></div>';
  if (s.nodes.length) {
    h += '<div class="form-row" style="display:flex;gap:8px;align-items:center">' +
      '<input type="text" class="input" placeholder="搜索节点" value="' + esc(s.nodeSearch || '') + '" data-sc-search style="flex:1">' +
      '<button type="button" class="btn" data-sc-check-all' + (s.checking ? ' disabled' : '') + '>' + (s.checking ? '检测中 ' + (s.checkDone || 0) + '/' + (s.checkTotal || 0) : '批量检测连通性') + '</button></div>';
    h += '<div id="sc-nodes-wrap"></div>';
  } else {
    h += '<div class="muted">还没有节点。先从上面导入一个订阅，或粘贴节点链接。</div>';
  }
  h += '</div></div><div>';
  // 3 导出分发
  h += '<div class="card"><div class="card-title">3 · 导出分发 <button type="button" class="info-btn" data-info="h199" aria-label="查看说明">!</button></div>';
  h += '<div class="form-row"><label>分发给谁</label><input type="text" class="input" placeholder="对方的名字或备注" value="' + esc(s.to || '') + '" data-sc-to></div>';
  h += '<div class="form-row"><label>到期时间</label><input type="text" class="input" placeholder="2027-01-15" value="' + esc(s.expires || '') + '" data-sc-expires></div>';
  h += '<div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px">' +
    '<button type="button" class="btn" data-sc-copy-links>复制选中链接</button>' +
    '<button type="button" class="btn" data-sc-download>下载 .txt</button>' +
    '<button type="button" class="btn primary" data-sc-generate' + (s.busy ? ' disabled' : '') + '>生成订阅链接</button>' +
    '<button type="button" class="btn" data-sc-record>记录这次分发</button></div>';
  if (s.generated) {
    h += '<div class="sc-gen-box"><div class="hint" style="word-break:break-all">' + esc(s.generated.sub_link || '') + '</div>' +
      '<div style="display:flex;gap:8px;align-items:center;margin-top:8px;flex-wrap:wrap">' +
      '<button type="button" class="btn" data-sc-copy-gen>复制链接</button>' +
      '<button type="button" class="btn" data-sc-gen-qr>二维码</button></div>' +
      (s.generated.sub_qr ? '<div style="text-align:center;margin-top:8px"><img src="' + esc(s.generated.sub_qr) + '" alt="订阅二维码" style="width:160px;height:160px;max-width:100%"></div>' : '') +
      '</div>';
  }
  h += '</div>';
  // 分发记录
  h += '<div class="card"><div class="card-title">分发记录 <button type="button" class="info-btn" data-info="h200" aria-label="查看说明">!</button> <button type="button" class="btn danger" data-sc-clear style="margin-left:auto">一键清空</button></div>';
  if (!s.records.length) {
    h += '<div class="muted">还没有分发记录。</div>';
  } else {
    // 三行式卡片（1.4.88，样图口径）：第一行名字＋复制图标＋到期药丸＋
    // 右侧红色文字“删除”；第二行“机场 · N 个节点”＋蓝色“查看节点”；
    // 第三行“分发于 YYYY-MM-DD HH:MM”。以前是左右两栏加两个按钮，
    // 1920 宽屏下也一样挤（标题拆三行、复制图标独占一行、时间是 ISO 原文）。
    h += '<div class="list">' + s.records.map((r) => {
      const exp = String(r.expires_at || '').trim();
      // 到期药丸（样图源码口径）：没填到期也显示蓝色药丸“到期 —”
      // （样图源码写死渲染，1.4.88 按样图为准）。
      const pill = ' <span class="badge ' + (scExpireSoon(exp) ? 'yellow' : 'blue') + '">到期 ' + esc(exp || '—') + '</span>';
      return '<div class="rec"><div class="rec-top"><strong>' + esc(r.to || '') + '</strong>' +
        ' <button type="button" class="icon-btn" data-sc-copy-rec="' + esc(r.id || '') + '" title="复制订阅链接">⧉</button>' + pill +
        ' <button type="button" class="icon-btn" data-sc-edit-exp="' + esc(r.id || '') + '" title="修改到期时间">✎</button>' +
        '<button type="button" class="rec-del" data-sc-del="' + esc(r.id || '') + '">删除</button></div>' +
        '<div class="rec-meta">' + esc(r.source || '') + ' · ' + ((r.nodes || []).length) + ' 个节点 ' +
        '<button type="button" class="rec-view" data-sc-detail="' + esc(r.id || '') + '">查看节点</button>' +
        ' <button type="button" class="rec-view" data-sc-qr-rec="' + esc(r.id || '') + '">二维码</button><br>分发于 ' + esc(scFmtDateTime(r.created_at)) + '</div></div>';
    }).join('') + '</div>';
  }
  h += '</div></div></div>';
  h += '<div class="hint" style="margin-top:12px">订阅转换是独立工具页：不写节点库、不动现有订阅、不新增后台任务；拉取只在点击时进行，带超时与大小上限。</div>';
  body.innerHTML = h;
  scRenderNodeList();
  // 绑定
  $$('#subconvert-body [data-sc-tab]').forEach((b) => b.addEventListener('click', () => { scState.tab = b.getAttribute('data-sc-tab'); renderSubConvert(); }));
  const urlInput = body.querySelector('[data-sc-url]');
  if (urlInput) urlInput.addEventListener('input', () => { scState.urlText = urlInput.value; });
  const pasteInput = body.querySelector('[data-sc-paste]');
  if (pasteInput) pasteInput.addEventListener('input', () => { scState.pasteText = pasteInput.value; });
  const linksInput = body.querySelector('[data-sc-links]');
  if (linksInput) linksInput.addEventListener('input', () => { scState.linkText = linksInput.value; });
  const fetchBtn = body.querySelector('[data-sc-fetch]');
  if (fetchBtn) fetchBtn.addEventListener('click', scFetchUrl);
  const parsePasteBtn = body.querySelector('[data-sc-parse-paste]');
  if (parsePasteBtn) parsePasteBtn.addEventListener('click', () => scImportFromText(scState.pasteText, '粘贴的订阅'));
  const parseLinksBtn = body.querySelector('[data-sc-parse-links]');
  if (parseLinksBtn) parseLinksBtn.addEventListener('click', () => scApplyParseResult(scParseLinkList(scState.linkText), '粘贴的链接'));
  const fileInput = body.querySelector('[data-sc-file]');
  if (fileInput) fileInput.addEventListener('change', () => { if (fileInput.files && fileInput.files[0]) scReadFile(fileInput.files[0]); });
  const dropZone = body.querySelector('[data-sc-drop]');
  if (dropZone) {
    dropZone.addEventListener('dragover', (e) => { e.preventDefault(); });
    dropZone.addEventListener('drop', (e) => { e.preventDefault(); if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0]) scReadFile(e.dataTransfer.files[0]); });
  }
  const searchInput = body.querySelector('[data-sc-search]');
  if (searchInput) {
    searchInput.addEventListener('input', (e) => { if (e.isComposing) return; scState.nodeSearch = searchInput.value; scState.nodePage = 1; scRenderNodeList(); });
    searchInput.addEventListener('compositionend', () => { scState.nodeSearch = searchInput.value; scState.nodePage = 1; scRenderNodeList(); });
  }
  const checkAllBtn = body.querySelector('[data-sc-check-all]');
  if (checkAllBtn) checkAllBtn.addEventListener('click', scCheckSelected);
  const toInput = body.querySelector('[data-sc-to]');
  if (toInput) toInput.addEventListener('input', () => { scState.to = toInput.value; });
  const expiresInput = body.querySelector('[data-sc-expires]');
  if (expiresInput) expiresInput.addEventListener('input', () => { scState.expires = expiresInput.value; });
  const copyLinksBtn = body.querySelector('[data-sc-copy-links]');
  if (copyLinksBtn) copyLinksBtn.addEventListener('click', () => { const t = scExportLinks(); if (!t) { toast('先勾选要导出的节点'); return; } scCopyText(t, '链接已复制'); });
  const dlBtn = body.querySelector('[data-sc-download]');
  if (dlBtn) dlBtn.addEventListener('click', scDownloadTxt);
  const genBtn = body.querySelector('[data-sc-generate]');
  if (genBtn) genBtn.addEventListener('click', scGenerate);
  const recBtn = body.querySelector('[data-sc-record]');
  if (recBtn) recBtn.addEventListener('click', scSaveRecord);
  const copyGenBtn = body.querySelector('[data-sc-copy-gen]');
  if (copyGenBtn) copyGenBtn.addEventListener('click', () => { if (scState.generated && scState.generated.sub_link) scCopyText(scState.generated.sub_link, '订阅链接已复制'); });
  const genQrBtn = body.querySelector('[data-sc-gen-qr]');
  if (genQrBtn) genQrBtn.addEventListener('click', () => {
    if (!scState.generated) return;
    const link = scState.generated.sub_link || '';
    const qr = scState.generated.sub_qr || '';
    openModal(
      '<div class="modal-title">订阅链接二维码</div>' +
      (qr ? '<div style="text-align:center;padding:12px 0"><img src="' + esc(qr) + '" alt="订阅二维码" style="width:240px;height:240px;max-width:100%"></div>' : '') +
      '<div class="hint" style="word-break:break-all">' + esc(link) + '</div>' +
      '<div style="display:flex;gap:8px;justify-content:flex-end;margin-top:12px">' +
      '<button type="button" class="btn" data-sc-modal-copy>复制链接</button>' +
      '<button type="button" class="btn" data-modal-close>关闭</button></div>'
    );
    const modal = document.querySelector('.modal');
    if (!modal) return;
    const cb = modal.querySelector('[data-sc-modal-copy]');
    if (cb) cb.addEventListener('click', () => scCopyText(link, '订阅链接已复制'));
  });
  $$('#subconvert-body [data-sc-copy-rec]').forEach((b) => b.addEventListener('click', () => {
    const rec = (scState.records || []).find((x) => x.id === b.getAttribute('data-sc-copy-rec'));
    if (rec && rec.sub_link) scCopyText(rec.sub_link, '订阅链接已复制');
  }));
  $$('#subconvert-body [data-sc-detail]').forEach((b) => b.addEventListener('click', () => scRecordDetail(b.getAttribute('data-sc-detail'))));
  $$('#subconvert-body [data-sc-qr-rec]').forEach((b) => b.addEventListener('click', () => scRecordQr(b.getAttribute('data-sc-qr-rec'))));
  $$('#subconvert-body [data-sc-edit-exp]').forEach((b) => b.addEventListener('click', () => scEditExpiry(b.getAttribute('data-sc-edit-exp'))));
  $$('#subconvert-body [data-sc-del]').forEach((b) => b.addEventListener('click', () => scDeleteRecord(b.getAttribute('data-sc-del'))));
  const clearBtn = body.querySelector('[data-sc-clear]');
  if (clearBtn) clearBtn.addEventListener('click', scClearRecords);
}
async function loadSubConvert() {
  renderSubConvert();
  scLoadRecords();
  return Promise.resolve();
}
function drawChart(series, label) {
  const cv = $('#traffic-chart');
  const ctx = cv.getContext('2d');
  const W = cv.width, H = cv.height;
  ctx.clearRect(0, 0, W, H);
  const dark = document.documentElement.dataset.theme === 'dark';
  const grid = dark ? '#334155' : '#e3e8f0';
  const text = dark ? '#94a3b8' : '#667085';
  ctx.font = '13px sans-serif';
  if (!series.length) {
    ctx.fillStyle = text; ctx.textAlign = 'center';
    // v1.4.44：label 本身就是“暂无数据”时（无落地节点）不再拼一遍，否则画出来是“暂无数据：暂无数据”。
    ctx.fillText(label === '暂无数据' ? '暂无数据' : label + '：暂无数据', W / 2, H / 2);
    trafficChartState = null;
    hideTrafficChartTip();
    return;
  }
  const pts = series.map((p) => ({ ts: p.ts, up: Number(p.up) || 0, down: Number(p.down) || 0 }));
  const maxV = Math.max.apply(null, pts.map((p) => Math.max(p.up, p.down)).concat([1]));
  const padL = 64, padR = 16, padT = 28, padB = 30;
  const iw = W - padL - padR, ih = H - padT - padB;
  // 网格 + Y 轴
  ctx.strokeStyle = grid; ctx.fillStyle = text; ctx.textAlign = 'right';
  for (let i = 0; i <= 4; i++) {
    const y = padT + ih - ih * i / 4;
    ctx.beginPath(); ctx.moveTo(padL, y); ctx.lineTo(W - padR, y); ctx.stroke();
    ctx.fillText(fmtBytes(maxV * i / 4), padL - 8, y + 4);
  }
  // X 轴标签（v1.4.35，P2-9：至少标 5 个时间点——首／1/4／中／3/4／末）。
  ctx.textAlign = 'center';
  const fmtTs = (ts) => { const d = new Date(ts); return isNaN(d) ? String(ts) : (d.getMonth() + 1) + '/' + d.getDate() + ' ' + String(d.getHours()).padStart(2, '0') + ':00'; };
  for (let ti = 0; ti < 5; ti++) {
    const idx = Math.round((pts.length - 1) * ti / 4);
    const x = padL + (pts.length === 1 ? iw / 2 : iw * idx / (pts.length - 1));
    ctx.fillText(fmtTs(pts[idx].ts), Math.max(padL, Math.min(W - padR, x)), H - 8);
  }
  const line = (key, color) => {
    ctx.strokeStyle = color; ctx.lineWidth = 2; ctx.beginPath();
    pts.forEach((p, i) => {
      const x = padL + (pts.length === 1 ? iw / 2 : iw * i / (pts.length - 1));
      const y = padT + ih - ih * p[key] / maxV;
      if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.stroke();
  };
  line('down', '#2563eb');
  line('up', '#16a34a');
  ctx.lineWidth = 1;
  // 图例
  ctx.textAlign = 'left';
  ctx.fillStyle = '#2563eb'; ctx.fillRect(padL, 8, 14, 4);
  ctx.fillStyle = text; ctx.fillText('下行', padL + 20, 14);
  ctx.fillStyle = '#16a34a'; ctx.fillRect(padL + 80, 8, 14, 4);
  ctx.fillStyle = text; ctx.fillText('上行', padL + 100, 14);
  ctx.fillStyle = text; ctx.textAlign = 'right'; ctx.fillText(label, W - padR, 14);
  trafficChartState = { pts, padL, padR, padT, padB, W, H };
}
// 流量图悬停数值（v1.4.35，P2-9）：鼠标移到折线图上时，HTML 悬浮条显示最近
// 那个点的时间与上下行数值（Canvas 本身画不出可断言的 DOM，悬浮条用 div 做，
// jsdom 也能测；位置跟鼠标走，离开图就藏起来）。
function hideTrafficChartTip() {
  const tip = $('#traffic-chart-tip');
  if (tip) { tip.classList.add('hidden'); tip.hidden = true; }
}
function trafficChartPointAt(e) {
  const cv = $('#traffic-chart');
  const st = trafficChartState;
  if (!cv || !st || !st.pts.length) return -1;
  const rect = cv.getBoundingClientRect ? cv.getBoundingClientRect() : null;
  const scaleX = rect && rect.width ? st.W / rect.width : 1;
  const cx = (e.clientX != null && rect) ? e.clientX - rect.left : (e.offsetX || 0);
  const x = cx * scaleX;
  const iw = st.W - st.padL - st.padR;
  if (x < st.padL || x > st.W - st.padR || iw <= 0) return -1;
  return Math.max(0, Math.min(st.pts.length - 1, Math.round((x - st.padL) / iw * (st.pts.length - 1))));
}
function onTrafficChartHover(e) {
  const tip = $('#traffic-chart-tip');
  const idx = trafficChartPointAt(e);
  if (!tip || idx < 0) { hideTrafficChartTip(); return; }
  const p = trafficChartState.pts[idx];
  const d = new Date(p.ts);
  const when = isNaN(d) ? String(p.ts) : d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0') + ' ' + String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
  tip.textContent = when + '　上行 ' + fmtBytes(p.up) + '　下行 ' + fmtBytes(p.down);
  const cv = $('#traffic-chart');
  const rect = cv && cv.getBoundingClientRect ? cv.getBoundingClientRect() : null;
  const cx = (e.clientX != null && rect) ? e.clientX - rect.left : (e.offsetX || 0);
  tip.style.left = Math.max(0, Math.min((rect ? rect.width : 900) - 220, cx + 12)) + 'px';
  tip.style.top = '8px';
  tip.classList.remove('hidden'); tip.hidden = false;
}
// 流量页限流表单（v1.4.33，P1-4）：GB=0 时禁用算法下拉并显示“不限流时
// 不用填算法”；保存时按下拉的真实值发，不悄悄把用户选的“按月”改成总量。
function syncTrafficLimitForm() {
  const gbEl = $('#limit-bytes-gb'), modeEl = $('#limit-mode'), noteEl = $('#traffic-limit-note');
  const unlimited = !gbEl || Number(gbEl.value) === 0;
  if (modeEl) modeEl.disabled = unlimited;
  if (noteEl) noteEl.hidden = !unlimited;
}
function initTraffic() {
  // v1.4.35（P2-9）：流量图悬停数值（mousemove 取最近点，mouseleave 藏悬浮条）。
  const chartCv = $('#traffic-chart');
  if (chartCv) {
    chartCv.addEventListener('mousemove', onTrafficChartHover);
    chartCv.addEventListener('mouseleave', hideTrafficChartTip);
  }
  on('#limit-bytes-gb', 'input', syncTrafficLimitForm);
  // v1.4.39：时间范围按钮改成选项卡样式，点击与键盘逻辑由 initTrafficTabs 管；
  // 这里不再单独绑 click，避免同一按钮两处都改状态。
  on('#traffic-limit-form', 'submit', async (e) => {
    e.preventDefault();
    if (!trafficLanding) { toast('请先选择落地', 'err'); return; }
    const gb = Number($('#limit-bytes-gb').value) || 0;
    if (gb < 0) { toast('流量上限不能为负', 'err'); return; }
    try {
      await apiPost('/api/v1/landings/' + trafficLanding + '/traffic', {
        limit_bytes: Math.round(gb * 1073741824),
        limit_mode: $('#limit-mode').value,
        speed_limit_mbps: Number($('#limit-speed').value) || 0,
      });
      toast('流量限制已保存', 'ok'); loadTrafficData();
    } catch (err) { toast('保存失败：' + err.message, 'err'); }
  });
  const reset = async (scope) => {
    if (!trafficLanding) { toast('请先选择落地', 'err'); return; }
    const ok = await confirmModal('重置用量', '<p>确定重置' + (scope === 'month' ? '当月' : '累计') + '用量吗？重置后计数从 0 开始算。</p>', '重置');
    if (!ok) return;
    try { await apiPost('/api/v1/traffic/reset', { landing_index: trafficLanding, scope }); toast('用量已重置', 'ok'); loadTrafficData(); }
    catch (e) { toast('重置失败：' + e.message, 'err'); }
  };
  on('#traffic-reset-month', 'click', () => reset('month'));
  on('#traffic-reset-total', 'click', () => reset('total'));
}

/* ---------- 集中管理（v1.2.0） ---------- */
let centralRemotes = [];
let centralLocalNodes = null; // v1.4.19：集中管理页本机节点（汇总接口的 local.nodes），null＝还没拉到
let centralNodeStats = null; // v1.3.52：集中管理页顶部的节点统计（/api/v1/central/remotes 回的 node_stats）
let centralDetailId = null;
let centralDetailPage = 1;
let centralDetailLandings = [];
let centralDetailRelayAddr = ''; // 当前展开的远程面板的任意门地址（编辑任意门落地时预填）
let centralDetailLinksRemote = null; // 落地链接缓存属于哪台远程
let centralDetailLinksGroups = null; // 该远程的 /links 分组缓存（展开时才取）

// apiRaw：与 api() 一样走 fetch，但业务失败（ok=false）时不抛错、把整包返回，
// 调用方才能按 side 写清是主面板的问题还是远程面板的问题。
async function apiRaw(path, opts) {
  const res = await fetch(path, Object.assign({ headers: { 'Content-Type': 'application/json' } }, opts || {}));
  let data = null;
  try { data = await res.json(); } catch (e) { /* 非 JSON 响应 */ }
  if (res.status === 401) { showLogin(); throw new Error('登录已过期，请重新登录'); }
  if (!res.ok) throw new Error((data && data.error) || ('请求失败（HTTP ' + res.status + '）'));
  return data || {};
}
async function apiPostRaw(path, body) { return apiRaw(path, { method: 'POST', body: JSON.stringify(body || {}) }); }
// 代理操作失败时的文案：side=remote 是远程面板的问题，side=local 是主面板的问题。
function centralOpError(d) {
  if (!d) return '操作失败';
  if (d.ok === false) return '失败（' + (d.side === 'remote' ? '远程面板的问题' : '主面板的问题') + '）：' + (d.error || '操作失败');
  return d.error || '操作失败';
}
async function centralTokenGenerate(rotated) {
  try {
    const r = await apiPost('/api/v1/settings/central-token/generate', {});
    $('#central-token-value').textContent = r.token || '';
    const box = $('#central-token-once');
    if (box) { box.classList.remove('hidden'); box.hidden = false; }
    toast(rotated ? '令牌已轮换，旧令牌已失效' : '令牌已生成，记得复制保存', 'ok');
    reloadSettingsForm();
  } catch (err) { toast('生成失败：' + err.message, 'err'); }
}
// ---------- “订阅出哪些节点”三选一（v1.3.17，下拉版 v1.3.21） ----------
// 模式存在令牌记录上（每人链接、独立合并订阅各一条），/sub/ 服务时按
// 令牌过滤链接；与 ?mode=split|global 的分流方式无关（那个只改 Clash 规则
// 的 MATCH 走向，不改链接集合）。
// v1.3.21：三选一从 radio-card 改成 <select> 下拉；每个表单各记各的上次
// 选择（key 不同），改一边不再同步另一边；编辑弹窗不记键，只按记录预选。
const SUB_MODE_LABELS = { both: '全部', relay: '仅中转', direct: '仅直连' };
function subModeValid(v) { return (v === 'relay' || v === 'direct' || v === 'both') ? v : 'both'; }
function subModeLabel(v) { return SUB_MODE_LABELS[subModeValid(v)] || '全部'; }
function savedSubMode(key) {
  try { return subModeValid(localStorage.getItem(key) || 'both'); } catch (e) { return 'both'; }
}
// 一组三选一下拉的 HTML（name 是 select 的名字；key 是这个表单专用的
// localStorage 键，空串 = 不记上次选择；新建／编辑订阅用户弹窗里动态生成）。
// v1.4.33（P1-1）：“订阅内容”改叫“订阅出哪些节点”，与档位弹窗统一叫法。
function subModeSelectHTML(name, key) {
  return '<label class="small">订阅出哪些节点：<select name="' + esc(name) + '"' + (key ? ' data-sub-mode-select data-sub-mode-key="' + esc(key) + '"' : '') + '>' +
    '<option value="both">全部</option>' +
    '<option value="relay">仅中转</option>' +
    '<option value="direct">仅直连</option>' +
    '</select></label>' +
    '<span class="small muted">全部：中转和直连的节点都进订阅；仅中转：只要走中转机的节点；仅直连：只要直连落地机的节点。只决定哪些节点进订阅；出直连链接还是中转链接，由“链接走直连还是中转”那一项决定。</span>';
}
function subModeOf(name) {
  const s = document.querySelector('select[name="' + name + '"]');
  return subModeValid(s ? s.value : 'both');
}
// 把一个下拉同步成指定值。
function syncSubModeSelect(sel, value) {
  if (!sel) return;
  sel.value = subModeValid(value);
}
// 绑定一个下拉：改了就只记自己表单的键，不动其他表单。
function bindSubModeSelect(sel) {
  if (!sel || sel._subModeBound) return;
  sel._subModeBound = true;
  const key = sel.dataset.subModeKey || '';
  if (!key) return;
  sel.addEventListener('change', () => {
    try { localStorage.setItem(key, subModeValid(sel.value)); } catch (e) {}
  });
}
function initSubMode() {
  $$('select[data-sub-mode-select]').forEach((sel) => {
    bindSubModeSelect(sel);
    syncSubModeSelect(sel, savedSubMode(sel.dataset.subModeKey || ''));
  });
}
/* ---------- 订阅到期时间（v1.3.20） ---------- */
// browserTimeZone: 浏览器所在 IANA 时区（v1.3.32：选日期时随请求发给后端，
// 后端按该时区算当天结束；拿不到时返回 ''，后端回退服务器本地时间）。
function browserTimeZone() {
  try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ''; } catch (e) { return ''; }
}
// expiryDay: RFC3339 -> 浏览器本地日期 YYYY-MM-DD（v1.3.32：以前直接取
// UTC 字符串前 10 位，UTC− 用户选 12 月 1 日存的是 2026-12-02T04:59:59Z，
// 显示会跳到 12 月 2 日；现在按浏览器本地年月日显示）。
function expiryDay(expiresAt) {
  const d = new Date(expiresAt);
  if (isNaN(d.getTime())) return '';
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return d.getFullYear() + '-' + m + '-' + day;
}
// fmtExpiry: "永久" / "2027-02-17 到期" / "已过期（2026-11-19）"。
function fmtExpiry(expiresAt) {
  if (!expiresAt) return '永久';
  const d = new Date(expiresAt);
  if (isNaN(d.getTime())) return '永久';
  const day = expiryDay(expiresAt);
  return d.getTime() < Date.now() ? '已过期（' + day + '）' : day + ' 到期';
}
// expiryBadge: 列表行里的到期徽章（永久灰、30 天内黄、7 天内与已过期红）。
function expiryBadge(expiresAt) {
  if (!expiresAt) return '<span class="badge grey">永久</span>';
  const d = new Date(expiresAt);
  if (isNaN(d.getTime())) return '<span class="badge grey">永久</span>';
  const day = expiryDay(expiresAt);
  if (d.getTime() < Date.now()) return '<span class="badge red">已过期 ' + esc(day) + '</span>';
  const days = Math.ceil((d.getTime() - Date.now()) / 86400000);
  const cls = days <= 7 ? 'red' : days <= 30 ? 'yellow' : 'green';
  return '<span class="badge ' + cls + '">' + esc(day) + ' 到期</span>';
}
// dateInputOfExpiry: RFC3339 -> date input 的 YYYY-MM-DD（空 = 永久）。
function dateInputOfExpiry(expiresAt) {
  if (!expiresAt) return '';
  const d = new Date(expiresAt);
  return isNaN(d.getTime()) ? '' : expiryDay(expiresAt);
}
/* ---------- 列表搜索（v1.3.20） ---------- */
// matchSubText: 不区分大小写，任一字段包含关键词即命中；关键词为空全过。
function matchSubText(q, fields) {
  if (!q) return true;
  const needle = String(q).toLowerCase();
  return fields.some((f) => String(f || '').toLowerCase().includes(needle));
}
// wireListSearch: 搜索框只绑一次（dataset.wired 守卫，多次调 loadX 也不会叠加）。
function wireListSearch(sel, onInput) {
  const el = $(sel);
  if (!el || el.dataset.wired) return;
  el.dataset.wired = '1';
  el.addEventListener('input', () => onInput(el.value.trim()));
}
/* ---------- 面板 Logo（v1.3.20） ---------- */
// initLogos: 登录页/侧边栏/设置页三处 Logo 的加载成败回退——/logo 200 就显示
// 图片、404 就显示默认样式。登录页在登录前就要能显示，所以启动时就绑。
function initLogos() {
  [['#login-logo', '#login-logo-default'], ['#brand-logo', '#brand-logo-default'], ['#logo-preview', '#logo-preview-default']].forEach(([imgSel, defSel]) => {
    const img = $(imgSel), def = $(defSel);
    if (!img || !def) return;
    img.addEventListener('error', () => { img.classList.add('hidden'); def.classList.remove('hidden'); });
    img.addEventListener('load', () => { img.classList.remove('hidden'); def.classList.add('hidden'); });
    if (img.complete && img.naturalWidth > 0) { img.classList.remove('hidden'); def.classList.add('hidden'); }
  });
}
// refreshLogoViews: 设置页回填后按有没有 Logo 切换三处显示（有 Logo 时带
// 时间戳重新拉一次，换图后立即生效，不用等缓存过期）。
function refreshLogoViews(hasLogo) {
  [['#login-logo', '#login-logo-default'], ['#brand-logo', '#brand-logo-default'], ['#logo-preview', '#logo-preview-default']].forEach(([imgSel, defSel]) => {
    const img = $(imgSel), def = $(defSel);
    if (!img || !def) return;
    if (hasLogo) { img.src = '/logo?' + Date.now(); img.classList.remove('hidden'); def.classList.add('hidden'); }
    else { img.classList.add('hidden'); def.classList.remove('hidden'); }
  });
}
// 上传 Logo：只接受图片（后端按文件头嗅探，超 2MB 后端直接拒）。
async function uploadLogo() {
  const input = $('#logo-input');
  const file = input && input.files && input.files[0];
  if (!file) { toast('请先选一张图片', 'err'); return; }
  const fd = new FormData();
  fd.append('logo', file);
  try {
    const r = await apiPostForm('/api/v1/settings/logo', fd);
    const msg = $('#logo-msg');
    if (msg) msg.textContent = '已上传，圆形显示在面板左上角与登录页。';
    toast('Logo 已上传', 'ok');
    refreshLogoViews(!!(r && r.has_logo));
    input.value = '';
  } catch (err) { toast('上传失败：' + err.message, 'err'); }
}
// 删除 Logo：删文件、清 MIME，之后显示默认样式。
async function deleteLogo() {
  const ok = await confirmModal('删除面板 Logo', '<p>删掉后面板左上角与登录页恢复默认样式。确定吗？</p>', '删除 Logo', true);
  if (!ok) return;
  try {
    await api('/api/v1/settings/logo', { method: 'DELETE' });
    const msg = $('#logo-msg');
    if (msg) msg.textContent = '已删除，恢复默认样式。';
    toast('Logo 已删除', 'ok');
    refreshLogoViews(false);
    const input = $('#logo-input');
    if (input) input.value = '';
  } catch (err) { toast('删除失败：' + err.message, 'err'); }
}
// ---------- 订阅链接 ----------
// 订阅链接默认不带 mode 参数（服务端缺省就是分流 MATCH,DIRECT）；只有在
// 模式选择里显式选了分流/全局，才在复制的链接与二维码里带上 ?mode=。
// ?mode= 只在一种情况下才需要：规则模式下想全走代理、又保留 TikTok/社交/
// 流媒体的分类分流（客户端切全局模式会忽略全部 rules，分类分流就没了）。
function subLinkWithMode(url, format) {
  const sel = $('#sub-mode');
  const mode = (sel && sel.value) || '';
  const q = [];
  if (format) q.push('format=' + format);
  if (mode) q.push('mode=' + mode);
  if (!q.length) return url;
  return url + '?' + q.join('&');
}
// 订阅链接二维码弹窗（v1.3.21）：设置页通用订阅与订阅用户的二维码以前是卡片内
// 行内展开，现在统一走弹窗。弹窗打开时改模式（内容三选一或 ?mode= 分流/全局）
// 也要同步更新：改模式的 change 监听里，弹窗开着就重新拉一次写进弹窗。
// 图片的复制/下载走页面已有的 data-copy-img / data-download-img 事件委托。
// 二维码编的是 Clash 订阅链接（?format=clash，v1.3.23 起显式指定，不再靠
// UA 嗅探：多数用户是 Clash 系，扫码导入直接拿 YAML）。
let openQrKind = null; // 当前打开的设置页二维码弹窗：'user' | null（v1.4.58：通用订阅已移除，generic 不再传）
async function showSubQrModal(kind) {
  openQrKind = kind;
  const m = openModal('<h2>订阅链接二维码</h2><p class="muted small">扫码后导入的是 Clash 订阅链接，直接进 Clash 系客户端；默认不带分流方式参数，选了全局才带 ?mode=global；换分流方式后二维码跟着重新生成。</p>' +
    '<div class="qr-wrap"><figure data-qr-modal-figure><img data-qr-modal-img alt="订阅链接二维码"><figcaption>订阅链接二维码</figcaption>' +
    '<div class="btn-row"><button class="btn secondary sm" type="button" data-copy-img>复制图片</button>' +
    '<button class="btn secondary sm" type="button" data-download-img="订阅链接-二维码.png">下载图片</button></div></figure></div>');
  if (!m) { openQrKind = null; return; }
  await refreshSubQrModal(kind);
}
async function refreshSubQrModal(kind) {
  const img = document.querySelector('[data-qr-modal-img]');
  const fig = document.querySelector('[data-qr-modal-figure]');
  if (!img) { openQrKind = null; return; } // 弹窗已经关了（或被别的弹窗顶掉），不用再拉
  const urlEl = $('#sub-user-url-value'); // v1.4.58：通用订阅已移除，只剩 user 这一路
  const url = subLinkWithMode(urlEl ? urlEl.textContent : '', 'clash');
  try {
    const r = await apiPost('/api/v1/subscription/qr', { url });
    if (!r.qr) throw new Error('后端没有返回二维码');
    img.src = r.qr;
    if (fig) fig.dataset.qr = r.qr;
  } catch (err) { toast('二维码生成失败：' + err.message, 'err'); }
}
// ---------- 重新复制订阅链接（v1.3.7） ----------
// 取回一条订阅链接：kind=user|indmerged，id 只在 user/indmerged 时传。
// 有密文返回 {url, legacy:false}；旧链接返回 {legacy:true, message}。
async function fetchSubLink(kind, id) {
  const q = new URLSearchParams({ kind });
  if (id) q.set('id', id);
  return await api('/api/v1/subscriptions/link?' + q.toString());
}
// 旧链接提示：没有密文，无法恢复；点轮换就调传入的轮换函数（轮换函数自己
// 负责把新链接显示出来），新链接随时能复制。
async function legacySubPrompt(onRotate) {
  const ok = await confirmModal('旧链接无法恢复',
    '<p>这条是 1.3.7 之前生成的旧链接，面板里没有存它的密文，无法恢复。点“轮换生成新链接”，旧链接立即失效，新链接随时能复制。</p>',
    '轮换生成新链接', true);
  if (!ok) return false;
  await onRotate();
  return true;
}
// ---------- 订阅对外域名（v1.3.2） ----------
// currentSubPath: 当前订阅路径段（settingsCache 里回填的 sub_path，
// 空 = 默认 sub）。v1.3.20：对外域名、Worker 示例、链接换基地址都走它，
// 不再写死 'sub'。
function currentSubPath() {
  const s = settingsCache && settingsCache.subscription;
  return (s && s.sub_path) || 'sub';
}
// 登录页公告（v1.3.21）：多行纯文本，留空 = 清掉，登录页不再显示。
async function saveLoginNotice() {
  const el = $('#login-notice-text');
  const status = $('#login-notice-status');
  const notice = el ? el.value.trim() : '';
  try {
    const r = await apiPost('/api/v1/settings/login-notice', { notice });
    if (status) status.textContent = r.login_notice ? '已保存，登录页会显示这段公告。' : '已清空，登录页不再显示公告。';
    toast('登录页公告已保存', 'ok');
  } catch (err) { toast('保存失败：' + err.message, 'err'); }
}
// 登录页签名（v1.3.21）：单行文本，留空 = 清掉，登录页副标题回落默认文案。
async function saveLoginSignature() {
  const el = $('#login-signature');
  const status = $('#login-signature-status');
  const signature = el ? el.value.trim() : '';
  try {
    const r = await apiPost('/api/v1/settings/login-signature', { signature });
    if (status) status.textContent = r.login_signature ? '已保存，登录页副标题会显示这句签名。' : '已清空，登录页副标题恢复默认。';
    toast('登录页签名已保存', 'ok');
  } catch (err) { toast('保存失败：' + err.message, 'err'); }
}
// ---------- 公告（v1.4.29，面板公告，多条，客户端首页公告栏显示） ----------
// 列表 + 新建/编辑共用弹窗 + 删除二次确认，照抄套餐档位（loadSubPlans /
// openSubPlanModal）的模式：openModal 弹窗、confirmModal 删除确认、
// 成功关弹窗回列表、失败保留表单与报错（弹窗内 error-box + toast）。
let announcementsCache = []; // 最近一次拉到的公告列表（按后端排序：置顶在前，其余创建时间倒序）
function announcementPreview(body) {
  const first = String(body || '').split(/\r?\n/)[0] || '';
  return first.length > 60 ? first.slice(0, 60) + '…' : first;
}
function validateAnnouncement(title, body) {
  const t = (title || '').trim();
  const b = (body || '').trim();
  if (!t) return '请先填公告标题';
  if ([...t].length > 60) return '标题最多 60 字，现在 ' + [...t].length + ' 字';
  if (!b) return '请先填公告内容';
  if ([...b].length > 2000) return '内容最多 2000 字，现在 ' + [...b].length + ' 字';
  // 纯文本校验与登录页公告同款：控制字符只认换行/回车/制表，其余拒绝（后端 400）。
  if (/[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]/.test(t) || /[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]/.test(b)) return '标题或内容里有不支持的控制字符（只认换行、回车、制表）';
  return '';
}
async function loadAnnouncements() {
  const list = $('#announcement-list');
  if (!list) return;
  try {
    const r = await api('/api/v1/announcements');
    const arr = r.announcements || (Array.isArray(r) ? r : []);
    announcementsCache = arr;
    if (!announcementsCache.length) { list.innerHTML = '<p class="muted small">暂无公告</p>'; return; }
    list.innerHTML = '<div class="table-wrap ann-table-wrap"><table><thead><tr><th>标题</th><th>创建时间</th><th>正文预览</th><th>操作</th></tr></thead><tbody>' +
      announcementsCache.map((a) => '<tr><td>' + esc(a.title || '') + (a.pinned ? ' <span class="badge yellow">置顶</span>' : '') + '</td>' +
        '<td>' + esc(fmtDate(a.created_at)) + '</td>' +
        '<td><span class="small muted">' + esc(announcementPreview(a.body)) + '</span></td>' +
        '<td><button class="btn secondary sm" type="button" data-announcement-edit="' + esc(a.id) + '">编辑</button> <button class="btn danger sm" type="button" data-announcement-delete="' + esc(a.id) + '">删除</button></td></tr>').join('') +
      '</tbody></table></div>';
    $$('[data-announcement-edit]', list).forEach((b) => b.addEventListener('click', () => {
      const a = announcementsCache.find((x) => x.id === b.dataset.announcementEdit);
      if (a) openAnnouncementModal(a);
    }));
    $$('[data-announcement-delete]', list).forEach((b) => b.addEventListener('click', async () => {
      const a = announcementsCache.find((x) => x.id === b.dataset.announcementDelete);
      const ok = await confirmModal('删除公告', '<p>删掉公告「' + esc(a ? a.title : '') + '」？删除后客户端不再显示这条公告，其他公告不受影响。确定吗？</p>', '删除', true);
      if (!ok) return;
      try { await api('/api/v1/announcements/' + encodeURIComponent(b.dataset.announcementDelete), { method: 'DELETE' }); toast('公告已删除', 'ok'); loadAnnouncements(); }
      catch (e) { toast('删除失败：' + e.message, 'err'); }
    }));
  } catch (e) { list.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>'; }
}
// 新建/编辑公告弹窗：字段与新建一致（编辑弹窗字段与新建一致）。
function openAnnouncementModal(a) {
  const isEdit = !!a;
  const p = a || {};
  const m = openModal('<h2>' + esc(isEdit ? '编辑公告' : '新建公告') + '</h2>' +
    '<p class="muted small">发到客户端首页公告栏：置顶的排在前面，其余按创建时间倒序。</p>' +
    '<div class="form-grid">' +
    '<div class="full"><label for="announcement-title">标题 <button type="button" class="info-btn" data-info="h135" aria-label="查看说明">!</button><span class="hint" hidden>必填，1–60 字</span><button type="button" class="ib-help-btn" data-ib-help="announcement-title" aria-label="标题填写说明" aria-expanded="false">!</button></label><input id="announcement-title" type="text" value="' + esc(p.title || '') + '" placeholder="如 维护通知" maxlength="60"></div>' +
    '<div class="full"><label for="announcement-body">内容 <button type="button" class="info-btn" data-info="h136" aria-label="查看说明">!</button><span class="hint" hidden>必填，1–2000 字</span><button type="button" class="ib-help-btn" data-ib-help="announcement-body" aria-label="内容填写说明" aria-expanded="false">!</button></label><textarea id="announcement-body" rows="5" maxlength="2000" placeholder="多行纯文本，如维护时间、影响范围">' + esc(p.body || '') + '</textarea></div>' +
    '<div class="full"><label class="check-inline"><input id="announcement-pinned" type="checkbox"' + (p.pinned ? ' checked' : '') + '> 置顶（置顶的公告排在前面）</label></div>' +
    '</div>' +
    '<div class="error-box" data-ann-error hidden></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn" type="button" data-ann-save>保存</button>' +
    '<button class="btn secondary" type="button" data-ann-cancel>取消</button></div>', true);
  if (!m) return;
  const errBox = m.querySelector('[data-ann-error]');
  const showErr = (msg) => { if (errBox) { errBox.textContent = msg; errBox.hidden = false; } toast(msg, 'err'); };
  onIn(m, '[data-ann-cancel]', 'click', closeModal);
  onIn(m, '[data-ann-save]', 'click', async () => {
    const title = (m.querySelector('#announcement-title') || {}).value || '';
    const body = (m.querySelector('#announcement-body') || {}).value || '';
    const pinned = !!(m.querySelector('#announcement-pinned') || {}).checked;
    const bad = validateAnnouncement(title, body);
    if (bad) { showErr(bad); return; }
    if (errBox) errBox.hidden = true;
    try {
      if (isEdit) await api('/api/v1/announcements/' + encodeURIComponent(a.id), { method: 'PUT', body: JSON.stringify({ title: title.trim(), body: body.trim(), pinned }) });
      else await apiPost('/api/v1/announcements', { title: title.trim(), body: body.trim(), pinned });
      closeModal();
      toast(isEdit ? '公告已保存' : '公告已新建', 'ok');
      loadAnnouncements();
    } catch (err) { showErr('保存失败：' + err.message); }
  });
}
function initAnnouncements() {
  on('#announcement-create', 'click', () => openAnnouncementModal(null));
}
// ---------- 客户端远程配置（v1.4.29，GET /client-config.json） ----------
// 管理员粘贴已签名的 client-config.json 全文，面板只原样存、原样下发，
// 不改内容、不验签；未发布时 GET 回 404。照抄登录页公告（saveLoginNotice）
// 的卡片模式：状态行 + 保存/撤下按钮，保存失败保留 textarea 与报错。
function clientConfigVersionOf(text) {
  try {
    const o = JSON.parse(text);
    if (!o || typeof o !== 'object' || Array.isArray(o)) return { ok: false };
    if (o.config_version == null) return { ok: true, version: null };
    const n = Number(o.config_version);
    return { ok: true, version: Number.isFinite(n) ? n : null };
  } catch (e) { return { ok: false }; }
}
function setClientConfigStatus(text) {
  const st = $('#client-config-status');
  if (st) st.textContent = text;
}
async function loadClientConfig() {
  const ta = $('#client-config-text');
  if (!ta && !$('#client-config-status')) return;
  try {
    // 不走 api()：未发布的 404 是正常状态（不是报错），要按状态码区分。
    const res = await fetch('/client-config.json');
    if (res.status === 404) {
      if (ta) ta.value = '';
      setClientConfigStatus('未发布');
      return;
    }
    if (!res.ok) { setClientConfigStatus('加载失败：HTTP ' + res.status); return; }
    const text = await res.text();
    if (ta) ta.value = text;
    const parsed = clientConfigVersionOf(text);
    if (!parsed.ok) { setClientConfigStatus('已发布（内容格式不对）'); return; }
    setClientConfigStatus(parsed.version == null ? '已发布（config_version: 未标明）' : '已发布（config_version: ' + parsed.version + '）');
  } catch (e) { setClientConfigStatus('加载失败：' + e.message); }
}
async function saveClientConfig() {
  const ta = $('#client-config-text');
  const err = $('#client-config-error');
  const showErr = (msg) => { if (err) { err.textContent = msg; err.hidden = false; } toast(msg, 'err'); };
  const raw = ta ? ta.value : '';
  if (!raw.trim()) { showErr('请先粘贴已签名的 client-config.json 全文'); return; }
  const parsed = clientConfigVersionOf(raw);
  if (!parsed.ok) { showErr('内容格式不对：请粘贴完整的已签名 client-config.json 全文'); return; }
  if (err) err.hidden = true;
  try {
    await apiPost('/api/v1/settings/client-config', { config: raw });
    toast('客户端远程配置已发布', 'ok');
    await loadClientConfig(); // 以 GET 回来的为准刷新状态行与版本号
  } catch (e) { showErr('保存失败：' + e.message); }
}
async function clearClientConfig() {
  const ok = await confirmModal('撤下客户端远程配置',
    '<p>撤下后 GET /client-config.json 回 404，客户端从面板拉不到这份配置，改走 Worker/Raw 备用地址；面板里存的配置全文会清空，其他设置不受影响。确定吗？</p>',
    '撤下', true);
  if (!ok) return;
  const ta = $('#client-config-text');
  const err = $('#client-config-error');
  const showErr = (msg) => { if (err) { err.textContent = msg; err.hidden = false; } toast(msg, 'err'); };
  try {
    await apiPost('/api/v1/settings/client-config', { config: '' });
    if (ta) ta.value = '';
    if (err) err.hidden = true;
    toast('客户端远程配置已撤下', 'ok');
    await loadClientConfig(); // 回到未发布（GET 应为 404）
  } catch (e) { showErr('撤下失败：' + e.message); }
}
function initClientConfig() {
  on('#client-config-save', 'click', () => saveClientConfig());
  on('#client-config-clear', 'click', () => clearClientConfig());
}
// 保存订阅路径（v1.3.20）：改路径 = 旧订阅链接全部失效 + 面板重启 +
// 重新登录 + 客户端重新导入，先弹确认框说清楚再调接口。
async function saveSubPath() {
  const input = $('#sub-path');
  const path = input ? input.value.trim() : '';
  const target = path || 'sub';
  const cur = currentSubPath();
  if (target === cur) { toast('订阅路径没变', 'ok'); return; }
  const ok = await confirmModal('改订阅路径',
    '<p>订阅路径将从 <b>/' + esc(cur) + '/</b> 改成 <b>/' + esc(target) + '/</b>。</p>' +
    '<p>改完之后：<b>旧订阅链接全部失效</b>，客户端须重新导入新链接；面板会重启一次，要重新登录；Worker 反代代码也要按新路径重新生成、重新部署。确定吗？</p>',
    '改路径并重启', true);
  if (!ok) return;
  try {
    const r = await apiPost('/api/v1/settings/sub-path', { path: target });
    toast(r.msg || '订阅路径已改，面板正在重启', 'ok');
    setTimeout(() => location.reload(), 1200);
  } catch (err) { toast('保存失败：' + err.message, 'err'); }
}
// 保存订阅对外域名：空 = 清除（恢复成面板自己的地址）；保存后把页面上
// 正在显示的一次性订阅链接就地换成新域名（只换地址部分，令牌与参数不动），
// 二维码收起来（里面还是旧链接，重新点一次就好）。
async function saveSubPublicDomain() {
  const input = $('#sub-public-domain');
  if (!input) return;
  const domain = input.value.trim();
  try {
    const r = await apiPost('/api/v1/settings/subscription-domain', { domain });
    input.value = r.domain || '';
    rebaseShownSubUrls(r.domain || '');
    const gdn = $('#gateway-domain-now');
    if (gdn) gdn.textContent = r.domain || '未配置';
    toast(r.domain ? '订阅对外域名已保存，订阅链接改用 https://' + r.domain + '/' + currentSubPath() + '/…' : '订阅对外域名已清除，订阅链接恢复成面板自己的地址', 'ok');
    if (settingsCache) settingsCache.subscription = Object.assign({}, settingsCache.subscription, { public_domain: r.domain || '' });
  } catch (err) { toast('保存失败：' + err.message, 'err'); }
}
// 保存订阅文件名称（v1.3.22）：空 = 清除（回落面板名）；非法字符服务端
// 返回 400，这里如实提示服务端的原话。
async function saveSubFileName() {
  const input = $('#sub-file-name');
  if (!input) return;
  const name = input.value.trim();
  try {
    const r = await apiPost('/api/v1/settings/subscription-filename', { name });
    input.value = r.file_name || '';
    toast(r.file_name ? '订阅文件名称已保存：' + r.file_name + '.yaml/.txt' : '订阅文件名称已清除，改回用面板名', 'ok');
  } catch (err) { toast('保存失败：' + err.message, 'err'); }
}
// 把页面上正在显示的一次性订阅链接换成新域名（只换地址部分）：
// 有域名 → https://域名 + 原路径；没域名 → 当前打开面板的地址 + 原路径。
// 路径段走当前订阅路径（v1.3.20 可自定义），不是写死的 /sub/。
function rebaseShownSubUrls(domain) {
  const base = domain ? 'https://' + domain : location.origin;
  const seg = currentSubPath();
  ['#sub-user-url-value'].forEach((sel) => {
    const el = $(sel);
    if (!el || !el.textContent) return;
    try {
      const u = new URL(el.textContent.trim());
      if (!u.pathname.startsWith('/' + seg + '/')) return;
      el.textContent = base + u.pathname + u.search + u.hash;
    } catch (e) { /* 不是合法 URL 就不动 */ }
  });
}
// ---------- 订阅用户：一人一条（v1.3.0） ----------
// 列表只含名字与生成时间，不含令牌；每行都有“复制”按钮，随时能重新拿链接。
// v1.3.20：列表搜索（名字/备注/勾选摘要）+ 分页（每页 20 条）+ 到期徽章 +
// 每行“二维码”按钮（扫码导入，编的是这条订阅的链接）。
let subUserPage = 1, subUserSearch = '';
// v1.4.55：订阅页顶部一次性展示条（#sub-user-once）当前显示的是哪个订阅
// 用户的链接（新建／复制／二维码／轮换时填进）。撤销成功后如果展示的正
// 是被撤销用户的链接，就把它清掉——那条链接已失效，不能再留在那；显示
// 的是别人的链接时不动。空串＝展示条没显示过任何用户的链接。
let lastShownSubUserId = '';
// ---------- 按订阅限流量（v1.3.25） ----------
// 限流表单共用：data-tl-gb（上限 GB，0=不限流）、data-tl-mode（total|monthly）、
// data-tl-reset（monthly|anniversary|custom）、data-tl-day（custom 时 1–31）。
// scope 是包含这组字段的容器（卡片、行或弹窗）。
// v1.4.33（P1-4）：GB 填 0（不限流）时整组算法／重置／几号置灰并附一句
// “不限流时不用填”；读值仍按原样发（不悄悄改算法），后端按 GB=0 不限流算。
function wireTrafficLimitUI(scope) {
  if (!scope || !scope.querySelector) return;
  const gb = scope.querySelector('[data-tl-gb]');
  const mode = scope.querySelector('[data-tl-mode]');
  const reset = scope.querySelector('[data-tl-reset]');
  const day = scope.querySelector('[data-tl-day]');
  const note = scope.querySelector('[data-tl-note]');
  const sync = () => {
    const monthly = mode && mode.value === 'monthly';
    const unlimited = gb && Number(gb.value) === 0;
    if (mode) mode.disabled = !!unlimited;
    if (reset) reset.disabled = !!unlimited || !monthly;
    if (day) day.disabled = !!unlimited || !(monthly && reset && reset.value === 'custom');
    if (note) note.hidden = !unlimited;
  };
  if (gb) gb.addEventListener('input', sync);
  if (mode) mode.addEventListener('change', sync);
  if (reset) reset.addEventListener('change', sync);
  sync();
}
// 读一组限流字段：返回 {limit_mb, limit_mode, reset_mode, reset_day}。
// limit_mb 是 MB（GB×1024），0 = 不限流。
function readTrafficLimit(scope) {
  if (!scope || !scope.querySelector) return { limit_mb: 0, limit_mode: 'total', reset_mode: 'monthly', reset_day: 1 };
  const gb = Number((scope.querySelector('[data-tl-gb]') || {}).value) || 0;
  const mode = ((scope.querySelector('[data-tl-mode]') || {}).value) || 'total';
  const reset = ((scope.querySelector('[data-tl-reset]') || {}).value) || 'monthly';
  const day = Number((scope.querySelector('[data-tl-day]') || {}).value) || 1;
  return { limit_mb: Math.max(0, Math.round(gb * 1024)), limit_mode: mode, reset_mode: reset, reset_day: Math.min(31, Math.max(1, day)) };
}
// 限流表单 HTML（编辑弹窗用，动态生成；u 是列表行对象，预填用）。
function trafficLimitHTML(u) {
  const gb = Math.round((u.traffic_limit_mb || 0) / 1024);
  const mode = u.traffic_limit_mode || 'total';
  const reset = u.reset_mode || 'monthly';
  const day = u.reset_day || 1;
  return '<div class="form-row"><label class="small">流量上限（GB，0 = 不限流）：<input data-tl-gb type="number" min="0" step="1" value="' + gb + '" style="width:90px"></label>' +
    '<label class="small">算法：<select data-tl-mode style="width:130px"><option value="total"' + (mode !== 'monthly' ? ' selected' : '') + '>累计（整个生命周期）</option><option value="monthly"' + (mode === 'monthly' ? ' selected' : '') + '>按月（每月重置）</option></select></label>' +
    '<label class="small">重置：<select data-tl-reset style="width:130px"><option value="monthly"' + (reset !== 'anniversary' && reset !== 'custom' ? ' selected' : '') + '>每月 1 号</option><option value="anniversary"' + (reset === 'anniversary' ? ' selected' : '') + '>跟随生成日</option><option value="custom"' + (reset === 'custom' ? ' selected' : '') + '>自定义每月几号</option></select></label>' +
    '<label class="small">几号：<input data-tl-day type="number" min="1" max="31" value="' + day + '" style="width:60px"></label></div>' +
    '<p class="small muted" data-tl-note hidden>不限流时不用填算法、重置与几号。</p>' +
    '<p class="muted small">开了限流才给这条订阅建独立转发（独立端口 → 同一落地），不开限流的继续走共享端口；超量时 80% 发 Telegram 提醒、100% 自动停用。统计是上行 + 下行合计、按 L3 字节计，分钟级采样。</p>';
}
// 重置模式写成人话。
function resetModeLabel(m) {
  return m === 'anniversary' ? '跟随生成日' : m === 'custom' ? '自定义每月几号' : '每月 1 号';
}
// 列表行里的用量文本：用量/上限、重置日、超量标红、转发未建提醒。
function userTrafficText(u) {
  const mb = u.traffic_limit_mb || 0;
  // v1.4.3：停用徽标不限流用户也要显示（手动停用的用户往往没开限流），
  // 所以先算出来；原因空（老记录）fallback 到流量用完。
  const disabledTag = u.traffic_disabled ? ' <span class="badge red">已停用（' + esc(disabledReasonText(u.disabled_reason) || '流量用完') + '）</span>' : '';
  if (!mb) return '流量：不限流（走共享端口）' + disabledTag;
  const limit = mb * 1048576;
  const used = u.traffic_used || 0;
  const pct = limit > 0 ? Math.round(used / limit * 100) : 0;
  const mode = u.traffic_limit_mode === 'monthly' ? '按月' : '累计';
  const reset = u.traffic_limit_mode === 'monthly'
    ? '，重置：' + resetModeLabel(u.reset_mode) + (u.next_reset_at ? '（下次 ' + fmtDate(u.next_reset_at) + '）' : '')
    : '';
  const usedTxt = u.has_used ? fmtBytes(used) + ' / ' + fmtBytes(limit) + '（' + pct + '%）' : '上限 ' + fmtBytes(limit) + '（用量未同步）';
  let tag = disabledTag;
  // 原来是 if/else if 二选一（停用徽标与 80% 徽标不同时出现），保持。
  if (!u.traffic_disabled && pct >= 80) tag += ' <span class="badge">已用 ' + pct + '%</span>';
  if (u.forward_count === 0) tag += ' <span class="badge red">转发未建，重新保存一次</span>';
  // v1.3.27：限流版本警告与采样失败警告（有值时用量不可信，另起一行红字提示）。
  let warn = '';
  if (u.limit_warn) warn += '<br><span class="warn">' + esc(u.limit_warn) + '</span>';
  if (u.traffic_warn) warn += '<br><span class="warn">用量可能不准：' + esc(u.traffic_warn) + '</span>';
  return '流量：' + mode + ' ' + usedTxt + reset + tag + warn;
}
// 表格里的用量格（v1.4.27）：只写“已用／总流量”，徽标放状态格。
function subUserTrafficCell(u) {
  const mb = u.traffic_limit_mb || 0;
  if (!mb) return '不限流';
  const limit = mb * 1048576;
  if (!u.has_used) return '— / ' + fmtBytes(limit);
  const pct = limit > 0 ? Math.round((u.traffic_used || 0) / limit * 100) : 0;
  return fmtBytes(u.traffic_used || 0) + ' / ' + fmtBytes(limit) + '（' + pct + '%）';
}
// 表格里的状态格（v1.4.27）：停用红、≥80% 黄、其余正常绿。
// v1.4.54：令牌失配（TokenHash 与 TokenEnc 对不上）时前面再挂一个红
// “令牌异常”徽标；编辑弹窗里有说明，操作菜单里点“轮换链接”修。
// 订阅用户与独立合并订阅共用这一格（两边列表都调它）。
function subUserStatusCell(u) {
  const broken = u.token_broken ? '<span class="badge red">令牌异常</span> ' : '';
  if (u.traffic_disabled) return broken + '<span class="badge red">已停用（' + esc(disabledReasonText(u.disabled_reason) || '流量用完') + '）</span>';
  const mb = u.traffic_limit_mb || 0;
  if (mb && u.has_used) {
    const pct = Math.round((u.traffic_used || 0) / (mb * 1048576) * 100);
    if (pct >= 100) return broken + '<span class="badge red">已用 ' + pct + '%</span>';
    if (pct >= 80) return broken + '<span class="badge yellow">已用 ' + pct + '%</span>';
  }
  return broken + '<span class="badge green">正常</span>';
}
// 手动恢复一条停用的订阅（订阅用户或独立合并订阅共用）：
// kind 是 'users' 或 'independent-merged'，恢复后刷新对应列表。
// v1.4.3：手动停用的恢复不看流量，确认文案按原因区分。
async function resumeSubTraffic(kind, id, reason) {
  const manual = reason === '手动停用' || reason === 'manual';
  const ok = await confirmModal('恢复订阅', manual ? '<p>确定恢复这条订阅吗？恢复后节点 60 秒内把这个人加回去。</p>' : '<p>流量回到上限以下才能恢复（已调高上限或到了下个周期）。确定恢复这条订阅的转发吗？</p>', '恢复', true);
  if (!ok) return;
  try {
    await apiPost('/api/v1/subscriptions/' + kind + '/' + encodeURIComponent(id) + '/resume', {});
    toast('已恢复，转发已加回去', 'ok');
    if (kind === 'independent-merged') loadIndMergedSubsList(); else loadSubUsers();
  } catch (e) { toast('恢复失败：' + e.message, 'err'); }
}

// 手动停用一条订阅（v1.4.3，订阅用户或独立合并订阅共用）：停用后节点
// 60 秒内拿掉这个人、新连接被拒，订阅也取不到节点；恢复用行上的
// “恢复”按钮。kind 是 'users' 或 'independent-merged'，停用后刷新对应列表。
async function disableSubTraffic(kind, id) {
  const ok = await confirmModal('停用订阅', '<p>停用后这个人的节点 60 秒内拿掉他，新连接被拒，订阅也取不到节点。确定停用吗？</p>', '停用', true);
  if (!ok) return;
  try {
    await apiPost('/api/v1/subscriptions/' + kind + '/' + encodeURIComponent(id) + '/disable', {});
    toast('已停用', 'ok');
    if (kind === 'independent-merged') loadIndMergedSubsList(); else loadSubUsers();
  } catch (e) { toast('停用失败：' + e.message, 'err'); }
}

// 用户“操作”菜单（v1.4.4，切片 4）：用户行上只留一个“操作”按钮，
// 点开弹窗列出该用户的全部操作：编辑、复制、二维码、轮换链接、
// 发到节点、轮换 UUID、停用／恢复、撤销。弹窗里的按钮沿用原来行上
// 按钮的 data-* 属性（选择器不变，旧测试只改成“先点操作菜单再点
// 对应项”）。点某一项先关菜单弹窗，再走原来的操作流程。
function openUserOpsMenu(kind, u) {
  if (!u) return;
  const id = u.id;
  const name = u.name || u.summary || id;
  const disabled = !!u.traffic_disabled;
  const item = (attr, label, danger) => '<div style="margin-bottom:8px"><button class="btn ' + (danger ? 'danger' : 'secondary') + '" type="button" style="width:100%;text-align:left" ' + attr + '>' + label + '</button></div>';
  let html = '<h2>操作：' + esc(name) + '</h2>';
  html += item('data-sub-user-edit="' + esc(id) + '"', '编辑') +
      item('data-sub-user-reset-pw="' + esc(id) + '"', '重置密码') +
      (disabled ? item('data-sub-user-resume="' + esc(id) + '"', '恢复') : item('data-sub-user-disable="' + esc(id) + '"', '停用')) +
      item('data-sub-user-copy="' + esc(id) + '"', '复制订阅链接') +
      item('data-sub-user-qr="' + esc(id) + '"', '二维码') +
      item('data-sub-user-rotate="' + esc(id) + '"', '轮换链接') +
      item('data-sub-user-nodes="' + esc(id) + '"', '发到节点') +
      item('data-sub-user-rotate-uuid="' + esc(id) + '"', '轮换 UUID') +
      item('data-sub-user-revoke="' + esc(id) + '"', '撤销', true);
  html += '<div class="btn-row"><button class="btn secondary" id="user-ops-close" type="button">关闭</button></div>';
  const m = openModal(html);
  if (!m) return;
  onIn(m, '#user-ops-close', 'click', closeModal);
  const act = (sel, fn) => { const b = m.querySelector(sel); if (b) b.addEventListener('click', () => { closeModal(); fn(); }); };
  act('[data-sub-user-edit]', () => openSubEditModal({ kind: 'user', id: u.id, name: u.name, note: u.note, selection: u.selection || [], mode: u.mode, expires_at: u.expires_at, traffic_limit_mb: u.traffic_limit_mb, traffic_limit_mode: u.traffic_limit_mode, reset_mode: u.reset_mode, reset_day: u.reset_day, group_id: u.group_id || '', plan_id: u.plan_id || '', plan_name: u.plan_name || '', username: u.username || '', backend_scope: u.backend_scope || '', link_mode: u.link_mode || '', token_broken: !!u.token_broken }));
    act('[data-sub-user-reset-pw]', () => openSubResetPasswordModal(u));
    if (disabled) act('[data-sub-user-resume]', () => resumeSubTraffic('users', id, u.disabled_reason));
    else act('[data-sub-user-disable]', () => disableSubTraffic('users', id));
    act('[data-sub-user-copy]', async () => {
      try {
        const r = await fetchSubLink('user', id);
        if (r.legacy) { await legacySubPrompt(() => rotateSubUser(id)); return; }
        $('#sub-user-url-value').textContent = r.url || '';
        lastShownSubUserId = id;
        // v1.4.56：复制只换链接，不显示账号——把新建成功时留下的账号区
        // 藏起来，免得显示成上一个新建用户的账号（与轮换 1.4.31 同款做法）。
        const accBox = $('#sub-user-account');
        if (accBox) { accBox.classList.add('hidden'); accBox.hidden = true; }
        const box = $('#sub-user-once');
        if (box) { box.classList.remove('hidden'); box.hidden = false; }
        copyText(subLinkWithMode(r.url || '', ''), null);
      } catch (e) { toast('复制失败：' + e.message, 'err'); }
    });
    act('[data-sub-user-qr]', async () => {
      try {
        const r = await fetchSubLink('user', id);
        if (r.legacy) { await legacySubPrompt(() => rotateSubUser(id)); return; }
        $('#sub-user-url-value').textContent = r.url || '';
        lastShownSubUserId = id;
        // v1.4.56：二维码只换链接，不显示账号——把新建成功时留下的账号区
        // 藏起来，免得显示成上一个新建用户的账号（与轮换 1.4.31 同款做法）。
        const accBox = $('#sub-user-account');
        if (accBox) { accBox.classList.add('hidden'); accBox.hidden = true; }
        const box = $('#sub-user-once');
        if (box) { box.classList.remove('hidden'); box.hidden = false; }
        await showSubQrModal('user');
      } catch (e) { toast('二维码失败：' + e.message, 'err'); }
    });
    act('[data-sub-user-rotate]', async () => {
      const ok = await confirmModal('轮换订阅用户链接', '<p>轮换后这个人的旧订阅链接立即失效，客户端里要换成新链接；其他人的链接不受影响。确定吗？</p>', '轮换', true);
      if (!ok) return;
      try { await rotateSubUser(id); }
      catch (e) { toast('轮换失败：' + e.message, 'err'); }
    });
    act('[data-sub-user-nodes]', () => openNodeAssignModal('subuser', id, u.name));
    act('[data-sub-user-rotate-uuid]', () => rotateNodeUUID('subuser', id, u.name));
    act('[data-sub-user-revoke]', async () => {
      const ok = await confirmModal('撤销订阅用户', '<p>撤销后这个人的订阅链接立即失效，其他人照常。确定吗？</p>', '撤销', true);
      if (!ok) return;
      try { await api('/api/v1/subscriptions/users/' + encodeURIComponent(id), { method: 'DELETE' });
        // v1.4.55：展示条正在显示的正是被撤销用户的链接时清掉它（已失效，
        // 不能再留在那）；显示的是别人的链接时不动。
        if (lastShownSubUserId && lastShownSubUserId === id) clearShownSubUserLink();
        toast('已撤销', 'ok'); loadSubUsers(); }
      catch (e) { toast('撤销失败：' + e.message, 'err'); }
    });
}

async function loadSubUsers() {
  const list = $('#sub-user-list');
  if (!list) return;
  try {
    const r = await api('/api/v1/subscriptions/users');
    const users = r.users || [];
    if (!users.length) { list.innerHTML = '<p class="muted small">还没有订阅用户：点“新建订阅用户”，选档位、填登录密码，每人一条独立链接。</p>'; return; }
    const filtered = users.filter((u) => matchSubText(subUserSearch, [u.name, u.note, u.summary, u.kind, u.plan_name, u.username, u.group_name]));
    if (!filtered.length) { list.innerHTML = '<p class="muted small">没有匹配的订阅用户，换个关键词试试。</p>'; return; }
    const pg = paginate(filtered, subUserPage);
    subUserPage = pg.cur;
    // v1.4.27：XBoard 式用户表——一行一个用户，列：序号、ID、名字、档位、
    // 权限组、已用／总流量、到期、注册时间、状态、链接走直连还是中转、操作。
    // v1.4.33：序号列按当前列表显示顺序排（跟着分页走，第 2 页从 21 开始），
    // 只用来看和指认，绝不能当编号用，接口里认人的还是 su- 编号；ID 列旁加
    // 一键复制按钮，点一下复制完整 ID（窄屏上 ID 即使截断显示，复制的也是
    // data 属性里的完整值），成功弹 toast“已复制”（走 copyText）。
    list.innerHTML = '<h3>订阅用户</h3><div class="table-wrap user-table-wrap"><table><thead><tr><th>序号</th><th>ID</th><th>名字</th><th>档位</th><th>权限组</th><th>已用／总流量</th><th>到期</th><th>注册时间</th><th>状态</th><th>链接走直连还是中转</th><th>操作</th></tr></thead><tbody>' +
      pg.slice.map((u, i) => '<tr><td>' + ((pg.cur - 1) * pg.per + i + 1) + '</td><td class="mono" title="' + esc(String(u.id)) + '">' + esc(String(u.id)) + ' <button class="btn secondary sm" type="button" data-sub-user-copy-id="' + esc(String(u.id)) + '" title="复制完整 ID">复制</button></td>' +
        '<td>' + esc(u.name || '') + (u.username ? '<br><span class="small muted">' + esc(u.username) + '</span>' : '') + (u.note ? '<br><span class="small muted">（' + esc(u.note) + '）</span>' : '') + '</td>' +
        '<td>' + esc(u.plan_name || '—') + '</td>' +
        '<td>' + esc(u.group_name || '—') + '</td>' +
        '<td>' + subUserTrafficCell(u) + '</td>' +
        '<td>' + expiryBadge(u.expires_at) + '</td>' +
        '<td>' + esc(fmtDate(u.created_at)) + '</td>' +
        '<td>' + subUserStatusCell(u) + '</td>' +
        '<td>' + esc(subLinkModeLabel(u.link_mode)) + '</td>' +
        '<td><button class="btn secondary sm" type="button" data-sub-user-menu="' + esc(u.id) + '">操作</button></td></tr>').join('') +
      '</tbody></table></div>' +
      pagerHtml(pg.total, pg.cur, pg.totalPages, 'subuser') +
      '<p class="muted small">编辑只改档位、勾选与内容，链接不变；撤销只影响那个人，其他人的链接照常；轮换后旧链接立即失效。</p>';
    if (pg.totalPages > 1 || pg.total > 10) wirePager(list, 'subuser', pg.cur, pg.totalPages, (p) => { subUserPage = p; loadSubUsers(); });
    $$('[data-sub-user-copy-id]', list).forEach((b) => b.addEventListener('click', () => copyText(b.dataset.subUserCopyId, b)));
    $$('[data-sub-user-menu]', list).forEach((b) => b.addEventListener('click', () => {
      const u = users.find((x) => x.id === b.dataset.subUserMenu);
      if (!u) return;
      openUserOpsMenu('user', u);
    }));
  } catch (e) { list.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>'; }
}
// 轮换一个订阅用户的链接（不含确认框，确认由调用方做）：旧链接立即失效，
// 新链接显示在订阅用户卡片里，随时能复制。
async function rotateSubUser(id) {
  const r = await apiPost('/api/v1/subscriptions/users/' + encodeURIComponent(id) + '/rotate', {});
  $('#sub-user-url-value').textContent = r.url || '';
  lastShownSubUserId = id;
  // v1.4.31：轮换只换链接，不显示账号——把新建成功时留下的账号区藏起来，
  // 免得显示成上一个新建用户的账号。
  const accBox = $('#sub-user-account');
  if (accBox) { accBox.classList.add('hidden'); accBox.hidden = true; }
  const box = $('#sub-user-once');
  if (box) { box.classList.remove('hidden'); box.hidden = false; }
  toast('已轮换，旧链接已失效', 'ok'); loadSubUsers();
  return r;
}
// v1.4.55：清掉订阅页顶部一次性展示条（#sub-user-once）：链接文本、登录
// 账号区与整个展示条一起藏起来，记录也清掉。只清展示条本身，不碰列表。
function clearShownSubUserLink() {
  const urlEl = $('#sub-user-url-value');
  if (urlEl) urlEl.textContent = '';
  const accBox = $('#sub-user-account');
  if (accBox) { accBox.classList.add('hidden'); accBox.hidden = true; }
  const box = $('#sub-user-once');
  if (box) { box.classList.add('hidden'); box.hidden = true; }
  lastShownSubUserId = '';
}
// ---------- 节点用户指派与轮换 UUID（v1.4.2，切片 3；v1.4.4 重构） ----------
// “发到节点”弹窗：四级指派（全部／组／节点／入站）＋节点列表搜索。
// 级别存在用户记录上（BackendScope／BackendTargets，见 node_assign.go），
// 节点侧的成员门（UserIDs）仍按旧逻辑同步：勾上的节点把人加进去，
// 不勾的拿掉；nil（全部用户）节点不用动。
//   - 全部：所有后端节点，全部入站（scope=all）。
//   - 组：跟所在分组走，节点取分组的 BackendNodeIDs（scope=group，
//     targets=[分组id]；没分组或分组没配节点时提示，不让保存）。
//   - 节点：自选节点，全部入站（scope=node，targets=[节点id]）。
//   - 入站：自选节点＋入站，配置下发时 users[].inbounds 只含勾的 tag
//     （scope=inbound，targets=["节点id:入站tag"]；某节点一个入站
//     都没勾 = 这个人不去该节点）。
async function openNodeAssignModal(kind, id, name) {
  const key = kind + ':' + id;
  let nodes = [];
  try { const r = await api('/api/v1/nodes'); nodes = r.nodes || []; }
  catch (e) { toast('拉节点列表失败：' + e.message, 'err'); return; }
  if (!nodes.length) { toast('还没有节点，先在节点页建一个', 'err'); return; }
  let assign = { scope: 'all', targets: [], group_id: '', group_name: '', group_nodes: [] };
  try { assign = await api('/api/v1/users/' + encodeURIComponent(key) + '/backend-assignment'); } catch (e) { /* 老面板没这个接口时按全部算 */ }
  const states = [];
  for (const n of nodes) {
    try {
      const r = await api('/api/v1/nodes/' + encodeURIComponent(n.id) + '/users');
      const all = r.all_users === true;
      const ids = r.user_ids || null;
      const eff = (r.users || []).map((u) => u.user_id);
      let inbounds = [];
      try { const ri = await api('/api/v1/nodes/' + encodeURIComponent(n.id) + '/inbounds'); inbounds = (ri.inbounds || []).filter((x) => x.enabled).map((x) => x.inbound_tag); } catch (e) { inbounds = []; }
      states.push({ node: n, all, ids, eff, inbounds, checked: all || (ids && ids.indexOf(key) !== -1) });
    } catch (e) { states.push({ node: n, error: true, checked: false, inbounds: [] }); }
  }
  let level = assign.scope || 'all';
  if (['all', 'group', 'node', 'inbound'].indexOf(level) === -1) level = 'all';
  const selNodes = new Set();
  const selInbounds = {}; // nodeId -> Set(tag)
  states.forEach((st) => { if (st.checked) selNodes.add(st.node.id); });
  if (level === 'node') { (assign.targets || []).forEach((t) => { const nid = Number(t); if (nid) selNodes.add(nid); }); }
  if (level === 'inbound') {
    (assign.targets || []).forEach((t) => {
      const p = String(t).split(':');
      if (p.length !== 2) return;
      const nid = Number(p[0]);
      if (!nid) return;
      if (!selInbounds[nid]) selInbounds[nid] = new Set();
      selInbounds[nid].add(p[1]);
      selNodes.add(nid);
    });
  }
  let query = '';
  const groupNodes = assign.group_nodes || [];
  const m = openModal('<h2>发到节点：' + esc(name || id) + '</h2>' +
    '<div><label for="assign-level">指派级别</label><select id="assign-level">' +
    '<option value="all"' + (level === 'all' ? ' selected' : '') + '>全部——所有后端节点，全部入站</option>' +
    '<option value="group"' + (level === 'group' ? ' selected' : '') + '>组——跟所在分组走</option>' +
    '<option value="node"' + (level === 'node' ? ' selected' : '') + '>节点——只上勾选的节点</option>' +
    '<option value="inbound"' + (level === 'inbound' ? ' selected' : '') + '>入站——只上勾选的节点与入站</option>' +
    '</select></div>' +
    '<p class="muted" id="assign-level-hint"></p>' +
    '<div><input id="assign-search" placeholder="搜索节点（名字／地址）"></div>' +
    '<div id="assign-list" style="margin-top:8px"></div>' +
    '<div class="btn-row"><button class="btn" id="assign-ok" type="button">保存</button><button class="btn secondary" id="assign-cancel" type="button">取消</button></div>');
  if (!m) return;
  const hintEl = () => m.querySelector('#assign-level-hint');
  const renderHint = () => {
    const el = hintEl();
    if (!el) return;
    if (level === 'all') el.textContent = '全部：这个人上所有后端节点，全部入站。';
    else if (level === 'group') {
      if (!assign.group_id) el.textContent = '组：这个人还没分组，先在编辑里给他分组，再回来选组级指派。';
      else if (!groupNodes.length) el.textContent = '组：所在分组“' + (assign.group_name || assign.group_id) + '”还没配后端节点，先在分组编辑里勾后端节点。';
      else el.textContent = '组：跟分组“' + (assign.group_name || assign.group_id) + '”走，上 ' + groupNodes.length + ' 个后端节点。';
    }
    else if (level === 'node') el.textContent = '节点：只上下面勾选的节点，全部入站。';
    else el.textContent = '入站：只上下面勾选的节点与入站；某节点一个入站都没勾 = 这个人不去该节点。';
  };
  const renderList = () => {
    const box = m.querySelector('#assign-list');
    if (!box) return;
    const q = query.trim().toLowerCase();
    const showNodes = level === 'all' ? states : (level === 'group' ? states.filter((st) => groupNodes.indexOf(st.node.id) !== -1) : states);
    const rows = showNodes.filter((st) => !q || (st.node.name || '').toLowerCase().indexOf(q) !== -1 || (st.node.address || '').toLowerCase().indexOf(q) !== -1);
    if (!rows.length) { box.innerHTML = '<p class="muted small">没有匹配的节点。</p>'; return; }
    box.innerHTML = rows.map((st) => {
      const nid = st.node.id;
      const checked = level === 'all' || level === 'group' ? true : selNodes.has(nid);
      const dis = st.error || level === 'all' || level === 'group';
      let ibHtml = '';
      if (level === 'inbound' && checked && st.inbounds.length) {
        const sel = selInbounds[nid] || new Set();
        ibHtml = '<div style="margin:4px 0 4px 24px">' + st.inbounds.map((tag) => '<label class="checkbox-row"><input type="checkbox" data-assign-inbound="' + nid + ':' + esc(tag) + '"' + (sel.has(tag) ? ' checked' : '') + '><span>' + esc(tag) + '</span></label>').join('') + '</div>';
      }
      return '<label class="checkbox-row"><input type="checkbox" data-assign-node="' + nid + '"' + (checked ? ' checked' : '') + (dis ? ' disabled' : '') + '><span>' + esc(st.node.name || '') + '（' + esc(st.node.address || '') + '）' + (st.all ? ' · 全部用户' : '') + (st.error ? ' · 拉取失败' : '') + '</span></label>' + ibHtml;
    }).join('');
    box.querySelectorAll('[data-assign-node]').forEach((cb) => cb.addEventListener('change', () => {
      const nid = Number(cb.dataset.assignNode);
      if (cb.checked) selNodes.add(nid); else { selNodes.delete(nid); delete selInbounds[nid]; }
      renderList();
    }));
    box.querySelectorAll('[data-assign-inbound]').forEach((cb) => cb.addEventListener('change', () => {
      const p = String(cb.dataset.assignInbound).split(':');
      const nid = Number(p[0]);
      if (!selInbounds[nid]) selInbounds[nid] = new Set();
      if (cb.checked) selInbounds[nid].add(p[1]); else selInbounds[nid].delete(p[1]);
    }));
  };
  renderHint();
  renderList();
  onIn(m, '#assign-level', 'change', (e) => { level = e.target.value; renderHint(); renderList(); });
  onIn(m, '#assign-search', 'input', (e) => { query = e.target.value; renderList(); });
  onIn(m, '#assign-cancel', 'click', closeModal);
  onIn(m, '#assign-ok', 'click', async () => {
    try {
      // 期望的节点集合（按级别算）。
      let wantNodes;
      if (level === 'all') wantNodes = states.filter((st) => !st.error).map((st) => st.node.id);
      else if (level === 'group') {
        if (!assign.group_id) { toast('组级指派要先给这个用户分组', 'err'); return; }
        wantNodes = groupNodes.slice();
      }
      else if (level === 'node') wantNodes = Array.from(selNodes);
      else {
        wantNodes = Object.keys(selInbounds).map((x) => Number(x)).filter((nid) => selInbounds[nid] && selInbounds[nid].size > 0);
      }
      // 先同步节点侧的成员门（旧逻辑）：勾上的节点加人，不勾的拿掉。
      for (const st of states) {
        if (st.error) continue;
        const want = wantNodes.indexOf(st.node.id) !== -1;
        if (want === st.checked) continue;
        let list;
        if (want) {
          if (st.all) continue; // 全部用户模式本来就有他，不用改
          list = (st.ids || []).slice();
          if (list.indexOf(key) === -1) list.push(key);
        } else {
          const base = st.all ? st.eff.slice() : (st.ids || []).slice();
          list = base.filter((k) => k !== key);
        }
        await api('/api/v1/nodes/' + encodeURIComponent(st.node.id) + '/users', { method: 'PUT', body: JSON.stringify({ user_ids: list }) });
      }
      // 再写四级指派。
      let scope = level, targets = [];
      if (level === 'node') targets = wantNodes.map((x) => String(x));
      else if (level === 'inbound') {
        targets = [];
        wantNodes.forEach((nid) => { Array.from(selInbounds[nid] || []).forEach((tag) => targets.push(nid + ':' + tag)); });
      } else if (level === 'group') targets = [assign.group_id];
      await api('/api/v1/users/' + encodeURIComponent(key) + '/backend-assignment', { method: 'PUT', body: JSON.stringify({ scope, targets }) });
      closeModal();
      toast('已保存，节点 60 秒内应用', 'ok');
      if (kind === 'independent-merged') loadIndMergedSubsList(); else loadSubUsers();
    } catch (e) { toast('保存失败：' + e.message, 'err'); }
  });
}
// 轮换一个用户在已指派节点上的 UUID（与“轮换”订阅链接是两回事：
// 这个换的是节点侧 VLESS 身份，订阅链接本身不动，下次取订阅即新 UUID）。
async function rotateNodeUUID(kind, id, name) {
  const key = kind + ':' + id;
  const ok = await confirmModal('轮换节点 UUID', '<p>确定轮换 <b>' + esc(name || id) + '</b> 在已指派节点上的 UUID 吗？</p><p>旧 UUID 在节点下次拉取（60 秒内）应用后失效，客户端须重新导入新 UUID。</p>', '轮换', true);
  if (!ok) return;
  try {
    const r = await apiPost('/api/v1/users/' + encodeURIComponent(key) + '/rotate-uuid', {});
    const uuids = r.uuids || {};
    const rows = Object.keys(uuids).map((nid) => '<div class="kv"><span>节点 ' + esc(nid) + '</span><b style="word-break:break-all">' + esc(uuids[nid]) + '</b></div>').join('');
    const m2 = openModal('<h2>UUID 已轮换</h2>' + (rows || '<p class="muted">该用户没有发到任何节点，无需轮换。</p>') + '<p class="muted">' + esc(r.note || '') + '</p><div class="btn-row"><button class="btn secondary" id="rot-uuid-close" type="button">知道了</button></div>');
    if (m2) onIn(m2, '#rot-uuid-close', 'click', closeModal);
  } catch (e) { toast('轮换失败：' + e.message, 'err'); }
}
// ---------- 新建订阅用户（v1.4.27，订阅体系统一方案 B） ----------
// 档位下拉联动：选档位后刷新默认值小字；applyOnOpen 为真时打开弹窗就
// 按默认档位填好（新建用），为假时只在切换档位时填（编辑用，打开时
// 不动已保存的值）。
function wireUserPlanSelect(m, applyOnOpen) {
  const sel = m.querySelector('[data-uf-plan]');
  const hint = m.querySelector('[data-uf-plan-hint]');
  if (!sel) return;
  const syncHint = () => {
    const p = (subPlansCache || []).find((x) => x.id === sel.value);
    if (hint) hint.textContent = p ? planDefaultsLine(p) : '';
  };
  // v1.4.32：选档位导致分组变化时，在分组下拉旁显示一行提示
  // “已按档位'XXX'切到分组'YYY'，可再改”。手动改分组下拉时清掉提示
  // （提示是上一次档位切换留下的，手动改过就过时了）。
  const groupHint = () => m.querySelector('[data-uf-group-hint]');
  const showGroupHint = (p, prevGroupId) => {
    const gh = groupHint();
    if (!gh) return;
    const gsel = m.querySelector('[data-uf-group]') || m.querySelector('[data-edit-group]');
    const cur = gsel ? gsel.value : '';
    if (!p || cur === prevGroupId) { gh.textContent = ''; return; }
    const g = (subGroupsCache || []).find((x) => x.id === cur);
    gh.textContent = '已按档位“' + p.name + '”切到分组“' + (g ? g.name : '不分组') + '”，可再改。';
  };
  const gsel0 = m.querySelector('[data-uf-group]') || m.querySelector('[data-edit-group]');
  if (gsel0) gsel0.addEventListener('change', () => { const gh = groupHint(); if (gh) gh.textContent = ''; });
  sel.addEventListener('change', () => {
    syncHint();
    const p = (subPlansCache || []).find((x) => x.id === sel.value);
    if (!p) { const gh = groupHint(); if (gh) gh.textContent = ''; return; }
    const gsel = m.querySelector('[data-uf-group]') || m.querySelector('[data-edit-group]');
    const prevGroupId = gsel ? gsel.value : '';
    applyPlanDefaults(m, p);
    showGroupHint(p, prevGroupId);
  });
  syncHint();
  if (applyOnOpen) {
    const p = (subPlansCache || []).find((x) => x.id === sel.value);
    if (p) applyPlanDefaults(m, p);
  }
}
// 按档位把流量、到期、分组填好（可再改）：流量按 MB→GB 换算填进限流
// 表单；到期天数换算成日期；分组切过去（编辑弹窗里切分组会重绘勾选树）。
function applyPlanDefaults(m, p) {
  const gbEl = m.querySelector('[data-tl-gb]');
  if (gbEl) gbEl.value = Math.round((p.traffic_limit_mb || 0) / 1024);
  const modeEl = m.querySelector('[data-tl-mode]');
  if (modeEl) { modeEl.value = p.traffic_limit_mode || 'total'; modeEl.dispatchEvent(new Event('change')); }
  const resetEl = m.querySelector('[data-tl-reset]');
  if (resetEl) { resetEl.value = p.reset_mode || 'monthly'; resetEl.dispatchEvent(new Event('change')); }
  const dayEl = m.querySelector('[data-tl-day]');
  if (dayEl) dayEl.value = p.reset_day || 1;
  const permEl = m.querySelector('[data-uf-permanent]') || m.querySelector('[data-edit-permanent]');
  const expEl = m.querySelector('[data-uf-expiry]') || m.querySelector('[data-edit-expiry]');
  if (permEl && expEl) {
    if ((p.expires_days || 0) > 0) { permEl.checked = false; expEl.disabled = false; expEl.value = dateInputOfDaysFromNow(p.expires_days); }
    else { permEl.checked = true; expEl.disabled = true; expEl.value = ''; }
  }
  const gsel = m.querySelector('[data-uf-group]') || m.querySelector('[data-edit-group]');
  if (gsel) { gsel.value = p.group_id || ''; gsel.dispatchEvent(new Event('change')); }
}
function dateInputOfDaysFromNow(days) {
  const d = new Date();
  d.setDate(d.getDate() + Number(days));
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  return d.getFullYear() + '-' + mm + '-' + dd;
}
// 新建订阅用户走独立弹窗：名字、档位、登录账号/密码、订阅出哪些节点、到期、
// 限流、分组、后端指派；其余原有字段与校验不动。成功关弹窗回列表，
// 新链接显示在卡片下方的链接区；失败保留表单与报错。
async function openSubUserModal() {
  if (!subPlansCache.length) { try { await loadSubPlans(); } catch (e) { /* 档位拉不到时下拉留空，保存会报后端原因 */ } }
  if (!subGroupsCache.length) { try { await loadSubGroups(); } catch (e) { /* 分组拉不到时只留“不分组” */ } }
  const m = openModal('<h2>新建订阅用户</h2>' +
    '<p class="muted small">每人一条独立链接；登录后按档位拿节点、看流量与到期。选档位后流量、到期、分组按档位默认值填好，可再改。</p>' +
    '<div class="form-grid">' +
    '<div><label for="new-user-name">名字 <button type="button" class="info-btn" data-info="h137" aria-label="查看说明">!</button><span class="hint" hidden>必填，用来认人</span></label><input id="new-user-name" type="text" placeholder="例如：张三的手机" maxlength="64"></div>' +
    '<div><label for="new-user-note">备注 <button type="button" class="info-btn" data-info="h138" aria-label="查看说明">!</button><span class="hint" hidden>选填</span></label><input id="new-user-note" type="text" placeholder="选填，例如：备用机"></div>' +
    '<div><label for="new-user-plan">套餐档位 <button type="button" class="info-btn" data-info="h139" aria-label="查看说明">!</button><span class="hint" hidden>选填，不选＝用默认档位兜底</span><button type="button" class="ib-help-btn" data-ib-help="user-plan" aria-label="套餐档位填写说明" aria-expanded="false">!</button></label><select id="new-user-plan" data-uf-plan><option value="">不选（用默认档位）</option>' + planSelectOptions('') + '</select><div class="small muted" data-uf-plan-hint></div></div>' +
    '<div><label for="new-user-group">所属分组 <button type="button" class="info-btn" data-info="h140" aria-label="查看说明">!</button><span class="hint" hidden>选填</span></label><select id="new-user-group" data-uf-group><option value="">不分组</option>' + (subGroupsCache || []).map((g) => '<option value="' + esc(g.id) + '">' + esc(g.name) + '</option>').join('') + '</select><div class="small muted" data-uf-group-hint></div><div class="small muted">进了组，订阅按组的落地出内容；自己的勾选保留着，出组后恢复。</div></div>' +
    '<div><label for="new-user-username">登录账号 <button type="button" class="info-btn" data-info="h141" aria-label="查看说明">!</button><span class="hint" hidden>选填，空着自动生成（格式 u-＋12 位随机字符）；生成后在下面成功区显示，事后在用户列表名字列小字里看</span><button type="button" class="ib-help-btn" data-ib-help="user-username" aria-label="登录账号填写说明" aria-expanded="false">!</button></label><input id="new-user-username" type="text" placeholder="留空自动生成" maxlength="64"></div>' +
    '<div><label for="new-user-password">登录密码 <button type="button" class="info-btn" data-info="h142" aria-label="查看说明">!</button><span class="hint" hidden>选填，不填＝不能登录（以后在编辑里设密码）；填了最少 6 位</span><button type="button" class="ib-help-btn" data-ib-help="user-password" aria-label="登录密码填写说明" aria-expanded="false">!</button></label><input id="new-user-password" type="password" autocomplete="new-password" placeholder="留空 = 不能登录" maxlength="64"></div>' +
    '<div><label for="new-user-link-mode">链接走直连还是中转 <button type="button" class="info-btn" data-info="h143" aria-label="查看说明">!</button><span class="hint" hidden>选填，默认“跟随节点”</span><button type="button" class="ib-help-btn" data-ib-help="user-link-mode" aria-label="链接走直连还是中转填写说明" aria-expanded="false">!</button></label><select id="new-user-link-mode" data-uf-link-mode>' + subLinkModeOptions('') + '</select><div class="small muted">订阅级设置优先于节点级：显式选了就按这个订阅的来，覆盖节点上的模式；选“跟随节点”时按节点模式出，和以前一样。</div></div>' +
    '</div>' +
    '<div style="margin-top:12px">' + subModeSelectHTML('sub-new-mode', '') + '</div>' +
    '<div class="form-row"><label class="small">到期时间：<input type="date" data-uf-expiry disabled></label>' +
    '<label class="small check"><input type="checkbox" data-uf-permanent checked> 永久</label>' +
    '<span class="small muted">勾永久 = 永不过期；填日期 = 当天 23:59:59 到期，到期后这条订阅打不开。</span></div>' +
    trafficLimitHTML({}) +
    '<p class="small muted">开了限流才给这个人建独立转发（独立端口 → 同一落地），不开限流的继续走共享端口；超量时 80% 发 Telegram 提醒、100% 自动停用，续量或等下个周期恢复。统计是上行 + 下行合计、按 L3 字节计（含包头，比客户端显示的多几个百分点），分钟级采样、超一点正常，配额留点余量。</p>' +
    '<div style="margin-top:12px"><label class="small">后端指派：<select data-uf-backend-scope style="width:220px"><option value="group" selected>跟档位分组走</option><option value="all">全部——所有后端节点，全部入站</option><option value="node">指定节点——保存后去“发到节点”里勾</option><option value="inbound">指定入站——保存后去“发到节点”里勾</option></select> <button type="button" class="ib-help-btn" data-ib-help="user-backend" aria-label="后端指派填写说明" aria-expanded="false">!</button></label>' +
    '<span class="small muted">与“发到节点”弹窗的四级口径一致。</span></div>' +
    '<div class="error-box" data-user-error hidden></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn" type="button" data-uf-save>新建</button>' +
    '<button class="btn secondary" type="button" data-uf-cancel>取消</button></div>', true);
  if (!m) return;
  // v1.4.31（P0-10）：照抄公告弹窗的 error-box ＋ toast 双通道；校验失败与
  // 接口失败都写进 error-box，弹窗保持打开、表单保留；成功时清空。
  const userErrBox = m.querySelector('[data-user-error]');
  const showUserErr = (msg) => { if (userErrBox) { userErrBox.textContent = msg; userErrBox.hidden = false; } toast(msg, 'err'); };
  wireTrafficLimitUI(m);
  syncSubModeSelect(m.querySelector('select[name="sub-new-mode"]'), 'both');
  onIn(m, '[data-uf-permanent]', 'change', () => {
    const d = m.querySelector('[data-uf-expiry]'), p = m.querySelector('[data-uf-permanent]');
    if (d && p) d.disabled = p.checked;
  });
  wireUserPlanSelect(m, true);
  onIn(m, '[data-uf-cancel]', 'click', closeModal);
  onIn(m, '[data-uf-save]', 'click', async () => {
    const name = ((m.querySelector('#new-user-name') || {}).value || '').trim();
    if (!name) { showUserErr('请先填名字（用来认人）'); return; }
    // v1.4.32：新建用户只必填名字。密码选填（不填＝不能登录，建完明确
    // 提示）；档位选填（不选＝默认档位兜底，后端 ensureDefaultPlan 已支持）。
    // 密码填了仍须 ≥6 位。
    const password = ((m.querySelector('#new-user-password') || {}).value || '');
    if (password && password.length < 6) { showUserErr('登录密码最少 6 位，留空 = 不能登录'); return; }
    const planId = (m.querySelector('[data-uf-plan]') || {}).value || '';
    const permEl = m.querySelector('[data-uf-permanent]');
    const dateEl = m.querySelector('[data-uf-expiry]');
    const expiresAt = (permEl && permEl.checked) ? '' : (dateEl ? dateEl.value : '');
    const tl = readTrafficLimit(m);
    const username = ((m.querySelector('#new-user-username') || {}).value || '').trim();
    const body = { name, note: ((m.querySelector('#new-user-note') || {}).value || '').trim(), plan_id: planId, password, mode: subModeOf('sub-new-mode'), expires_at: expiresAt, timezone: browserTimeZone(), traffic_limit_mb: tl.limit_mb, traffic_limit_mode: tl.limit_mode, reset_mode: tl.reset_mode, reset_day: tl.reset_day, group_id: ((m.querySelector('[data-uf-group]') || {}).value || ''), backend_scope: ((m.querySelector('[data-uf-backend-scope]') || {}).value || 'group'), link_mode: ((m.querySelector('[data-uf-link-mode]') || {}).value || '') };
    if (username) body.username = username;
    if (userErrBox) userErrBox.hidden = true;
    try {
      const r = await apiPost('/api/v1/subscriptions/users', body);
      closeModal();
      const urlEl = $('#sub-user-url-value');
      if (urlEl) urlEl.textContent = r.url || '';
      lastShownSubUserId = r.id || '';
      // v1.4.31（P0-9）：成功区同时显示生成的登录账号（后端回包带 username，
      // 空着建时就是自动生成的那个），密码是刚填的。
      const accEl = $('#sub-user-username-value');
      if (accEl) accEl.textContent = r.username || username || '';
      // v1.4.32：没填密码时成功区明确提示不能登录（以前文案默认“密码是
      // 你刚填的”，没填密码时是错的）；填了密码时保持原句。
      const accNote = $('#sub-user-account-note');
      if (accNote) accNote.textContent = password ? '登录账号是上面这个，密码是你刚填的；以后在用户列表名字列小字里也能看到账号。' : '没填登录密码，这个账号还不能登录；以后在用户列表点“编辑”设置密码。';
      const accBox = $('#sub-user-account');
      if (accBox) { accBox.classList.remove('hidden'); accBox.hidden = false; }
      const box = $('#sub-user-once');
      if (box) { box.classList.remove('hidden'); box.hidden = false; }
      // v1.4.39：新建成功后切到“订阅用户”选项卡，让成功区（链接＋登录账号）立刻可见
      // （用户可能正在“分组”或“套餐档位”选项卡里建用户，成功区在“订阅用户”选项卡里）。
      showSubwsTab('users');
      if (r.warning) toast(r.warning, 'err');
      else toast(password ? '订阅用户已新建，链接显示在下面，随时能复制' : '订阅用户已新建，链接显示在下面；没填登录密码，这个账号还不能登录，以后在编辑用户里设置密码', 'ok');
      loadSubUsers();
    } catch (err) { showUserErr('新建失败：' + err.message); }
  });
}
// 重置一个订阅用户的登录密码（v1.4.27）：弹窗只填新密码；重置后该用户
// 已登录的客户端会话被吊销，须用新密码重新登录；订阅链接不变。
// 确认说明直接写在弹窗里（不再套一层 confirmModal：confirmModal 会顶掉
// 当前弹窗，失败时表单就回不来了）。
async function openSubResetPasswordModal(u) {
  const m = openModal('<h2>重置密码：' + esc(u.name || u.id) + '</h2>' +
    '<p class="muted small">重置后该用户已登录的客户端会话将被吊销，须用新密码重新登录；订阅链接不变，其他人照常。</p>' +
    '<div><label for="reset-pw">新密码 <button type="button" class="info-btn" data-info="h144" aria-label="查看说明">!</button><span class="hint" hidden>必填，最少 6 位</span><button type="button" class="ib-help-btn" data-ib-help="user-password" aria-label="登录密码填写说明" aria-expanded="false">!</button></label><input id="reset-pw" type="password" autocomplete="new-password" data-reset-pw placeholder="最少 6 位" maxlength="64"></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn danger" type="button" data-reset-save>重置密码</button>' +
    '<button class="btn secondary" type="button" data-reset-cancel>取消</button></div>');
  if (!m) return;
  onIn(m, '[data-reset-cancel]', 'click', closeModal);
  onIn(m, '[data-reset-save]', 'click', async () => {
    const pw = ((m.querySelector('[data-reset-pw]') || {}).value || '');
    if (!pw || pw.length < 6) { toast('新密码最少 6 位', 'err'); return; }
    try {
      await apiPost('/api/v1/subscriptions/users/' + encodeURIComponent(u.id) + '/reset-password', { password: pw });
      closeModal();
      toast('密码已重置，该用户须用新密码重新登录', 'ok');
    } catch (err) { toast('重置失败：' + err.message, 'err'); }
  });
}
// ---------- 套餐档位（v1.4.27，订阅体系统一方案 B） ----------
// 一档 = 一套默认值（流量上限、算法、重置、到期天数、订阅出哪些节点、关联分组），
// 建用户时选档位按默认值填好，可再改。永远至少有一条“默认”档位。
let subPlansCache = []; // 最近一次拉到的档位列表（下拉与弹窗共用）
let subPlanSearch = ''; // 档位列表搜索词
let subPlanPage = 1;
function planTrafficText(p) {
  const mb = p.traffic_limit_mb || 0;
  return mb ? fmtBytes(mb * 1048576) : '不限流';
}
function planExpiresText(p) {
  const d = p.expires_days || 0;
  return d ? d + ' 天' : '永久';
}
function planResetText(p) {
  if (p.traffic_limit_mode !== 'monthly') return '累计';
  if (p.reset_mode === 'anniversary') return '按月，跟随生成日';
  if (p.reset_mode === 'custom') return '按月，每月 ' + (p.reset_day || 1) + ' 号';
  return '按月，每月 1 号';
}
function defaultPlanId() {
  const d = (subPlansCache || []).find((p) => p.name === '默认');
  return d ? d.id : ((subPlansCache[0] || {}).id || '');
}
function planDefaultsLine(p) {
  if (!p) return '';
  return '档位默认值：流量 ' + planTrafficText(p) + ' · ' + planResetText(p) +
    ' · 到期 ' + planExpiresText(p) + ' · 分组 ' + (p.group_name || '不关联') + ' · 内容' + subModeLabel(p.mode);
}
function planSelectOptions(selectedId) {
  return (subPlansCache || []).map((p) => '<option value="' + esc(p.id) + '"' + (p.id === selectedId ? ' selected' : '') + '>' + esc(p.name) + '</option>').join('');
}
async function loadSubPlans() {
  const list = $('#sub-plan-list');
  if (!list) return;
  try {
    const r = await api('/api/v1/subscriptions/plans');
    subPlansCache = r.plans || [];
    const filtered = subPlansCache.filter((p) => matchSubText(subPlanSearch, [p.name, p.note, p.group_name]));
    if (!subPlansCache.length) { list.innerHTML = '<p class="muted small">还没有档位：点“新建档位”，先建一条“默认”档位。</p>'; return; }
    if (!filtered.length) { list.innerHTML = '<p class="muted small">没有匹配的档位，换个关键词试试。</p>'; return; }
    const pg = paginate(filtered, subPlanPage);
    subPlanPage = pg.cur;
    list.innerHTML = '<div class="table-wrap"><table><thead><tr><th>名字</th><th>关联分组</th><th>流量上限</th><th>到期天数</th><th>订阅出哪些节点</th><th>用户数</th><th>操作</th></tr></thead><tbody>' +
      pg.slice.map((p) => '<tr><td>' + esc(p.name || '') + (p.note ? '<br><span class="small muted">' + esc(p.note) + '</span>' : '') + '</td>' +
        '<td>' + esc(p.group_name || '不关联') + '</td>' +
        '<td>' + esc(planTrafficText(p) + '（' + planResetText(p) + '）') + '</td>' +
        '<td>' + esc(planExpiresText(p)) + '</td>' +
        '<td>' + esc(subModeLabel(p.mode)) + '</td>' +
        '<td>' + esc(String(p.user_count == null ? 0 : p.user_count)) + '</td>' +
        '<td><button class="btn secondary sm" type="button" data-sub-plan-edit="' + esc(p.id) + '">编辑</button> <button class="btn danger sm" type="button" data-sub-plan-delete="' + esc(p.id) + '">删除</button></td></tr>').join('') +
      '</tbody></table></div>' + pagerHtml(pg.total, pg.cur, pg.totalPages, 'subplan') +
      '<p class="muted small">删档位不删用户：有用户在用时后端会拒绝删除，先把这些用户换到别的档位再删。</p>';
    if (pg.totalPages > 1 || pg.total > 10) wirePager(list, 'subplan', pg.cur, pg.totalPages, (p) => { subPlanPage = p; loadSubPlans(); });
    $$('[data-sub-plan-edit]', list).forEach((b) => b.addEventListener('click', () => {
      const p = subPlansCache.find((x) => x.id === b.dataset.subPlanEdit);
      if (p) openSubPlanModal(p);
    }));
    $$('[data-sub-plan-delete]', list).forEach((b) => b.addEventListener('click', async () => {
      const p = subPlansCache.find((x) => x.id === b.dataset.subPlanDelete);
      const n = p ? (p.user_count || 0) : 0;
      const ok = await confirmModal('删除档位', '<p>删掉档位「' + esc(p ? p.name : '') + '」？' + (n > 0 ? '该档位下有 <b>' + n + ' 个用户</b>在用，后端会拒绝删除：要先把这些用户换到别的档位再删。' : '该档位下没有用户。') + '删除后档位本身消失，不删用户、不换链接。确定吗？</p>', '删除', true);
      if (!ok) return;
      try { await api('/api/v1/subscriptions/plans/' + encodeURIComponent(b.dataset.subPlanDelete), { method: 'DELETE' }); toast('档位已删除', 'ok'); loadSubPlans(); loadSubUsers(); }
      catch (e) { toast('删除失败：' + e.message, 'err'); }
    }));
  } catch (e) { list.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>'; }
}
// MB 转 GB 显示（v1.4.33，P1-3）：历史 MB 值按 /1024 显示；整除显示整数，
// 否则保留两位小数（如 1536 MB → 1.5 GB）。
function mbToGbDisplay(mb) {
  const v = (mb || 0) / 1024;
  return String(Number.isInteger(v) ? v : Math.round(v * 100) / 100);
}
// 档位到期示例日期（v1.4.33，P1-3）：自建用户起 N 天，按浏览器本地日期算。
function planExpiryExample(days) {
  if (!days || days <= 0) return '永久，不过期';
  const d = new Date(Date.now() + days * 86400000);
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  return '约 ' + d.getFullYear() + '-' + mm + '-' + dd + ' 到期（自建用户起 ' + days + ' 天）';
}
// 新建/编辑档位弹窗：字段与新建一致（编辑弹窗字段与新建一致）。
function openSubPlanModal(plan) {
  const isEdit = !!plan;
  const p = plan || {};
  const m = openModal('<h2>' + esc(isEdit ? '编辑档位' : '新建档位') + '</h2>' +
    '<p class="muted small">档位是一套默认值：建用户时选档位，流量、到期与分组按这里填好，可再改。</p>' +
    '<div class="form-grid">' +
    '<div><label for="plan-name">名字 <button type="button" class="info-btn" data-info="h145" aria-label="查看说明">!</button><span class="hint" hidden>必填</span><button type="button" class="ib-help-btn" data-ib-help="plan-name" aria-label="名字填写说明" aria-expanded="false">!</button></label><input id="plan-name" type="text" value="' + esc(p.name || '') + '" placeholder="如 默认、V1" maxlength="64"></div>' +
    '<div><label for="plan-group">关联分组 <button type="button" class="info-btn" data-info="h146" aria-label="查看说明">!</button><span class="hint" hidden>选填</span><button type="button" class="ib-help-btn" data-ib-help="plan-group" aria-label="关联分组填写说明" aria-expanded="false">!</button></label><select id="plan-group"><option value="">不关联</option>' + (subGroupsCache || []).map((g) => '<option value="' + esc(g.id) + '">' + esc(g.name) + '</option>').join('') + '</select></div>' +
    '<div><label for="plan-traffic-gb">流量上限（GB） <button type="button" class="info-btn" data-info="h147" aria-label="查看说明">!</button><span class="hint" hidden>必填，0 = 不限流</span><button type="button" class="ib-help-btn" data-ib-help="plan-traffic" aria-label="流量上限填写说明" aria-expanded="false">!</button></label><input id="plan-traffic-gb" type="number" min="0" step="0.01" value="' + esc(mbToGbDisplay(p.traffic_limit_mb)) + '"></div>' +
    '<p class="small muted" data-plan-tl-note hidden>不限流时不用填算法、重置与几号。</p>' +
    '<div><label for="plan-traffic-mode">算法 <button type="button" class="info-btn" data-info="h148" aria-label="查看说明">!</button><span class="hint" hidden>必填</span><button type="button" class="ib-help-btn" data-ib-help="plan-traffic-mode" aria-label="算法填写说明" aria-expanded="false">!</button></label><select id="plan-traffic-mode"><option value="total">累计（整个生命周期）</option><option value="monthly">按月（每月重置）</option></select></div>' +
    '<div><label for="plan-reset">重置 <button type="button" class="info-btn" data-info="h149" aria-label="查看说明">!</button><span class="hint" hidden>按月时有效</span><button type="button" class="ib-help-btn" data-ib-help="plan-reset" aria-label="重置填写说明" aria-expanded="false">!</button></label><select id="plan-reset"><option value="monthly">每月 1 号</option><option value="anniversary">跟随生成日</option><option value="custom">自定义每月几号</option></select></div>' +
    '<div><label for="plan-reset-day">几号 <button type="button" class="info-btn" data-info="h150" aria-label="查看说明">!</button><span class="hint" hidden>自定义时填 1–31</span></label><input id="plan-reset-day" type="number" min="1" max="31" value="' + esc(String(p.reset_day || 1)) + '"></div>' +
    '<div><label for="plan-expires">到期天数 <button type="button" class="info-btn" data-info="h151" aria-label="查看说明">!</button><span class="hint" hidden>必填，0 = 永久</span><button type="button" class="ib-help-btn" data-ib-help="plan-expires" aria-label="到期天数填写说明" aria-expanded="false">!</button></label><input id="plan-expires" type="number" min="0" step="1" value="' + esc(String(p.expires_days == null ? 0 : p.expires_days)) + '"><div class="small muted" data-plan-expires-example></div></div>' +
    '<div><label for="plan-mode">订阅出哪些节点 <button type="button" class="info-btn" data-info="h152" aria-label="查看说明">!</button><span class="hint" hidden>必填</span><button type="button" class="ib-help-btn" data-ib-help="plan-content" aria-label="订阅出哪些节点填写说明" aria-expanded="false">!</button></label><select id="plan-mode"><option value="both">全部</option><option value="relay">仅中转</option><option value="direct">仅直连</option></select></div>' +
    '<div class="full"><label for="plan-note">备注 <button type="button" class="info-btn" data-info="h153" aria-label="查看说明">!</button><span class="hint" hidden>选填</span><button type="button" class="ib-help-btn" data-ib-help="plan-note" aria-label="备注填写说明" aria-expanded="false">!</button></label><input id="plan-note" type="text" value="' + esc(p.note || '') + '" placeholder="选填，如价格、适用人群"></div>' +
    '</div>' +
    '<div class="error-box" data-plan-error hidden></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn" type="button" data-plan-save>保存</button>' +
    '<button class="btn secondary" type="button" data-plan-cancel>取消</button></div>', true);
  if (!m) return;
  // v1.4.31（P0-10）：照抄公告弹窗的 error-box ＋ toast 双通道。
  const planErrBox = m.querySelector('[data-plan-error]');
  const showPlanErr = (msg) => { if (planErrBox) { planErrBox.textContent = msg; planErrBox.hidden = false; } toast(msg, 'err'); };
  const setSel = (id, v) => { const el = m.querySelector('#' + id); if (el) el.value = v; };
  setSel('plan-group', p.group_id || '');
  setSel('plan-traffic-mode', p.traffic_limit_mode || 'total');
  setSel('plan-reset', p.reset_mode || 'monthly');
  setSel('plan-mode', subModeValid(p.mode || 'both'));
  // 联动：算法不是按月时重置与几号置灰；重置不是自定义时几号置灰。
  // v1.4.33（P1-4）：GB 填 0（不限流）时算法／重置／几号整组置灰并显示
  // “不限流时不用填”；保存时各字段仍按原值发，不悄悄改算法。
  const syncPlanTl = () => {
    const gbEl = m.querySelector('#plan-traffic-gb');
    const mode = m.querySelector('#plan-traffic-mode');
    const reset = m.querySelector('#plan-reset');
    const day = m.querySelector('#plan-reset-day');
    const note = m.querySelector('[data-plan-tl-note]');
    const monthly = mode && mode.value === 'monthly';
    const unlimited = gbEl && Number(gbEl.value) === 0;
    if (mode) mode.disabled = !!unlimited;
    if (reset) reset.disabled = !!unlimited || !monthly;
    if (day) day.disabled = !!unlimited || !(monthly && reset && reset.value === 'custom');
    if (note) note.hidden = !unlimited;
  };
  ['#plan-traffic-gb', '#plan-traffic-mode', '#plan-reset'].forEach((s) => { const el = m.querySelector(s); if (el) el.addEventListener(s === '#plan-traffic-gb' ? 'input' : 'change', syncPlanTl); });
  syncPlanTl();
  // v1.4.33（P1-3）：到期天数下方即时算出示例日期（本地时区）。
  const syncPlanExpiresExample = () => {
    const ex = m.querySelector('[data-plan-expires-example]');
    if (ex) ex.textContent = planExpiryExample(Number((m.querySelector('#plan-expires') || {}).value) || 0);
  };
  const expInput = m.querySelector('#plan-expires');
  if (expInput) expInput.addEventListener('input', syncPlanExpiresExample);
  syncPlanExpiresExample();
  onIn(m, '[data-plan-cancel]', 'click', closeModal);
  onIn(m, '[data-plan-save]', 'click', async () => {
    const name = ((m.querySelector('#plan-name') || {}).value || '').trim();
    if (!name) { showPlanErr('请先填档位名字'); return; }
    const trafficGb = Number((m.querySelector('#plan-traffic-gb') || {}).value) || 0;
    if (trafficGb < 0) { showPlanErr('流量上限不能小于 0'); return; }
    const trafficMb = Math.round(trafficGb * 1024);
    const expiresDays = Number((m.querySelector('#plan-expires') || {}).value) || 0;
    if (expiresDays < 0) { showPlanErr('到期天数不能小于 0'); return; }
    const body = {
      name,
      group_id: (m.querySelector('#plan-group') || {}).value || '',
      traffic_limit_mb: Math.max(0, Math.round(trafficMb)),
      traffic_limit_mode: (m.querySelector('#plan-traffic-mode') || {}).value || 'total',
      reset_mode: (m.querySelector('#plan-reset') || {}).value || 'monthly',
      reset_day: Math.min(31, Math.max(1, Number((m.querySelector('#plan-reset-day') || {}).value) || 1)),
      expires_days: Math.max(0, Math.round(expiresDays)),
      mode: subModeValid((m.querySelector('#plan-mode') || {}).value || 'both'),
      note: ((m.querySelector('#plan-note') || {}).value || '').trim(),
    };
    if (planErrBox) planErrBox.hidden = true;
    try {
      if (isEdit) await api('/api/v1/subscriptions/plans/' + encodeURIComponent(plan.id), { method: 'PUT', body: JSON.stringify(body) });
      else await apiPost('/api/v1/subscriptions/plans', body);
      closeModal();
      toast(isEdit ? '档位已保存' : '档位已新建', 'ok');
      loadSubPlans();
    } catch (err) { showPlanErr('保存失败：' + err.message); }
  });
}
// 订阅工作区选项卡互跳 + 设置页指针卡跳订阅页（v1.4.33，v1.4.39 改切选项卡）：
// 栏内按钮切到对应选项卡，不用换顶级导航；设置页里的指针卡点一下直接 goto('subscription')。
function initSubscriptionJumps() {
  // v1.4.39：订阅页三栏改成子选项卡，互跳按钮改切选项卡（不再滚动到卡片）；
  // 切完再把目标选项卡按钮聚焦，键盘用户知道焦点在哪。
  $$('[data-sub-jump]').forEach((b) => b.addEventListener('click', () => {
    const tab = b.dataset.subJump || '';
    if (!subwsTabValid(tab)) return;
    showSubwsTab(tab);
    const btn = document.getElementById('subws-tab-' + tab);
    if (btn) btn.focus();
  }));
  $$('[data-sub-goto]').forEach((b) => b.addEventListener('click', () => goto(b.dataset.subGoto || 'subscription')));
}
function initSubPlans() {
  on('#sub-plan-create', 'click', () => openSubPlanModal(null));
  wireListSearch('#sub-plan-search', (q) => { subPlanSearch = q; subPlanPage = 1; loadSubPlans(); });
}
// ---------- 分组（权限组，v1.3.26） ----------
// 一组 = 一组落地 + 一组用户，组里的人用组里的节点。建一次组、加用户就行，
// 不用每人重复勾落地；改组的落地，组里所有人的订阅下次更新立即同步。
let subGroupsCache = []; // 最近一次拉到的分组列表（下拉与弹窗共用）
let subGroupSearch = ''; // 分组列表搜索词
let subGroupPage = 1;
function populateSubGroupSelect(sel, selectedId) {
  if (!sel) return;
  const cur = selectedId !== undefined ? selectedId : sel.value;
  sel.innerHTML = '<option value="">不分组</option>' + (subGroupsCache || []).map((g) => '<option value="' + esc(g.id) + '"' + (g.id === cur ? ' selected' : '') + '>' + esc(g.name) + '</option>').join('');
  sel.value = cur || '';
}
async function loadSubGroups() {
  const list = $('#sub-group-list');
  if (!list) return;
  try {
    const r = await api('/api/v1/subscriptions/groups');
    subGroupsCache = r.groups || [];
    const filtered = subGroupsCache.filter((g) => matchSubText(subGroupSearch, [g.name, g.note, g.summary].concat((g.members || []).map((mm) => mm.name))));
    if (!subGroupsCache.length) { list.innerHTML = '<p class="muted small">还没有分组：点“新建分组”，先填名字建个空组，建好后再配落地、成员与后端节点。</p>'; return; }
    if (!filtered.length) { list.innerHTML = '<p class="muted small">没有匹配的分组，换个关键词试试。</p>'; return; }
    const pg = paginate(filtered, subGroupPage);
    subGroupPage = pg.cur;
    // v1.4.35（P2-8）：分组列表改成与档位一致的表格（名字／落地数／成员数／后端节点数／操作），
    // 落地数与成员数不再只藏在 summary 小字里。
    list.innerHTML = '<h3>分组</h3><div class="table-wrap"><table><thead><tr><th>名字</th><th>落地数</th><th>成员数</th><th>后端节点数</th><th>操作</th></tr></thead><tbody>' +
      pg.slice.map((g) => '<tr><td>' + esc(g.name || '') + (g.note ? '<br><span class="small muted">' + esc(g.note) + '</span>' : '') + '</td>' +
        '<td>' + ((g.selection || []).filter((e) => !e.node).length) + '</td>' +
        '<td>' + ((g.members || []).length) + '</td>' +
        '<td>' + ((g.backend_node_ids || []).length) + '</td>' +
        '<td><button class="btn secondary sm" type="button" data-sub-group-members="' + esc(g.id) + '">成员</button> <button class="btn secondary sm" type="button" data-sub-group-edit="' + esc(g.id) + '">编辑</button> <button class="btn danger sm" type="button" data-sub-group-delete="' + esc(g.id) + '">删除</button></td></tr>').join('') +
      '</tbody></table></div>' + pagerHtml(pg.total, pg.cur, pg.totalPages, 'subgroup') +
      '<p class="muted small">删组不删用户、不换令牌：成员恢复自己原来勾的落地，链接不变。空组里的成员按自己的勾选出订阅，不会断网。</p>';
    if (pg.totalPages > 1 || pg.total > 10) wirePager(list, 'subgroup', pg.cur, pg.totalPages, (p) => { subGroupPage = p; loadSubGroups(); });
    $$('[data-sub-group-members]', list).forEach((b) => b.addEventListener('click', () => {
      const g = subGroupsCache.find((x) => x.id === b.dataset.subGroupMembers);
      if (g) openSubGroupDetailModal(g);
    }));
    $$('[data-sub-group-edit]', list).forEach((b) => b.addEventListener('click', () => {
      const g = subGroupsCache.find((x) => x.id === b.dataset.subGroupEdit);
      if (g) openSubGroupModal(g);
    }));
    $$('[data-sub-group-delete]', list).forEach((b) => b.addEventListener('click', async () => {
      const g = subGroupsCache.find((x) => x.id === b.dataset.subGroupDelete);
      const ok = await confirmModal('删除分组', '<p>删掉分组「' + esc(g ? g.name : '') + '」？成员恢复自己原来勾的落地，不删用户、不换令牌、链接不变。确定吗？</p>', '删除', true);
      if (!ok) return;
      try { await api('/api/v1/subscriptions/groups/' + encodeURIComponent(b.dataset.subGroupDelete), { method: 'DELETE' }); toast('分组已删除，成员已恢复自己勾选', 'ok'); loadSubGroups(); loadSubUsers(); }
      catch (e) { toast('删除失败：' + e.message, 'err'); }
    }));
  } catch (e) { list.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>'; }
}
// 新建/编辑分组弹窗（v1.4.32，先建后配）：新建分两步——第 1 步只填
// 名字（必填）＋备注（选填），点“建组”即建成空组，进入第 2 步组详情页
// （openSubGroupDetailModal）配落地、成员与后端节点；编辑走原来的单
// 弹窗，但落地集合允许清空（空组也能保存）。成员多选只列订阅用户
// （v1.4.31 起不再列合并订阅）。
async function openSubGroupModal(group) {
  if (!group) {
    const m1 = openModal('<h2>新建分组</h2>' +
      '<p class="muted small">先建个空组：只填名字就能建，落地、成员与后端节点建好后再配，不用一次全勾完。</p>' +
      '<label class="small">名字：<input type="text" data-group-name style="width:200px" placeholder="如 美国组"></label>' +
      '<label class="small" style="margin-left:8px">备注：<input type="text" data-group-note style="width:160px" placeholder="选填"></label>' +
      '<div class="error-box" data-group-error hidden></div>' +
      '<div class="btn-row" style="margin-top:12px"><button class="btn" type="button" data-group-save>建组</button>' +
      '<button class="btn secondary" type="button" data-group-cancel>取消</button></div>', true);
    if (!m1) return;
    const errBox1 = m1.querySelector('[data-group-error]');
    const showErr1 = (msg) => { if (errBox1) { errBox1.textContent = msg; errBox1.hidden = false; } toast(msg, 'err'); };
    onIn(m1, '[data-group-cancel]', 'click', closeModal);
    onIn(m1, '[data-group-save]', 'click', async () => {
      const name = ((m1.querySelector('[data-group-name]') || {}).value || '').trim();
      if (!name) { showErr1('请先填分组名字'); return; }
      const note = ((m1.querySelector('[data-group-note]') || {}).value || '').trim();
      if (errBox1) errBox1.hidden = true;
      try {
        const r = await apiPost('/api/v1/subscriptions/groups', { name, note, selection: [], members: [], backend_node_ids: [] });
        closeModal();
        toast('分组已新建（空组），下面配落地、成员与后端节点', 'ok');
        loadSubGroups(); loadSubUsers();
        openSubGroupDetailModal({ id: r.id, name, note, selection: [], members: [], backend_node_ids: [] });
      } catch (err) { showErr1('新建失败：' + err.message); }
    });
    return;
  }
  const isEdit = true;
  const m = openModal('<h2>编辑分组</h2>' +
    '<p class="muted small">一组 = 一组落地 + 一组用户，组里的人用组里的节点。改组的落地，组里所有人的订阅下次更新立即同步，链接不变。</p>' +
    '<label class="small">名字：<input type="text" data-group-name style="width:200px" value="' + esc(group ? group.name || '' : '') + '" placeholder="如 美国组"></label>' +
    '<label class="small" style="margin-left:8px">备注：<input type="text" data-group-note style="width:160px" value="' + esc(group ? group.note || '' : '') + '" placeholder="选填"></label>' +
    '<div data-group-tree style="margin-top:12px">加载中…</div>' +
    '<p class="muted small">落地可以先不勾：空组也能保存；组里的人在空组里时按自己的勾选出订阅，不会断网。后端节点也在上面的树里勾（节点下不勾入站 = 该节点全部入站）。</p>' +
    '<div data-group-members style="margin-top:12px">加载中…</div>' +
    '<p class="muted small">成员一人只能进一个组：勾了这里的人，会自动从原来那个组里出来。</p>' +
    '<div class="error-box" data-group-error hidden></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn" type="button" data-group-save>保存</button>' +
    '<button class="btn secondary" type="button" data-group-cancel>取消</button></div>', true);
  if (!m) return;
  // v1.4.31（P0-10）：照抄公告弹窗的 error-box ＋ toast 双通道。
  const groupErrBox = m.querySelector('[data-group-error]');
  const showGroupErr = (msg) => { if (groupErrBox) { groupErrBox.textContent = msg; groupErrBox.hidden = false; } toast(msg, 'err'); };
  const checked = {};
  markCheckedForSelection(checked, group ? group.selection || [] : []);
  const treeBox = m.querySelector('[data-group-tree]');
  try {
    // v1.4.47：分组的树也带后端节点（节点→入站三级，只列本机节点）；
    // 后端节点不再是树外单独一排复选框，勾选与后端节点 id 都从这棵树出。
    const panels = await fetchSubTreePanels(true, { localNodesOnly: true });
    renderSubEditTree(treeBox, panels, checked, { showNodes: true });
  } catch (e) {
    if (treeBox) treeBox.innerHTML = '<div class="error-box">勾选树加载失败：' + esc(e.message) + '</div>';
  }
  // 成员多选：只列订阅用户（v1.4.31，P0-4：合并订阅已退场，不再列出；
  // 已在组里的合并订阅成员保存时原样保留，不会被踢出）。当前成员预选；
  // 已在别的组里的人会标注出来，勾过来即换组。
  const memBox = m.querySelector('[data-group-members]');
  let members = { users: [] };
  try {
    const ru = await api('/api/v1/subscriptions/users');
    members.users = ru.users || [];
  } catch (e) {
    if (memBox) memBox.innerHTML = '<div class="error-box">成员列表加载失败：' + esc(e.message) + '</div>';
  }
  // v1.4.83：成员列表加搜索＋分页＋跳页＋每页条数（跟勾选树同一套做法：
  // wirePager／pagerHtml／paginate，条数与树共用同一个 localStorage 键）。
  // 勾选存在 selectedMemberIds 集合里（事实来源），不在 DOM 里读——
  // 翻页后别的页的框不在页面上，保存时读 DOM 会丢勾选。集合初值就是
  // 当前组已有的成员；点框只改集合＋小结文字，不重渲染。
  const selectedMemberIds = new Set((group ? group.members || [] : []).filter((x) => x.kind === 'user').map((x) => x.id));
  let memberQuery = '';
  let memberPage = 1;
  let memberPageSize = subTreeStoredPageSize();
  let memberPageInfo = { cur: 1, totalPages: 1 };
  const memberSummaryText = () => selectedMemberIds.size ? '已选 ' + selectedMemberIds.size + ' 个成员' : '未选任何成员';
  const renderMembers = () => {
    if (!memBox) return;
    const s = memberQuery.trim().toLowerCase();
    const filtered = s ? members.users.filter((u) => (u.name || '').toLowerCase().indexOf(s) !== -1) : members.users;
    const pg = paginate(filtered, memberPage, memberPageSize);
    memberPage = pg.cur;
    memberPageInfo = { cur: pg.cur, totalPages: pg.totalPages };
    let h = '<p class="small"><b>成员</b></p>';
    h += '<p class="small" style="margin-top:8px"><b>订阅用户</b></p>';
    h += '<input type="text" data-member-search placeholder="搜索成员（名字）" value="' + esc(memberQuery) + '" aria-label="搜索成员">';
    h += '<p class="muted small" data-member-summary style="margin:6px 0 0">' + esc(memberSummaryText()) + '</p>';
    if (!members.users.length) {
      h += '<p class="muted small">还没有订阅用户。</p>';
    } else if (!pg.slice.length) {
      h += '<p class="muted small">没有匹配的成员。</p>';
    } else {
      h += pg.slice.map((u) => '<label class="checkbox-row"><input type="checkbox" data-group-member-user="' + esc(u.id) + '"' + (selectedMemberIds.has(u.id) ? ' checked' : '') + '><span>' + esc(u.name || '') + (u.group_id && u.group_id !== (group ? group.id : '') ? ' <span class="muted small">（在分组「' + esc(u.group_name || '') + '」里）</span>' : '') + '</span></label>').join('');
    }
    h += pagerHtml(pg.total, pg.cur, pg.totalPages, 'membersub', { size: memberPageSize });
    memBox.innerHTML = h;
    wireMembers();
  };
  const wireMembers = () => {
    $$('[data-group-member-user]', memBox).forEach((cb) => cb.addEventListener('change', () => {
      const id = cb.dataset.groupMemberUser;
      if (cb.checked) selectedMemberIds.add(id); else selectedMemberIds.delete(id);
      const sum = memBox.querySelector('[data-member-summary]');
      if (sum) sum.textContent = memberSummaryText();
    }));
    // 搜索：输完即过滤（先过滤再分页），重渲染后把焦点与光标还给搜索框。
    // v1.4.82 同款：输入法组词时 input 事件的 isComposing 为 true，此时不重
    // 渲染，等 compositionend 后再跑一次过滤，否则中文打不出来。
    const si = memBox.querySelector('[data-member-search]');
    if (si) {
      const applySearch = () => {
        memberQuery = si.value;
        memberPage = 1;
        renderMembers();
        const ni = memBox.querySelector('[data-member-search]');
        if (ni) { ni.focus(); try { ni.setSelectionRange(ni.value.length, ni.value.length); } catch (e) { /* 没有这方法就跳过 */ } }
      };
      si.addEventListener('input', (e) => {
        if (e.isComposing) return;
        applySearch();
      });
      si.addEventListener('compositionend', () => { applySearch(); });
    }
    // 分页条（命名空间 membersub，沿用 wirePager／pagerHtml；命名空间里
    // 不能带横线——wirePager 读的是 dataset[ns + 'Page']）。
    wirePager(memBox, 'membersub', memberPageInfo.cur, memberPageInfo.totalPages, (pg) => { memberPage = pg; renderMembers(); }, (v) => { savePageSize(v); memberPageSize = v; memberPage = 1; renderMembers(); });
  };
  renderMembers();
  onIn(m, '[data-group-cancel]', 'click', closeModal);
  onIn(m, '[data-group-save]', 'click', async () => {
    const name = ((m.querySelector('[data-group-name]') || {}).value || '').trim();
    if (!name) { showGroupErr('请先填分组名字'); return; }
    const selection = subEditTreeSelection(checked);
    // v1.4.83：保存读 selectedMemberIds 集合，不读页面上的框——翻页后别的页
    // 的框不在 DOM 里，读 DOM 会丢勾选；集合就是事实来源。
    const members = Array.from(selectedMemberIds).map((id) => ({ kind: 'user', id }));
    // v1.4.47：后端节点 id 从树里勾的节点派生（与后端 derivation 一致，
    // 树是唯一事实来源）；不勾节点 = 组级指派下成员上不了任何后端节点。
    const backend_node_ids = subEditTreeNodeIDs(checked);
    if (groupErrBox) groupErrBox.hidden = true;
    try {
      const body = { name, note: ((m.querySelector('[data-group-note]') || {}).value || '').trim(), selection, members, backend_node_ids };
      if (isEdit) await api('/api/v1/subscriptions/groups/' + encodeURIComponent(group.id), { method: 'PUT', body: JSON.stringify(body) });
      else await apiPost('/api/v1/subscriptions/groups', body);
      closeModal();
      toast(isEdit ? '分组已保存，成员订阅下次更新即同步' : '分组已新建', 'ok');
      loadSubGroups(); loadSubUsers();
    } catch (err) { showGroupErr('保存失败：' + err.message); }
  });
}
// 组详情页（v1.4.32，第 2 步）：新建空组后进入，或组行点“成员”进入。
// 三个区各自保存，不用一次全量提交：落地（勾选树，复用订阅编辑弹窗
// 同一套）与后端节点保存时走 PUT，但成员与另一区按当前值原样带上；
// 成员加/减走增量接口（一次只动一个人，漏勾不会踢人）。勾已在别组的人
// 时二次确认“这个人会从原组出来”。
async function openSubGroupDetailModal(group) {
  let cur = group;
  const m = openModal('<h2>分组：' + esc(cur.name || '') + '</h2>' +
    '<p class="muted small" data-detail-summary></p>' +
    '<div data-detail-landings style="margin-top:12px">加载中…</div>' +
    '<div data-detail-members style="margin-top:12px">加载中…</div>' +
    '<div class="error-box" data-detail-error hidden></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn secondary" type="button" data-detail-close>完成</button></div>', true);
  if (!m) return;
  const errBox = m.querySelector('[data-detail-error]');
  const showErr = (msg) => { if (errBox) { errBox.textContent = msg; errBox.hidden = false; } toast(msg, 'err'); };
  const clearErr = () => { if (errBox) errBox.hidden = true; };
  let memberSearch = '';
  let addSearch = '';
  const memberPairs = () => (cur.members || []).map((x) => ({ kind: x.kind, id: x.id }));
  const refreshGroup = async () => {
    try {
      const r = await api('/api/v1/subscriptions/groups');
      const found = (r.groups || []).find((x) => x.id === cur.id);
      if (found) cur = found;
    } catch (e) { /* 拉不到就用手头的 cur 继续画 */ }
    renderSummary();
    await renderLandings();
    await renderMembers();
  };
  const renderSummary = () => {
    const el = m.querySelector('[data-detail-summary]');
    if (!el) return;
    const sel = cur.selection || [];
    const nLandings = sel.filter((e) => !e.node).length;
    const nNodes = sel.filter((e) => e.node).length;
    el.textContent = (cur.note ? cur.note + ' · ' : '') + (sel.length ? (cur.summary || '') + ' · 落地 ' + nLandings + ' 个、后端节点 ' + nNodes + ' 个' : '空组 · 落地 0 个（成员按自己的勾选出订阅，不会断网）') + ' · ' + (cur.members || []).length + ' 个成员';
  };
  const renderLandings = async () => {
    const box = m.querySelector('[data-detail-landings]');
    if (!box) return;
    const checked = {};
    markCheckedForSelection(checked, cur.selection || []);
    box.innerHTML = '<p class="small"><b>落地与后端节点</b> <span class="muted">（勾了才按组的落地出内容；不勾就是空组；节点下不勾入站 = 该节点全部入站）</span></p><div data-detail-tree>加载中…</div>' +
      '<div class="btn-row" style="margin-top:8px"><button class="btn sm" type="button" data-detail-save-landings>保存落地与后端节点</button></div>';
    const treeBox = box.querySelector('[data-detail-tree]');
    try {
      const panels = await fetchSubTreePanels(true, { localNodesOnly: true });
      renderSubEditTree(treeBox, panels, checked, { showNodes: true });
    } catch (e) {
      if (treeBox) treeBox.innerHTML = '<div class="error-box">勾选树加载失败：' + esc(e.message) + '</div>';
    }
    box.querySelector('[data-detail-save-landings]').addEventListener('click', async () => {
      clearErr();
      // v1.4.47：后端节点 id 从树里勾的节点派生（与后端 derivation 一致）。
      const body = { name: cur.name, note: cur.note || '', selection: subEditTreeSelection(checked), members: memberPairs(), backend_node_ids: subEditTreeNodeIDs(checked) };
      try {
        await api('/api/v1/subscriptions/groups/' + encodeURIComponent(cur.id), { method: 'PUT', body: JSON.stringify(body) });
        toast('落地与后端节点已保存，成员订阅下次更新即同步', 'ok');
        loadSubGroups(); loadSubUsers();
        await refreshGroup();
      } catch (err) { showErr('保存落地失败：' + err.message); }
    });
  };
  const renderMembers = async () => {
    const box = m.querySelector('[data-detail-members]');
    if (!box) return;
    let users = [];
    try {
      const ru = await api('/api/v1/subscriptions/users');
      users = ru.users || [];
    } catch (e) {
      box.innerHTML = '<div class="error-box">成员列表加载失败：' + esc(e.message) + '</div>';
      return;
    }
    const curIds = new Set((cur.members || []).filter((x) => x.kind === 'user').map((x) => x.id));
    box.innerHTML = '<p class="small"><b>成员</b> <span class="muted">（加/减一次只动一个人，不会因为漏勾把别人踢出组）</span></p>' +
      '<p><label class="small">搜索当前成员：<input type="search" data-detail-member-search style="width:180px" value="' + esc(memberSearch) + '" placeholder="名字、备注、账号"></label></p>' +
      '<div data-detail-member-list></div>' +
      '<p style="margin-top:8px"><label class="small">添加成员：<input type="search" data-detail-add-search style="width:180px" value="' + esc(addSearch) + '" placeholder="搜名字、备注、账号"></label></p>' +
      '<div data-detail-add-list></div>';
    const renderMemberList = () => {
      const listEl = box.querySelector('[data-detail-member-list]');
      if (!listEl) return;
      const q = memberSearch.trim();
      const rows = (cur.members || []).filter((x) => x.kind === 'user').filter((mm) => {
        if (!q) return true;
        const u = users.find((x) => x.id === mm.id);
        return u ? matchSubText(q, [u.name, u.note, u.username]) : matchSubText(q, [mm.name]);
      });
      listEl.innerHTML = rows.length ? rows.map((mm) => {
        const u = users.find((x) => x.id === mm.id);
        return '<div class="kv"><span>' + esc(u ? (u.name || '') : (mm.name || mm.id)) + (u && u.username ? ' <span class="small muted">' + esc(u.username) + '</span>' : '') + '</span><span><button class="btn danger sm" type="button" data-detail-remove="' + esc(mm.id) + '">移出</button></span></div>';
      }).join('') : '<p class="muted small">还没有成员。</p>';
      $$('[data-detail-remove]', listEl).forEach((b) => b.addEventListener('click', async () => {
        clearErr();
        try {
          await api('/api/v1/subscriptions/groups/' + encodeURIComponent(cur.id) + '/members/user/' + encodeURIComponent(b.dataset.detailRemove), { method: 'DELETE' });
          toast('已移出分组，这个人恢复自己原来的勾选', 'ok');
          loadSubGroups(); loadSubUsers();
          await refreshGroup();
        } catch (err) { showErr('移出失败：' + err.message); }
      }));
    };
    const renderAddList = () => {
      const listEl = box.querySelector('[data-detail-add-list]');
      if (!listEl) return;
      const q = addSearch.trim();
      const cands = users.filter((u) => !curIds.has(u.id) && (!q || matchSubText(q, [u.name, u.note, u.username])));
      listEl.innerHTML = cands.length ? cands.map((u) => '<div class="kv"><span>' + esc(u.name || '') + (u.group_id && u.group_id !== cur.id ? ' <span class="muted small">（在分组「' + esc(u.group_name || '') + '」里）</span>' : '') + '</span><span><button class="btn secondary sm" type="button" data-detail-add="' + esc(u.id) + '">加入</button></span></div>').join('') : '<p class="muted small">没有可添加的订阅用户。</p>';
      $$('[data-detail-add]', listEl).forEach((b) => b.addEventListener('click', async () => {
        const u = users.find((x) => x.id === b.dataset.detailAdd);
        if (!u) return;
        // 勾已在别组的人须二次确认。不能用 confirmModal：它会顶掉当前
        // 详情弹窗（openModal 替换 #modal-root），改用行内确认。
        if (u.group_id && u.group_id !== cur.id) {
          const row = b.closest('.kv');
          if (row) {
            row.innerHTML = '<span>「' + esc(u.name || '') + '」现在在分组「' + esc(u.group_name || '') + '」里，加进来会从原组出来，确定吗？</span><span><button class="btn sm" type="button" data-detail-add-confirm>确定加入</button> <button class="btn secondary sm" type="button" data-detail-add-cancel>取消</button></span>';
            row.querySelector('[data-detail-add-cancel]').addEventListener('click', () => renderAddList());
            row.querySelector('[data-detail-add-confirm]').addEventListener('click', async () => {
              clearErr();
              try {
                await apiPost('/api/v1/subscriptions/groups/' + encodeURIComponent(cur.id) + '/members', { kind: 'user', id: u.id });
                toast('已加入分组（从原组换过来）', 'ok');
                loadSubGroups(); loadSubUsers();
                await refreshGroup();
              } catch (err) { showErr('加入失败：' + err.message); }
            });
          }
          return;
        }
        clearErr();
        try {
          await apiPost('/api/v1/subscriptions/groups/' + encodeURIComponent(cur.id) + '/members', { kind: 'user', id: u.id });
          toast('已加入分组', 'ok');
          loadSubGroups(); loadSubUsers();
          await refreshGroup();
        } catch (err) { showErr('加入失败：' + err.message); }
      }));
    };
    box.querySelector('[data-detail-member-search]').addEventListener('input', (e) => { memberSearch = e.target.value; renderMemberList(); });
    box.querySelector('[data-detail-add-search]').addEventListener('input', (e) => { addSearch = e.target.value; renderAddList(); });
    renderMemberList();
    renderAddList();
  };
  onIn(m, '[data-detail-close]', 'click', () => { closeModal(); loadSubGroups(); loadSubUsers(); });
  renderSummary();
  await renderLandings();
  await renderMembers();
}
function initSubGroups() {
  on('#sub-group-create', 'click', () => openSubGroupModal(null));
  wireListSearch('#sub-group-search', (q) => { subGroupSearch = q; subGroupPage = 1; loadSubGroups(); });
}
// ---------- 编辑订阅用户 / 合并订阅（v1.3.19） ----------
// 把面板数据渲染成勾选树（面板框 + 落地行，半选态与全选框与集中管理页同一套）：
// container 是弹窗里的容器，panels 是 fetchSubTreePanels() 的返回，
// checked 是 "面板id:落地编号" -> true 的自有映射（改它不影响集中管理页的勾选）。
// opts.showNodes（v1.4.41，独立合并订阅的编辑树）：每面板再列后端节点
// （与落地同一套勾选交互，键是 panel:node:<节点 id>）；分组／订阅用户
// 的树不传这个选项，行为原样。
// v1.4.81：勾选树每页条数——默认 10（弹窗里 10 行一页刚好）；以前在别的
// 列表里选过条数就沿用那个记住的值（全站 localStorage 共用一个键）。
function subTreeStoredPageSize() {
  try { const v = Number(localStorage.getItem(PAGE_SIZE_KEY)); return PAGE_SIZE_OPTIONS.indexOf(v) !== -1 ? v : 10; } catch (e) { return 10; }
}
function renderSubEditTree(container, panels, checked, opts) {
  const showNodes = !!(opts && opts.showNodes);
  if (!container) return;
  // 一面板下可勾的项：落地（panel:<编号>）＋后端节点（panel:node:<id>）。
  const panelItems = (p) => {
    const items = (p.landings || []).map((l) => ({ key: subTreeKey(p.id, l.index), isNode: false }));
    if (showNodes) (p.nodes || []).forEach((n) => items.push({ key: subTreeNodeKey(p.id, n.id), isNode: true }));
    return items;
  };
  const total = panels.reduce((n, p) => n + panelItems(p).length, 0);
  const totalLandings = panels.reduce((n, p) => n + (p.landings || []).length, 0);
  const totalNodes = total - totalLandings;
  // ---- v1.4.81：视图状态（只影响显示，不影响勾选） ----
  // 展开／页码／条数／搜索记在闭包里，不混进 checked；翻页、收起、搜索都只
  // 重渲染，不动 checked。分页单位是节点行（入站藏在折叠里不占页数），
  // 落地行不参与分页（数量少、是老系统遗留）。
  let pageSize = subTreeStoredPageSize();
  let query = '';
  const expandedPanels = new Set();
  const expandedNodes = new Set();
  const panelPages = {};
  let pageInfo = {}; // 面板序号 -> {cur, totalPages}（本次渲染算出来的，供 wirePager 用）
  panels.forEach((p) => {
    panelPages[p.id] = 1;
    if (panelItems(p).some((it) => checked[it.key])) expandedPanels.add(p.id);
    if (showNodes) (p.nodes || []).forEach((n) => {
      if ((n.inbounds || []).some((ib) => checked[subTreeInboundKey(p.id, n.id, ib.tag)])) expandedNodes.add(subTreeNodeKey(p.id, n.id));
    });
  });
  const q = () => query.trim().toLowerCase();
  const nodeNameMatches = (n) => {
    const s = q();
    if (!s) return true;
    return (n.name || '').toLowerCase().indexOf(s) !== -1 || (n.address || '').toLowerCase().indexOf(s) !== -1;
  };
  const nodeMatches = (n) => {
    if (nodeNameMatches(n)) return true;
    const s = q();
    return (n.inbounds || []).some((ib) => (ib.tag || '').toLowerCase().indexOf(s) !== -1);
  };
  const landingMatches = (l) => {
    const s = q();
    if (!s) return true;
    return (l.title || '').toLowerCase().indexOf(s) !== -1;
  };
  const panelVisible = (p) => {
    if (!q()) return true;
    return (p.landings || []).some(landingMatches) || (showNodes && (p.nodes || []).some(nodeMatches));
  };
  const nodeInboundChecked = (p, n) => (n.inbounds || []).filter((ib) => checked[subTreeInboundKey(p.id, n.id, ib.tag)]).length;
  const panelCheckedCount = (p) => panelItems(p).filter((it) => checked[it.key]).length;
  const treeSummaryText = () => {
    let nl = 0, nn = 0, ni = 0;
    Object.keys(checked).forEach((k) => {
      if (!isSubTreeItemKey(k)) {
        const nk = k.slice(0, k.lastIndexOf(':'));
        if (checked[nk]) ni++;
        return;
      }
      if (k.indexOf(':node:') >= 0) nn++; else nl++;
    });
    const parts = [];
    if (nl) parts.push(nl + ' 个落地');
    if (nn) parts.push(nn + ' 个节点');
    if (ni) parts.push(ni + ' 条入站');
    return parts.length ? '已选' + parts.join('、') : '未选任何内容';
  };
  const render = () => {
    const s = q();
    pageInfo = {};
    let h = '<label class="checkbox-row"><input type="checkbox" data-edit-all><span>全选全部面板（共 ' + (showNodes ? total + ' 项：' + totalLandings + ' 个落地＋' + totalNodes + ' 个后端节点' : total + ' 个落地') + '）</span></label>';
    h += '<input type="text" data-tree-search placeholder="搜索节点（名字／地址／入站）" value="' + esc(query) + '" aria-label="搜索节点">';
    h += '<p class="muted small" data-tree-summary style="margin:6px 0 0">' + esc(treeSummaryText()) + '</p>';
    panels.forEach((p, pi) => {
      if (!panelVisible(p)) return;
      const nodes = showNodes ? (p.nodes || []) : [];
      const items = panelItems(p);
      const expanded = !!s || expandedPanels.has(p.id);
      h += '<div style="margin-top:10px"><div class="subtree-head"><button type="button" class="subtree-toggle" data-panel-toggle="' + esc(p.id) + '" aria-expanded="' + expanded + '">' + (expanded ? '▾' : '▸') + '</button><label class="checkbox-row"><input type="checkbox" data-edit-panel="' + esc(p.id) + '"><b>' + esc(p.name) + '</b><span class="muted small">（' + p.landings.length + ' 个落地' + (nodes.length ? '、' + nodes.length + ' 个后端节点' : '') + (p.online === false ? '，离线' : '') + '）</span></label>' + (items.length ? '<span class="muted small" data-panel-summary="' + esc(p.id) + '">已选 ' + panelCheckedCount(p) + '/' + items.length + '</span>' : '') + '</div>';
      if (!expanded) { h += '</div>'; return; }
      h += '<div data-panel-body="' + esc(p.id) + '">';
      const landings = (p.landings || []).filter(landingMatches);
      if (!p.landings.length) {
        h += '<p class="muted small" style="margin:4px 0 0 28px">没有落地。</p>';
      } else if (!landings.length) {
        h += '<p class="muted small" style="margin:4px 0 0 28px">没有匹配的落地。</p>';
      } else {
        landings.forEach((l) => {
          const key = subTreeKey(p.id, l.index);
          h += '<div style="margin:4px 0 0 28px"><label class="checkbox-row" style="margin:0"><input type="checkbox" data-edit-landing="' + esc(key) + '"' + (checked[key] ? ' checked' : '') + '><span>' + esc(l.title) + ' <span class="small">#' + esc(l.index) + '</span></span></label></div>';
        });
      }
      if (showNodes) {
        if (!nodes.length) {
          h += '<p class="muted small" style="margin:4px 0 0 28px">没有后端节点。</p>';
        } else {
          h += '<p class="small" style="margin:8px 0 0 28px"><b>后端节点</b> <span class="muted">（节点下不勾入站 = 该节点全部入站；勾了哪条就只出哪条）</span></p>';
          const matched = nodes.filter(nodeMatches);
          if (!matched.length) {
            h += '<p class="muted small" style="margin:4px 0 0 28px">没有匹配的后端节点。</p>';
          } else {
            const pg = paginate(matched, panelPages[p.id] || 1, pageSize);
            panelPages[p.id] = pg.cur;
            pageInfo[pi] = { cur: pg.cur, totalPages: pg.totalPages };
            pg.slice.forEach((n) => {
              const key = subTreeNodeKey(p.id, n.id);
              const sub = n.address ? esc(n.address) : (n.health ? esc(n.health) : '');
              const ibs = n.inbounds || [];
              const nIn = nodeInboundChecked(p, n);
              const nodeExpanded = !!s || expandedNodes.has(key);
              const ibSummary = !ibs.length ? '' : (nIn ? '已选 ' + nIn + '/' + ibs.length + ' 入站' : '全部入站');
              h += '<div style="margin:4px 0 0 28px"><div class="subtree-head">' +
                (ibs.length ? '<button type="button" class="subtree-toggle" data-node-toggle="' + esc(key) + '" aria-expanded="' + nodeExpanded + '">' + (nodeExpanded ? '▾' : '▸') + '</button>' : '<span class="subtree-toggle" aria-hidden="true" style="visibility:hidden"></span>') +
                '<label class="checkbox-row" style="margin:0"><input type="checkbox" data-edit-node="' + esc(key) + '"' + (checked[key] ? ' checked' : '') + '><span>' + esc(n.name) + (sub ? ' <span class="muted small">' + sub + '</span>' : '') + ' <span class="tag">后端节点</span></span></label>' +
                (ibSummary ? '<span class="muted small" data-node-summary="' + esc(key) + '">' + ibSummary + '</span>' : '') + '</div>';
              if (ibs.length && nodeExpanded) {
                const showIbs = (s && !nodeNameMatches(n)) ? ibs.filter((ib) => (ib.tag || '').toLowerCase().indexOf(s) !== -1) : ibs;
                showIbs.forEach((ib) => {
                  const ikey = subTreeInboundKey(p.id, n.id, ib.tag);
                  h += '<div style="margin:2px 0 0 28px"><label class="checkbox-row" style="margin:0"><input type="checkbox" data-edit-inbound="' + esc(ikey) + '"' + (checked[ikey] ? ' checked' : '') + '><span>' + esc(ib.tag) + (ib.protocol ? ' <span class="muted small">' + esc(ib.protocol) + '</span>' : '') + '</span></label></div>';
                });
              }
              h += '</div>';
            });
            h += pagerHtml(pg.total, pg.cur, pg.totalPages, 'subtreep' + pi, { size: pageSize });
          }
        }
      }
      h += '</div></div>';
    });
    container.innerHTML = h;
    wireAll();
    refresh();
  };
  const refresh = () => {
    $$('[data-edit-panel]', container).forEach((cb) => {
      const pid = cb.dataset.editPanel;
      const panel = panels.find((p) => p.id === pid);
      const items = panel ? panelItems(panel) : [];
      if (!items.length) { cb.checked = false; cb.indeterminate = false; return; }
      const n = items.filter((it) => checked[it.key]).length;
      cb.checked = n === items.length;
      cb.indeterminate = n > 0 && n < items.length;
    });
    const all = container.querySelector('[data-edit-all]');
    const n = Object.keys(checked).filter(isSubTreeItemKey).length;
    if (all) { all.checked = total > 0 && n === total; all.indeterminate = n > 0 && n < total; }
    // v1.4.81：小结行（面板“已选 x/y”、节点“全部入站／已选 x/y 入站”、顶部汇总）只改文字，不重渲染。
    $$('[data-panel-summary]', container).forEach((el) => {
      const panel = panels.find((p) => p.id === el.dataset.panelSummary);
      if (!panel) return;
      const items = panelItems(panel);
      el.textContent = items.length ? '已选 ' + panelCheckedCount(panel) + '/' + items.length : '';
    });
    $$('[data-node-summary]', container).forEach((el) => {
      const key = el.dataset.nodeSummary;
      const i = key.indexOf(':node:');
      if (i < 0) return;
      const panel = panels.find((p) => p.id === key.slice(0, i));
      const node = panel ? (panel.nodes || []).find((x) => subTreeNodeKey(panel.id, x.id) === key) : null;
      if (!node) return;
      const ibs = node.inbounds || [];
      const nIn = nodeInboundChecked(panel, node);
      el.textContent = !ibs.length ? '' : (nIn ? '已选 ' + nIn + '/' + ibs.length + ' 入站' : '全部入站');
    });
    const ts = container.querySelector('[data-tree-summary]');
    if (ts) ts.textContent = treeSummaryText();
  };
  // 清掉某个前缀下的全部入站勾选（v1.4.47）：节点／面板／全选取消时，
  // 它下面的入站框一起取消、键一起删——入站只在节点勾着时才有意义。
  const clearInboundKeys = (prefix) => {
    Object.keys(checked).forEach((k) => { if (!isSubTreeItemKey(k) && k.startsWith(prefix)) delete checked[k]; });
    $$('[data-edit-inbound]', container).forEach((ib) => { if ((ib.dataset.editInbound || '').startsWith(prefix)) ib.checked = false; });
  };
  const wireAll = () => {
    // 折叠开关（只重渲染，不动 checked）。
    $$('[data-panel-toggle]', container).forEach((b) => b.addEventListener('click', () => {
      const pid = b.dataset.panelToggle;
      if (expandedPanels.has(pid)) expandedPanels.delete(pid); else expandedPanels.add(pid);
      render();
    }));
    $$('[data-node-toggle]', container).forEach((b) => b.addEventListener('click', () => {
      const key = b.dataset.nodeToggle;
      if (expandedNodes.has(key)) expandedNodes.delete(key); else expandedNodes.add(key);
      render();
    }));
    // 搜索：输完即过滤（先过滤再分页），重渲染后把焦点与光标还给搜索框。
    // v1.4.82：输入法组词（中文拼音）时 input 事件的 isComposing 为 true，
    // 此时不重渲染——每敲一个键就销毁重建搜索框会打断组词、候选框消失、
    // 字打不出来；等 compositionend 后再跑一次过滤。
    const si = container.querySelector('[data-tree-search]');
    if (si) {
      const applySearch = () => {
        query = si.value;
        panels.forEach((p) => { panelPages[p.id] = 1; });
        render();
        const ni = container.querySelector('[data-tree-search]');
        if (ni) { ni.focus(); try { ni.setSelectionRange(ni.value.length, ni.value.length); } catch (e) { /* 没有这方法就跳过 */ } }
      };
      si.addEventListener('input', (e) => {
        if (e.isComposing) return;
        applySearch();
      });
      si.addEventListener('compositionend', () => { applySearch(); });
    }
    // 分页条（每面板一个命名空间 subtreep<序号>，沿用 wirePager／pagerHtml；
// 命名空间里不能带横线——wirePager 读的是 dataset[ns + 'Page']，带横线
// 的 data-subtree-p0-page 对应的是 dataset.subtreeP0Page，对不上号）。
    panels.forEach((p, pi) => {
      const info = pageInfo[pi];
      if (!info) return;
      const ns = 'subtreep' + pi;
      wirePager(container, ns, info.cur, info.totalPages, (pg) => { panelPages[p.id] = pg; render(); }, (v) => { savePageSize(v); pageSize = v; panelPages[p.id] = 1; render(); });
    });
    $$('[data-edit-all]', container).forEach((cb) => cb.addEventListener('change', () => {
      const on = cb.checked;
      panels.forEach((p) => panelItems(p).forEach((it) => {
        if (on) checked[it.key] = true;
        else delete checked[it.key];
      }));
      if (!on) clearInboundKeys('');
      $$('[data-edit-panel]', container).forEach((c) => { c.checked = on; c.indeterminate = false; });
      $$('[data-edit-landing],[data-edit-node]', container).forEach((c) => { c.checked = on; });
      refresh();
    }));
    $$('[data-edit-panel]', container).forEach((cb) => cb.addEventListener('change', () => {
      const pid = cb.dataset.editPanel;
      const panel = panels.find((p) => p.id === pid);
      if (!panel) return;
      panelItems(panel).forEach((it) => {
        if (cb.checked) checked[it.key] = true;
        else delete checked[it.key];
      });
      if (!cb.checked) clearInboundKeys(pid + ':');
      $$('[data-edit-landing],[data-edit-node]', container).forEach((lc) => { if ((lc.dataset.editLanding || lc.dataset.editNode || '').startsWith(pid + ':')) lc.checked = cb.checked; });
      refresh();
    }));
    $$('[data-edit-landing],[data-edit-node]', container).forEach((cb) => cb.addEventListener('change', () => {
      const key = cb.dataset.editLanding || cb.dataset.editNode;
      if (cb.checked) checked[key] = true;
      else {
        delete checked[key];
        if (cb.dataset.editNode) clearInboundKeys(key + ':');
      }
      refresh();
    }));
    $$('[data-edit-inbound]', container).forEach((cb) => cb.addEventListener('change', () => {
      const key = cb.dataset.editInbound;
      if (cb.checked) {
        checked[key] = true;
        // v1.4.48：勾入站自动勾上它的父节点（与“取消节点时清掉它下面
        // 入站”对称）——入站键只在节点勾着时才收进 selection，只勾入站
        // 不勾节点时保存会发空集合（前端还弹“已保存”）。父节点勾上后
        // refresh() 会把面板／全选的半选态一起刷回来。
        const nodeKey = key.slice(0, key.lastIndexOf(':'));
        if (!checked[nodeKey]) {
          checked[nodeKey] = true;
          $$('[data-edit-node]', container).forEach((nc) => { if (nc.dataset.editNode === nodeKey) nc.checked = true; });
        }
      } else delete checked[key];
      refresh();
    }));
  };
  render();
}

// 把勾选映射收成后端要的 selection 数组。节点键 panel:node:<id> 收成
// {panel, node}，节点下勾了入站的再带 inbounds（v1.4.47；不勾入站
// = 全部入站，inbounds 字段不发）；落地键 panel:<编号> 收成
// {panel, landing}。入站键只认节点已勾的——节点没勾时它下面的入站
// 键即使残留也不收。
function subEditTreeSelection(checked) {
  const sel = [];
  Object.keys(checked).forEach((key) => {
    const ni = key.indexOf(':node:');
    if (ni > 0) {
      if (!isSubTreeItemKey(key)) return; // 入站键在节点键那轮统一收
      const nodeId = Number(key.slice(ni + 6));
      if (nodeId > 0) {
        const entry = { panel: key.slice(0, ni), node: nodeId };
        const inbounds = [];
        Object.keys(checked).forEach((k) => {
          if (k.startsWith(key + ':')) inbounds.push(k.slice(key.length + 1));
        });
        if (inbounds.length) entry.inbounds = inbounds.sort();
        sel.push(entry);
      }
      return;
    }
    const idx = key.lastIndexOf(':');
    if (idx > 0) sel.push({ panel: key.slice(0, idx), landing: Number(key.slice(idx + 1)) });
  });
  return sel;
}
// 编辑订阅用户 / 合并订阅：改勾选集合与订阅出哪些节点，不换令牌、不换链接——
// 保存后旧链接继续能用，下次取订阅即按新勾选出内容。
// opts: {kind:'user'|'indmerged', id, name, note, selection, mode, group_id}
// 分组（v1.3.26）：选了组后勾选树变只读、显示组的落地（写明“由分组决定”）；
// 保存时 group_id 一起发，进组不改自己的勾选，出组恢复自己勾选。
async function openSubEditModal(opts) {
  const isIndMerged = opts.kind === 'indmerged';
  // v1.4.27：订阅用户编辑要选档位，档位下拉用缓存；缓存空时先拉一次。
  if (!isIndMerged && !subPlansCache.length) { try { await loadSubPlans(); } catch (e) { /* 档位拉不到时下拉留空，保存会报后端原因 */ } }
  // v1.4.32：分组下拉同样用缓存（档位切分组时要按档位 group_id 预选，
  // 缓存空时先拉一次；不拉时下拉里只有“不分组”，档位关联的分组选不上）。
  if (!isIndMerged && !subGroupsCache.length) { try { await loadSubGroups(); } catch (e) { /* 分组拉不到时只留“不分组” */ } }
  const bs = opts.backend_scope || 'group';
  const m = openModal('<h2>' + esc(isIndMerged ? '编辑独立合并订阅' : '编辑订阅用户') + '</h2>' +
    // v1.4.54：令牌失配时顶上挂一句说明（列表里已标“令牌异常”），
    // 告诉管理员这条链接拉不到订阅、该点“轮换链接”。
    (opts.token_broken ? '<div class="warn-box">' + (isIndMerged ? '这份合并订阅' : '这个用户') + '的订阅令牌对不上（常见于备份恢复时令牌与校验值混配），面板上显示的链接拉不到订阅。点操作菜单里的「轮换链接」生成新链接，旧链接立即失效，客户端要重新导入。</div>' : '') +
    '<p class="muted small">改勾选、改内容，链接不变：保存后旧订阅链接继续能用，下次更新订阅即按新勾选同步。</p>' +
    '<label class="small">' + esc(isIndMerged ? '名字（选填）：' : '名字：') + '<input type="text" data-edit-name style="width:200px" value="' + esc(opts.name || '') + '"></label>' +
    '<label class="small" style="margin-left:8px">备注：<input type="text" data-edit-note style="width:160px" value="' + esc(opts.note || '') + '" placeholder="选填"></label>' +
    (isIndMerged ? '' :
    '<div style="margin-top:12px"><label class="small">所属分组：<select data-edit-group style="width:160px"><option value="">不分组</option></select></label>' +
    '<span class="muted small">进了组，订阅按组的落地出内容；自己的勾选保留着，出组后恢复。</span><span class="small muted" data-uf-group-hint></span></div>') +
    '<div style="margin-top:12px"><label class="small">套餐档位：<select data-uf-plan style="width:160px">' + planSelectOptions(opts.plan_id || defaultPlanId()) + '</select> <button type="button" class="ib-help-btn" data-ib-help="user-plan" aria-label="套餐档位填写说明" aria-expanded="false">!</button></label>' +
      '<span class="small muted" data-uf-plan-hint></span></div>' +
      '<div class="form-row" style="margin-top:8px"><label class="small">登录账号：<input type="text" data-uf-username style="width:180px" value="' + esc(opts.username || '') + '" placeholder="留空 = 保持不变"> <button type="button" class="ib-help-btn" data-ib-help="user-username" aria-label="登录账号填写说明" aria-expanded="false">!</button></label>' +
      '<label class="small">登录密码：<input type="password" autocomplete="new-password" data-uf-password style="width:180px" placeholder="留空 = 不改"> <button type="button" class="ib-help-btn" data-ib-help="user-password" aria-label="登录密码填写说明" aria-expanded="false">!</button></label></div>' +
      '<div style="margin-top:8px"><label class="small">后端指派：<select data-uf-backend-scope style="width:220px"><option value="group"' + (bs === 'group' ? ' selected' : '') + '>跟档位分组走</option><option value="all"' + (bs === 'all' ? ' selected' : '') + '>全部——所有后端节点，全部入站</option><option value="node"' + (bs === 'node' ? ' selected' : '') + '>指定节点——保存后去“发到节点”里勾</option><option value="inbound"' + (bs === 'inbound' ? ' selected' : '') + '>指定入站——保存后去“发到节点”里勾</option></select> <button type="button" class="ib-help-btn" data-ib-help="user-backend" aria-label="后端指派填写说明" aria-expanded="false">!</button></label>' +
      '<span class="small muted">与“发到节点”弹窗的四级口径一致；选“指定节点/入站”时，保存后去“发到节点”里勾选具体节点/入站。</span></div>' +
      '<div style="margin-top:8px"><label class="small">链接走直连还是中转：<select data-uf-link-mode style="width:180px">' + subLinkModeOptions(opts.link_mode) + '</select> <button type="button" class="ib-help-btn" data-ib-help="user-link-mode" aria-label="链接走直连还是中转填写说明" aria-expanded="false">!</button></label>' +
      '<span class="small muted">订阅级设置优先于节点级：显式选了就按这个订阅的来，覆盖节点上的模式；选“跟随节点”时按节点模式出，和以前一样；选回“跟随节点”会把订阅级设置清掉。</span></div>' +
    '<div data-edit-tree style="margin-top:12px">加载中…</div>' +
    '<p class="muted small hidden" data-edit-group-note hidden></p>' +
    '<p class="muted small">' + esc(isIndMerged ? '全部不勾 = 还没勾落地和后端节点，订阅拉出来是空的；随时回来勾。' : '全部不勾 = 全部落地（单面板全量订阅）。') + '</p>' +
    '<div style="margin-top:12px">' + subModeSelectHTML('sub-edit-mode', '') + '</div>' +
    '<div class="form-row"><label class="small">到期时间：<input type="date" data-edit-expiry value="' + esc(dateInputOfExpiry(opts.expires_at)) + '"' + (opts.expires_at ? '' : ' disabled') + '></label>' +
    '<label class="small check"><input type="checkbox" data-edit-permanent' + (opts.expires_at ? '' : ' checked') + '> 永久</label></div>' +
    '<p class="muted small">到期时间到了，这条订阅就打不开；改到期时间不换令牌，链接不变。勾永久 = 永不过期；填日期 = 当天 23:59:59 到期。</p>' +
    trafficLimitHTML(opts) +
    ((opts.traffic_limit_mb || 0) > 0 ? '<div style="margin-top:12px"><h3 class="small">中转端口（按人转发）</h3><div data-edit-forwards class="small muted">加载中…</div><p class="muted small">端口被封或想换个端口时，在这里按落地逐条换：换完订阅链接里的中转端口跟着变，客户端要重新导入一次订阅；换的瞬间正在用的连接会断一下。换端口立即生效，不用点下面的保存。</p></div>' : '') +
    '<div class="error-box" data-edit-error hidden></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn" type="button" data-edit-save>保存</button>' +
    '<button class="btn secondary" type="button" data-edit-cancel>取消</button></div>', true);
  if (!m) return;
  // v1.4.31（P0-10）：照抄公告弹窗的 error-box ＋ toast 双通道。
  const editErrBox = m.querySelector('[data-edit-error]');
  const showEditErr = (msg) => { if (editErrBox) { editErrBox.textContent = msg; editErrBox.hidden = false; } toast(msg, 'err'); };
  wireTrafficLimitUI(m);
  // 更换中转端口（v1.3.34）：开了限流的订阅才有按人转发，逐条显示当前端口。
  if ((opts.traffic_limit_mb || 0) > 0) loadEditForwards(m, opts);
  // 永久勾选与日期框联动：勾永久时日期框置灰。
  onIn(m, '[data-edit-permanent]', 'change', () => {
    const d = m.querySelector('[data-edit-expiry]'), p = m.querySelector('[data-edit-permanent]');
    if (d && p) d.disabled = p.checked;
  });
  // 三选一下拉按当前值预选（只改弹窗里这一个下拉，不动页面上其他表单与上次选择）。
  syncSubModeSelect(m.querySelector('select[name="sub-edit-mode"]'), subModeValid(opts.mode || 'both'));
  // 分组（v1.3.26）：下拉按当前归属预选；切分组时重绘勾选树——进了组
  // 显示组的落地且只读（由分组决定），切回不分组恢复自己的勾选且可编辑。
  // checked 对象保持同一个引用（保存时 subEditTreeSelection 读它）。
  const checked = {};
  const treeBox = m.querySelector('[data-edit-tree]');
  const groupSel = m.querySelector('[data-edit-group]');
  populateSubGroupSelect(groupSel, opts.group_id || '');
  let editPanels = null;
  const applyEditGroup = (groupId) => {
    const note = m.querySelector('[data-edit-group-note]');
    if (!editPanels) return;
    for (const k in checked) delete checked[k];
    if (groupId) {
      const g = (subGroupsCache || []).find((x) => x.id === groupId);
      markCheckedForSelection(checked, g ? g.selection || [] : []);
      renderSubEditTree(treeBox, editPanels, checked, { showNodes: true });
      if (treeBox) treeBox.querySelectorAll('input').forEach((cb) => { cb.disabled = true; });
      if (note) { note.textContent = '由分组决定：订阅按分组的落地出内容，自己的勾选保留着；改落地去分组里改。'; note.classList.remove('hidden'); note.hidden = false; }
    } else {
      markCheckedForSelection(checked, opts.selection || []);
      renderSubEditTree(treeBox, editPanels, checked, { showNodes: true });
      if (note) { note.classList.add('hidden'); note.hidden = true; }
    }
  };
  try {
    // v1.4.47：勾选树带后端节点（节点→入站三级）：独立合并订阅全量
    // 节点，订阅用户只列本机节点（远程节点条目在用户那路不合法）。
    editPanels = await fetchSubTreePanels(true, { localNodesOnly: !isIndMerged });
    applyEditGroup(groupSel ? groupSel.value : '');
  } catch (e) {
    if (treeBox) treeBox.innerHTML = '<div class="error-box">勾选树加载失败：' + esc(e.message) + '</div>';
  }
  onIn(m, '[data-edit-group]', 'change', () => { applyEditGroup(groupSel ? groupSel.value : ''); });
  // R8：记下打开时档位下拉的显示值（无档位用户这里显示的是默认档位，
  // 不是原值）。保存时只有最终值跟它不一样才发 plan_id，没动就不发，
  // 后端指针语义缺省=保持原值，就不会悄悄给无档位用户挂上默认档位。
  const initialPlanId = isIndMerged ? '' : ((m.querySelector('[data-uf-plan]') || {}).value || '');
  // v1.4.27：档位下拉只在切换时按档位填默认值（打开时不动已保存的值）。
  if (!isIndMerged) wireUserPlanSelect(m, false);
  onIn(m, '[data-edit-cancel]', 'click', closeModal);
  onIn(m, '[data-edit-save]', 'click', async () => {
    const name = ((m.querySelector('[data-edit-name]') || {}).value || '').trim();
    const selection = subEditTreeSelection(checked);
    if (!isIndMerged && !name) { showEditErr('请先填名字（用来认人）'); return; }
    // v1.4.27：编辑时填了密码 = 重设，最少 6 位；留空 = 不改。
    const password = isIndMerged ? '' : ((m.querySelector('[data-uf-password]') || {}).value || '');
    if (password && password.length < 6) { showEditErr('登录密码最少 6 位，留空 = 不改'); return; }
    const mode = subModeOf('sub-edit-mode');
    // 到期时间：勾永久 = 空串（永不过期）；不勾 = 日期框的值。
    const permEl = m.querySelector('[data-edit-permanent]');
    const expEl = m.querySelector('[data-edit-expiry]');
    const expiresAt = (permEl && permEl.checked) ? '' : (expEl ? expEl.value : '');
    const groupId = (m.querySelector('[data-edit-group]') || {}).value || '';
    if (editErrBox) editErrBox.hidden = true;
    try {
      const url = isIndMerged
        ? '/api/v1/subscriptions/independent-merged/' + encodeURIComponent(opts.id)
        : '/api/v1/subscriptions/users/' + encodeURIComponent(opts.id);
      const tl = readTrafficLimit(m);
      const body = isIndMerged
        ? { selection, name, mode, expires_at: expiresAt, timezone: browserTimeZone(), traffic_limit_mb: tl.limit_mb, traffic_limit_mode: tl.limit_mode, reset_mode: tl.reset_mode, reset_day: tl.reset_day }
        : { name, note: ((m.querySelector('[data-edit-note]') || {}).value || '').trim(), selection, mode, expires_at: expiresAt, timezone: browserTimeZone(), group_id: groupId, traffic_limit_mb: tl.limit_mb, traffic_limit_mode: tl.limit_mode, reset_mode: tl.reset_mode, reset_day: tl.reset_day, backend_scope: (m.querySelector('[data-uf-backend-scope]') || {}).value || 'group', link_mode: (m.querySelector('[data-uf-link-mode]') || {}).value || '' };
      if (!isIndMerged) {
        // R8：只有档位下拉最终值跟打开时不一样才发 plan_id（后端指针
        // 语义：缺省=保持原值）；没改就不发该字段。
        const curPlanId = (m.querySelector('[data-uf-plan]') || {}).value || '';
        if (curPlanId !== initialPlanId) body.plan_id = curPlanId;
        const username = ((m.querySelector('[data-uf-username]') || {}).value || '').trim();
        if (username) body.username = username;
        if (password) body.password = password;
      }
      const r = await api(url, { method: 'PUT', body: JSON.stringify(body) });
      closeModal();
      if (r && r.warning) toast(r.warning, 'err');
      else toast('已保存，订阅链接不变，下次更新即按新勾选同步', 'ok');
      if (isIndMerged) loadIndMergedSubsList(); else loadSubUsers();
    } catch (err) { showEditErr('保存失败：' + err.message); }
  });
}
// 更换中转端口（v1.3.34）：编辑弹窗里按落地逐条显示一条订阅的按人转发，
// 每条可换端口。行内改（不当场开新弹窗，编辑弹窗保持打开、未保存的
// 改动不丢）：点“更换端口”后该行变成输入框，填自定义端口、或留空自动分配。
async function loadEditForwards(m, opts) {
  const box = m.querySelector('[data-edit-forwards]');
  if (!box) return;
  const kind = opts.kind === 'indmerged' ? 'independent-merged' : 'users';
  const render = (list, portStart, portEnd) => {
    box.innerHTML = list.map((f, i) => '<div class="kv" data-fwd-row="' + i + '"><span>' + esc(f.panel_name || f.panel_id) + ' · ' + esc(f.landing_name || f.landing_addr) + (f.disabled ? ' <span class="badge red">已停用</span>' : '') + '<br><span class="muted">中转端口：<b>' + f.listen_port + '</b></span></span><span><button class="btn secondary sm" type="button" data-fwd-change="' + i + '">更换端口</button></span></div>').join('');
    box.querySelectorAll('[data-fwd-change]').forEach((b) => b.addEventListener('click', () => {
      const f = list[Number(b.dataset.fwdChange)];
      const row = box.querySelector('[data-fwd-row="' + b.dataset.fwdChange + '"]');
      if (!f || !row) return;
      row.innerHTML = '<span><label class="small">新端口（留空自动分配）：<input type="number" data-fwd-new-port style="width:100px" min="' + portStart + '" max="' + portEnd + '" placeholder="留空自动分配"></label><br><span class="muted small">端口段 ' + portStart + '–' + portEnd + '；撞了会报错、不应用。换完订阅链接跟着变，客户端要重新导入一次；换的瞬间正在用的连接会断一下。</span></span><span><button class="btn sm" type="button" data-fwd-confirm>确定更换</button> <button class="btn secondary sm" type="button" data-fwd-cancel>取消</button></span>';
      row.querySelector('[data-fwd-cancel]').addEventListener('click', () => render(list, portStart, portEnd));
      row.querySelector('[data-fwd-confirm]').addEventListener('click', async () => {
        const v = ((row.querySelector('[data-fwd-new-port]') || {}).value || '').trim();
        const newPort = v === '' ? 0 : Number(v);
        if (v !== '' && (!Number.isInteger(newPort) || newPort < 1 || newPort > 65535)) { toast('端口填 1–65535 的数字，或留空自动分配', 'err'); return; }
        try {
          const r = await apiPost('/api/v1/subscriptions/' + kind + '/' + encodeURIComponent(opts.id) + '/change-port', { panel_id: f.panel_id, landing_addr: f.landing_addr, new_port: newPort });
          let msg = '已换成新端口 ' + r.new_port + '，订阅链接已变、客户端要重新导入一次订阅';
          if (r.warning) msg += '；' + r.warning;
          toast(msg, 'ok');
          if (kind === 'independent-merged') loadIndMergedSubsList(); else loadSubUsers();
          await loadEditForwards(m, opts);
        } catch (e) { toast('换端口失败：' + e.message, 'err'); }
      });
    }));
  };
  try {
    const r = await api('/api/v1/subscriptions/' + kind + '/' + encodeURIComponent(opts.id) + '/forwards');
    const list = r.forwards || [];
    if (!list.length) { box.innerHTML = '<span class="muted">这条订阅还没有按人转发（没开限流或转发还没建起来，重新保存一次订阅）。</span>'; return; }
    render(list, r.port_start || 30000, r.port_end || 39999);
  } catch (e) {
    box.innerHTML = '<span class="warn">转发列表加载失败：' + esc(e.message) + '</span>';
  }
}
// ---------- 订阅网关代码生成与检测（v1.3.50） ----------
// 部署方式三档：worker（Cloudflare Worker）/ caddy（Caddy 一键容器）/
// install（脚本直装）。点哪档就向后端要哪档的代码（值已按面板当前值填好）。
let gatewayType = '';
// v1.4.78：生成的代码不再铺在页面上，改走 openModal 宽弹窗显示
// （复制／下载／检测按钮、检测结果、部署步骤都在弹窗里；关掉回原页面，
// 表单值不动）。#gateway-auto-check 最近检查状态行留在页面上，不动。
const GATEWAY_TYPE_TITLE = { worker: 'Worker', caddy: 'Caddy 一键容器', install: '脚本直装' };
const GATEWAY_STEPS_HTML = '<p class="small">Worker 部署步骤：<a href="https://dash.cloudflare.com/workers" target="_blank" rel="noopener">Cloudflare 后台 → Workers</a> → 找到绑订阅对外域名那个 → Edit code → 粘贴代码 → Save and deploy（用 wrangler 的话下好 worker.js 与 wrangler.toml 放同一目录再 <a href="https://developers.cloudflare.com/workers/wrangler/install-and-update/" target="_blank" rel="noopener">wrangler deploy</a>）。Caddy 容器：下面把 docker-compose.yml 与 Caddyfile 两个文件下好、放同一目录，命令在那个目录里执行，docker compose up -d。脚本直装：下好 install.sh，用 root 跑 sudo bash install.sh。部署后订阅链接不变，令牌和参数都不变。</p>';
async function loadGatewayCode(type) {
  gatewayType = type;
  document.querySelectorAll('[data-gateway-type]').forEach((b) => {
    const on = b.dataset.gatewayType === type;
    b.classList.toggle('btn', on);
    b.classList.toggle('secondary', !on);
  });
  let r;
  try {
    r = await api('/api/v1/settings/gateway/code?type=' + encodeURIComponent(type));
  } catch (err) { toast('生成失败：' + err.message, 'err'); return; }
  const title = (GATEWAY_TYPE_TITLE[type] || type) + ' 生成代码';
  const m = openModal('<h2>' + esc(title) + '</h2>' +
    (r.note ? '<div class="warn-box">' + esc(r.note) + '</div>' : '') +
    '<pre id="gateway-code" class="mono" style="white-space:pre-wrap;word-break:break-all">' + esc(r.content || '') + '</pre>' +
    '<div class="btn-row"><button class="btn secondary sm" id="gateway-copy" type="button">复制代码</button>' +
    '<button class="btn secondary sm" id="gateway-check" type="button">检测网关</button></div>' +
    '<div class="btn-row" id="gateway-downloads" style="margin-top:8px"></div>' +
    '<div id="gateway-check-results" style="margin-top:8px"></div>' +
    GATEWAY_STEPS_HTML, true);
  if (!m) return;
  // 每个部署文件一个下载按钮（用已取到的内容生成 Blob 下，不用新接口）：
  // Worker 是 worker.js＋wrangler.toml，Caddy 是 docker-compose.yml 与
  // Caddyfile 两个，脚本直装是 install.sh 一个。
  const dlBox = $('#gateway-downloads', m);
  if (dlBox) {
    (r.files || []).forEach((f) => {
      if (!f || !f.name) return;
      const b = document.createElement('button');
      b.className = 'btn secondary sm'; b.type = 'button';
      b.textContent = '下载 ' + f.name;
      b.setAttribute('data-gateway-download', f.name);
      b.addEventListener('click', () => downloadTextFile(f.name, f.content || ''));
      dlBox.appendChild(b);
    });
  }
  onIn(m, '#gateway-copy', 'click', (e) => { copyText($('#gateway-code', m).textContent, e.target); });
  onIn(m, '#gateway-check', 'click', async () => { await checkGateway(); });
}
// 检测项中文名（v1.3.50 手动检测与 v1.4.74 自动检查最近一次结果共用）。
function gatewayCheckLabel(name) { return { 'public-info': '公告', 'client-config': '远程配置', 'subscription': '订阅拉取', 'subconvert': '订阅转换' }[name] || name; }
// 检测逐条渲染（手动检测与自动检查最近一次结果共用；订阅那项下分两行：
// 每类一行，写清类型、状态与数量；没有令牌的那类只报“无此类型订阅”，不算不通）。
// /sc/ 那项没有分发记录时 Skipped=true，显示“跳过”，不算不通。
function gatewayCheckRowsHTML(checks) {
  return (checks || []).map((c) => {
    const st = c.ok ? '<b>通</b>' : '<span class="warn">不通</span>';
    const ms = (c.ms != null) ? '（' + c.ms + 'ms）' : '';
    if (c.skipped) return '<div>' + gatewayCheckLabel(c.name) + '：跳过 —— ' + esc(c.reason || '') + '</div>';
    if (c.name === 'subscription' && c.subs && c.subs.length) {
      const rows = c.subs.map((s) => {
        const name = esc(s.label || s.kind || '');
        if (s.skipped) return '<div style="margin-left:16px">' + name + '：无此类型订阅</div>';
        if (s.ok) return '<div style="margin-left:16px">' + name + '：' + esc(s.reason || '通') + '</div>';
        return '<div style="margin-left:16px">' + name + '：<span class="warn">不通</span> —— ' + esc(s.reason || '') + '</div>';
      }).join('');
      return '<div>' + gatewayCheckLabel(c.name) + '：' + st + ms + '</div>' + rows;
    }
    if (c.name === 'subscription' && c.ok) {
      // 旧形状（没有 subs）：订阅通时直接显示理由。
      return '<div>' + gatewayCheckLabel(c.name) + '：' + st + ms + ' —— ' + esc(c.reason || '') + '</div>';
    }
    const why = c.ok ? '' : ' —— ' + esc(c.reason || '');
    return '<div>' + gatewayCheckLabel(c.name) + '：' + st + ms + why + '</div>';
  }).join('');
}
// 最近一次网关检查展示（v1.4.74）：设置接口下发的
// subscription.gateway_last_check，或手动检测刚跑完的结果；没有时提示
// 自动检查的节奏。时间直接显示服务端给的 RFC3339 串（与 OSS“上次同步”
// 同款，不转本地时区）。
function renderGatewayLastCheck(last) {
  const box = $('#gateway-auto-check');
  if (!box) return;
  if (!last || !last.checks || !last.checks.length) {
    box.innerHTML = '<span class="muted">自动检查还没跑过：每 15 分钟自动跑一次，失败会发 Telegram 提醒。</span>';
    return;
  }
  const src = last.auto ? '最近一次自动检查' : '最近一次检查（手动）';
  const head = src + '：' + esc(last.checked_at || '') + '，' + (last.all_ok ? '<b>全部通过</b>' : '<span class="warn">有路不通</span>');
  box.innerHTML = '<div>' + head + '</div>' + gatewayCheckRowsHTML(last.checks);
}
// 检测网关三条路：服务端去请求订阅对外域名，逐条返回状态；
// 令牌只留在服务端，返回里只有状态与节点数。
async function checkGateway() {
  const btn = $('#gateway-check'), box = $('#gateway-check-results');
  if (!btn || !box) return;
  btn.disabled = true;
  const old = btn.textContent; btn.textContent = '检测中…';
  try {
    const r = await apiPost('/api/v1/settings/gateway/check', {});
    if (!r.checks || !r.checks.length) {
      box.innerHTML = '<span class="warn">' + esc(r.reason || '检测失败') + '</span>';
      return;
    }
    box.innerHTML = gatewayCheckRowsHTML(r.checks);
    // 手动检测刚跑完的结果也进“最近一次检查”展示（v1.4.74）。
    renderGatewayLastCheck({ checked_at: new Date().toISOString(), all_ok: r.all_ok, checks: r.checks, auto: false });
  } catch (err) {
    box.innerHTML = '<span class="warn">检测失败：' + esc(err.message) + '</span>';
  } finally { btn.disabled = false; btn.textContent = old; }
}
// 订阅链接弹窗（v1.4.36：第 6 批改名而来——旧合并订阅已退场，
// 现在只给独立合并订阅显示链接；轮换／撤销走独立合并订阅自己的操作菜单）：显示一条订阅链接，带复制、
// 二维码与模式选择。opts: {title, rotated, name, mode}
// mode 是这条订阅的内容范围（both|relay|direct），显示用。
function openSubLinkModal(url, opts) {
  opts = opts || {};
  let curUrl = url;
  const m = openModal('<h2>' + esc(opts.title || '订阅链接') + '</h2>' +
    (opts.rotated ? '<div class="warn-box" data-merged-warn>这份选择之前生成过，已轮换：旧链接立即失效，请用下面这条新链接。</div>' : '<div class="warn-box" data-merged-warn>链接已加密存在面板里，关掉弹窗后在独立合并订阅列表里点行、选“查看链接”随时能拿。</div>') +
    (opts.name ? '<div class="kv"><span>归属到人</span><b>' + esc(opts.name) + '</b></div>' : '') +
    '<div class="kv"><span>订阅链接</span><b class="mono" style="word-break:break-all" data-merged-url>' + esc(curUrl) + '</b></div>' +
    (opts.mode ? '<div class="kv"><span>订阅出哪些节点</span><b>' + esc(subModeLabel(opts.mode)) + '</b></div>' : '') +
    (opts.expires_at !== undefined ? '<div class="kv"><span>到期时间</span><b>' + esc(fmtExpiry(opts.expires_at)) + '</b></div>' : '') +
    '<p class="muted small">分流方式（可选）：<select data-sub-mode><option value="" selected>默认（不带参数，服务端按分流出）</option><option value="split">分流（TikTok/社交/流媒体走节点，其他直连）</option><option value="global">全局（全部走代理）</option></select>　客户端按 UA 自动识别格式（Clash 系拿 YAML，其他拿 base64 列表）；也可以手动加后缀：?format=clash / base64 / plain，?mode=split / global。默认复制的链接不带模式参数；只有规则模式下想全走代理、又保留分类分流时，才选全局。</p>' +
    '<div class="btn-row"><button class="btn sm" type="button" data-sub-copy-url>复制订阅链接</button>' +
    '<button class="btn secondary sm" type="button" data-sub-copy-clash>复制 Clash 链接</button>' +
    '<button class="btn secondary sm" type="button" data-sub-copy-plain>复制明文链接</button>' +
    '<button class="btn secondary sm" type="button" data-sub-qr>二维码</button>' +
    '<button class="btn secondary sm" type="button" data-sub-close>关闭</button></div>' +
    '<div class="qr-wrap hidden" data-sub-qr-box><figure data-sub-qr-figure><img data-sub-qr-img alt="订阅链接二维码"><figcaption>订阅链接二维码</figcaption>' +
    '<div class="btn-row"><button class="btn secondary sm" type="button" data-copy-img>复制图片</button>' +
    '<button class="btn secondary sm" type="button" data-download-img="订阅链接-二维码.png">下载图片</button></div></figure></div>');
  if (!m) return null;
  const modeOf = () => { const s = m.querySelector('[data-sub-mode]'); return (s && s.value) || ''; };
  const withMode = (fmt) => { const q = []; if (fmt) q.push('format=' + fmt); const md = modeOf(); if (md) q.push('mode=' + md); return q.length ? curUrl + '?' + q.join('&') : curUrl; };
  onIn(m, '[data-sub-copy-url]', 'click', (e) => copyText(withMode(''), e.target));
  onIn(m, '[data-sub-copy-clash]', 'click', (e) => copyText(withMode('clash'), e.target));
  onIn(m, '[data-sub-copy-plain]', 'click', (e) => copyText(withMode('plain'), e.target));
  const loadModalQr = async () => {
    const box = m.querySelector('[data-sub-qr-box]'), img = m.querySelector('[data-sub-qr-img]'), fig = m.querySelector('[data-sub-qr-figure]');
    if (!box || !img) return;
    try {
      const r = await apiPost('/api/v1/subscription/qr', { url: withMode('') });
      if (!r.qr) throw new Error('后端没有返回二维码');
      img.src = r.qr;
      if (fig) fig.dataset.qr = r.qr;
      box.classList.remove('hidden');
    } catch (err) { toast('二维码生成失败：' + err.message, 'err'); }
  };
  onIn(m, '[data-sub-qr]', 'click', async () => {
    const box = m.querySelector('[data-sub-qr-box]');
    if (!box) return;
    if (!box.classList.contains('hidden')) { box.classList.add('hidden'); return; }
    await loadModalQr();
  });
  onIn(m, '[data-sub-mode]', 'change', async () => {
    const box = m.querySelector('[data-sub-qr-box]');
    if (box && !box.classList.contains('hidden')) await loadModalQr();
  });
  onIn(m, '[data-sub-close]', 'click', closeModal);
  return m;
}
// 单落地“订阅”按钮：开独立合并订阅新建弹窗（第 1 步），点的那个落地
// 预选进第 2 步的勾选树；建好后“去勾选落地”时已勾上，保存即生效。
// v1.4.40：旧合并订阅彻底移除，退场提示与 askSubModeForSelection 一并删除。
// ---------- 集中管理卡片汇总（v1.3.4） ----------
// 远程落地流量与到期都来自集中管理快照（主面板每 2 分钟拉远程状态，
// 快照里的 traffic/days_left 与远程面板自己的 /api/v1/central/traffic
// 读的是同一份流量库，不用再为每张卡片单独拉一次；详情弹窗打开后
// 还会再从远程实时拉一次流量汇总，拉到了就更新成最新数）。
// 节点级流量做不到：子节点共用落地端口，中转机按端口计分不清节点，
// 只能显示所属落地的共享流量（见 loadCentralLandings 里的标注）。

// centralOnlineBadge 远程面板在线徽章。
function centralOnlineBadge(rm) {
  return '<span class="badge ' + (rm.online ? 'green' : 'red') + '">' + (rm.online ? '在线' : '离线') + '</span>';
}

// centralTrafficAgg 把一台远程面板全部落地的流量加总：今日/本月/累计
// 各自相加；已用是各落地 used_bytes 之和，上限是各落地 limit_bytes 之和
// （有限制的落地才计入上限）；pct = 已用/上限。
function centralTrafficAgg(landings) {
  let today = 0, month = 0, total = 0, used = 0, limit = 0, has = false;
  (landings || []).forEach((l) => {
    const t = l.traffic || {};
    if (t.today_up != null || t.today_down != null || t.total_up != null || t.total_down != null) has = true;
    today += (Number(t.today_up) || 0) + (Number(t.today_down) || 0);
    month += (Number(t.month_up) || 0) + (Number(t.month_down) || 0);
    total += (Number(t.total_up) || 0) + (Number(t.total_down) || 0);
    used += Number(t.used_bytes) || 0;
    if (t.limit_bytes) limit += Number(t.limit_bytes) || 0;
  });
  return { today, month, total, used, limit, pct: limit ? Math.min(100, Math.round(used / limit * 100)) : 0, has };
}

// centralTrafficMiniText 卡片上的流量汇总行，和本机小卡片的
// trafficMiniText 同一款式：有限制显示“已用 / 上限（%）”，不限只显示已用。
function centralTrafficMiniText(landings) {
  const a = centralTrafficAgg(landings);
  if (!a.has) return '暂无流量数据';
  if (!a.limit) return '不限 · 已用 ' + fmtBytes(a.used);
  return fmtBytes(a.used) + ' / ' + fmtBytes(a.limit) + '（' + a.pct + '%）';
}

// centralExpirySummary 一台远程面板的到期汇总：取全部落地里最近的到期
// （已到期的优先报已到期）；全部永久返回“全部永久”；没有落地返回“暂无落地”。
function centralExpirySummary(landings) {
  const list = (landings || []).filter((l) => l && l.days_left != null);
  if (!list.length) {
    return { text: (landings || []).length ? '全部永久' : '暂无落地', cls: 'grey' };
  }
  let nearest = list[0];
  list.forEach((l) => { if (l.days_left < nearest.days_left) nearest = l; });
  const name = centralLandingTitle(nearest);
  const d = nearest.days_left;
  if (d < 0) return { text: '已到期 ' + Math.abs(d) + ' 天（' + name + '）', cls: 'red' };
  if (d === 0) return { text: '今天到期（' + name + '）', cls: 'red' };
  return { text: '最早剩余 ' + d + ' 天（' + name + '）', cls: d <= 7 ? 'red' : d <= 30 ? 'yellow' : 'green' };
}

// centralDetailEl 集中管理详情弹窗里的落地容器（详情弹窗打开时才有）。
function centralDetailEl() { return $('#central-detail-modal'); }

// 集中管理页选项卡（v1.3.13）：两个大选项卡，顺序是已登记的远程面板（默认）、
// 登记远程面板。合并订阅已退场（v1.4.27），不在这里设选项卡；已生成的旧
// 记录只在列表区只读展示。已登记的远程面板选项卡内部再按每个面板分子选项卡
// （一个远程面板一个子选项卡）。两层都复用设置页选项卡模式（原生 button＋
// aria-selected＋方向键，localStorage 记住上次；大选项卡、子选项卡、设置页
// 各用各的键）。
// 数据更新方式：loadCentral() 每次重拉 /api/v1/central/remotes 接口重绘全部
// 内容（隐藏的大选项卡、隐藏的子选项卡也一样画），切选项卡只是显隐、不额外
// 拉数据，所以切过去永远是最新数据；2 分钟轮询是后端 centralLoop，详情弹窗
// 照常工作（读 centralRemotes 缓存）。
const CENTRAL_TABS = ['list', 'add', 'indmerged'];
const CENTRAL_TAB_KEY = 'zhexuexi-panel-central-tab';
const CENTRAL_SUB_TAB_KEY = 'zhexuexi-panel-central-sub-tab';
function centralTabValid(id) { return CENTRAL_TABS.indexOf(id) >= 0; }
function showCentralTab(id) {
  if (!centralTabValid(id)) id = 'list';
  CENTRAL_TABS.forEach((t) => {
    const btn = document.getElementById('central-tab-' + t);
    if (btn) btn.setAttribute('aria-selected', t === id ? 'true' : 'false');
    setVisible(document.getElementById('central-panel-' + t), t === id);
  });
  try { localStorage.setItem(CENTRAL_TAB_KEY, id); } catch (e) { /* 隐私模式等存不了就每次回已登记 */ }
  if (id === 'indmerged') { loadIndMergedSubsList(); }
}
function initCentralTabs() {
  let saved = null;
  try { saved = localStorage.getItem(CENTRAL_TAB_KEY); } catch (e) { /* 读不到就用默认 */ }
  showCentralTab(centralTabValid(saved) ? saved : 'list');
  // 绑定只做一次：重复调用不能再叠加监听，否则一次按键会连跳多个选项卡。
  if (initCentralTabs.bound) return;
  initCentralTabs.bound = true;
  CENTRAL_TABS.forEach((t) => {
    on('#central-tab-' + t, 'click', () => showCentralTab(t));
  });
  const bar = document.querySelector('.central-tabs');
  if (bar) bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.centralTab : null;
    if (!cur || !centralTabValid(cur)) return;
    let idx = CENTRAL_TABS.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % CENTRAL_TABS.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + CENTRAL_TABS.length) % CENTRAL_TABS.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = CENTRAL_TABS.length - 1;
    else return;
    e.preventDefault();
    showCentralTab(CENTRAL_TABS[idx]);
    const btn = document.getElementById('central-tab-' + CENTRAL_TABS[idx]);
    if (btn) btn.focus();
  });
}
// 子选项卡：一个远程面板一个，按钮与面板都由 loadCentral() 按当前登记列表重建
// （面板增删后跟着变）。正显示的面板被删了就回落到第一个子选项卡。
// 按钮是动态重建的，点按与方向键用事件委托（栏上只绑一次，不会叠加）。
function centralSubTabIds() { return (centralRemotes || []).map((rm) => rm.id); }
function showCentralSubTab(id) {
  const ids = centralSubTabIds();
  if (!ids.length) return;
  if (ids.indexOf(id) < 0) id = ids[0];
  ids.forEach((rid) => {
    const btn = document.getElementById('central-sub-tab-' + rid);
    if (btn) btn.setAttribute('aria-selected', rid === id ? 'true' : 'false');
    setVisible(document.getElementById('central-sub-panel-' + rid), rid === id);
  });
  try { localStorage.setItem(CENTRAL_SUB_TAB_KEY, id); } catch (e) { /* 存不了就每次回第一个 */ }
}
function initCentralSubTabs() {
  const bar = $('#central-sub-tabs');
  if (!bar || initCentralSubTabs.bound) return;
  initCentralSubTabs.bound = true;
  bar.addEventListener('click', (e) => {
    const btn = e.target && e.target.closest ? e.target.closest('[data-central-sub-tab]') : null;
    if (btn) showCentralSubTab(btn.dataset.centralSubTab);
  });
  bar.addEventListener('keydown', (e) => {
    const cur = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.centralSubTab : null;
    const ids = centralSubTabIds();
    if (!cur || ids.indexOf(cur) < 0) return;
    let idx = ids.indexOf(cur);
    if (e.key === 'ArrowRight') idx = (idx + 1) % ids.length;
    else if (e.key === 'ArrowLeft') idx = (idx - 1 + ids.length) % ids.length;
    else if (e.key === 'Home') idx = 0;
    else if (e.key === 'End') idx = ids.length - 1;
    else return;
    e.preventDefault();
    showCentralSubTab(ids[idx]);
    const btn = document.getElementById('central-sub-tab-' + ids[idx]);
    if (btn) btn.focus();
  });
}
function renderCentralSubTabs() {
  const bar = $('#central-sub-tabs');
  const holder = $('#central-sub-panels');
  if (!bar || !holder) return;
  const remotes = centralRemotes || [];
  const localHtml = centralLocalNodesHtml();
  if (!remotes.length) {
    bar.innerHTML = '';
    holder.innerHTML = localHtml + '<div class="empty">还没登记远程面板。<br>到被管面板的设置页生成远程管理令牌，再到“登记远程面板”选项卡填地址和令牌登记。登记后这里会显示每台远程面板的在线状态、版本、落地数、流量汇总与最近到期时间。</div>';
  } else {
    bar.innerHTML = remotes.map((rm) =>
      '<button type="button" class="central-tab" role="tab" id="central-sub-tab-' + esc(rm.id) + '" aria-controls="central-sub-panel-' + esc(rm.id) + '" aria-selected="false" data-central-sub-tab="' + esc(rm.id) + '">' + esc(rm.name || rm.base_url) + '</button>').join('');
    holder.innerHTML = localHtml + remotes.map((rm) =>
      '<div class="central-sub-panel" role="tabpanel" id="central-sub-panel-' + esc(rm.id) + '" aria-labelledby="central-sub-tab-' + esc(rm.id) + '" hidden>' + centralRemoteCardHtml(rm) + '</div>').join('');
  }
  holder.querySelectorAll('[data-central-open]').forEach((b) => b.addEventListener('click', () => window.open(b.dataset.centralOpen, '_blank', 'noopener')));
  holder.querySelectorAll('[data-central-detail]').forEach((b) => b.addEventListener('click', () => openCentralDetail(b.dataset.centralDetail)));
  holder.querySelectorAll('[data-central-del]').forEach((b) => b.addEventListener('click', () => centralDeregister(b.dataset.centralDel)));
  holder.querySelectorAll('[data-central-token]').forEach((b) => b.addEventListener('click', () => centralChangeToken(b.dataset.centralToken)));
  holder.querySelectorAll('[data-central-edit]').forEach((b) => b.addEventListener('click', () => centralEditRemote(b.dataset.centralEdit)));
  // v1.4.19：节点行详情——远程走代理接口，本机走本地接口（openNodeDetailModal）。
  holder.querySelectorAll('[data-central-node-detail]').forEach((b) => b.addEventListener('click', () => {
    const parts = String(b.dataset.centralNodeDetail || '').split(':');
    openCentralNodeDetail(parts[0], parts[1], b.dataset.centralNodeName || '');
  }));
  holder.querySelectorAll('[data-central-local-node-detail]').forEach((b) => b.addEventListener('click', () => openNodeDetailModal(b.dataset.centralLocalNodeDetail, b.dataset.centralLocalNodeName || '')));
  if (!remotes.length) return;
  let saved = null;
  try { saved = localStorage.getItem(CENTRAL_SUB_TAB_KEY); } catch (e) { /* 读不到就用第一个 */ }
  showCentralSubTab(saved);
}
// 一台远程面板的卡片（v1.3.4 的卡片内容，原样搬出 loadCentral 的 map 循环）。
function centralRemoteCardHtml(rm) {
  const landings = rm.landings || [];
  const onlineCount = landings.filter((l) => l.online === true).length;
  const offlineCount = landings.filter((l) => l.online === false).length;
  const unknownCount = landings.length - onlineCount - offlineCount;
  const exp = centralExpirySummary(landings);
  const t = centralTrafficAgg(landings);
  const trafficLine = t.has ? '今日 ' + fmtBytes(t.today) + ' · 本月 ' + fmtBytes(t.month) + ' · 累计 ' + fmtBytes(t.total) : '';
  const disk = (rm.disk_pct == null) ? '—' : Math.round(rm.disk_pct) + '%';
  const checked = rm.last_checked_at ? esc(fmtDate(rm.last_checked_at)) : '尚未拉取';
  const onlineLine = landings.length ? '（在线 ' + onlineCount + ' / 离线 ' + offlineCount + (unknownCount ? ' / 未知 ' + unknownCount : '') + '）' : '';
  return '<div class="mini-card static">' +
    '<div class="mini-top"><span>' + centralOnlineBadge(rm) +
    ' <span class="tag" title="这是登记在主面板上的另一台面板，数据由主面板每 2 分钟拉取；点“打开远程面板”跳到它自己的页面">远程面板</span></span></div>' +
    '<div class="mini-row"><span>地址</span><b class="mono" style="word-break:break-all">' + esc(rm.base_url) + '</b></div>' +
    '<div class="mini-row"><span>版本</span><b>' + esc(rm.version || '—') + '</b></div>' +
    '<div class="mini-row"><span>落地</span><b>' + landings.length + ' 个 ' + onlineLine + '</b></div>' +
    '<div class="mini-row"><span>流量</span><b>' + esc(centralTrafficMiniText(landings)) + '</b></div>' +
    (trafficLine ? '<div class="mini-row"><span></span><span class="small muted">' + esc(trafficLine) + '</span></div>' : '') +
    '<div class="mini-row"><span>到期</span><b><span class="badge ' + exp.cls + '">' + esc(exp.text) + '</span></b></div>' +
    '<div class="mini-row"><span>磁盘使用率</span><b>' + disk + '</b></div>' +
    '<div class="mini-row"><span>realm</span><b>' + (rm.realm_running ? '在跑' : '没在跑') + '</b></div>' +
    '<div class="mini-row"><span>上次检查</span><b>' + checked + '</b></div>' +
    (rm.online ? '' : '<div class="error-box">' + esc(rm.error || '远程面板连不上') + '</div>') +
    '<div class="btn-row">' +
    '<button class="btn sm" type="button" data-central-detail="' + esc(rm.id) + '">查看详情</button>' +
    '<button class="btn secondary sm" type="button" data-central-open="' + esc(rm.base_url) + '">打开远程面板 ↗</button>' +
    '<button class="btn secondary sm" type="button" data-central-edit="' + esc(rm.id) + '">编辑</button>' +
    '<button class="btn secondary sm" type="button" data-central-token="' + esc(rm.id) + '">更换令牌</button>' +
    '<button class="btn danger sm" type="button" data-central-del="' + esc(rm.id) + '">取消登记</button></div>' +
    centralRemoteNodesHtml(rm) + '</div>';
}
// ---------- 集中管理节点子列表（v1.4.19，切片 9） ----------
// 每台远程面板的卡片下面展开“节点”子列表（节点名、健康、本期流量）；
// 数据是 2 分钟拉取链快照里带的 nodes（central/status 下发），不另起轮询。
// 状态标注：从没拉成功过 → “尚未拉取”；失联 → “离线，显示上次数据”
// （数字是上次拉到的，不清零）；远程版本低于 1.4.19 → 看不到节点，写明版本太旧。
function centralRemoteNodesState(rm) {
  if (!rm.last_ok_at) return 'never';
  if (!rm.online) return 'offline_cached';
  return 'online';
}
function centralNodeHealthLabel(h) {
  if (h === 'online') return '在线';
  if (h === 'offline') return '离线';
  return '从未上报';
}
// 一行节点（远程与本机共用）：圆点＋名字＋健康、本期流量、详情按钮。
// detailAttr 是详情按钮的 data-* 属性（远程：data-central-node-detail＝
// “远程id:节点id”；本机：data-central-local-node-detail＝“节点id”）。
function centralNodeRowHtml(n, detailAttr) {
  const t = n.traffic || {};
  const period = (Number(t.up_period) || 0) + (Number(t.down_period) || 0);
  return '<div style="display:flex;align-items:center;gap:8px;margin-top:4px"><span style="flex:1">' + nodeHealthDot(n.health) + ' ' + esc(n.name || ('节点 ' + n.node_id)) + ' <span class="small muted">' + esc(centralNodeHealthLabel(n.health)) + '</span></span>' +
    '<span class="small">本期 ' + esc(fmtBytes(period)) + '</span>' +
    '<button class="btn secondary sm" type="button" ' + detailAttr + '>详情</button></div>';
}
function centralRemoteNodesHtml(rm) {
  const nodes = rm.nodes || [];
  const state = centralRemoteNodesState(rm);
  let note = '';
  if (state === 'never') note = '（尚未拉取）';
  else if (state === 'offline_cached') note = '（离线，显示上次数据）';
  let body = '';
  if (state === 'never') {
    body = '<p class="muted small" style="margin:6px 0 0">尚未拉取：这台远程面板还没成功拉过一次，节点列表是空的。</p>';
  } else if (rm.nodes_supported === false) {
    body = '<p class="muted small" style="margin:6px 0 0">远程面板版本太旧（' + esc(rm.version || '—') + '，需要 1.4.19+），节点列表不可见，先升级远程面板。</p>';
  } else if (!nodes.length) {
    body = '<p class="muted small" style="margin:6px 0 0">这台远程面板没有后端节点。</p>';
  } else {
    body = nodes.map((n) => centralNodeRowHtml(n, 'data-central-node-detail="' + esc(rm.id) + ':' + esc(String(n.node_id)) + '" data-central-node-name="' + esc(n.name || '') + '"')).join('');
  }
  return '<details class="central-nodes" style="margin-top:10px"><summary>节点（' + nodes.length + ' 个）' + esc(note) + '</summary><div style="margin-top:6px">' + body + '</div></details>';
}
// 本机节点卡片（v1.4.19，切片 9）：集中管理页同一页可见，数据是汇总接口
// 的 local.nodes（现场算，与远程快照里的 nodes 同形状）。没有本机节点
// 时显示一行“没有节点”，不隐藏卡片；汇总接口拉不到时（centralLocalNodes
// 为 null）整张卡片不出现，免得误报“没有节点”。
function centralLocalNodesHtml() {
  if (centralLocalNodes == null) return '';
  const nodes = centralLocalNodes;
  const body = nodes.length
    ? nodes.map((n) => centralNodeRowHtml(n, 'data-central-local-node-detail="' + esc(String(n.node_id)) + '" data-central-local-node-name="' + esc(n.name || '') + '"')).join('')
    : '<p class="muted small" style="margin:6px 0 0">本机没有后端节点。</p>';
  return '<div class="mini-card static" style="margin-bottom:12px"><div class="mini-top"><h3>本机</h3><span><span class="tag">本机面板</span></span></div>' +
    '<div class="mini-row"><span>节点</span><b>' + nodes.length + ' 个</b></div>' + body + '</div>';
}
async function loadCentral() {
  centralDetailId = null;
  loadSubGroups(); // v1.3.26：集中管理页生成表单的“所属分组”下拉也要有数据
  try {
    const r = await api('/api/v1/central/remotes');
    centralRemotes = r.remotes || [];
    centralNodeStats = r.node_stats || null;
    renderCentralNodeStats();
    // v1.4.19：顺带拉节点汇总接口取本机节点（local.nodes），集中管理页
    // 同一页可见；best-effort，拉不到就不画本机卡片，不影响远程卡片。
    try {
      const cn = await api('/api/v1/central/nodes');
      centralLocalNodes = (cn.local && cn.local.nodes) || [];
    } catch (e2) { centralLocalNodes = null; }
    renderCentralSubTabs();
  } catch (e) {
    centralNodeStats = null;
    renderCentralNodeStats();
    const holder = $('#central-sub-panels');
    if (holder) holder.innerHTML = '<div class="card"><div class="error-box">加载失败：' + esc(e.message) + '</div></div>';
  }
}

// ---------- 节点统计（v1.3.52；v1.4.59 改 A/B/C 三种样式可切换） ----------
// 集中管理页顶部的节点统计：总数（中转/直连/其它）+ 按面板分行
// （本机一行、每台远程面板一行）。只计数，不标在线/离线——在线探测
// 只是 TCP 握手，标了会误导；远程失联时行上注明“离线，显示上次数据”，
// 数字是上次拉到的，不清零；从没拉成功过的标“尚未拉取”。
// v1.4.59：三种样式全做（A 大数字卡片／B 对比表格／C 环形图＋清单），卡片
// 头右上角三段式切换，默认卡片；选择记 localStorage（zhexuexi-panel-*
// 前缀，与 1.4.43 导航收起、1.4.14 列表视图同款做法），下次打开还是
// 上次选的。样式只改排版，不动计数口径：只算登记面板的落地节点
// （全部／本机／各登记面板 × 中转／直连／其它），后端节点不混进三类数字，
// 另起一行单独显示（v1.4.68，见 renderCentralNodeStats 里的后端行）。
// 面板数可变：A 小卡自动换行、“全部”置顶；B 只加行；C 右边清单变长、
// 环形不动。节点页“节点统计”子选项卡复用下面这套切换与环形 helper。
const STATS_VIEWS = ['card', 'table', 'chart'];
const STATS_VIEW_LABELS = { card: '卡片', table: '表格', chart: '图表' };
const CENTRAL_STATS_VIEW_KEY = 'zhexuexi-panel-central-stats-view';
const NODES_STATS_VIEW_KEY = 'zhexuexi-panel-nodes-stats-view';
function loadStatsView(key) {
  try { const v = localStorage.getItem(key); return STATS_VIEWS.indexOf(v) >= 0 ? v : 'card'; } catch (e) { return 'card'; }
}
function saveStatsView(key, v) {
  if (STATS_VIEWS.indexOf(v) < 0) v = 'card';
  try { localStorage.setItem(key, v); } catch (e) { /* 存不了就每次回卡片 */ }
}
// 三段式切换控件：点哪个就切到哪种样式并记下来；onPick 由调用方传
// （一般是重渲染本处统计的函数）。
function statsSwitcherHtml(key, current) {
  return '<div class="stats-switcher" role="group" aria-label="统计样式"><span class="stats-thumb" aria-hidden="true"></span>' +
    STATS_VIEWS.map((v) => '<button type="button" class="sw' + (v === current ? ' active' : '') + '" data-stats-view="' + v + '" data-stats-key="' + esc(key) + '" aria-pressed="' + (v === current ? 'true' : 'false') + '">' + STATS_VIEW_LABELS[v] + '</button>').join('') + '</div>';
}
function wireStatsSwitcher(root, onPick) {
  if (!root) return;
  $$('[data-stats-view]', root).forEach((b) => b.addEventListener('click', () => {
    const v = b.dataset.statsView;
    saveStatsView(b.dataset.statsKey, v);
    onPick(v);
  }));
  positionStatsThumb(root);
  if (!statsThumbResizeWired) {
    statsThumbResizeWired = true;
    window.addEventListener('resize', () => positionStatsThumb(document));
  }
}
// v1.4.101：分段控件滑动滑块——按选中按钮的 offsetLeft／offsetWidth 定位
// .stats-thumb（蓝渐变片），点击与窗口缩放时重算；统计每次重渲染都会重建
// switcher HTML，wireStatsSwitcher 在绑定点击后立刻定位一次。
let statsThumbResizeWired = false;
function positionStatsThumb(root) {
  if (!root) return;
  root.querySelectorAll('.stats-switcher').forEach((sw) => {
    const thumb = sw.querySelector('.stats-thumb');
    const act = sw.querySelector('.sw.active');
    if (!thumb || !act) return;
    thumb.style.left = act.offsetLeft + 'px';
    thumb.style.width = act.offsetWidth + 'px';
  });
}
// 环形图：segments [{label, value, color}]，total 为总数，centerLabel 是
// 中心数字下面的小字。周长 2π×58≈364.4，每段按占比切；总数 0 时只画
// 灰色底环。图例跟在环下面。
function statsDonutHtml(segments, total, centerLabel) {
  const C = 2 * Math.PI * 58;
  let start = 0;
  let arcs = '';
  (segments || []).forEach((s) => {
    const v = Number(s.value) || 0;
    if (!v || !total) return;
    const len = C * v / total;
    arcs += '<circle cx="75" cy="75" r="58" fill="none" stroke="' + esc(s.color) + '" stroke-width="16" stroke-dasharray="' + len.toFixed(1) + ' ' + (C - len).toFixed(1) + '" stroke-dashoffset="' + (-start).toFixed(1) + '" transform="rotate(-90 75 75)"/>';
    start += len;
  });
  const legend = (segments || []).filter((s) => (Number(s.value) || 0) > 0 || !total)
    .map((s) => '<span><i class="stats-dot" style="background:' + esc(s.color) + '"></i>' + esc(s.label) + ' ' + (Number(s.value) || 0) + '</span>').join('');
  return '<div class="stats-donut-wrap"><svg width="150" height="150" viewBox="0 0 150 150">' +
    '<circle cx="75" cy="75" r="58" fill="none" stroke="rgba(100,116,139,.18)" stroke-width="16"/>' + arcs + '</svg>' +
    '<div class="stats-donut-center"><div class="n">' + total + '</div><div class="l">' + esc(centerLabel) + '</div></div>' +
    (legend ? '<div class="stats-legend">' + legend + '</div>' : '') + '</div>';
}
function statsRowNote(row) {
  if (row.never_polled) return '（尚未拉取）';
  if (row.offline) return '（离线，显示上次数据）';
  return '';
}
// 集中管理统计的行：全部（置顶）＋本机＋每台远程面板；每行是
// {name, count:{relay,direct,other}, note}。
function centralStatsRows(st) {
  const rows = [];
  const total = st.total || {};
  rows.push({ name: '全部节点', count: total, note: '', total: true });
  rows.push({ name: (st.local && st.local.name) || '本机', count: (st.local && st.local.count) || {}, note: statsRowNote(st.local || {}) });
  (st.remotes || []).forEach((row) => {
    rows.push({ name: row.name || '—', count: row.count || {}, note: statsRowNote(row) });
  });
  return rows;
}
function centralCountTotal(c) {
  c = c || {};
  return (Number(c.relay) || 0) + (Number(c.direct) || 0) + (Number(c.other) || 0);
}
function centralCountBreak(c) {
  c = c || {};
  const relay = Number(c.relay) || 0, direct = Number(c.direct) || 0, other = Number(c.other) || 0;
  return '<i class="stats-dot" style="background:#2563EB"></i>中转 ' + relay +
    '<i class="stats-dot" style="background:#16A34A"></i>直连 ' + direct +
    '<i class="stats-dot" style="background:#D97706"></i>其它 ' + other;
}
function centralStatsTilesHtml(st) {
  const rows = centralStatsRows(st);
  return '<div class="stats-tiles">' + rows.map((row, i) => {
    const n = centralCountTotal(row.count);
    return '<div class="stats-tile"><div class="t-label">' + esc(row.name) + '</div>' +
      '<div class="t-num' + (i === 0 ? ' hot' : '') + '">' + n + '<small>个</small></div>' +
      '<div class="t-break">' + centralCountBreak(row.count) + '</div>' +
      (row.note ? '<div class="t-break">' + esc(row.note) + '</div>' : '') + '</div>';
  }).join('') + '</div>';
}
function centralStatsTableHtml(st) {
  const rows = centralStatsRows(st);
  const max = Math.max.apply(null, rows.map((r) => centralCountTotal(r.count)).concat([0]));
  // v1.4.71：同上，集中管理统计表也包一层 .stats-table-wrap（手机横滑、桌面无变化）。
  return '<div class="stats-table-wrap"><table class="stats-table"><tr><th>面板</th><th>中转</th><th>直连</th><th>其它</th><th>合计</th></tr>' +
    rows.map((row) => {
      const c = row.count || {};
      const relay = Number(c.relay) || 0, direct = Number(c.direct) || 0, other = Number(c.other) || 0;
      const n = relay + direct + other;
      const pct = max ? Math.round(100 * n / max) : 0;
      return '<tr' + (row.total ? ' class="total"' : '') + '><td><span class="panel-name">' + esc(row.name) + (row.note ? ' <span class="muted small">' + esc(row.note) + '</span>' : '') + '</span></td>' +
        '<td>' + relay + '</td><td>' + direct + '</td><td>' + other + '</td>' +
        '<td><span class="bar"><i style="width:' + pct + '%"></i></span>' + n + '</td></tr>';
    }).join('') + '</table></div>';
}
function centralStatsChartHtml(st) {
  const rows = centralStatsRows(st);
  const total = st.total || {};
  const relay = Number(total.relay) || 0, direct = Number(total.direct) || 0, other = Number(total.other) || 0;
  const max = Math.max.apply(null, rows.slice(1).map((r) => centralCountTotal(r.count)).concat([0]));
  const donut = statsDonutHtml([
    { label: '中转', value: relay, color: '#2563EB' },
    { label: '直连', value: direct, color: '#16A34A' },
    { label: '其它', value: other, color: '#D97706' },
  ], relay + direct + other, '全部节点');
  const list = rows.slice(1).map((row) => {
    const n = centralCountTotal(row.count);
    const pct = max ? Math.round(100 * n / max) : 0;
    return '<div class="stats-row"><div class="r-name" title="' + esc(row.name) + esc(row.note) + '">' + esc(row.name) + '</div>' +
      '<div class="r-bar"><i style="width:' + pct + '%"></i></div>' +
      '<div class="r-num">' + n + ' <span>个' + esc(row.note) + '</span></div></div>';
  }).join('');
  return '<div class="stats-dash">' + donut + '<div class="stats-rows">' + (list || '<p class="muted small">还没有登记的远程面板。</p>') + '</div></div>';
}
function renderCentralNodeStats() {
  const box = $('#central-node-stats');
  if (!box) return;
  const st = centralNodeStats;
  if (!st) { box.innerHTML = ''; return; }
  // v1.4.41：标题写清口径——这里数的只是落地自带的中转链接数（落地
  // 子节点），卡片上的“节点 N 个”数的是后端节点，两处定义不同，不要
  // 混着看；计数口径本身不动。v1.4.68：后端节点另起一行显示（下面
  // centralBackendLineHtml），仍不混进落地三类数字。
  const view = loadStatsView(CENTRAL_STATS_VIEW_KEY);
  const body = view === 'table' ? centralStatsTableHtml(st) : view === 'chart' ? centralStatsChartHtml(st) : centralStatsTilesHtml(st);
  box.innerHTML = '<div class="card" style="margin-bottom:12px"><div class="stats-head"><div><h3>节点统计</h3>' +
    '<p class="muted small" style="margin:2px 0 0">落地节点按中转／直连／其它分；后端节点另见下面一行</p></div>' +
    statsSwitcherHtml(CENTRAL_STATS_VIEW_KEY, view) + '</div>' + body +
    centralBackendLineHtml(st.backend) +
    '<p class="small muted" style="margin:12px 0 0">只计数，不标在线/离线；数字跟着登记走，增删落地／后端节点后刷新就变。</p></div>';
  wireStatsSwitcher(box, () => renderCentralNodeStats());
}
// v1.4.68：后端节点另起一行（不混进落地三类数字）：后端节点 X 个 · 入站 Y 个。
// 入站数含停用的，与节点页“节点统计”同一口径；0 个时也显示。st.backend
// 缺失（旧数据）时不显示这一行、不报错。
function centralBackendLineHtml(b) {
  if (!b) return '';
  const n = Number(b.nodes) || 0, m = Number(b.inbounds) || 0;
  return '<p class="small" style="margin:12px 0 0">后端节点 ' + n + ' 个 · 入站 ' + m + ' 个</p>';
}

// ---------- 集中管理详情弹窗（v1.3.4） ----------
// 点卡片弹出该面板的详情：落地列表、每个落地的节点、状态、证书、流量。
// 落地列表按需加载（1.2.5 的懒加载思路：打开弹窗才拉，链接再点开才取）。
async function openCentralDetail(id) {
  const rm = centralRemotes.find((x) => x.id === id);
  if (!rm) { toast('找不到这台远程面板', 'err'); return; }
  const landings = rm.landings || [];
  const exp = centralExpirySummary(landings);
  const disk = (rm.disk_pct == null) ? '—' : Math.round(rm.disk_pct) + '%';
  const m = openModal(
    '<div style="display:flex;justify-content:space-between;gap:8px;flex-wrap:wrap;align-items:center"><h2>' + esc(rm.name || rm.base_url) + '</h2><span>' + centralOnlineBadge(rm) +
    ' <span class="tag" title="这是登记在主面板上的另一台面板，数据由主面板每 2 分钟拉取；点“打开远程面板”跳到它自己的页面">远程面板</span></span></div>' +
    '<div class="kv"><span>地址</span><b class="mono" style="word-break:break-all">' + esc(rm.base_url) + '</b></div>' +
    '<div class="kv"><span>版本</span><b>' + esc(rm.version || '—') + ' · 磁盘 ' + disk + ' · ' + (rm.realm_running ? 'realm 在跑' : 'realm 没在跑') + '</b></div>' +
    '<div class="kv"><span>流量汇总</span><b id="central-detail-traffic">' + esc(centralTrafficMiniText(landings)) + '</b></div>' +
    '<div class="kv"><span>到期</span><b><span class="badge ' + exp.cls + '">' + esc(exp.text) + '</span></b></div>' +
    '<div class="btn-row">' +
    '<button class="btn secondary sm" type="button" data-cd-open="' + esc(rm.base_url) + '">打开远程面板 ↗</button>' +
    '<button class="btn secondary sm" type="button" data-cd-add="' + esc(id) + '">＋ 加落地</button>' +
    '<button class="btn secondary sm" type="button" data-cd-check="' + esc(id) + '">远程体检</button>' +
    '<button class="btn secondary sm" type="button" data-cd-realm="' + esc(id) + '">重启 realm</button>' +
    '<button class="btn secondary sm" type="button" data-cd-links="' + esc(id) + '">查看链接</button>' +
    '<button class="btn secondary sm" type="button" data-cd-token="' + esc(id) + '">更换令牌</button>' +
    '<button class="btn danger sm" type="button" data-cd-remove="' + esc(id) + '">取消登记</button></div>' +
    '<h3 style="margin-top:14px">落地（' + landings.length + ' 个）</h3>' +
    '<div id="central-detail-modal">加载中…</div>' +
    '<div class="btn-row"><button class="btn secondary" id="central-detail-close" type="button">关闭</button></div>', true);
  if (!m) return;
  onIn(m, '#central-detail-close', 'click', () => { centralDetailId = null; closeModal(); });
  $$('[data-cd-open]', m).forEach((b) => b.addEventListener('click', () => window.open(b.dataset.cdOpen, '_blank', 'noopener')));
  $$('[data-cd-add]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); centralAddLanding(b.dataset.cdAdd); }));
  $$('[data-cd-check]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); centralCheck(b.dataset.cdCheck); }));
  $$('[data-cd-realm]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); centralRestart(b.dataset.cdRealm); }));
  $$('[data-cd-links]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); centralLinks(b.dataset.cdLinks); }));
  $$('[data-cd-token]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); centralChangeToken(b.dataset.cdToken); }));
  $$('[data-cd-remove]', m).forEach((b) => b.addEventListener('click', () => { closeModal(); centralDeregister(b.dataset.cdRemove); }));
  loadCentralLandings(id);
  // 流量汇总再从远程面板实时拉一次（central/traffic 代理接口，和快照
  // 读同一份流量库）：拉到了就更新成最新数，拉不到（远程离线/版本太旧）
  // 就留着快照里的数，不报错。
  try {
    const tr = await api('/api/v1/central/remotes/' + encodeURIComponent(id) + '/traffic');
    const el = $('#central-detail-traffic');
    if (el && tr && tr.summary) {
      const s2 = tr.summary;
      const used = Number(s2.used_bytes) || 0;
      const lim = Number(s2.limit_bytes) || 0;
      el.textContent = lim ? fmtBytes(used) + ' / ' + fmtBytes(lim) + '（' + Math.min(100, Number(s2.pct) || 0) + '%）' : '不限 · 已用 ' + fmtBytes(used);
      if (tr.note) el.title = tr.note;
    }
  } catch (e) { /* 快照里的数就是兜底 */ }
}
// 集中管理落地标题：有备注名称时“名称 地址”，没有时只显示地址；
// 名称与地址相同时也只显示一次（被管面板没设名称时 name 会回退成地址）。
function centralLandingTitle(l) {
  const addr = l.landing || l.domain || '';
  const name = (l.name || '').trim();
  if (name && name !== addr) return name + ' ' + addr;
  return addr;
}
// ---------- 合并订阅：按落地分层勾选 ----------
// 订阅的最小单位是单个落地：面板 → 下面列它的落地，每级都有勾选框；
// 勾面板即选它下面全部落地，部分选时面板框显示半选；顶上再放一个“全选全部面板”。
function subTreeKey(panel, index) { return panel + ':' + index; }
// 后端节点条目的勾选键（v1.4.41）：panel:node:<节点 id>，与落地键
// panel:<落地编号> 不会撞（落地编号是纯数字，node: 前缀区分开）。
function subTreeNodeKey(panel, nodeId) { return panel + ':node:' + nodeId; }
// 节点下某条入站的勾选键（v1.4.47）：panel:node:<节点 id>:<入站 tag>。
// 入站 tag 里没有冒号，不会跟节点键撞。
function subTreeInboundKey(panel, nodeId, tag) { return panel + ':node:' + nodeId + ':' + tag; }
// 入站键是不是树的第一、二级项（落地键／节点键）：入站键形如
// panel:node:<id>:<tag>，多一段冒号，不计入面板／全选的计数
// （v1.4.47：不勾入站 = 全部入站，入站框不参与半选／全选态）。
function isSubTreeItemKey(key) {
  const ni = key.indexOf(':node:');
  if (ni < 0) return key.indexOf(':') > 0;
  return key.indexOf(':', ni + 6) < 0;
}
function subTreeKeyForEntry(e) {
  if (!e) return '';
  return e.node ? subTreeNodeKey(e.panel, e.node) : subTreeKey(e.panel, e.landing);
}
// 把一份勾选集合打进 checked 映射（v1.4.47）：节点条目除了节点键，
// 勾了入站的再把每条入站键也打上；落地条目只打落地键。
function markCheckedForSelection(checked, sel) {
  (sel || []).forEach((e) => {
    const key = subTreeKeyForEntry(e);
    if (key) checked[key] = true;
    if (e.node && (e.inbounds || []).length) {
      (e.inbounds || []).forEach((tag) => { if (tag) checked[subTreeInboundKey(e.panel, e.node, tag)] = true; });
    }
  });
}
// 从 checked 映射里收出勾中的后端节点 id（v1.4.47，分组保存时
// backend_node_ids 从树派生用）：只认节点键，不认入站键。
function subEditTreeNodeIDs(checked) {
  const ids = [];
  Object.keys(checked || {}).forEach((key) => {
    const ni = key.indexOf(':node:');
    if (ni > 0 && key.indexOf(':', ni + 6) < 0) {
      const nodeId = Number(key.slice(ni + 6));
      if (nodeId > 0 && !ids.includes(nodeId)) ids.push(nodeId);
    }
  });
  return ids.sort((a, b) => a - b);
}
// 取订阅勾选树的面板数据（本面板 + 已登记的远程面板，各带落地列表）：
// 订阅编辑弹窗（v1.3.19）用。v1.4.36：集中管理页的生成树已撤（#central-sub-tree
// 元素不在了），只剩旧记录只读列表。管理面板模式没有本机
// 落地，订阅树里不列“本面板”，只列远程面板。
// v1.4.47：includeNodes=true 时各面板再带后端节点列表（独立合并订阅
// 的编辑树用）：本机节点走 GET /api/v1/nodes，远程节点走集中管理快照
// 的 rm.nodes（NodeID／Name／Health，无地址与入站——地址与入站只在
// 保存／取订阅时按需拉详情）。管理面板模式下本机没有落地，但后端节
// 点（美国01、测试机）是本机的，树里单独列一组“本面板”。
// v1.4.47：节点下再带入站列表（勾选树第三级，节点→入站）：本机节点
// 走 GET /api/v1/nodes/{id}/inbounds，远程节点走代理
// GET /api/v1/central/nodes/{remote_id}/{node_id} 的 inbounds；
// 只留启用的入站。拉不到时该节点不带入站（勾节点 = 全部入站）。
// opts.localNodesOnly=true 时远程面板不列节点（分组／订阅用户的树：
// 远程节点条目在那路不合法，只列本机节点）。
async function fetchSubTreePanels(includeNodes, opts) {
  const localNodesOnly = !!(opts && opts.localNodesOnly);
  const r = await api('/api/v1/central/remotes');
  const remotes = r.remotes || [];
  const panels = [];
  let localNodes = [];
  const inboundListOf = (list) => (list || []).filter((x) => x.enabled).map((x) => ({ tag: x.inbound_tag, protocol: x.protocol || '' }));
  const withInbounds = async (nodes, fetchOne) => {
    return Promise.all(nodes.map(async (n) => {
      let inbounds = [];
      try { const d = await fetchOne(n); inbounds = inboundListOf(d.inbounds); } catch (e) { inbounds = []; }
      return { ...n, inbounds };
    }));
  };
  if (includeNodes) {
    try {
      const cn = await api('/api/v1/nodes');
      const base = (cn.nodes || []).map((n) => ({ id: n.id, name: n.name || n.address || ('#' + n.id), address: n.address || '' }));
      localNodes = await withInbounds(base, async (n) => api('/api/v1/nodes/' + encodeURIComponent(n.id) + '/inbounds'));
    } catch (e) { localNodes = []; }
  }
  if (!managerOnly) {
    if (!landingsCache.length) { try { await loadOverview(); } catch (e) { /* 总览读不到就只显示远程 */ } }
    panels.push({ id: 'local', name: '本面板', online: true, landings: (landingsCache || []).map((l) => ({ index: l.index, title: centralLandingTitle(l) })), nodes: localNodes });
  } else if (includeNodes) {
    panels.push({ id: 'local', name: '本面板', online: true, landings: [], nodes: localNodes });
  }
  for (const rm of remotes) {
    let landings = (rm.landings || []).map((l) => ({ index: l.index, title: centralLandingTitle(l) }));
    if (!landings.length && rm.online) {
      try {
        const d = await api('/api/v1/central/remotes/' + encodeURIComponent(rm.id) + '/landings');
        landings = (d.landings || []).map((l) => ({ index: l.index, title: centralLandingTitle(l) }));
      } catch (e) { /* 取不到就显示空 */ }
    }
    const nodes = includeNodes && !localNodesOnly ? await withInbounds((rm.nodes || []).map((n) => ({ id: n.node_id, name: n.name || ('#' + n.node_id), health: n.health || '' })), async (n) => api('/api/v1/central/nodes/' + encodeURIComponent(rm.id) + '/' + encodeURIComponent(n.id))) : [];
    panels.push({ id: rm.id, name: rm.name, online: rm.online, landings, nodes });
  }
  return panels;
}
// ---------- 独立合并订阅（v1.4.34，第 4 批） ----------
// 集中管理页第三个选项卡（v1.4.34）：一行一个订阅，列：序号、ID、名字、勾选摘要、
// 订阅出哪些节点、到期、已用／总流量、状态、操作。名字列只放名字＋短 ID
// （ims-xxxxxx），完整链接只在点行弹出的弹窗里出现（带复制按钮），
// 不把行撑高。序号按当前列表显示顺序排（跟着分页走，第 2 页从 21 开始），
// 只用来看和指认，接口里认人的还是 ims- 编号。ID 列旁一键复制按钮，
// 点一下复制完整 ID（data 属性里的完整值），成功弹 toast“已复制”。
let indMergedSubPage = 1, indMergedSubSearch = '';
let indMergedSearchBound = false;
async function loadIndMergedSubsList() {
  const list = $('#indmerged-list');
  if (!list) return;
  if (!indMergedSearchBound) {
    indMergedSearchBound = true;
    wireListSearch('#indmerged-search', (q) => { indMergedSubSearch = q; indMergedSubPage = 1; loadIndMergedSubsList(); });
    on('#indmerged-create', 'click', () => openIndMergedCreateModal());
  }
  try {
    const r = await api('/api/v1/subscriptions/independent-merged');
    const subs = r.subs || [];
    if (!subs.length) { list.innerHTML = '<p class="muted small">还没有独立合并订阅：点“新建独立合并订阅”，先建一条（名字选填、可以先不勾落地和后端节点），再勾落地和后端节点。</p>'; return; }
    const filtered = subs.filter((s) => matchSubText(indMergedSubSearch, [s.name, s.summary, s.id]));
    if (!filtered.length) { list.innerHTML = '<p class="muted small">没有匹配的独立合并订阅，换个关键词试试。</p>'; return; }
    const pg = paginate(filtered, indMergedSubPage);
    indMergedSubPage = pg.cur;
    // v1.4.41：badge 原来与 h3 文本完全重复（“独立合并订阅 独立合并订
    // 阅”），改成条数。
    list.innerHTML = '<h3>独立合并订阅 <span class="badge">共 ' + filtered.length + ' 条</span></h3><div class="table-wrap indmerged-table-wrap"><table><thead><tr><th>序号</th><th>ID</th><th>名字</th><th>勾选摘要</th><th>订阅出哪些节点</th><th>到期</th><th>已用／总流量</th><th>状态</th><th>操作</th></tr></thead><tbody>' +
      pg.slice.map((s, i) => '<tr data-indmerged-row="' + esc(s.id) + '"><td>' + ((pg.cur - 1) * pg.per + i + 1) + '</td><td class="mono" title="' + esc(String(s.id)) + '">' + esc(String(s.id)) + ' <button class="btn secondary sm" type="button" data-indmerged-copy-id="' + esc(String(s.id)) + '" title="复制完整 ID">复制</button></td>' +
        '<td>' + esc(s.name || '未命名') + '<br><span class="small muted">' + esc(String(s.id)) + '</span></td>' +
        '<td>' + (s.empty ? '<span class="muted">尚未勾选落地或后端节点</span>' : esc(s.summary || '')) + '</td>' +
        '<td>' + esc(subModeLabel(s.mode)) + '</td>' +
        '<td>' + expiryBadge(s.expires_at) + '</td>' +
        '<td>' + subUserTrafficCell(s) + '</td>' +
        '<td>' + subUserStatusCell(s) + '</td>' +
        '<td><button class="btn secondary sm" type="button" data-indmerged-menu="' + esc(s.id) + '">操作</button></td></tr>').join('') +
      '</tbody></table></div>' +
      pagerHtml(pg.total, pg.cur, pg.totalPages, 'indmerged') +
      '<p class="muted small">点一行或“操作”弹出全部操作：查看链接、复制链接、轮换令牌、编辑成员/到期/限流、停用、删除。轮换后旧链接立即失效。</p>';
    if (pg.totalPages > 1 || pg.total > 10) wirePager(list, 'indmerged', pg.cur, pg.totalPages, (p) => { indMergedSubPage = p; loadIndMergedSubsList(); });
    $$('[data-indmerged-copy-id]', list).forEach((b) => b.addEventListener('click', (e) => { e.stopPropagation(); copyText(b.dataset.indmergedCopyId, b); }));
    $$('[data-indmerged-menu]', list).forEach((b) => b.addEventListener('click', (e) => {
      e.stopPropagation();
      const s = subs.find((x) => x.id === b.dataset.indmergedMenu);
      if (s) openIndMergedOpsModal(s);
    }));
    $$('[data-indmerged-row]', list).forEach((tr) => tr.addEventListener('click', () => {
      const s = subs.find((x) => x.id === tr.dataset.indmergedRow);
      if (s) openIndMergedOpsModal(s);
    }));
  } catch (e) { list.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>'; }
}
// 独立合并订阅“操作”菜单（照抄 openUserOpsMenu 的全宽按钮列表做法）：
// 查看链接、复制链接、复制 Clash 链接、复制明文链接、二维码、编辑、
// 发到节点、轮换 UUID、轮换令牌、停用／恢复、转发列表（开了限流才有）、删除。
function openIndMergedOpsModal(s) {
  if (!s) return;
  const id = s.id;
  const name = s.name || s.summary || id;
  const disabled = !!s.traffic_disabled;
  const item = (attr, label, danger) => '<div style="margin-bottom:8px"><button class="btn ' + (danger ? 'danger' : 'secondary') + '" type="button" style="width:100%;text-align:left" ' + attr + '>' + label + '</button></div>';
  let html = '<h2>操作：' + esc(name) + '</h2>';
  html += item('data-indmerged-view', '查看链接') +
    item('data-indmerged-copy', '复制订阅链接') +
    item('data-indmerged-copy-clash', '复制 Clash 链接') +
    item('data-indmerged-copy-plain', '复制明文链接') +
    item('data-indmerged-qr', '二维码') +
    item('data-indmerged-edit', '编辑成员 / 到期 / 限流') +
    item('data-indmerged-nodes', '发到节点') +
    item('data-indmerged-rotate-uuid', '轮换 UUID') +
    item('data-indmerged-rotate', '轮换令牌') +
    (disabled ? item('data-indmerged-resume', '恢复') : item('data-indmerged-disable', '停用')) +
    ((s.traffic_limit_mb || 0) > 0 ? item('data-indmerged-forwards', '转发列表 / 换端口') : '') +
    item('data-indmerged-delete', '删除', true);
  html += '<div class="btn-row"><button class="btn secondary" id="indmerged-ops-close" type="button">关闭</button></div>';
  const m = openModal(html);
  if (!m) return;
  onIn(m, '#indmerged-ops-close', 'click', closeModal);
  const act = (sel, fn) => { const b = m.querySelector(sel); if (b) b.addEventListener('click', () => { closeModal(); fn(); }); };
  const linkOf = async () => {
    const r = await fetchSubLink('indmerged', id);
    if (r.legacy) throw new Error('这条订阅没有密文，无法取回链接，请轮换生成新链接');
    return r;
  };
  act('[data-indmerged-view]', async () => {
    try {
      const r = await linkOf();
      openSubLinkModal(r.url || '', { title: '订阅链接', name: s.name || undefined, mode: s.mode || undefined, expires_at: r.expires_at });
    } catch (e) { toast('查看链接失败：' + e.message, 'err'); }
  });
  const copyWith = async (fmt) => {
    try {
      const r = await linkOf();
      copyText(subLinkWithMode(r.url || '', fmt), null);
    } catch (e) { toast('复制失败：' + e.message, 'err'); }
  };
  act('[data-indmerged-copy]', () => copyWith(''));
  act('[data-indmerged-copy-clash]', () => copyWith('clash'));
  act('[data-indmerged-copy-plain]', () => copyWith('plain'));
  act('[data-indmerged-qr]', async () => {
    try {
      const r = await linkOf();
      const m2 = openSubLinkModal(r.url || '', { title: '订阅链接', name: s.name || undefined, mode: s.mode || undefined, expires_at: r.expires_at });
      if (m2) { const qb = m2.querySelector('[data-sub-qr]'); if (qb) qb.click(); }
    } catch (e) { toast('二维码失败：' + e.message, 'err'); }
  });
  act('[data-indmerged-edit]', () => openSubEditModal({ kind: 'indmerged', id: s.id, name: s.name, selection: s.selection || [], mode: s.mode, expires_at: s.expires_at, traffic_limit_mb: s.traffic_limit_mb, traffic_limit_mode: s.traffic_limit_mode, reset_mode: s.reset_mode, reset_day: s.reset_day, token_broken: !!s.token_broken }));
  act('[data-indmerged-nodes]', () => openNodeAssignModal('indmerged', id, name));
  act('[data-indmerged-rotate-uuid]', () => rotateNodeUUID('indmerged', id, name));
  act('[data-indmerged-rotate]', async () => {
    const ok = await confirmModal('轮换订阅链接', '<p>轮换后旧订阅链接立即失效，客户端里已导入的订阅要换成新链接。确定吗？</p>', '轮换订阅链接', true);
    if (!ok) return;
    try {
      const r = await apiPost('/api/v1/subscriptions/independent-merged/' + encodeURIComponent(id) + '/rotate', {});
      openSubLinkModal(r.url || '', { title: '订阅链接', rotated: true, name: s.name || undefined, mode: r.mode || s.mode || undefined });
      loadIndMergedSubsList();
    } catch (e) { toast('轮换失败：' + e.message, 'err'); }
  });
  if (disabled) act('[data-indmerged-resume]', () => resumeSubTraffic('independent-merged', id, s.disabled_reason));
  else act('[data-indmerged-disable]', () => disableSubTraffic('independent-merged', id));
  act('[data-indmerged-forwards]', () => openSubEditModal({ kind: 'indmerged', id: s.id, name: s.name, selection: s.selection || [], mode: s.mode, expires_at: s.expires_at, traffic_limit_mb: s.traffic_limit_mb, traffic_limit_mode: s.traffic_limit_mode, reset_mode: s.reset_mode, reset_day: s.reset_day }));
  act('[data-indmerged-delete]', async () => {
    const ok = await confirmModal('删除独立合并订阅', '<p>删除后这条订阅链接立即失效，按人转发会回收。确定吗？</p>', '删除', true);
    if (!ok) return;
    try { await api('/api/v1/subscriptions/independent-merged/' + encodeURIComponent(id), { method: 'DELETE' }); toast('已删除', 'ok'); loadIndMergedSubsList(); }
    catch (e) { toast('删除失败：' + e.message, 'err'); }
  });
}
// 新建独立合并订阅（两步，与分组同一套“先建实体、后配成员”）：
// 第 1 步只填名字（选填）＋订阅出哪些节点＋到期/限流，点“创建”即建成
// （Selection 允许空）；第 2 步去勾选落地（打开编辑弹窗里的勾选树），
// 可稍后做——列表行点“操作”→“编辑成员”随时能勾。
async function openIndMergedCreateModal(preselection) {
  // preselection: [{panel, landing}]，单落地“订阅”按钮点进来时带上；
  // 建好后“去勾选落地”时预勾进第 2 步的勾选树。不传 = 空着以后再勾。
  const m = openModal('<h2>新建独立合并订阅</h2>' +
    '<p class="muted small">先建一条，名字可以不填；建好后去勾选落地和后端节点（第 2 步），也可以先空着、以后再勾。空订阅拉出来是空的，不会报错。</p>' +
    '<label class="small">名字（选填）：<input type="text" data-indmerged-name style="width:220px" placeholder="如 香港＋美国合订"></label>' +
    '<div style="margin-top:12px">' + subModeSelectHTML('indmerged-mode', '') + '</div>' +
    '<div class="form-row" style="margin-top:12px"><label class="small">到期时间：<input type="date" data-indmerged-expiry></label>' +
    '<label class="small check"><input type="checkbox" data-indmerged-permanent checked> 永久</label></div>' +
    '<p class="muted small">勾永久 = 永不过期；填日期 = 当天 23:59:59 到期。</p>' +
    trafficLimitHTML({}) +
    '<div class="error-box" data-indmerged-error hidden></div>' +
    '<div class="btn-row" style="margin-top:12px"><button class="btn" type="button" data-indmerged-save>创建</button>' +
    '<button class="btn secondary" type="button" data-indmerged-cancel>取消</button></div>', true);
  if (!m) return;
  wireTrafficLimitUI(m);
  const errBox = m.querySelector('[data-indmerged-error]');
  const showErr = (msg) => { if (errBox) { errBox.textContent = msg; errBox.hidden = false; } toast(msg, 'err'); };
  onIn(m, '[data-indmerged-permanent]', 'change', () => {
    const d = m.querySelector('[data-indmerged-expiry]'), p = m.querySelector('[data-indmerged-permanent]');
    if (d && p) d.disabled = p.checked;
  });
  const expEl = m.querySelector('[data-indmerged-expiry]');
  if (expEl) expEl.disabled = true;
  syncSubModeSelect(m.querySelector('select[name="indmerged-mode"]'), 'both');
  onIn(m, '[data-indmerged-cancel]', 'click', closeModal);
  onIn(m, '[data-indmerged-save]', 'click', async () => {
    const name = ((m.querySelector('[data-indmerged-name]') || {}).value || '').trim();
    const mode = subModeOf('indmerged-mode');
    const permEl = m.querySelector('[data-indmerged-permanent]');
    const expiresAt = (permEl && permEl.checked) ? '' : ((m.querySelector('[data-indmerged-expiry]') || {}).value || '');
    const tl = readTrafficLimit(m);
    if (errBox) errBox.hidden = true;
    try {
      const r = await apiPost('/api/v1/subscriptions/independent-merged', { name, mode, expires_at: expiresAt, timezone: browserTimeZone(), traffic_limit_mb: tl.limit_mb, traffic_limit_mode: tl.limit_mode, reset_mode: tl.reset_mode, reset_day: tl.reset_day });
      toast('已创建', 'ok');
      loadIndMergedSubsList();
      // 第 2 步：同一弹窗内切到“已创建”——先把链接给出来（带复制按钮），
      // 再点“去勾选落地”打开编辑弹窗里的勾选树（可稍后做）。
      const body = m.querySelector('.modal-body');
      if (body) {
        body.innerHTML = '<h2>已创建独立合并订阅</h2>' +
          '<div class="kv"><span>订阅链接</span><b class="mono" style="word-break:break-all">' + esc(r.url || '') + '</b></div>' +
          '<p class="muted small">链接已加密存在面板里，关掉弹窗后在独立合并订阅列表里点行、选“查看链接”随时能拿。</p>' +
          '<div class="btn-row"><button class="btn" type="button" data-indmerged-copy-link>复制订阅链接</button>' +
          '<button class="btn secondary" type="button" data-indmerged-goto-tree>去勾选落地和后端节点</button>' +
          '<button class="btn secondary" type="button" data-indmerged-done>完成</button></div>';
        onIn(body, '[data-indmerged-copy-link]', 'click', (e) => copyText(r.url || '', e.target));
        onIn(body, '[data-indmerged-goto-tree]', 'click', () => {
          closeModal();
          openSubEditModal({ kind: 'indmerged', id: r.id, name: r.name || '', selection: (preselection || []), mode: r.mode || 'both', expires_at: r.expires_at, traffic_limit_mb: r.traffic_limit_mb || 0, traffic_limit_mode: r.traffic_limit_mode, reset_mode: r.reset_mode, reset_day: r.reset_day });
        });
        onIn(body, '[data-indmerged-done]', 'click', closeModal);
      } else closeModal();
    } catch (e) { showErr('创建失败：' + e.message); }
  });
}
// 集中管理落地详情字段（v1.3.21）：行头与详情弹窗共用同一份计算，改一处两处都变。
function centralLandingFacts(l) {
  const ports = (l.ports || []).map((p) => esc(p.proto) + ' ' + esc(p.listen) + '→' + esc(p.remote)).join('、') || '—';
  const on = l.online === true ? '<span class="badge green">在线</span>' : l.online === false ? '<span class="badge red">离线</span>' : '<span class="badge">未知</span>';
  const lat = l.latency_ms == null ? '—' : esc(l.latency_ms) + ' ms';
  const cert = l.cert_days_left == null ? '—' : esc(l.cert_days_left) + ' 天' + (l.renew_mode ? '（' + esc(l.renew_mode) + '）' : '');
  const exp = l.days_left == null ? '永久' : (l.days_left < 0 ? '已到期 ' + esc(-l.days_left) + ' 天' : '剩余 ' + esc(l.days_left) + ' 天');
  const tr = l.traffic || {};
  // v1.3.32：agent 在线时流量是节点侧推来的总量，标来源。
  const src = l.metering_source === 'agent' ? ' · 节点侧' : '';
  const traffic = '今日 ' + esc(fmtBytes((tr.today_up || 0) + (tr.today_down || 0))) + ' / 本月 ' + esc(fmtBytes((tr.month_up || 0) + (tr.month_down || 0))) + ' / 累计 ' + esc(fmtBytes((tr.total_up || 0) + (tr.total_down || 0))) + (tr.limit_bytes ? '（上限 ' + esc(fmtBytes(tr.limit_bytes)) + '，已用 ' + esc(Math.round(tr.pct || 0)) + '%）' : '（不限）') + src;
  const subs = (l.subnodes || []).map((sn) =>
    '<div class="kv"><span>' + esc(sn.domain) + '</span><span><button class="btn danger sm" type="button" data-central-delsub="' + esc(l.index) + '|' + esc(sn.domain) + '">删除节点</button></span></div>'
  ).join('');
  // 行头也放到期与流量（和本机卡片同一款式）：不用点开就看得到。
  const expCls = l.days_left == null ? 'grey' : l.days_left < 0 ? 'red' : l.days_left <= 7 ? 'red' : l.days_left <= 30 ? 'yellow' : 'green';
  const trafficHead = '今日 ' + esc(fmtBytes((tr.today_up || 0) + (tr.today_down || 0))) + ' · 累计 ' + esc(fmtBytes((tr.total_up || 0) + (tr.total_down || 0))) + src;
  // 子节点没有独立流量：同一落地的节点共用一份流量（中转机按端口统计，
  // 分不清节点），下面正文里的流量就是该落地的共享流量，别当成单个节点的。
  const subShared = (l.subnodes && l.subnodes.length)
    ? '<div class="small muted">子节点流量：同一落地的节点共用一份流量（中转机按端口统计，分不清节点），下面是该落地的共享流量。</div>'
    : '';
  return { ports, on, lat, cert, exp, expCls, traffic, trafficHead, subs, subShared };
}
// 集中管理落地详情正文（v1.3.21）：以前是详情弹窗里的手风琴展开体，现在是
// 点行弹出的独立落地详情弹窗的正文（kv + 子节点 + 链接与二维码 + 操作按钮）。
function centralLandingBodyHtml(l) {
  const f = centralLandingFacts(l);
  return f.subShared +
    '<div class="kv"><span>落地</span><b>' + esc(centralLandingTitle(l)) + '</b></div>' +
    '<div class="kv"><span>监听端口</span><b>' + f.ports + '</b></div>' +
    '<div class="kv"><span>证书</span><b>' + f.cert + '</b></div>' +
    '<div class="kv"><span>到期</span><b>' + f.exp + '</b></div>' +
    '<div class="kv"><span>流量</span><b>' + f.traffic + '</b></div>' +
    (f.subs ? '<div class="kv"><span>子节点</span><b>' + esc((l.subnodes || []).length) + ' 个</b></div>' + f.subs : '') +
    '<div class="central-landing-links" data-central-links-box="' + esc(l.index) + '"></div>' +
    '<div class="btn-row"><button class="btn secondary sm" type="button" data-central-addnode="' + esc(l.index) + '">＋ 新增节点</button>' +
    '<button class="btn secondary sm" type="button" data-central-edit="' + esc(l.index) + '">编辑落地</button>' +
    '<button class="btn secondary sm" type="button" data-central-renew="' + esc(l.index) + '">续期</button>' +
    '<button class="btn secondary sm" type="button" data-central-traffic="' + esc(l.index) + '">流量设置</button>' +
    '<button class="btn secondary sm" type="button" data-central-addtraffic="' + esc(l.index) + '">续量</button>' +
    '<button class="btn secondary sm" type="button" data-central-origlink="' + esc(l.index) + '">补链接</button>' +
    '<button class="btn secondary sm" type="button" data-central-certs="' + esc(l.index) + '">证书</button>' +
    '<button class="btn secondary sm" type="button" data-central-new-user="' + esc(l.index) + '">新建订阅用户</button>' +
    '<button class="btn danger sm" type="button" data-central-del-landing="' + esc(l.index) + '">删除该落地</button></div>';
}
async function loadCentralLandings(id, page) {
  if (page) centralDetailPage = page;
  centralDetailId = id;
  if (centralDetailLinksRemote !== id) { centralDetailLinksGroups = null; centralDetailLinksRemote = null; }
  const rm = centralRemotes.find((x) => x.id === id);
  const detail = centralDetailEl();
  if (!detail) { // 详情弹窗没开（直接调了这个函数）：先开弹窗，弹窗里会再调一次拉取
    openCentralDetail(id);
    return;
  }
  detail.innerHTML = '加载中…';
  try {
    const r = await api('/api/v1/central/remotes/' + encodeURIComponent(id) + '/landings');
    centralDetailLandings = r.landings || [];
    centralDetailRelayAddr = (r.remote && r.remote.relay_addr) || '';
    const pg = paginate(centralDetailLandings, centralDetailPage);
    centralDetailPage = pg.cur;
    const cachedNote = r.note ? '<div class="warn-box">' + esc(r.note) + '</div>' : '';
    if (!centralDetailLandings.length) {
      detail.innerHTML = cachedNote + '<div class="empty">这台远程面板还没有落地。</div>';
      return;
    }
    detail.innerHTML = cachedNote +
      '<p class="muted small">点一行弹出它的详情（链接、二维码与操作）。实时日志不代理，要看日志点上面卡片里的“打开远程面板”跳过去。</p>' +
      pg.slice.map((l) => {
        const f = centralLandingFacts(l);
        return '<div class="central-landing">' +
          '<div class="central-landing-head" data-central-toggle="' + esc(l.index) + '" role="button" tabindex="0"><span>' + esc(centralLandingTitle(l)) + ' <span class="small">#' + esc(l.index) + '</span></span><span>' + f.on + ' ' + f.lat +
          ' <span class="small">到期 <span class="badge ' + f.expCls + '">' + f.exp + '</span></span>' +
          ' <span class="small muted">' + f.trafficHead + '</span>' +
          ' <span class="central-caret">▸</span></span></div></div>';
      }).join('') + pagerHtml(pg.total, pg.cur, pg.totalPages, 'central');
    $$('[data-central-toggle]', detail).forEach((h) => {
      const open = () => showCentralLandingDetail(id, Number(h.dataset.centralToggle));
      h.addEventListener('click', open);
      h.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(); } });
    });
    if (pg.totalPages > 1 || pg.total > 10) wirePager(detail, 'central', pg.cur, pg.totalPages, (p) => loadCentralLandings(id, p));
  } catch (e) {
    detail.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>';
  }
}
// 集中管理落地详情弹窗（v1.3.21）：以前是详情弹窗里的手风琴展开体，现在点行
// 弹独立的落地详情弹窗（与本机落地详情弹窗同一套样式）。返回按钮回到远程面板
// 详情弹窗（重新拉取，回到全部收起）。
function showCentralLandingDetail(remoteId, index) {
  const l = centralDetailLandings.find((x) => x.index === index);
  if (!l) return;
  const m = openModal('<h2>' + esc(centralLandingTitle(l)) + '</h2>' + centralLandingBodyHtml(l) +
    '<div class="btn-row" style="margin-top:12px"><button class="btn secondary" type="button" data-central-back>返回</button></div>', true);
  if (!m) return;
  onIn(m, '[data-central-back]', 'click', () => { closeModal(); openCentralDetail(remoteId); });
  $$('[data-central-addnode]', m).forEach((b) => b.addEventListener('click', () => {
    centralAddNodeWizard(remoteId, Number(b.dataset.centralAddnode), centralLandingTitle(l));
  }));
  $$('[data-central-edit]', m).forEach((b) => b.addEventListener('click', () => {
    centralEditLanding(remoteId, Number(b.dataset.centralEdit), l);
  }));
  $$('[data-central-renew]', m).forEach((b) => b.addEventListener('click', () => centralRenewLanding(remoteId, Number(b.dataset.centralRenew))));
  $$('[data-central-traffic]', m).forEach((b) => b.addEventListener('click', () => {
    centralTrafficSettings(remoteId, Number(b.dataset.centralTraffic), l);
  }));
  $$('[data-central-addtraffic]', m).forEach((b) => b.addEventListener('click', () => centralAddTraffic(remoteId, Number(b.dataset.centralAddtraffic))));
  $$('[data-central-origlink]', m).forEach((b) => b.addEventListener('click', () => {
    centralPasteOrigLink(remoteId, Number(b.dataset.centralOriglink), l);
  }));
  $$('[data-central-certs]', m).forEach((b) => b.addEventListener('click', () => centralCerts(remoteId)));
  $$('[data-central-delsub]', m).forEach((b) => b.addEventListener('click', () => {
    const parts = String(b.dataset.centralDelsub).split('|');
    centralDeleteSubnode(remoteId, Number(parts[0]), parts[1]);
  }));
  // v1.4.31（P0-4）：旧“订阅”按钮已撤（点进去只是退场提示）：改成直接跳
  // 新建订阅用户（用户管理页＋新建弹窗），不再走合并订阅。
  $$('[data-central-new-user]', m).forEach((b) => b.addEventListener('click', () => {
    closeModal();
    goto('subscription');
    openSubUserModal();
  }));
  $$('[data-central-del-landing]', m).forEach((b) => b.addEventListener('click', () => centralDeleteLanding(remoteId, Number(b.dataset.centralDelLanding))));
  centralLoadLandingLinks(remoteId, index, m);
}
async function centralLoadLandingLinks(remoteId, index, rootEl) {
  const detail = rootEl || centralDetailEl();
  const box = detail ? $('[data-central-links-box="' + index + '"]', detail) : null;
  if (!box || box.dataset.loaded) return;
  box.innerHTML = '<p class="muted">链接加载中…</p>';
  try {
    if (centralDetailLinksRemote !== remoteId || !centralDetailLinksGroups) {
      const r = await api('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/links');
      centralDetailLinksGroups = r.groups || [];
      centralDetailLinksRemote = remoteId;
    }
    const l = centralDetailLandings.find((x) => x.index === index);
    const g = (centralDetailLinksGroups || []).find((x) => x.landing_index === index) ||
      (centralDetailLinksGroups || []).find((x) => l && x.landing === l.landing);
    const boxNow = detail ? $('[data-central-links-box="' + index + '"]', detail) : null;
    if (!boxNow) return; // 列表已重渲染（翻页等），不写回旧节点
    if (!g || !(g.links || []).length) { boxNow.innerHTML = '<p class="muted">暂无链接：先在远程面板的节点链接页生成，或给这个落地粘贴原始链接。</p>'; }
    else { boxNow.innerHTML = linksHtml(g.links, g.qr || {}); }
    boxNow.dataset.loaded = '1';
  } catch (e) {
    const boxNow = detail ? $('[data-central-links-box="' + index + '"]', detail) : null;
    if (boxNow) boxNow.innerHTML = '<div class="error-box">链接加载失败：' + esc(e.message) + '</div>';
  }
}
async function centralLinks(id) {
  const rm = centralRemotes.find((x) => x.id === id);
  const m = openModal('<h2>' + esc(rm ? rm.name : '') + ' 的节点链接</h2><div id="central-links-body">加载中…</div><div class="btn-row"><button class="btn secondary" id="central-links-close" type="button">关闭</button></div>');
  onIn(m, '#central-links-close', 'click', closeModal);
  try {
    const r = await api('/api/v1/central/remotes/' + encodeURIComponent(id) + '/links');
    const groups = r.groups || [];
    const body = $('#central-links-body', m);
    if (!groups.length) { body.innerHTML = '<div class="empty">这台远程面板还没有节点链接。</div>'; return; }
    // 默认全收起：只列落地名，点哪行展开哪行的链接与二维码（单开手风琴）
    let openGroup = null;
    body.innerHTML = '<p class="muted small">点一行展开看它的链接与二维码；一次只展开一个，再点一次收起。</p>' + groups.map((g, i) =>
      '<div class="central-link-group">' +
      '<div class="central-link-head" data-central-group-toggle="' + i + '" role="button" tabindex="0"><span>' + esc(centralLandingTitle(g)) + '</span><span>' + groupTagsHtml(g) + ' <span class="central-caret">▸</span></span></div>' +
      '<div class="central-link-body hidden" data-central-group-body="' + i + '">' + linksHtml(g.links || [], g.qr || {}) + '</div></div>'
    ).join('');
    $$('[data-central-group-toggle]', body).forEach((h) => {
      const toggle = () => {
        const i = Number(h.dataset.centralGroupToggle);
        const wasOpen = openGroup === i;
        $$('.central-link-body', body).forEach((b) => b.classList.add('hidden'));
        $$('.central-caret', body).forEach((c) => { c.textContent = '▸'; });
        if (wasOpen) { openGroup = null; return; }
        openGroup = i;
        const b = $('[data-central-group-body="' + i + '"]', body);
        if (b) b.classList.remove('hidden');
        const c = h.querySelector('.central-caret');
        if (c) c.textContent = '▾';
      };
      h.addEventListener('click', toggle);
      h.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggle(); } });
    });
  } catch (e) {
    const body = $('#central-links-body', m);
    if (body) body.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>';
  }
}
function centralAddLanding(id) {
  const rm = centralRemotes.find((x) => x.id === id);
  const m = openModal('<h2>给 ' + esc(rm ? rm.name : '') + ' 加落地</h2>' +
    '<p class="muted">提交后主面板会先校验，再用令牌调远程面板加落地；远程面板跑安装脚本要一会儿，请耐心等。字段与本地加落地一致。</p>' +
    '<label>落地 IP 或域名 <button type="button" class="info-btn" data-info="h154" aria-label="查看说明">!</button><span class="hint" hidden>必填，如 203.0.113.1</span></label><input id="central-add-landing" placeholder="203.0.113.1">' +
    '<label>名称 / 备注 <button type="button" class="info-btn" data-info="h155" aria-label="查看说明">!</button><span class="hint" hidden>选填，显示名，如 香港-01；空着显示落地地址</span></label><input id="central-add-name" placeholder="如 香港-01" maxlength="64">' +
    '<label>原始节点链接 <button type="button" class="info-btn" data-info="h156" aria-label="查看说明">!</button><span class="hint" hidden>选填，落地机上生成的节点链接（vless:// 等开头）；填了卡片上直接出中转链接与二维码，不填以后也能在管理里补粘贴</span></label><input id="central-add-orig-link" placeholder="vless://11111111-2222-3333-4444-555555555555@203.0.113.1:443?security=tls&sni=example.com#示例">' +
    '<label>节点名称 <button type="button" class="info-btn" data-info="h157" aria-label="查看说明">!</button><span class="hint" hidden>选填，生成链接时的备注名；空着用原始链接自己的备注名</span></label><input id="central-add-link-name" placeholder="如 香港-01" maxlength="64">' +
    '<label>预设 <button type="button" class="info-btn" data-info="h158" aria-label="查看说明">!</button><span class="hint" hidden>落地机装的节点类型</span></label><select id="central-add-preset"><option value="1">预设 1：landing-node（Xray 核心）</option><option value="2">预设 2：landing-node（sing-box 核心）</option><option value="3">预设 3：自定义端口</option></select>' +
    '<div id="central-add-sb-wrap" class="hidden"><label>sing-box 模式</label><select id="central-add-sb-mode"><option value="1">TLS（443）</option><option value="2">明文（8080）</option></select></div>' +
    '<div id="central-add-custom-wrap" class="hidden"><label>自定义端口 <button type="button" class="info-btn" data-info="h159" aria-label="查看说明">!</button><span class="hint" hidden>必填，逗号分隔，如 443,8388；可写 监听:落地，如 10443:443</span></label><input id="central-add-custom" placeholder="443,8388"></div>' +
    '<label>模式 <button type="button" class="info-btn" data-info="h160" aria-label="查看说明">!</button><span class="hint" hidden>任意门：节点域名永远指落地，中转只做端口转发</span></label><select id="central-add-mode"><option value="standard" selected>标准模式</option><option value="door">任意门模式</option></select>' +
    '<div id="central-add-relay-wrap" class="hidden"><label>中转地址 <button type="button" class="info-btn" data-info="h161" aria-label="查看说明">!</button><span class="hint" hidden>任意门链接用这个地址生成</span></label><input id="central-add-relay-addr" placeholder="留空 = 自动用中转机公网 IP"></div>' +
    '<label>证书域名 <button type="button" class="info-btn" data-info="h162" aria-label="查看说明">!</button><span class="hint" hidden>用于签证书，如 example.com</span></label><input id="central-add-cert" placeholder="example.com">' +
    '<label>证书签发方式 <button type="button" class="info-btn" data-info="h163" aria-label="查看说明">!</button><span class="hint" hidden>决定证书怎么签、怎么续签；要和落地机装节点时选的方式一致</span></label><select id="central-add-cert-mode"><option value="http01" selected>默认走 80（HTTP-01）</option><option value="dns01">DNS 验证 Cloudflare（DNS-01）</option></select>' +
    '<p class="small">默认走 80：落地机装节点时用 80 端口验证域名签证书，最常用、不用多配；代价是 80 必须直通落地，改了监听端口或域名指着中转时，续签要手动把域名改回指向落地。DNS 验证：落地机用 Cloudflare 令牌在 DNS 里加验证记录签证书，续签全自动，域名指哪都行、不用 80；前提是装节点时选了 DNS 验证并配好令牌，没配令牌的落地别选这个。</p>' +
    '<label>节点时长</label><select id="central-add-duration"><option value="0">永久（默认）</option><option value="30">30 天</option><option value="90">90 天</option><option value="180">180 天</option><option value="365">365 天</option><option value="custom">自定义天数</option></select>' +
    '<div id="central-add-duration-wrap" class="hidden"><label>自定义天数</label><input id="central-add-duration-custom" type="number" min="1" max="3650" placeholder="如 60"></div>' +
    '<label>流量上限（GB）<button type="button" class="info-btn" data-info="h164" aria-label="查看说明">!</button><span class="hint" hidden>0 = 不限</span></label><input id="central-add-traffic" type="number" min="0" step="1" placeholder="0">' +
    '<label>流量上限算法</label><select id="central-add-traffic-mode"><option value="total">总量（整个生命周期）</option><option value="monthly">按月（每月重置）</option></select>' +
    '<label>流量倍率 <button type="button" class="info-btn" data-info="h165" aria-label="查看说明">!</button><span class="hint" hidden>实际流量 × 倍率计入订阅用量，默认 1；贵的线路调高</span></label><input id="central-add-traffic-multiplier" type="number" min="0.1" max="100" step="0.1" placeholder="1">' +
    '<label>限速（Mbps）<button type="button" class="info-btn" data-info="h166" aria-label="查看说明">!</button><span class="hint" hidden>0 = 不限速</span></label><input id="central-add-speed" type="number" min="0" step="1" placeholder="0">' +
    '<div class="checkbox-row"><input type="checkbox" id="central-add-want-udp"><label for="central-add-want-udp" style="margin:0;font-weight:400">同时转发 UDP（HY2 / TUIC 需要）</label></div>' +
    '<div class="error-box hidden" id="central-add-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="central-add-ok" type="button">提交并添加落地</button><button class="btn secondary" id="central-add-cancel" type="button">取消</button></div>');
  onIn(m, '#central-add-cancel', 'click', closeModal);
  onIn(m, '#central-add-preset', 'change', () => {
    const v = $('#central-add-preset', m).value;
    const sb = $('#central-add-sb-wrap', m);
    const cw = $('#central-add-custom-wrap', m);
    if (sb) sb.classList.toggle('hidden', v !== '2');
    if (cw) cw.classList.toggle('hidden', v !== '3');
  });
  onIn(m, '#central-add-mode', 'change', () => {
    const w = $('#central-add-relay-wrap', m);
    if (w) w.classList.toggle('hidden', $('#central-add-mode', m).value !== 'door');
  });
  onIn(m, '#central-add-duration', 'change', () => {
    const w = $('#central-add-duration-wrap', m);
    if (w) w.classList.toggle('hidden', $('#central-add-duration', m).value !== 'custom');
  });
  onIn(m, '#central-add-ok', 'click', async () => {
    const payload = buildCentralAddPayload(m);
    if (!payload) return;
    // v1.4.31（P0-2）：发请求前不关弹窗，成功才关、失败把错误留在弹窗内
    // error-box、表单保留；提交中禁用按钮防重复提交。
    const btn = $('#central-add-ok', m);
    const showErr = (msg) => { const eb = $('#central-add-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
    const setBusy = (on) => { if (btn) { btn.disabled = on; btn.textContent = on ? '正在远程加落地，请稍等…' : '提交并添加落地'; } };
    setBusy(true);
    try {
      const d = await centralSubmitAdd(id, payload, null);
      if (d.ok === false) {
        setBusy(false);
        if (d.need_choice) {
          await showShareChoice(d, payload, async (choice) => {
            try {
              const d2 = await centralSubmitAdd(id, payload, choice);
              if (d2.ok === false) { toast(centralOpError(d2), 'err'); return; }
              toast('远程加落地成功', 'ok');
              showCentralAddResult(d2);
            } catch (err) { toast('远程加落地失败：' + err.message, 'err'); }
          });
          return;
        }
        showErr(centralOpError(d)); return;
      }
      closeModal();
      toast('远程加落地成功', 'ok');
      showCentralAddResult(d);
    } catch (err) { setBusy(false); showErr('远程加落地失败：' + err.message); }
  });
}
// 集中管理加落地：字段与本地 buildAddPayload 一致（名称/原始链接/节点名称/
// 模式+中转地址/sing-box 模式/自定义端口/签发方式/时长/流量/限速/UDP）。
function buildCentralAddPayload(m) {
  const landing = $('#central-add-landing', m).value.trim();
  const certDomain = $('#central-add-cert', m).value.trim();
  if (!landing) { toast('请填写落地 IP 或域名', 'err'); return null; }
  if (!/^[A-Za-z0-9.-]+$/.test(landing)) { toast('落地 IP 或域名格式不正确', 'err'); return null; }
  if (certDomain && !/^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/.test(certDomain)) { toast('证书域名格式不正确，如 example.com', 'err'); return null; }
  const preset = $('#central-add-preset', m).value;
  let customPorts = '';
  if (preset === '3') {
    customPorts = $('#central-add-custom', m).value.trim();
    if (!customPorts) { toast('自定义端口必填，如 443,8388', 'err'); return null; }
    if (!/^[\d,: ]+$/.test(customPorts)) { toast('自定义端口格式不正确，只能是数字、逗号和冒号', 'err'); return null; }
  }
  let duration = Number($('#central-add-duration', m).value) || 0;
  if ($('#central-add-duration', m).value === 'custom') {
    duration = Number($('#central-add-duration-custom', m).value) || 0;
    if (duration < 1 || duration > 3650) { toast('自定义天数请填 1–3650', 'err'); return null; }
  }
  const trafficGb = Number($('#central-add-traffic', m).value) || 0;
  if (trafficGb < 0) { toast('流量上限不能为负', 'err'); return null; }
  const speed = Number($('#central-add-speed', m).value) || 0;
  if (speed < 0) { toast('限速不能为负', 'err'); return null; }
  const mult = parseTrafficMultiplier($('#central-add-traffic-multiplier', m));
  if (mult == null) return null;
  const mode = $('#central-add-mode', m).value;
  const relayAddr = (mode === 'door' && $('#central-add-relay-addr', m)) ? $('#central-add-relay-addr', m).value.trim() : '';
  const name = $('#central-add-name', m).value.trim();
  if (name && name.length > 64) { toast('名称不能超过 64 字', 'err'); return null; }
  const origLink = $('#central-add-orig-link', m).value.trim();
  if (origLink && !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(origLink)) { toast('原始节点链接格式不正确，需以 vless://、trojan://、ss://、vmess://、hysteria2://、anytls:// 或 tuic:// 开头', 'err'); return null; }
  const linkName = $('#central-add-link-name', m).value.trim();
  if (linkName && linkName.length > 64) { toast('节点名称不能超过 64 字', 'err'); return null; }
  return {
    landing, preset, mode,
    name: name || undefined,
    orig_link: origLink || undefined,
    link_name: linkName || undefined,
    relay_addr: relayAddr || undefined,
    sb_mode: preset === '2' ? $('#central-add-sb-mode', m).value : undefined,
    custom_ports: customPorts || undefined,
    want_udp: $('#central-add-want-udp', m).checked,
    cert_domain: certDomain || undefined,
    cert_mode: $('#central-add-cert-mode', m).value,
    duration_days: duration,
    traffic_limit_bytes: Math.round(trafficGb * 1073741824),
    traffic_limit_mode: trafficGb > 0 ? $('#central-add-traffic-mode', m).value : undefined,
    traffic_multiplier: mult,
    speed_limit_mbps: speed,
  };
}
async function centralSubmitAdd(id, payload, shareChoice) {
  const body = Object.assign({}, payload);
  if (shareChoice) { body.share_mode = shareChoice.mode; if (shareChoice.overrides) body.listen_overrides = shareChoice.overrides; }
  return apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(id) + '/landings', body);
}
function showCentralAddResult(d) {
  openModal('<h2>✅ 远程落地添加成功</h2>' +
    (d.door_note ? '<div class="warn-box">' + esc(d.door_note) + '</div>' : '') +
    (d.manual ? '<div class="warn-box">' + esc(d.manual) + '</div>' : '') +
    ((d.qr && Object.keys(d.qr).length) ? '' : '<p class="muted">二维码生成失败，仅显示链接。</p>') +
    linksHtml(d.links, d.qr) +
    '<div class="btn-row"><button class="btn" id="central-add-done" type="button">完成</button></div>');
  on('#central-add-done', 'click', () => { closeModal(); loadCentral(); });
}
/* ---------- 远程给落地加节点：两步向导（与本地 addNodeWizard 同款） ---------- */
async function centralAddNodeWizard(remoteId, index, label) {
  const m = openModal('<h2>给远程落地加节点（第 1 步，共 2 步）</h2>' +
    '<p>面板在中转机上，够不着落地机，所以分两步走：先填新子域名，拿到落地机命令；到落地机跑完命令，再把新链接粘贴回来登记。</p>' +
    '<p class="small">远程落地：' + esc(label || index) + '</p>' +
    '<label>新子域名 <button type="button" class="info-btn" data-info="h167" aria-label="查看说明">!</button><span class="hint" hidden>如 node2.example.com</span></label><input id="central-wizard-sub" placeholder="node2.example.com">' +
    '<div class="btn-row"><button class="btn" id="central-wz-next" type="button">生成落地机命令</button><button class="btn secondary" id="central-wz-cancel" type="button">取消</button></div>');
  onIn(m, '#central-wz-cancel', 'click', closeModal);
  onIn(m, '#central-wz-next', 'click', async () => {
    const sub = $('#central-wizard-sub', m).value.trim();
    if (!sub || !/^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/.test(sub)) { toast('请填写正确的子域名，如 node2.example.com', 'err'); return; }
    try {
      const r = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/landings/' + index + '/add-node', { subdomain: sub });
      if (r.ok === false) { toast(centralOpError(r), 'err'); return; }
      const cmd = (r.wizard && r.wizard.landing_cmd) || r.landing_cmd || '';
      const m2 = openModal('<h2>给远程落地加节点（第 2 步，共 2 步）</h2>' +
        '<p>到落地机上执行下面这条命令，跑完会生成新节点链接：</p>' +
        (cmd ? '<pre class="cmd">' + esc(cmd) + '</pre><div class="btn-row"><button class="btn secondary sm" type="button" data-copy="' + esc(cmd) + '">复制命令</button></div>' : '<p class="muted">后端未返回命令，请联系管理员确认命令模板。</p>') +
        '<label>粘贴新节点链接 <button type="button" class="info-btn" data-info="h168" aria-label="查看说明">!</button><span class="hint" hidden>落地机跑完命令后生成的那条链接</span></label><input id="central-wz-link" placeholder="vless://…@' + esc(sub) + ':443?…">' +
        '<div class="btn-row"><button class="btn" id="central-wz-done" type="button">登记并生成 twin</button><button class="btn secondary" id="central-wz-back" type="button">上一步</button></div>');
      onIn(m2, '#central-wz-back', 'click', () => centralAddNodeWizard(remoteId, index, label));
      onIn(m2, '#central-wz-done', 'click', async () => {
        const link = $('#central-wz-link', m2).value.trim();
        if (!link || !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(link)) { toast('请粘贴正确的节点链接（vless:// 等开头）', 'err'); return; }
        try {
          const r2 = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/landings/' + index + '/add-node', { subdomain: sub, new_link: link });
          if (r2.ok === false) { toast(centralOpError(r2), 'err'); return; }
          closeModal();
          openModal('<h2>✅ 子节点已登记</h2>' + linksHtml(r2.links, r2.qr) +
            '<div class="btn-row"><button class="btn" id="central-wz-close" type="button">完成</button></div>');
          on('#central-wz-close', 'click', () => { closeModal(); if (centralDetailId === remoteId) loadCentralLandings(remoteId); });
        } catch (e) { toast('登记失败：' + e.message, 'err'); }
      });
    } catch (e) { toast('生成命令失败：' + e.message, 'err'); }
  });
}
async function centralDeleteLanding(id, index) {
  const ok = await confirmModal('删除远程落地', '<p>确定删除这台远程面板上的落地 <b>#' + index + '</b> 吗？删除是软删除：先进入远程面板的回收站保留 7 天。</p>', '删除（进回收站）', true);
  if (!ok) return;
  try {
    const d = await apiRaw('/api/v1/central/remotes/' + encodeURIComponent(id) + '/landings/' + index, { method: 'DELETE' });
    if (d.ok === false) { toast(centralOpError(d), 'err'); return; }
    toast('远程落地已删除（进回收站）', 'ok');
    loadCentral();
    if (centralDetailId === id) loadCentralLandings(id);
  } catch (err) { toast('删除失败：' + err.message, 'err'); }
}
// ---------- 远程编辑落地：表单与本地 editLanding 同款，提交走代理接口 ----------
// 预填值来自集中管理状态里的远程落地摘要（1.2.8 起含全部字段）；保存后重写
// 远程转发配置并重启远程 realm，正在用的节点会瞬断几秒。
function centralEditLanding(remoteId, index, l) {
  if (!l) { toast('找不到这个落地，请刷新页面再试', 'err'); return; }
  const t = l.traffic || {};
  const customPorts = l.custom_ports || '';
  const sbMode = l.sb_mode || '';
  const relayAddr = centralDetailRelayAddr || '';
  const m = openModal('<h2>编辑远程落地：' + esc(centralLandingTitle(l)) + '</h2>' +
    '<p class="muted">改地址、端口、模式后会重写远程转发配置并重启远程 realm，正在用的节点会瞬断几秒；到期与流量状态会跟着新地址走，不会丢。</p>' +
    '<label>落地 IP 或域名</label><input id="central-edit-landing" value="' + esc(l.landing) + '">' +
    '<label>名称 / 备注 <button type="button" class="info-btn" data-info="h169" aria-label="查看说明">!</button><span class="hint" hidden>显示名，空着显示落地地址；改名只改显示，不动转发配置</span></label><input id="central-edit-name" value="' + esc(l.name && l.name !== l.landing ? l.name : '') + '" placeholder="' + esc(l.landing) + '" maxlength="64">' +
    '<label>预设</label><select id="central-edit-preset">' +
    '<option value="1"' + (l.preset === '1' ? ' selected' : '') + '>预设 1：landing-node（Xray 核心）</option>' +
    '<option value="2"' + (l.preset === '2' ? ' selected' : '') + '>预设 2：landing-node（sing-box 核心）</option>' +
    '<option value="3"' + (l.preset === '3' ? ' selected' : '') + '>预设 3：自定义端口</option></select>' +
    '<label>模式</label><select id="central-edit-mode">' +
    '<option value="standard"' + (l.mode !== 'door' ? ' selected' : '') + '>标准模式</option>' +
    '<option value="door"' + (l.mode === 'door' ? ' selected' : '') + '>任意门模式</option></select>' +
    '<div id="central-edit-relay-addr-wrap"' + (l.mode === 'door' ? '' : ' class="hidden"') + '><label>中转地址 <button type="button" class="info-btn" data-info="h170" aria-label="查看说明">!</button><span class="hint" hidden>任意门链接用这个地址生成，空着用当前设置</span></label>' +
    '<input id="central-edit-relay-addr" value="' + esc(relayAddr) + '" placeholder="留空 = 自动用中转机公网 IP"></div>' +
    '<div id="central-edit-sb-mode-wrap"' + (l.preset === '2' ? '' : ' class="hidden"') + '><label>sing-box 模式</label><select id="central-edit-sb-mode">' +
    '<option value="1"' + (sbMode !== '2' ? ' selected' : '') + '>TLS（443）</option>' +
    '<option value="2"' + (sbMode === '2' ? ' selected' : '') + '>明文（8080）</option></select></div>' +
    '<div id="central-edit-custom-ports-wrap"' + (l.preset === '3' ? '' : ' class="hidden"') + '><label>自定义端口 <button type="button" class="info-btn" data-info="h171" aria-label="查看说明">!</button><span class="hint" hidden>逗号分隔，如 443,8388；可写 监听:落地，如 10443:443</span></label>' +
    '<input id="central-edit-custom-ports" value="' + esc(customPorts) + '" placeholder="443,8388"></div>' +
    '<label>证书域名</label><input id="central-edit-cert-domain" value="' + esc(l.cert_domain || '') + '" placeholder="example.com">' +
    '<label>证书签发方式 <button type="button" class="info-btn" data-info="h172" aria-label="查看说明">!</button><span class="hint" hidden>决定续签方式怎么判；DNS 验证的落地续签不走 80，判自动</span></label><select id="central-edit-cert-mode">' +
    '<option value=""' + (!l.cert_mode ? ' selected' : '') + '>未设置（按旧逻辑判断）</option>' +
    '<option value="http01"' + (l.cert_mode === 'http01' ? ' selected' : '') + '>默认走 80（HTTP-01）</option>' +
    '<option value="dns01"' + (l.cert_mode === 'dns01' ? ' selected' : '') + '>DNS 验证 Cloudflare（DNS-01）</option></select>' +
    '<p class="small">默认走 80：落地机用 80 端口验证域名签证书，80 改了监听端口时续签要手动。DNS 验证：落地机用 Cloudflare 令牌在 DNS 里加验证记录签证书，续签全自动，不用 80；前提是装节点时选了 DNS 验证并配好令牌，没配令牌的落地别选这个。</p>' +
    '<label>节点时长</label><select id="central-edit-duration">' +
    '<option value="-1" selected>保持不变</option><option value="0">改为永久</option><option value="30">从现在起 30 天</option>' +
    '<option value="90">从现在起 90 天</option><option value="180">从现在起 180 天</option>' +
    '<option value="365">从现在起 365 天</option>' +
    '<option value="custom">自定义天数</option></select>' +
    '<div id="central-edit-duration-custom-wrap" class="hidden"><label>自定义天数</label><input id="central-edit-duration-custom" type="number" min="1" max="3650" placeholder="如 60"></div>' +
    '<label>流量上限（GB，0 = 不限）</label><input id="central-edit-traffic" type="number" min="0" step="1" value="' + Math.round((t.limit_bytes || 0) / 1073741824) + '">' +
    '<label>流量上限算法</label><select id="central-edit-traffic-mode"><option value="total"' + (t.limit_mode !== 'monthly' ? ' selected' : '') + '>总量（整个生命周期）</option><option value="monthly"' + (t.limit_mode === 'monthly' ? ' selected' : '') + '>按月（每月重置）</option></select>' +
    '<label>流量倍率 <button type="button" class="info-btn" data-info="h173" aria-label="查看说明">!</button><span class="hint" hidden>实际流量 × 倍率计入订阅用量，默认 1；贵的线路调高</span></label><input id="central-edit-traffic-multiplier" type="number" min="0.1" max="100" step="0.1" value="' + (l.traffic_multiplier || 1) + '">' +
    '<label>限速（Mbps，0 = 不限速）</label><input id="central-edit-speed" type="number" min="0" step="1" value="' + (l.speed_limit_mbps || 0) + '">' +
    '<label class="checkbox-row"><input type="checkbox" id="central-edit-want-udp"' + (l.want_udp ? ' checked' : '') + '><span style="font-weight:400">同时转发 UDP（HY2 / TUIC 需要）</span></label>' +
    '<label>原始节点链接 <button type="button" class="info-btn" data-info="h174" aria-label="查看说明">!</button><span class="hint" hidden>选填；有它卡片上才出中转链接，改地址/端口后链接自动跟着重算</span></label><input id="central-edit-orig-link" value="' + esc(l.orig_link || '') + '" placeholder="vless://…">' +
    '<label>节点名称 <button type="button" class="info-btn" data-info="h175" aria-label="查看说明">!</button><span class="hint" hidden>选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”</span></label><input id="central-edit-link-name" value="' + esc(l.orig_link_name || '') + '" placeholder="如 香港-01" maxlength="64">' +
    '<div class="btn-row"><button class="btn" id="central-edit-ok" type="button">保存（重启远程 realm 生效）</button><button class="btn secondary" id="central-edit-cancel" type="button">取消</button></div>');
  onIn(m, '#central-edit-cancel', 'click', closeModal);
  const syncEdit = () => {
    const pv = $('#central-edit-preset', m).value;
    const sbw = $('#central-edit-sb-mode-wrap', m); if (sbw) sbw.classList.toggle('hidden', pv !== '2');
    const cpw = $('#central-edit-custom-ports-wrap', m); if (cpw) cpw.classList.toggle('hidden', pv !== '3');
    const raw = $('#central-edit-relay-addr-wrap', m); if (raw) raw.classList.toggle('hidden', $('#central-edit-mode', m).value !== 'door');
  };
  onIn(m, '#central-edit-preset', 'change', syncEdit);
  onIn(m, '#central-edit-mode', 'change', syncEdit);
  onIn(m, '#central-edit-duration', 'change', () => {
    const w = $('#central-edit-duration-custom-wrap', m);
    if (w) w.classList.toggle('hidden', $('#central-edit-duration', m).value !== 'custom');
  });
  onIn(m, '#central-edit-ok', 'click', async () => {
    const payload = buildCentralEditPayload(m);
    if (!payload) return;
    const ok = await confirmModal('保存编辑', '<p>保存后会重写远程转发配置并<b>重启远程 realm，正在用的节点会瞬断几秒</b>。确定保存吗？</p>', '保存并重启远程 realm');
    if (!ok) return;
    const btn = $('#central-edit-ok', m); if (btn) { btn.disabled = true; btn.textContent = '保存中…'; }
    try {
      const d = await centralSubmitEdit(remoteId, index, payload, null);
      if (d.ok === false) {
        if (btn) { btn.disabled = false; btn.textContent = '保存（重启远程 realm 生效）'; }
        if (d.need_choice) {
          await showShareChoice(d, payload, async (choice) => {
            try {
              const d2 = await centralSubmitEdit(remoteId, index, payload, choice);
              if (d2.ok === false) { toast(centralOpError(d2), 'err'); return; }
              closeModal();
              toast('远程落地已更新，realm 已重启', 'ok');
              if (centralDetailId === remoteId) loadCentralLandings(remoteId);
            } catch (err) { toast('保存失败：' + err.message, 'err'); }
          });
          return;
        }
        toast(centralOpError(d), 'err'); return;
      }
      closeModal();
      toast('远程落地已更新，realm 已重启', 'ok');
      if (centralDetailId === remoteId) loadCentralLandings(remoteId);
    } catch (e) {
      if (btn) { btn.disabled = false; btn.textContent = '保存（重启远程 realm 生效）'; }
      toast('保存失败：' + e.message, 'err');
    }
  });
}
async function centralSubmitEdit(id, index, payload, shareChoice) {
  const body = Object.assign({}, payload);
  if (shareChoice) { body.share_mode = shareChoice.mode; if (shareChoice.overrides) body.listen_overrides = shareChoice.overrides; }
  return apiRaw('/api/v1/central/remotes/' + encodeURIComponent(id) + '/landings/' + index, { method: 'PUT', body: JSON.stringify(body) });
}
// 远程编辑表单取值：与本地 buildEditPayload 同一套校验。
function buildCentralEditPayload(m) {
  const landing = $('#central-edit-landing', m).value.trim();
  const certDomain = $('#central-edit-cert-domain', m).value.trim();
  if (!landing) { toast('请填写落地 IP 或域名', 'err'); return null; }
  if (!/^[A-Za-z0-9.-]+$/.test(landing)) { toast('落地 IP 或域名格式不正确', 'err'); return null; }
  if (certDomain && !/^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/.test(certDomain)) { toast('证书域名格式不正确，如 example.com', 'err'); return null; }
  const preset = $('#central-edit-preset', m).value;
  let customPorts = '';
  if (preset === '3') {
    customPorts = $('#central-edit-custom-ports', m).value.trim();
    if (!customPorts) { toast('自定义端口必填，如 443,8388', 'err'); return null; }
    if (!/^[\d,: ]+$/.test(customPorts)) { toast('自定义端口格式不正确，只能是数字、逗号和冒号', 'err'); return null; }
  }
  let duration = Number($('#central-edit-duration', m).value);
  if ($('#central-edit-duration', m).value === 'custom') {
    duration = Number($('#central-edit-duration-custom', m).value) || 0;
    if (duration < 1 || duration > 3650) { toast('自定义天数请填 1–3650', 'err'); return null; }
  }
  const trafficGb = Number($('#central-edit-traffic', m).value) || 0;
  if (trafficGb < 0) { toast('流量上限不能为负', 'err'); return null; }
  const speed = Number($('#central-edit-speed', m).value) || 0;
  if (speed < 0) { toast('限速不能为负', 'err'); return null; }
  const mult = parseTrafficMultiplier($('#central-edit-traffic-multiplier', m));
  if (mult == null) return null;
  const mode = $('#central-edit-mode', m).value;
  const relayAddr = (mode === 'door' && $('#central-edit-relay-addr', m)) ? $('#central-edit-relay-addr', m).value.trim() : '';
  const name = $('#central-edit-name', m).value.trim();
  if (name && name.length > 64) { toast('名称不能超过 64 字', 'err'); return null; }
  const origLink = $('#central-edit-orig-link', m).value.trim();
  if (origLink && !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(origLink)) { toast('原始节点链接格式不正确，需以 vless://、trojan://、ss://、vmess://、hysteria2://、anytls:// 或 tuic:// 开头', 'err'); return null; }
  const linkName = $('#central-edit-link-name', m).value.trim();
  if (linkName && linkName.length > 64) { toast('节点名称不能超过 64 字', 'err'); return null; }
  return {
    landing, preset, mode,
    name: name || undefined,
    orig_link: origLink || undefined,
    link_name: linkName || undefined,
    relay_addr: relayAddr || undefined,
    sb_mode: preset === '2' ? $('#central-edit-sb-mode', m).value : undefined,
    custom_ports: customPorts || undefined,
    want_udp: $('#central-edit-want-udp', m).checked,
    cert_domain: certDomain || undefined,
    cert_mode: $('#central-edit-cert-mode', m).value || undefined,
    duration_days: duration,
    traffic_limit_bytes: Math.round(trafficGb * 1073741824),
    traffic_limit_mode: trafficGb > 0 ? $('#central-edit-traffic-mode', m).value : undefined,
    traffic_multiplier: mult,
    speed_limit_mbps: speed,
  };
}
async function centralRenewLanding(remoteId, index) {
  const m = openModal('<h2>远程续期</h2><p>续期只延长时限；如果是因为流量用完被停用，请另外「续量」。</p>' +
    '<label>快捷天数</label><select id="central-renew-days"><option value="30">30 天</option><option value="90" selected>90 天</option><option value="180">180 天</option><option value="365">365 天</option></select>' +
    '<label>自定义天数 <button type="button" class="info-btn" data-info="h176" aria-label="查看说明">!</button><span class="hint" hidden>填了就用自定义（1–3650 天），不填用上面的快捷天数</span></label><input id="central-renew-days-custom" type="number" min="1" max="3650" placeholder="如 45">' +
    '<div class="error-box hidden" id="central-renew-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="central-renew-ok" type="button">确认续期</button><button class="btn secondary" id="central-renew-cancel" type="button">取消</button></div>');
  const showCentralRenewErr = (msg) => { const eb = $('#central-renew-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#central-renew-cancel', 'click', closeModal);
  onIn(m, '#central-renew-ok', 'click', async () => {
    const custom = $('#central-renew-days-custom', m).value.trim();
    let days;
    if (custom !== '') {
      days = Number(custom);
      if (!days || days < 1 || days > 3650) { showCentralRenewErr('自定义天数请填 1–3650'); return; }
    } else days = Number($('#central-renew-days', m).value);
    try {
      const d = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/landings/' + index + '/renew', { days });
      if (d.ok === false) { showCentralRenewErr(centralOpError(d)); return; }
      closeModal();
      toast('远程续期成功，已延长 ' + days + ' 天', 'ok');
      if (centralDetailId === remoteId) loadCentralLandings(remoteId);
    } catch (e) { showCentralRenewErr('续期失败：' + e.message); }
  });
}
async function centralTrafficSettings(remoteId, index, l) {
  const t = (l && l.traffic) || {};
  const m = openModal('<h2>远程流量限制</h2>' +
    '<label>流量上限（GB，0 = 不限）</label><input id="central-ts-gb" type="number" min="0" step="1" value="' + Math.round((t.limit_bytes || 0) / 1073741824) + '">' +
    '<label>算法</label><select id="central-ts-mode"><option value="total"' + (t.limit_mode !== 'monthly' ? ' selected' : '') + '>总量</option><option value="monthly"' + (t.limit_mode === 'monthly' ? ' selected' : '') + '>按月</option></select>' +
    '<label>限速（Mbps，0 = 不限速）</label><input id="central-ts-speed" type="number" min="0" step="1" value="' + (l ? (l.speed_limit_mbps || 0) : 0) + '">' +
    '<div class="error-box hidden" id="central-ts-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="central-ts-ok" type="button">保存</button><button class="btn secondary" id="central-ts-cancel" type="button">取消</button></div>');
  const showCentralTsErr = (msg) => { const eb = $('#central-ts-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#central-ts-cancel', 'click', closeModal);
  onIn(m, '#central-ts-ok', 'click', async () => {
    const gb = Number($('#central-ts-gb', m).value) || 0;
    if (gb < 0) { showCentralTsErr('流量上限不能为负'); return; }
    try {
      const d = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/landings/' + index + '/traffic', {
        limit_bytes: Math.round(gb * 1073741824),
        limit_mode: gb > 0 ? $('#central-ts-mode', m).value : 'total',
        speed_limit_mbps: Number($('#central-ts-speed', m).value) || 0,
      });
      if (d.ok === false) { showCentralTsErr(centralOpError(d)); return; }
      closeModal();
      toast('远程流量限制已保存', 'ok');
      if (centralDetailId === remoteId) loadCentralLandings(remoteId);
    } catch (e) { showCentralTsErr('保存失败：' + e.message); }
  });
}
async function centralAddTraffic(remoteId, index) {
  const m = openModal('<h2>远程续量</h2><p>给流量上限增加额度。续完仍有余额且之前因流量停用的，会自动恢复转发。</p>' +
    '<label>增加多少 GB</label><input id="central-addtraffic-gb" type="number" min="1" step="1" value="50">' +
    '<div class="error-box hidden" id="central-at-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="central-at-ok" type="button">确认续量</button><button class="btn secondary" id="central-at-cancel" type="button">取消</button></div>');
  const showCentralAtErr = (msg) => { const eb = $('#central-at-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#central-at-cancel', 'click', closeModal);
  onIn(m, '#central-at-ok', 'click', async () => {
    const gb = Number($('#central-addtraffic-gb', m).value);
    if (!gb || gb < 1) { showCentralAtErr('请填大于 0 的 GB 数'); return; }
    try {
      const d = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/landings/' + index + '/add-traffic', { bytes: Math.round(gb * 1073741824) });
      if (d.ok === false) { showCentralAtErr(centralOpError(d)); return; }
      closeModal();
      toast('远程续量成功，已增加 ' + gb + ' GB', 'ok');
      if (centralDetailId === remoteId) loadCentralLandings(remoteId);
    } catch (e) { showCentralAtErr('续量失败：' + e.message); }
  });
}
async function centralDeleteSubnode(remoteId, index, domain) {
  const ok = await confirmModal('删除远程子节点', '<p>确定删除子节点 <b>' + esc(domain) + '</b> 吗？</p><p>只删远程面板里的登记，不影响该落地的转发和其他节点。落地机上的对应节点请另外到落地机上删除。</p>', '删除该节点', true);
  if (!ok) return;
  try {
    const d = await apiRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/landings/' + index + '/subnodes/' + encodeURIComponent(domain), { method: 'DELETE' });
    if (d.ok === false) { toast(centralOpError(d), 'err'); return; }
    toast('远程子节点已删除', 'ok');
    if (centralDetailId === remoteId) loadCentralLandings(remoteId);
  } catch (e) { toast('删除失败：' + e.message, 'err'); }
}
async function centralPasteOrigLink(remoteId, index, l) {
  const m = openModal('<h2>给远程落地补粘贴原始链接' + (l ? '：' + esc(centralLandingTitle(l)) : '') + '</h2>' +
    '<p class="muted">把落地机上生成的节点链接粘贴进来，远程面板会算出中转 + 直连链接，卡片上直接显示，历史记录里也会记一笔。原始链接只存在远程面板自己的状态文件里，不会进日志与审计。</p>' +
    '<label>原始节点链接 <button type="button" class="info-btn" data-info="h177" aria-label="查看说明">!</button><span class="hint" hidden>vless:// / trojan:// / ss:// / vmess:// / anytls:// 开头</span></label><input id="central-paste-orig-link" placeholder="vless://…">' +
    '<label>节点名称 <button type="button" class="info-btn" data-info="h178" aria-label="查看说明">!</button><span class="hint" hidden>选填；直连备注“&lt;名称&gt;-直连”、中转备注“&lt;名称&gt;-中转”，空着用原链接备注名</span></label><input id="central-paste-link-name" placeholder="如 香港-01" maxlength="64">' +
    '<div class="error-box hidden" id="central-paste-err" hidden></div>' +
    '<div class="btn-row"><button class="btn" id="central-paste-ok" type="button">生成中转链接</button><button class="btn secondary" id="central-paste-cancel" type="button">取消</button></div>');
  const showCentralPasteErr = (msg) => { const eb = $('#central-paste-err', m); if (eb) { eb.textContent = msg; eb.classList.remove('hidden'); eb.hidden = false; } toast(msg, 'err'); };
  onIn(m, '#central-paste-cancel', 'click', closeModal);
  onIn(m, '#central-paste-ok', 'click', async () => {
    const origLink = $('#central-paste-orig-link', m).value.trim();
    const linkName = $('#central-paste-link-name', m).value.trim();
    if (!origLink || !/^(vless|trojan|ss|vmess|hysteria2|hy2|tuic|anytls):\/\//.test(origLink)) { showCentralPasteErr('请粘贴正确的节点链接（vless:// 等开头）'); return; }
    if (linkName && linkName.length > 64) { showCentralPasteErr('节点名称不能超过 64 字'); return; }
    try {
      const r = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/landings/' + index + '/orig-link', { orig_link: origLink, link_name: linkName || undefined });
      if (r.ok === false) { showCentralPasteErr(centralOpError(r)); return; }
      openModal('<h2>✅ 中转链接已生成</h2>' + linksHtml(r.links, r.qr) +
        '<div class="btn-row"><button class="btn" id="central-paste-done" type="button">完成</button></div>');
      on('#central-paste-done', 'click', () => { closeModal(); if (centralDetailId === remoteId) loadCentralLandings(remoteId); });
    } catch (e) { showCentralPasteErr('生成失败：' + e.message); }
  });
}
// 远程证书：弹窗列出该远程面板全部落地的证书剩余天数与续签方式；
// 手动续签仍按本地证书页的六步引导走（点“打开远程面板”跳过去按引导操作）。
async function centralCerts(remoteId) {
  const rm = centralRemotes.find((x) => x.id === remoteId);
  const m = openModal('<h2>' + esc(rm ? rm.name : '') + ' 的证书</h2><div id="central-certs-body">加载中…</div><div class="btn-row"><button class="btn secondary" id="central-certs-close" type="button">关闭</button></div>');
  onIn(m, '#central-certs-close', 'click', closeModal);
  try {
    const r = await api('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/certs');
    const certs = r.certs || [];
    const body = $('#central-certs-body', m);
    if (!certs.length) { body.innerHTML = '<div class="empty">这台远程面板还没有落地证书信息。</div>'; return; }
    body.innerHTML = certs.map((c) => '<div class="kv"><span>' + esc(c.domain || c.landing || '') + '</span><b>' + (c.days_left == null ? '无证书' : esc(c.days_left) + ' 天') + (c.renew_mode ? '（' + esc(c.renew_mode) + '）' : '') + '</b></div>').join('') +
      '<p class="muted small">需要手动续签的落地：点“打开远程面板”跳过去，按证书页的六步引导操作；面板不申请、不续签证书，只探测显示。</p>';
  } catch (e) {
    const body = $('#central-certs-body', m);
    if (body) body.innerHTML = '<div class="error-box">加载失败：' + esc(e.message) + '</div>';
  }
}
// 远程体检：跑远程面板的 check.sh，结果与本地体检同款展示；一键修复同样走代理。
async function centralCheck(remoteId) {
  const rm = centralRemotes.find((x) => x.id === remoteId);
  const m = openModal('<h2>' + esc(rm ? rm.name : '') + ' 的体检结果</h2><div id="central-check-body">体检中，请稍候…</div><div class="btn-row"><button class="btn secondary" id="central-check-close" type="button">关闭</button></div>');
  onIn(m, '#central-check-close', 'click', closeModal);
  try {
    const c = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/check', {});
    if (c.ok === false) { const b = $('#central-check-body', m); if (b) b.innerHTML = '<div class="error-box">' + esc(centralOpError(c)) + '</div>'; return; }
    let h = '';
    (c.sections || []).forEach((sec) => {
      h += '<h3 style="margin-top:12px">' + esc(sec.name) + ' <span class="badge ' + (sec.status === 'pass' ? 'green' : sec.status === 'warn' ? 'yellow' : 'red') + '">' + esc(sec.status) + '</span></h3>';
      (sec.items || []).forEach((it) => {
        h += '<div class="kv"><span>' + (it.level === 'pass' ? '✅' : it.level === 'warn' ? '⚠️' : '❌') + ' ' + esc(it.message) + '</span></div>';
      });
    });
    const issues = c.issues || [];
    if (issues.length) {
      h += '<h3 style="margin-top:12px">发现的问题（一键修复）</h3>';
      issues.forEach((is, i) => {
        // v1.3.46：同款逻辑——只有可修复的才画“一键修复”，没有修复办法的画“查看原因”。
        const fixable = is.fix && is.fix !== 'manual';
        h += '<div class="kv"><span>❌ ' + esc(is.message || is.code) + '</span><span><button class="btn sm" type="button" data-central-fix="' + i + '">' + (fixable ? '一键修复' : '查看原因') + '</button></span></div>';
      });
      const body = $('#central-check-body', m);
      body.innerHTML = h;
      body.dataset.issues = JSON.stringify(issues);
      $$('[data-central-fix]', body).forEach((b) => b.addEventListener('click', () => {
        const is = JSON.parse(body.dataset.issues)[Number(b.dataset.centralFix)];
        if (is.fix && is.fix !== 'manual') centralFixIssue(remoteId, is); else viewIssue(is);
      }));
    } else {
      h += '<div class="ok-box" style="margin-top:12px">全部正常，没有发现问题。</div>';
      const body = $('#central-check-body', m);
      if (body) body.innerHTML = h;
    }
  } catch (e) {
    const body = $('#central-check-body', m);
    if (body) body.innerHTML = '<div class="error-box">体检失败：' + esc(e.message) + '</div>';
  }
}
async function centralFixIssue(remoteId, issue) {
  if (!issue) return;
  if (issue.fix === 'manual_renew') { toast('该问题需要手动续签：点“打开远程面板”跳过去，按证书页六步引导操作'); return; }
  if (issue.fix === 'choose_share') { toast('该问题需要选择分流方式：点“打开远程面板”跳过去，到添加落地重新提交'); return; }
  try {
    const r = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(remoteId) + '/fix', { issue_code: issue.code, landing: issue.landing });
    if (r.ok === false) { toast(centralOpError(r), 'err'); return; }
    if (r.need_choice) { toast('需要先选择分流方式：点“打开远程面板”跳过去，到添加落地重新提交'); return; }
    // v1.3.46：同款逻辑——后端回 need_manual 时展示原因，不再 toast“修复已执行”。
    if (r.need_manual) { await confirmModal('需要手动处理', '<p>' + esc(r.reason || issue.message || issue.code) + '</p><p class="muted">远程面板上的问题，点“打开远程面板”跳过去手动处理。</p>', '知道了'); return; }
    toast('远程修复已执行：' + (r.msg || issue.code), 'ok');
    loadCentral();
  } catch (e) { toast('修复失败：' + e.message, 'err'); }
}
async function centralRestart(id) {
  const rm = centralRemotes.find((x) => x.id === id);
  const ok = await confirmModal('重启远程 realm', '<p>确定重启远程面板 ' + esc(rm ? rm.name : '') + ' 上的 realm 吗？正在用的节点会短暂断开。</p>', '重启 realm');
  if (!ok) return;
  try {
    const d = await apiPostRaw('/api/v1/central/remotes/' + encodeURIComponent(id) + '/service/restart', {});
    if (d.ok === false) { toast(centralOpError(d), 'err'); return; }
    toast('远程 realm 已重启', 'ok');
    loadCentral();
  } catch (err) { toast('重启失败：' + err.message, 'err'); }
}
async function centralDeregister(id) {
  const rm = centralRemotes.find((x) => x.id === id);
  const ok = await confirmModal('取消登记', '<p>确定取消登记远程面板 <b>' + esc(rm ? rm.name : '') + '</b> 吗？只删主面板的登记，不影响远程面板本身。</p>', '取消登记', true);
  if (!ok) return;
  try {
    await api('/api/v1/central/remotes/' + encodeURIComponent(id), { method: 'DELETE' });
    toast('已取消登记', 'ok');
    loadCentral();
  } catch (e) { toast('取消失败：' + e.message, 'err'); }
}
// 更换一台已登记远程面板的令牌（v1.3.31）：弹窗只填新令牌，当前令牌
// 不回显原文、只显示“已设置”。提交后后端拿新令牌当场连一次远程面板，
// 验过才保存，验不过原令牌不动、错误显示在弹窗里不关闭。
async function centralChangeToken(id) {
  const rm = centralRemotes.find((x) => x.id === id);
  if (!rm) { toast('找不到这台远程面板', 'err'); return; }
  const m = openModal('<h2>更换令牌</h2>' +
    '<p class="muted">远程面板 <b>' + esc(rm.name || rm.base_url) + '</b>（<span class="mono">' + esc(rm.base_url) + '</span>）</p>' +
    '<p class="muted">当前令牌：已设置（原文不显示）。先到被管面板的设置页生成新令牌，填进来；提交后会拿新令牌当场连一次远程面板，验过才保存，验不过原令牌不动。</p>' +
    '<label>新令牌 <button type="button" class="info-btn" data-info="h179" aria-label="查看说明">!</button><span class="hint" hidden>必填，以 rpt_ 开头，不回显</span></label><input id="central-token-new" type="password" placeholder="rpt_…" autocomplete="new-password">' +
    '<div class="error-box hidden" id="central-token-err"></div>' +
    '<div class="btn-row"><button class="btn" id="central-token-save" type="button">保存新令牌</button><button class="btn secondary" id="central-token-cancel" type="button">取消</button></div>');
  if (!m) return;
  onIn(m, '#central-token-cancel', 'click', () => closeModal());
  onIn(m, '#central-token-save', 'click', async () => {
    const input = $('#central-token-new', m);
    const token = input ? input.value.trim() : '';
    const errBox = $('#central-token-err', m);
    const showErr = (msg) => { if (errBox) { errBox.textContent = msg; errBox.classList.remove('hidden'); } };
    if (!token) { showErr('请填新令牌'); return; }
    try {
      const d = await apiRaw('/api/v1/central/remotes/' + encodeURIComponent(id) + '/token', { method: 'PUT', body: JSON.stringify({ token }) });
      if (d.ok === false) { showErr(centralOpError(d)); return; }
      closeModal();
      toast('令牌已更换', 'ok');
      loadCentral();
    } catch (e) { showErr(e.message); }
  });
}
// 编辑一台已登记远程面板的名字与地址（v1.3.49）：弹窗预填当前名字与
// 地址，只改这两项，ID 与令牌不动；保存后后端拿存的令牌当场连一次新
// 地址，验过才保存，验不过原值不动、错误显示在弹窗里不关闭。只改管理
// 面板去拉远程的地址，不动订阅链接本身，客户端不用重新导入。
async function centralEditRemote(id) {
  const rm = centralRemotes.find((x) => x.id === id);
  if (!rm) { toast('找不到这台远程面板', 'err'); return; }
  const m = openModal('<h2>编辑远程面板</h2>' +
    '<p class="muted">只改名字与地址，令牌不变。保存后会拿存的令牌当场连一次新地址，验过才保存，验不过原值不动。订阅链接本身不受影响，客户端不用重新导入。</p>' +
    '<label>名称 <button type="button" class="info-btn" data-info="h180" aria-label="查看说明">!</button><span class="hint" hidden>必填，最多 64 个字</span></label><input id="central-edit-name" type="text" value="' + esc(rm.name || '') + '" maxlength="64">' +
    '<label>地址 <button type="button" class="info-btn" data-info="h181" aria-label="查看说明">!</button><span class="hint" hidden>必填，写到端口为止，如 https://域名:11111</span></label><input id="central-edit-url" type="text" value="' + esc(rm.base_url || '') + '">' +
    '<div class="error-box hidden" id="central-edit-err"></div>' +
    '<div class="btn-row"><button class="btn" id="central-edit-save" type="button">保存</button><button class="btn secondary" id="central-edit-cancel" type="button">取消</button></div>');
  if (!m) return;
  onIn(m, '#central-edit-cancel', 'click', () => closeModal());
  onIn(m, '#central-edit-save', 'click', async () => {
    const nameEl = $('#central-edit-name', m);
    const urlEl = $('#central-edit-url', m);
    const name = nameEl ? nameEl.value.trim() : '';
    const baseUrl = urlEl ? urlEl.value.trim() : '';
    const errBox = $('#central-edit-err', m);
    const showErr = (msg) => { if (errBox) { errBox.textContent = msg; errBox.classList.remove('hidden'); } };
    if (!name) { showErr('请填名称'); return; }
    if (!baseUrl) { showErr('请填地址'); return; }
    try {
      const d = await apiRaw('/api/v1/central/remotes/' + encodeURIComponent(id), { method: 'POST', body: JSON.stringify({ name, base_url: baseUrl }) });
      if (d.ok === false) { showErr(centralOpError(d)); return; }
      closeModal();
      toast('远程面板已更新', 'ok');
      loadCentral();
    } catch (e) { showErr(e.message); }
  });
}
async function centralRefreshAll() {
  try {
    const r = await api('/api/v1/central/remotes');
    centralRemotes = r.remotes || [];
    for (const rm of centralRemotes) {
      try { await apiPost('/api/v1/central/remotes/' + encodeURIComponent(rm.id) + '/poll', {}); } catch (e) { /* 单台失败不影响其他 */ }
    }
    await loadCentral();
    toast('已刷新', 'ok');
  } catch (e) { toast('刷新失败：' + e.message, 'err'); }
}
function initCentral() {
  initCentralTabs(); // v1.3.13：大选项卡绑定 + 恢复上次大选项卡
  initCentralSubTabs(); // v1.3.13：子选项卡事件委托（栏只绑一次）+ 恢复上次子选项卡在重绘时做
  on('#central-refresh', 'click', centralRefreshAll);
  on('#central-add-form', 'submit', async (e) => {
    e.preventDefault();
    const name = $('#central-name').value.trim();
    const baseUrl = $('#central-url').value.trim();
    const token = $('#central-token').value.trim();
    if (!baseUrl || !token) { toast('请填远程面板地址和令牌', 'err'); return; }
    try {
      const d = await apiPostRaw('/api/v1/central/remotes', { name, base_url: baseUrl, token });
      if (d.ok === false) { toast(centralOpError(d), 'err'); return; }
      // v1.3.33：登记时顺带导入远程已有的按人转发记录（分配端口不再撞）。
      toast('远程面板已登记' + (d.imported ? '，已导入远程的 ' + d.imported + ' 条转发记录' : ''), 'ok');
      if (d.import_warning) { toast(d.import_warning, 'err'); }
      e.target.reset();
      loadCentral();
    } catch (err) { toast('登记失败：' + err.message, 'err'); }
  });
}

/* ---------- 启动 ---------- */
// initMachineIP v1.4.25：顶栏本机 IP 一键复制。IP 由 loadOverview 从
// status 回的 machine_ip 填进 #machine-ip；点复制时读当前文本，
// 没拿到（还是 —）就提示、不复制。复用 copyText（clipboard＋execCommand
// 兜底，成功 toast「已复制」＋按钮短暂变「已复制 ✓」）。
function initMachineIP() {
  on('#machine-ip-copy', 'click', (e) => {
    const ip = ($('#machine-ip') || {}).textContent || '';
    if (!ip || ip === '—') { toast('本机 IP 还没拿到，稍后再试', 'err'); return; }
    copyText(ip, e.target.closest('button'));
  });
}

document.addEventListener('DOMContentLoaded', () => {
  // 启动成功标记：index.html 里的内联兜底脚本靠它判断 app.js 是否跑起来了
  window.__panelBooted = true;
  // 看门狗：10 秒后还在加载态（会话校验挂起、网络卡住），直接放登录页，页面不白板
  setTimeout(() => {
    const lv = $('#loading-view');
    if (lv && !lv.classList.contains('hidden')) showLogin();
  }, 10000);
  // 单个初始化失败不能拖垮后面的：逐个包 try/catch，checkMe 必须执行，
  // 否则登录页和后台都出不来，页面就是白板。
  const safeInit = (fn) => { try { fn(); } catch (e) { /* 忽略：单个初始化失败不影响其他 */ } };
  safeInit(initTheme);
  safeInit(initLgMenu); // v1.4.103：右上「新建」菜单（从 1.4.101 恢复）
  safeInit(initLogos); // v1.3.20：登录页/侧边栏 Logo 加载成败回退（登录前就要能显示）
  safeInit(buildNav);
  safeInit(initNavMini); // v1.4.43：导航收起开关绑定 + 恢复上次状态
  safeInit(initDrawer);
  safeInit(initLogin);
  safeInit(initCheck);
  safeInit(initAddForm);
  safeInit(initAddTabs); // v1.3.41：添加落地表单选项卡绑定 + 恢复上次选项卡
  safeInit(initServiceTabs); // v1.3.41：服务与日志页选项卡绑定 + 恢复上次选项卡
  safeInit(initLinksTabs); // v1.4.35：节点链接页选项卡绑定 + 恢复上次选项卡
  safeInit(initFirewallTabs); // v1.3.41：端口管理页选项卡绑定 + 恢复上次选项卡
  safeInit(initSubwsTabs); // v1.4.39：订阅工作区子选项卡绑定 + 恢复上次选项卡
  safeInit(initTutorialTabs); // v1.4.49：教程页子选项卡绑定 + 恢复上次选项卡
  safeInit(initNodesTabs); // v1.4.39：节点页子选项卡绑定 + 恢复上次选项卡
  safeInit(initCertsTabs); // v1.4.39：落地证书页子选项卡绑定 + 恢复上次选项卡
  safeInit(initManageTabs); // v1.4.39：落地管理页子选项卡绑定 + 恢复上次选项卡
  safeInit(initTrafficTabs); // v1.4.39：流量页时间范围选项卡绑定 + 恢复上次范围
  safeInit(initTwin);
  safeInit(initSubMode); // v1.3.17：“订阅出哪些节点”三选一绑定 + 恢复上次选择
  safeInit(initService);
  safeInit(initSettings);
  safeInit(initSubGroups); // v1.3.26：分组卡片新建按钮 + 搜索框绑定
  safeInit(initSubscriptionJumps); // v1.4.33：订阅工作区选项卡互跳 + 设置页指针卡跳订阅页
  safeInit(initSubPlans); // v1.4.27：套餐档位卡片新建按钮 + 搜索框绑定
  safeInit(initAnnouncements); // v1.4.29：公告卡片新建按钮绑定
  safeInit(initClientConfig); // v1.4.29：客户端远程配置保存／撤下按钮绑定
  safeInit(initMonitorSettings);
  safeInit(initLatencySettings);
  safeInit(initUpdatePoll);
  safeInit(initFirewall);
  safeInit(initTraffic);
  safeInit(initCentral);
  safeInit(initNodes); // v1.4.0：节点页建节点表单与复制按钮绑定
  safeInit(initNodeCerts); // v1.4.12：节点证书页签发／续签／删除／手动两步走绑定
  safeInit(initMachineIP); // v1.4.25：顶栏本机 IP 一键复制
  let refreshing = false;
  const refreshBtn = on('#refresh-btn', 'click', async () => {
    if (refreshing || !refreshBtn) return; // 正在刷时再点无效
    refreshing = true;
    refreshBtn.disabled = true; refreshBtn.classList.add('spinning');
    try {
      await loadPage(currentPage);
      loadTopbarMachine(); // v1.4.90：顶栏机器状态随手动刷新再取一次
      toast('已刷新', 'ok');
    } catch (e) {
      toast('刷新失败：' + (e.message || e), 'err');
    } finally {
      refreshing = false;
      refreshBtn.disabled = false; refreshBtn.classList.remove('spinning');
    }
  });
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    if (ibHelpOpenKey) { ibHelpHide(); return; } // v1.4.12：提示框开着先关提示框，不关弹窗
    if (infoNoteOpen()) { closeInfoNote(); return; } // v1.4.98：说明弹窗开着只关说明，不关底下弹窗
    closeModal();
  });
  // checkMe 必须执行：不管前面哪个初始化失败，都要决定显示登录页还是后台
  try { checkMe(); } catch (e) { showLogin(); }
});
