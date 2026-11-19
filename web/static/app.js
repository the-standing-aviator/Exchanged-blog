'use strict';
/* ================= 配置与状态 ================= */
const DEFAULT_BASE = '/api';
let CFG = {};
try { CFG = JSON.parse(localStorage.getItem('zili_cfg') || '{}'); } catch (e) { CFG = {}; }
let BASE = CFG.base || DEFAULT_BASE;
let FORCE_MOCK = !!CFG.mock;
let MODE = 'detecting'; // live | mock

const store = {
  token: localStorage.getItem('zili_token') || '',
  username: localStorage.getItem('zili_user') || '',
  unread: 0,                                  // 未读通知数，驱动顶栏红点
  list: { page: 1, keyword: '', tag: '' },
  profileTab: 'articles',                     // 个人中心默认页签
  editing: null,
};

// 未读数轮询。每 30 秒拉一次，比 SSE 简单得多，
// 且多实例部署时不需要 Redis Pub/Sub。
const UNREAD_POLL_MS = 30000;
let unreadTimer = null;

async function refreshUnread() {
  if (!store.token) { store.unread = 0; return; }
  try {
    const d = await api('/notifications/unread-count', { auth: true });
    const next = d.count || 0;
    if (next !== store.unread) { store.unread = next; renderMast(currentActiveKey); }
  } catch (e) { /* 未读数失败静默忽略，不影响主流程 */ }
}

function startUnreadPolling() {
  stopUnreadPolling();
  refreshUnread();
  unreadTimer = setInterval(refreshUnread, UNREAD_POLL_MS);
}
function stopUnreadPolling() {
  if (unreadTimer) { clearInterval(unreadTimer); unreadTimer = null; }
}

const view = document.getElementById('view');
const nav = document.getElementById('nav');
const mastRight = document.getElementById('mastRight');

/* ================= 数据：本地演示 ================= */
const nowISO = (d) => new Date(d).toISOString();
const MOCK = {
  users: [
    { id: 1, username: 'alice', following_count: 3, follower_count: 6 },
    { id: 2, username: 'bob', following_count: 1, follower_count: 2 },
    { id: 3, username: 'carol', following_count: 5, follower_count: 4 },
    { id: 4, username: 'dorian', following_count: 2, follower_count: 1 },
  ],
  articles: [
    {
      id: 6, title: '把队列放进数据库之后，我们删掉了三个组件',
      preview: '唯一约束负责去重，SKIP LOCKED 负责领取，发布与入队在同一个事务里完成。',
      likes: 21, tags: ['PostgreSQL', '架构'], author_id: 2, author_name: 'bob',
      created_at: nowISO('2026-11-18T09:20:00+08:00'), updated_at: nowISO('2026-11-18T09:20:00+08:00'),
      content: '队列不一定需要独立的中间件。当作业量在每天几十条的量级时，数据库本身就具备三件我们需要的能力：唯一约束可以去重，SKIP LOCKED 可以并发领取而不互相阻塞，事务可以保证“写了计划”和“入了队”要么都成功、要么都不成功。\n代价是吞吐有上限。我们把升级条件写死：作业积压超过三十分钟，就换成独立队列。这样做的原因不是省事，而是让扩容成为一个可以被观测的事件，而不是一场争论。\n删掉三个组件之后，部署只剩一台机器、四个进程和一个库。故障面变小，监控项也变少——这是这类小系统最实际的收益。'
    },
    {
      id: 5, title: 'P95 比平均值更诚实',
      preview: '平均值会把长尾藏起来，而用户感受到的恰恰是那条长尾。',
      likes: 34, tags: ['性能'], author_id: 1, author_name: 'alice',
      created_at: nowISO('2026-11-17T20:05:00+08:00'), updated_at: nowISO('2026-11-17T20:05:00+08:00'),
      content: '平均值是一个很容易让人安心的指标。一次卡顿被一百次正常请求摊平，报表上看起来毫无问题，但那个卡住的用户已经走了。\n所以写入延迟用 P95 观察：95% 的请求在两秒内完成，剩下 5% 才允许更慢。它回答的是“最容易被抱怨的那部分用户经历了什么”。\n监控里能直接读到，讨论就不需要靠“最近是不是有点慢”这种体感。'
    },
    {
      id: 4, title: '两级评论的取舍：为什么不做无限楼中楼',
      preview: '限制层级不是偷懒，是让删评论之后对话仍然成立。',
      likes: 18, tags: ['设计', '数据模型'], author_id: 3, author_name: 'carol',
      created_at: nowISO('2026-11-16T16:40:00+08:00'), updated_at: nowISO('2026-11-16T16:40:00+08:00'),
      content: '层级越深，删除越难处理。评论被删之后，如果直接从列表里删掉，指向它的回复就变成孤儿；如果保留占位，层级又会让界面无限缩进。\n我们最后只保留两级：顶级评论和回复。回复一条回复会返回 400，前端直接把按钮禁用。\n删除时保留占位、清空内容、保留作者名，回复继续挂在下面。看起来不优雅，但对话是完整的。'
    },
    {
      id: 3, title: 'RESTful 三件套比 toggle 更好维护',
      preview: '点赞用 POST / DELETE / GET 三条路径，重复操作幂等，状态永远由服务端说了算。',
      likes: 9, tags: ['API'], author_id: 1, author_name: 'alice',
      created_at: nowISO('2026-11-15T21:56:00+08:00'), updated_at: nowISO('2026-11-15T21:56:00+08:00'),
      content: 'toggle 接口看起来省事，一次请求就把状态翻过来。但它有一个隐藏前提：客户端必须知道当前状态，否则重复点击就会把状态打反。\n改成三件套之后，点赞是 POST，取消是 DELETE，查询是 GET。重复点赞返回同样的结果，计数不会变成 6；重复取消也不会把数字减成负数。\n前端可以乐观更新，失败再回滚。服务端只负责一件事：让状态可重复地到达同一个结果。'
    },
    {
      id: 2, title: '汇率接口为什么把数字做成字符串',
      preview: '浮点数在金额上不是精度问题，是信任问题。',
      likes: 12, tags: ['精度', 'API'], author_id: 2, author_name: 'bob',
      created_at: nowISO('2026-11-14T11:10:00+08:00'), updated_at: nowISO('2026-11-14T11:10:00+08:00'),
      content: '0.1 加 0.2 在 JavaScript 里不等于 0.3。这不是冷知识，它在金额上会变成真实的差额。\n接口里的 rate、amount、result 全部用字符串返回，保留原始精度，展示时再格式化。要计算就交给高精度库，或者只做展示。\n代价是前端多一步解析，收益是没有人需要解释“为什么少了三分钱”。'
    },
    {
      id: 1, title: 'Go 并发入门：goroutine 与 channel 的基本用法',
      preview: '并发不是把代码变快，而是让等待可以重叠。',
      likes: 27, tags: ['Go', '并发'], author_id: 1, author_name: 'alice',
      created_at: nowISO('2026-11-13T08:30:00+08:00'), updated_at: nowISO('2026-11-13T08:30:00+08:00'),
      content: 'goroutine 是 Go 里最轻的并发单位。启动它只需要一个 go 关键字，开销小到可以在一个请求里开几十个。\nchannel 负责在它们之间传值。无缓冲 channel 是同步交接，有缓冲 channel 是带容量的队列。select 让多个 channel 的等待变成一次选择。\n真正要小心的是结束条件：谁负责关闭 channel，谁负责退出循环。大多数并发 bug 不在启动，而在收尾。'
    },
  ],
  comments: {
    1: [
      { id: 11, content: 'channel 关闭的那一段讲得很清楚，之前一直不敢关，怕 panic。', deleted: false, author_id: 2, author_name: 'bob', parent_id: null, created_at: nowISO('2026-11-13T10:12:00+08:00'), replies: [
        { id: 12, content: '原则是只由发送方关闭，接收方不要关。', deleted: false, author_id: 1, author_name: 'alice', parent_id: 11, created_at: nowISO('2026-11-13T10:26:00+08:00') },
      ] },
      { id: 13, content: '', deleted: true, author_id: 3, author_name: 'carol', parent_id: null, created_at: nowISO('2026-11-13T11:02:00+08:00'), replies: [
        { id: 14, content: '占位保留下来，后面的回复才没有断线。', deleted: false, author_id: 2, author_name: 'bob', parent_id: 13, created_at: nowISO('2026-11-13T11:20:00+08:00') },
      ] },
    ],
    6: [
      { id: 61, content: 'SKIP LOCKED 在 PostgreSQL 里确实好用，但要注意长事务会拖住领取。', deleted: false, author_id: 1, author_name: 'alice', parent_id: null, created_at: nowISO('2026-11-18T12:00:00+08:00'), replies: [] },
    ],
  },
  favorites: [{ article_id: 2, favorited_at: nowISO('2026-11-16T11:52:00+08:00') }],
  following: { 1: [2, 3], 2: [1], 3: [1, 2, 4], 4: [1] },
  followers: { 1: [2, 3, 4], 2: [1, 3], 3: [1], 4: [3] },
  likes: new Set(),
  // 个人简介（离线演示用）
  bio: { alice: '关注分布式系统与汇率市场', bob: '后端工程师', carol: '', dorian: '' },
  // 谁点赞过哪些文章（离线演示用）
  likedBy: { alice: [1, 5], bob: [2, 6], carol: [4], dorian: [] },
  rates: [
    { id: 175, from_currency: 'USD', to_currency: 'SGD', rate: '1.2896', date: nowISO('2026-11-18T08:00:00+08:00') },
    { id: 174, from_currency: 'USD', to_currency: 'CNY', rate: '6.6672', date: nowISO('2026-11-18T08:00:00+08:00') },
    { id: 173, from_currency: 'USD', to_currency: 'JPY', rate: '151.4200', date: nowISO('2026-11-18T08:00:00+08:00') },
    { id: 172, from_currency: 'USD', to_currency: 'EUR', rate: '0.9184', date: nowISO('2026-11-18T08:00:00+08:00') },
    { id: 171, from_currency: 'USD', to_currency: 'GBP', rate: '0.7861', date: nowISO('2026-11-18T08:00:00+08:00') },
    { id: 170, from_currency: 'USD', to_currency: 'HKD', rate: '7.8102', date: nowISO('2026-11-18T08:00:00+08:00') },
    { id: 169, from_currency: 'USD', to_currency: 'KRW', rate: '1382.50', date: nowISO('2026-11-18T08:00:00+08:00') },
    { id: 168, from_currency: 'USD', to_currency: 'AUD', rate: '1.5012', date: nowISO('2026-11-18T08:00:00+08:00') },
  ],
  articlesTotalSeed: 6,
};

const CURRENCIES = ['AUD','BGN','BRL','CAD','CHF','CNY','CZK','DKK','EUR','GBP','HKD','HUF','IDR','ILS','INR','ISK','JPY','KRW','MXN','MYR','NOK','NZD','PHP','PLN','RON','SEK','SGD','THB','TRY','USD','ZAR'];

// 币种中文名。数据源只提供 ISO 4217 三位代码，普通用户看不懂缩写，
// 所以凡是展示币种的地方都带上中文名。
const CCY_NAME = {
  AUD: '澳元', BGN: '保加利亚列弗', BRL: '巴西雷亚尔', CAD: '加元',
  CHF: '瑞士法郎', CNY: '人民币', CZK: '捷克克朗', DKK: '丹麦克朗',
  EUR: '欧元', GBP: '英镑', HKD: '港币', HUF: '匈牙利福林',
  IDR: '印尼盾', ILS: '以色列谢克尔', INR: '印度卢比', ISK: '冰岛克朗',
  JPY: '日元', KRW: '韩元', MXN: '墨西哥比索', MYR: '马来西亚林吉特',
  NOK: '挪威克朗', NZD: '新西兰元', PHP: '菲律宾比索', PLN: '波兰兹罗提',
  RON: '罗马尼亚列伊', SEK: '瑞典克朗', SGD: '新加坡元', THB: '泰铢',
  TRY: '土耳其里拉', USD: '美元', ZAR: '南非兰特',
};
// ccyName 返回中文名，未知币种回退为空字符串（只显示代码）。
function ccyName(code) { return CCY_NAME[code] || ''; }
// ccyLabel 返回「中文名 代码」的组合，用于下拉选项等空间充足处。
function ccyLabel(code) { const n = ccyName(code); return n ? n + ' ' + code : code; }

/* ================= 本地演示路由器 ================= */
function mockRequest(path, opts = {}) {
  const method = (opts.method || 'GET').toUpperCase();
  const url = new URL('http://mock' + path);
  const p = url.pathname.replace(/^\/api/, '');
  const q = url.searchParams;
  const page = parseInt(q.get('page') || '1', 10);
  const pageSize = Math.min(parseInt(q.get('page_size') || '10', 10), 100);
  const pageOf = (arr) => ({ list: arr.slice((page - 1) * pageSize, page * pageSize), total: arr.length, page, page_size: pageSize });
  const needAuth = () => {
    if (!store.username) { const e = new Error('缺少认证信息'); e.code = 40100; throw e; }
    return store.username;
  };
  let m;

  if (p === '/auth/register' || p === '/auth/login') {
    const body = opts.body || {};
    if (!body.username || String(body.username).trim().length < 3) { const e = new Error('用户名长度需为 3–32 个字符'); e.code = 40000; throw e; }
    if (!body.password || String(body.password).length < 6) { const e = new Error('密码长度需为 6–64 个字符'); e.code = 40000; throw e; }
    if (p === '/auth/register' && MOCK.users.some(u => u.username === body.username)) { const e = new Error('用户名已存在'); e.code = 40900; throw e; }
    if (p === '/auth/login' && !MOCK.users.some(u => u.username === body.username)) {
      const e = new Error('用户名或密码错误'); e.code = 40100; throw e;
    }
    return { token: 'Bearer mock.' + btoa(unescape(encodeURIComponent(body.username))) + '.sig' };
  }
  if (p === '/auth/me') { needAuth(); return { username: store.username }; }

  if (p === '/articles' && method === 'GET') {
    let list = MOCK.articles.slice().sort((a, b) => new Date(b.created_at) - new Date(a.created_at));
    const kw = (q.get('keyword') || '').toLowerCase();
    const tag = q.get('tag') || '';
    if (kw) list = list.filter(a => (a.title + a.content).toLowerCase().includes(kw));
    if (tag) list = list.filter(a => a.tags.includes(tag));
    return pageOf(list.map(a => ({ id: a.id, title: a.title, preview: a.preview, likes: a.likes, tags: a.tags, author_name: a.author_name, created_at: a.created_at })));
  }
  if (p === '/articles' && method === 'POST') {
    const me = needAuth(); const u = MOCK.users.find(x => x.username === me);
    const body = opts.body || {};
    if (!body.title || !body.content) { const e = new Error('标题与正文不能为空'); e.code = 40000; throw e; }
    const art = { id: Math.max(...MOCK.articles.map(a => a.id)) + 1, title: body.title, content: body.content, preview: body.preview || '', likes: 0, tags: body.tags || [], author_id: u ? u.id : 1, author_name: me, created_at: nowISO(new Date()), updated_at: nowISO(new Date()) };
    MOCK.articles.unshift(art); MOCK.comments[art.id] = [];
    return art;
  }
  if ((m = p.match(/^\/articles\/(\d+)$/))) {
    const id = +m[1];
    const art = MOCK.articles.find(a => a.id === id);
    if (!art) { const e = new Error('文章不存在'); e.code = 40400; throw e; }
    if (method === 'GET') return art;
    if (method === 'PUT') {
      const me = needAuth();
      if (art.author_name !== me) { const e = new Error('无权操作该资源'); e.code = 40300; throw e; }
      const b = opts.body || {};
      art.title = b.title; art.content = b.content; art.preview = b.preview || ''; art.tags = b.tags || []; art.updated_at = nowISO(new Date());
      return art;
    }
    if (method === 'DELETE') {
      const me = needAuth();
      if (art.author_name !== me) { const e = new Error('无权操作该资源'); e.code = 40300; throw e; }
      MOCK.articles = MOCK.articles.filter(a => a.id !== id);
      return null;
    }
  }
  if ((m = p.match(/^\/articles\/(\d+)\/like$/))) {
    const id = +m[1]; needAuth();
    const art = MOCK.articles.find(a => a.id === id);
    if (!art) { const e = new Error('文章不存在'); e.code = 40400; throw e; }
    const key = store.username + ':' + id;
    if (method === 'POST' && !MOCK.likes.has(key)) { MOCK.likes.add(key); art.likes += 1; }
    if (method === 'DELETE' && MOCK.likes.has(key)) { MOCK.likes.delete(key); art.likes = Math.max(0, art.likes - 1); }
    return { liked: MOCK.likes.has(key), likes: art.likes };
  }
  if ((m = p.match(/^\/articles\/(\d+)\/favorite$/))) {
    const id = +m[1]; needAuth();
    const art = MOCK.articles.find(a => a.id === id);
    if (!art) { const e = new Error('文章不存在'); e.code = 40400; throw e; }
    if (method === 'POST' && !MOCK.favorites.some(f => f.article_id === id)) MOCK.favorites.unshift({ article_id: id, favorited_at: nowISO(new Date()) });
    if (method === 'DELETE') MOCK.favorites = MOCK.favorites.filter(f => f.article_id !== id);
    return { favorited: MOCK.favorites.some(f => f.article_id === id) };
  }
  if ((m = p.match(/^\/articles\/(\d+)\/comments$/))) {
    const id = +m[1];
    if (method === 'GET') {
      const list = MOCK.comments[id] || [];
      const total = list.filter(c => !c.deleted).length;
      return { list: pageOf(list).list, total, page, page_size: pageSize };
    }
    const me = needAuth();
    const body = opts.body || {};
    if (!body.content || body.content.length > 500) { const e = new Error('评论内容需为 1–500 字符'); e.code = 40000; throw e; }
    if (body.parent_id) {
      const parent = (MOCK.comments[id] || []).find(c => c.id === body.parent_id);
      if (!parent) { const e = new Error('评论不存在'); e.code = 40400; throw e; }
      if (parent.deleted) { const e = new Error('评论不存在'); e.code = 40400; throw e; }
      if (parent.parent_id !== null) { const e = new Error('评论最多支持两级回复'); e.code = 40000; throw e; }
      const rep = { id: Date.now(), content: body.content, deleted: false, author_id: 0, author_name: me, parent_id: parent.id, created_at: nowISO(new Date()) };
      parent.replies = parent.replies || []; parent.replies.push(rep);
      return rep;
    }
    const c = { id: Date.now(), content: body.content, deleted: false, author_id: 0, author_name: me, parent_id: null, created_at: nowISO(new Date()), replies: [] };
    MOCK.comments[id] = MOCK.comments[id] || []; MOCK.comments[id].unshift(c);
    return c;
  }
  if ((m = p.match(/^\/comments\/(\d+)$/))) {
    needAuth();
    for (const arr of Object.values(MOCK.comments)) {
      for (const c of arr) {
        if (c.id === +m[1]) { c.deleted = true; c.content = ''; return null; }
        const rep = (c.replies || []).find(r => r.id === +m[1]);
        if (rep) { c.replies = c.replies.filter(r => r.id !== rep.id); return null; }
      }
    }
    return null;
  }
  if (p === '/users/me/favorites') {
    needAuth();
    const favs = MOCK.favorites.map(f => {
      const a = MOCK.articles.find(x => x.id === f.article_id);
      return a ? { id: a.id, title: a.title, preview: a.preview, likes: a.likes, tags: a.tags, author_name: a.author_name, created_at: a.created_at, favorited_at: f.favorited_at } : null;
    }).filter(Boolean);
    return pageOf(favs);
  }
  if ((m = p.match(/^\/users\/(\d+)$/))) {
    const u = MOCK.users.find(x => x.id === +m[1]);
    if (!u) { const e = new Error('用户不存在'); e.code = 40400; throw e; }
    return { id: u.id, username: u.username, following_count: u.following_count, follower_count: u.follower_count, is_following: !!store.username && (MOCK.following[u.id] || []).includes(MOCK.users.find(x => x.username === store.username)?.id) };
  }
  if ((m = p.match(/^\/users\/(\d+)\/follow$/))) {
    needAuth();
    const target = +m[1];
    const me = MOCK.users.find(x => x.username === store.username);
    if (!target) { const e = new Error('用户不存在'); e.code = 40400; throw e; }
    if (me && me.id === target) { const e = new Error('不能关注自己'); e.code = 40000; throw e; }
    const u = MOCK.users.find(x => x.id === target);
    if (!u) { const e = new Error('用户不存在'); e.code = 40400; throw e; }
    MOCK.following[me.id] = MOCK.following[me.id] || [];
    if (method === 'POST' && !MOCK.following[me.id].includes(target)) { MOCK.following[me.id].push(target); u.follower_count += 1; }
    if (method === 'DELETE') { MOCK.following[me.id] = MOCK.following[me.id].filter(i => i !== target); u.follower_count = Math.max(0, u.follower_count - 1); }
    return { following: MOCK.following[me.id].includes(target) };
  }
  if ((m = p.match(/^\/users\/(\d+)\/(following|followers)$/))) {
    const id = +m[1];
    if (!MOCK.users.some(u => u.id === id)) { const e = new Error('用户不存在'); e.code = 40400; throw e; }
    const ids = (m[2] === 'following' ? MOCK.following[id] : MOCK.followers[id]) || [];
    return pageOf(ids.map(i2 => { const u = MOCK.users.find(x => x.id === i2); return { id: u.id, username: u.username, followed_at: nowISO('2026-11-16T15:47:00+08:00') }; }));
  }
  if (p === '/exchange-rates' && method === 'GET') {
    let list = MOCK.rates.slice();
    const from = q.get('from'), to = q.get('to');
    if (from) list = list.filter(r => r.from_currency === from);
    if (to) list = list.filter(r => r.to_currency === to);
    return pageOf(list);
  }
  if (p === '/exchange-rates/convert') {
    const from = (q.get('from') || '').toUpperCase(), to = (q.get('to') || '').toUpperCase(), amount = q.get('amount');
    if (!/^[A-Z]{3}$/.test(from) || !/^[A-Z]{3}$/.test(to)) { const e = new Error('币种码需为 3 位字母'); e.code = 40000; throw e; }
    if (from === to) { const e = new Error('源币种与目标币种不能相同'); e.code = 40000; throw e; }
    if (!amount || isNaN(Number(amount)) || Number(amount) < 0) { const e = new Error('金额格式非法或为负数'); e.code = 40000; throw e; }
    const r = MOCK.rates.find(x => x.from_currency === from && x.to_currency === to);
    if (!r) { const e = new Error('该币种对的汇率不存在'); e.code = 40400; throw e; }
    const result = (Number(amount) * Number(r.rate)).toFixed(2);
    return { from_currency: from, to_currency: to, amount: String(amount), rate: r.rate, result, rate_date: r.date };
  }
  // 个人中心（离线演示：基于 MOCK 数据模拟）
  if (p === '/users/me' && method === 'GET') {
    const u = MOCK.users.find(x => x.username === store.username) || MOCK.users[0];
    return {
      id: u.id, username: u.username, bio: MOCK.bio[u.username] || '',
      article_count: MOCK.articles.filter(a => a.author_name === u.username).length,
      following_count: u.following_count, follower_count: u.follower_count,
      like_count: MOCK.articles.filter(a => (MOCK.likedBy[u.username] || []).includes(a.id)).length,
      favorite_count: MOCK.favorites.length,
      created_at: nowISO('2026-11-01T00:00:00+08:00'),
    };
  }
  if (p === '/users/me' && method === 'PUT') {
    const b = opts.body || {};
    if (!b.username || b.username.length < 3) { const e = new Error('用户名需为 3–32 个字符'); e.code = 40000; throw e; }
    MOCK.bio[b.username] = b.bio || '';
    return { id: 1, username: b.username, bio: b.bio || '', article_count: 0,
      following_count: 0, follower_count: 0, like_count: 0, favorite_count: 0,
      created_at: nowISO('2026-11-01T00:00:00+08:00') };
  }
  if (p === '/users/me/articles' || p === '/users/me/likes' ||
      p === '/users/me/comments' || p === '/users/me/favorites') {
    let list;
    if (p === '/users/me/articles') list = MOCK.articles.filter(a => a.author_name === store.username);
    else if (p === '/users/me/likes') {
      const ids = MOCK.likedBy[store.username] || [];
      list = MOCK.articles.filter(a => ids.includes(a.id));
    } else if (p === '/users/me/comments') {
      const ids = new Set();
      Object.values(MOCK.comments).flat().forEach(c => { if (c.author_name === store.username) ids.add(c.id); });
      list = MOCK.articles.filter(a => MOCK.comments[a.id]);
    } else {
      const ids = MOCK.favorites.map(f => f.article_id);
      list = MOCK.articles.filter(a => ids.includes(a.id));
    }
    return pageOf(list.map(a => ({
      id: a.id, title: a.title, preview: a.preview, likes: a.likes,
      tags: a.tags, author_name: a.author_name, created_at: a.created_at,
    })));
  }

  // 通知（离线演示：空列表）
  if (p === '/notifications') {
    return { list: [], total: 0, page, page_size: pageSize, unread_count: 0 };
  }
  if (p === '/notifications/unread-count') return { count: 0 };
  if (p === '/notifications/read-all') return null;
  if (/^\/notifications\/\d+\/read$/.test(p)) return null;

  const err = new Error('演示数据不支持该接口：' + method + ' ' + p);
  err.code = 40400;
  throw err;
}

/* ================= 请求封装 ================= */
async function api(path, { method = 'GET', body, auth = false } = {}) {
  if (FORCE_MOCK || MODE === 'mock') return mockRequest(path, { method, body });
  const headers = {};
  if (body) headers['Content-Type'] = 'application/json';
  if (auth || store.token) { if (!store.token) { const e = new Error('未登录'); e.code = 40100; throw e; } headers['Authorization'] = store.token; }
  let res;
  try {
    res = await fetch(BASE.replace(/\/$/, '') + path, { method, headers, body: body ? JSON.stringify(body) : undefined });
  } catch (e) {
    MODE = 'mock';
    updateMode();
    return mockRequest(path, { method, body });
  }
  let data = null;
  try { data = await res.json(); } catch (e) { /* 非 JSON */ }
  if (!data) { const e = new Error('响应不是合法 JSON'); e.code = 50000; throw e; }
  if (data.code === 0) { MODE = 'live'; updateMode(); return data.data; }
  if (res.status === 401) { logout(true); }
  const e = new Error(data.message || '请求失败'); e.code = data.code; throw e;
}

/* ================= 工具 ================= */
function esc(s) { return String(s == null ? '' : s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])); }
let toastTimer = null;
function toast(msg, isErr) {
  const el = document.getElementById('toast');
  el.textContent = msg; el.className = 'toast show' + (isErr ? ' err' : '');
  clearTimeout(toastTimer); toastTimer = setTimeout(() => { el.className = 'toast'; }, 2600);
}
const MONTH = ['一', '二', '三', '四', '五', '六', '七', '八', '九', '十', '十一', '十二'];
function fmtDate(iso) {
  const d = new Date(iso); if (isNaN(d)) return '';
  return MONTH[d.getMonth()] + '月' + d.getDate() + '日';
}
function fmtDateShort(iso) { const d = new Date(iso); return isNaN(d) ? '' : String(d.getMonth() + 1).padStart(2, '0') + '/' + String(d.getDate()).padStart(2, '0'); }
function fmtDateTime(iso) { const d = new Date(iso); return isNaN(d) ? '' : d.toLocaleString('zh-CN', { hour12: false }); }
function updateMode() {
  const p = document.getElementById('footerState');
  if (p) p.textContent = MODE === 'live' ? '已连接服务器' : (MODE === 'mock' ? '离线示例数据' : '正在连接…');
}
function logout(silent) {
  store.token = ''; store.username = ''; store.unread = 0;
  localStorage.removeItem('zili_token'); localStorage.removeItem('zili_user');
  stopUnreadPolling();
  renderMast(); if (!silent) toast('已退出登录');
  openAuth('login');
}
const heartSVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><path d="M12 20s-7-4.6-7-9.4A4.1 4.1 0 0 1 12 8a4.1 4.1 0 0 1 7 2.6C19 15.4 12 20 12 20z"/></svg>';
const starSVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><path d="M12 4l2.5 5.2 5.7.8-4.1 4 1 5.7L12 17l-5.1 2.7 1-5.7-4.1-4 5.7-.8z"/></svg>';

/* ================= 报头 ================= */
const NAV_ITEMS = [
  { key: 'home', label: '阅读', href: '#/' },
  { key: 'favorites', label: '我的收藏', href: '#/favorites' },
  { key: 'fx', label: '汇率换算', href: '#/fx' },
  { key: 'write', label: '写文章', href: '#/write' },
];
// currentActiveKey 记住当前高亮的导航项，供异步刷新红点时重绘顶栏。
let currentActiveKey = 'home';

function renderMast(active) {
  currentActiveKey = active || '';
  nav.innerHTML = NAV_ITEMS.map(i => `<a href="${i.href}" data-key="${i.key}" class="${active === i.key ? 'on' : ''}">${i.label}</a>`).join('');
  const pill = `<span class="status-pill"><i class="dot ${MODE === 'live' ? '' : 'demo'}"></i>${MODE === 'live' ? '在线' : '离线'}</span>`;

  if (store.username) {
    // 头像可点击进入个人中心；铃铛显示未读数红点
    const badge = store.unread > 0
      ? `<i class="badge">${store.unread > 99 ? '99+' : store.unread}</i>` : '';
    mastRight.innerHTML = `${pill}
      <a class="bell" href="#/notifications" title="通知">${BELL_SVG}${badge}</a>
      <a class="who" href="#/me" title="个人中心"><span class="avatar">${esc(store.username.slice(0, 1).toUpperCase())}</span>${esc(store.username)}</a>
      <button class="ghost" id="logoutBtn">退出</button>`;
    const lb = document.getElementById('logoutBtn'); if (lb) lb.onclick = () => logout(false);
  } else {
    mastRight.innerHTML = `${pill}<button class="ghost" id="loginBtn">登录</button><button class="solid" id="registerBtn">注册</button>`;
    const bl = document.getElementById('loginBtn'); if (bl) bl.onclick = () => openAuth('login');
    const rb = document.getElementById('registerBtn'); if (rb) rb.onclick = () => openAuth('register');
  }
  updateMode();
}

const BELL_SVG = `<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.6"><path d="M12 3a5.5 5.5 0 0 0-5.5 5.5v3.2L5 15h14l-1.5-3.3V8.5A5.5 5.5 0 0 0 12 3z"/><path d="M9.6 18a2.4 2.4 0 0 0 4.8 0"/></svg>`;

/* ================= 视图：首页 ================= */
async function viewHome() {
  renderMast('home');
  view.innerHTML = `<div class="wrap"><div class="intro" id="intro"></div></div><div class="wrap body-grid">
    <div><div class="section-head"><h2>最新文章</h2><small id="listCount"></small></div>
      <div class="tools">
        <div class="search"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="#4d5a53" stroke-width="1.6"><circle cx="11" cy="11" r="6.4"/><path d="M16 16l4.2 4.2"/></svg>
          <input id="kw" type="text" placeholder="搜索标题或正文，例如 Go、并发" value="${esc(store.list.keyword)}"></div>
      </div>
      <div class="tagbar" id="tagbar"></div>
      <div class="list" id="list"><p class="empty">正在整理书架…</p></div>
      <div class="pager" id="pager"></div>
    </div>
    <aside class="rail" id="rail"></aside>
  </div>`;
  const kw = document.getElementById('kw');
  let deb;
  kw.oninput = () => { clearTimeout(deb); deb = setTimeout(() => { store.list.keyword = kw.value.trim(); store.list.page = 1; loadList(); }, 320); };
  await loadIntro();
  await loadList();
  await loadRail();
}

async function loadIntro() {
  const intro = document.getElementById('intro');
  try {
    const arts = await api('/articles?page=1&page_size=1');
    const rates = await api('/exchange-rates?page=1&page_size=1');
    const usd = await api('/exchange-rates?from=USD&to=CNY&page=1&page_size=1').catch(() => null);
    intro.innerHTML = `
      <div>
        <h1>写下还没想清楚的，<br>再把它读<em>明白</em>。</h1>
        <p class="lede">在这里写下投资与技术的思考，读别人的经验，点赞、收藏、评论、关注。附一个每小时更新的汇率工具，随手换算常用货币。</p>
      </div>
      <div class="facts">
        <div class="fact"><span>收录文章</span><b>${arts.total}</b></div>
        <div class="fact"><span>汇率记录</span><b>${rates.total}</b></div>
        <div class="fact"><span>当前用户</span><b style="font-size:18px">${store.username ? esc(store.username) : '游客'}</b></div>
        ${usd && usd.list.length ? `<div class="fx-mini"><small>USD → CNY 参考</small><b style="font-family:var(--serif);font-size:18px;font-variant-numeric:tabular-nums">${esc(usd.list[0].rate)}</b></div>` : ''}
      </div>`;
  } catch (e) { intro.innerHTML = `<div><h1>写下还没想清楚的，<br>再把它读<em>明白</em>。</h1><p class="lede">${esc(e.message)}</p></div>`; }
}

async function loadList() {
  const listEl = document.getElementById('list');
  const qs = new URLSearchParams({ page: store.list.page, page_size: 10 });
  if (store.list.keyword) qs.set('keyword', store.list.keyword);
  if (store.list.tag) qs.set('tag', store.list.tag);
  try {
    const data = await api('/articles?' + qs.toString());
    renderTagbar(data.list);
    document.getElementById('listCount').textContent = '共 ' + data.total + ' 篇';
    if (!data.list.length) { listEl.innerHTML = '<p class="empty">没有匹配的文章。换个关键词，或清空标签筛选。</p>'; }
    else {
      listEl.innerHTML = data.list.map(a => `
        <article class="row">
          <div class="stamp"><b>${fmtDateShort(a.created_at)}</b>${new Date(a.created_at).getFullYear()}</div>
          <div>
            <h3><a href="#/article/${a.id}">${esc(a.title)}</a></h3>
            <p class="preview">${esc(a.preview || '（无摘要）')}</p>
            <div class="meta">
              <span>${esc(a.author_name)}</span>
              ${a.tags.map(t => `<a class="tag" href="#/?tag=${encodeURIComponent(t)}">${esc(t)}</a>`).join('')}
            </div>
          </div>
          <div class="right"><div class="likes">${a.likes}</div><span>次赞</span></div>
        </article>`).join('');
    }
    renderPager(data);
  } catch (e) { listEl.innerHTML = `<p class="empty">${esc(e.message)}</p>`; }
}
function renderTagbar(list) {
  // 标签栏应保持稳定：翻页时如果只从当前页提取标签，标签会随页码跳动。
  // 策略：只在「筛选条件变化」时重建标签集，纯翻页时复用上次的集合。
  const sig = (store.list.keyword || '') + '|' + (store.list.tag || '');
  if (sig !== renderTagbar._sig || !renderTagbar._tags) {
    renderTagbar._sig = sig;
    renderTagbar._tags = Array.from(new Set(list.flatMap(a => a.tags)));
  }
  const tags = renderTagbar._tags;
  const bar = document.getElementById('tagbar');
  if (!bar) return;
  bar.innerHTML = `<button class="chip ${store.list.tag ? '' : 'on'}" data-tag="">全部</button>` +
    tags.map(t => `<button class="chip ${store.list.tag === t ? 'on' : ''}" data-tag="${esc(t)}">${esc(t)}</button>`).join('');
  bar.querySelectorAll('.chip').forEach(b => b.onclick = () => { store.list.tag = b.dataset.tag; store.list.page = 1; loadList(); });
}
function renderPager(data) {
  const pager = document.getElementById('pager');
  const totalPages = Math.max(1, Math.ceil(data.total / data.page_size));
  pager.innerHTML = `<span>第 ${data.page} / ${totalPages} 页 · 每页 ${data.page_size} 条</span><div class="pages">
    <button class="page-btn" data-p="${data.page - 1}" ${data.page <= 1 ? 'disabled' : ''}>上一页</button>
    ${Array.from({ length: totalPages }, (_, i) => i + 1).slice(0, 7).map(n => `<button class="page-btn ${n === data.page ? 'on' : ''}" data-p="${n}">${n}</button>`).join('')}
    <button class="page-btn" data-p="${data.page + 1}" ${data.page >= totalPages ? 'disabled' : ''}>下一页</button></div>`;
  pager.querySelectorAll('.page-btn[data-p]').forEach(b => b.onclick = () => { const n = +b.dataset.p; if (n < 1 || n > totalPages) return; store.list.page = n; loadList(); });
}
async function loadRail() {
  const rail = document.getElementById('rail');
  const tags = Array.from(new Set(MOCK.articles.flatMap(a => a.tags))).slice(0, 6);
  const rates = await api('/exchange-rates?page=1&page_size=5').catch(() => ({ list: [] }));
  rail.innerHTML = `
    <div class="card">
      <h4>汇率速览<small>每小时更新</small></h4>
      <ul>${rates.list.map(r => `<li><span>${esc(ccyName(r.from_currency) || r.from_currency)} → ${esc(ccyName(r.to_currency) || r.to_currency)}</span><span class="rate-line"><b>${esc(r.rate)}</b></span></li>`).join('')}</ul>
      <p class="note">数据来自欧洲央行，均以美元为基准货币，每小时自动更新一次。</p>
    </div>
    <div class="card">
      <h4>常见标签<small>筛选</small></h4>
      <ul>${tags.map(t => `<li><a href="#/?tag=${encodeURIComponent(t)}">${esc(t)}</a><em>标签</em></li>`).join('')}</ul>
    </div>`;
}

/* ================= 视图：文章详情 ================= */
async function viewArticle(id) {
  renderMast('home');
  view.innerHTML = `<div class="wrap detail"><div class="article" id="article"><p class="empty">读取中…</p></div><aside class="rail" id="rail"></aside></div>`;
  let art;
  try { art = await api('/articles/' + id); } catch (e) {
    document.getElementById('article').innerHTML = `<p class="empty">${esc(e.message)}<br><br><a class="ghost" href="#/">回到列表</a></p>`;
    return;
  }
  const canEdit = store.username && art.author_name === store.username;
  document.getElementById('article').innerHTML = `
    <div class="crumb"><a href="#/">阅读</a>　/　${art.tags.map(t => `<a href="#/?tag=${encodeURIComponent(t)}">${esc(t)}</a>`).join('　') || '未分类'}</div>
    <h1>${esc(art.title)}</h1>
    <div class="byline"><span>${esc(art.author_name)}</span><span>${fmtDateTime(art.created_at)}</span><span>${art.likes} 次赞</span>
      ${canEdit ? `<button class="link-btn" id="editBtn">编辑</button><button class="link-btn" id="delBtn">删除</button>` : ''}</div>
    <div class="body-text">${String(art.content).split('\n').filter(Boolean).map(p => `<p>${esc(p)}</p>`).join('')}</div>
    <div class="actionbar">
      <button class="act" id="likeBtn">${heartSVG}<span>点赞</span><b id="likeCount">${art.likes}</b></button>
      <button class="act" id="favBtn">${starSVG}<span>收藏</span></button>
      <span style="margin-left:auto;font-size:12.5px;color:var(--ink-3)">两级评论 · 回复一条回复会被拒绝</span>
    </div>
    <div class="comments">
      <h2>评论</h2><div class="count" id="cCount">读取中…</div>
      <div id="cList"></div>
      <div class="composer" id="composer">
        <div class="replying" id="replying" hidden></div>
        <textarea id="cText" maxlength="500" placeholder="写下你的看法，1–500 字符"></textarea>
        <div class="foot"><span class="hint"><b id="cNum">0</b> / 500</span><button class="solid" id="cSend">发表评论</button></div>
      </div>
    </div>`;
  if (canEdit) {
    document.getElementById('editBtn').onclick = () => { location.hash = '#/edit/' + art.id; };
    document.getElementById('delBtn').onclick = async () => {
      if (!confirm('删除后文章会从所有列表消失，确认删除？')) return;
      try { await api('/articles/' + art.id, { method: 'DELETE', auth: true }); toast('已删除'); location.hash = '#/'; }
      catch (e) { toast(e.message, true); }
    };
  }
  // 侧栏：作者 + 同标签文章
  const rail = document.getElementById('rail');
  if (rail) {
    const related = await api('/articles?' + new URLSearchParams({ tag: art.tags[0] || '', page: 1, page_size: 4 })).catch(() => ({ list: [] }));
    rail.innerHTML = `
      <div class="card">
        <h4>作者<small>ID ${art.author_id || '—'}</small></h4>
        <div class="person" style="border:none;padding:0 0 10px">
          <div class="id"><span class="avatar">${esc(String(art.author_name).slice(0, 1).toUpperCase())}</span>
            <div><div class="nm">${esc(art.author_name)}</div><div class="sm">写于 ${fmtDate(art.created_at)}</div></div></div>
        </div>
        <a class="ghost" style="display:inline-block" href="#/user/${art.author_id || 1}">查看主页与关注</a>
      </div>
      <div class="card">
        <h4>同一标签<small>${esc(art.tags[0] || '暂无标签')}</small></h4>
        <ul>${related.list.filter(a => a.id !== art.id).slice(0, 4).map(a => `<li><a href="#/article/${a.id}">${esc(a.title)}</a><em>${a.likes}</em></li>`).join('') || '<li><span>暂时没有其它文章</span><em>—</em></li>'}</ul>
      </div>
      <div class="card">
        <h4>参与讨论<small>需登录</small></h4>
        <p class="note" style="margin:0">点赞、收藏与评论都需要先登录。评论支持两级：可以直接评论文章，也可以回复别人的评论；回复的回复不再展开。</p>
      </div>`;
  }
  // 点赞 / 收藏状态
  let liked = false, likes = art.likes, favorited = false;
  const likeBtn = document.getElementById('likeBtn'), favBtn = document.getElementById('favBtn');
  const syncLike = () => { likeBtn.classList.toggle('on', liked); document.getElementById('likeCount').textContent = likes; };
  if (store.username) {
    Promise.all([
      api('/articles/' + art.id + '/like', { auth: true }).then(d => { liked = d.liked; likes = d.likes; syncLike(); }).catch(() => {}),
      api('/articles/' + art.id + '/favorite', { auth: true }).then(d => { favorited = d.favorited; favBtn.classList.toggle('on', favorited); }).catch(() => {}),
    ]);
  }
  syncLike();
  likeBtn.onclick = async () => {
    if (!store.username) return openAuth('login', '点赞需要先登录');
    const next = !liked; liked = next; likes += next ? 1 : -1; syncLike(); // 乐观更新
    try { const d = await api('/articles/' + art.id + '/like', { method: next ? 'POST' : 'DELETE', auth: true }); liked = d.liked; likes = d.likes; syncLike(); }
    catch (e) { liked = !next; likes += next ? -1 : 1; syncLike(); toast(e.message, true); }
  };
  favBtn.onclick = async () => {
    if (!store.username) return openAuth('login', '收藏需要先登录');
    const next = !favorited; favorited = next; favBtn.classList.toggle('on', next);
    try { await api('/articles/' + art.id + '/favorite', { method: next ? 'POST' : 'DELETE', auth: true }); toast(next ? '已加入收藏' : '已取消收藏'); }
    catch (e) { favorited = !next; favBtn.classList.toggle('on', !next); toast(e.message, true); }
  };

  // 评论
  let replyTo = null;
  let replyToName = '';
  const cEl = document.getElementById('cList');
  const replying = document.getElementById('replying');
  const cText = document.getElementById('cText');
  document.getElementById('cNum').textContent = '0';
  cText.oninput = () => { document.getElementById('cNum').textContent = cText.value.length; };
  async function loadComments() {
    try {
      const data = await api('/articles/' + art.id + '/comments?page=1&page_size=10');
      document.getElementById('cCount').textContent =
        data.total > 0 ? `共 ${data.total} 层楼` : '还没有评论';
      cEl.innerHTML = data.list.map(c => `
        <div class="c-item">
          <div class="c-head"><b>${esc(c.author_name)}</b><span>${fmtDateTime(c.created_at)}</span>${c.deleted ? '<span>已删除</span>' : '<span class="floor-tag">楼主</span>'}</div>
          ${c.deleted ? `<p class="c-body gone">${esc(c.author_name)} 的评论已删除</p>` : `<p class="c-body">${esc(c.content)}</p>`}
          <div class="c-act">
            ${c.parent_id === null && !c.deleted ? `<button data-reply="${c.id}" data-name="${esc(c.author_name)}">回复</button>` : ''}
            ${!c.deleted && store.username === c.author_name ? `<button data-del="${c.id}">删除</button>` : ''}
          </div>
          ${(c.replies && c.replies.length) ? `<div class="replies">${c.replies.map(r => `
            <div class="reply">
              <div class="c-head"><b>${esc(r.author_name)}</b>
                ${r.reply_to_name && r.reply_to_name !== r.author_name
                  ? `<span class="reply-to">回复 <b>${esc(r.reply_to_name)}</b></span>` : ''}
                <span>${fmtDateTime(r.created_at)}</span>${r.deleted ? '<span>已删除</span>' : ''}</div>
              ${r.deleted ? `<p class="c-body gone">${esc(r.author_name)} 的回复已删除</p>` : `<p class="c-body">${esc(r.content)}</p>`}
              <div class="c-act">
                ${!r.deleted ? `<button data-reply="${r.id}" data-name="${esc(r.author_name)}">回复</button>` : ''}
                ${!r.deleted && store.username === r.author_name ? `<button data-del="${r.id}">删除</button>` : ''}
              </div>
            </div>`).join('')}</div>` : ''}
        </div>`).join('') || '<p class="empty">还没有评论，写下第一条。</p>';

      // 楼内任何一条都能回复，传的是 reply_to_id（不是 parent_id）
      cEl.querySelectorAll('[data-reply]').forEach(b => b.onclick = () => {
        replyTo = +b.dataset.reply;
        replyToName = b.dataset.name || '';
        replying.hidden = false;
        replying.innerHTML = `<span>正在回复 <b>${esc(replyToName)}</b></span><button id="cancelReply">取消</button>`;
        document.getElementById('cancelReply').onclick = () => {
          replyTo = null; replyToName = ''; replying.hidden = true;
        };
        cText.focus();
      });
      cEl.querySelectorAll('[data-del]').forEach(b => b.onclick = async () => {
        if (!confirm('删除评论后会留下占位，回复仍然保留。确认？')) return;
        try { await api('/comments/' + b.dataset.del, { method: 'DELETE', auth: true }); toast('已删除'); loadComments(); } catch (e) { toast(e.message, true); }
      });
    } catch (e) { cEl.innerHTML = `<p class="empty">${esc(e.message)}</p>`; }
  }
  document.getElementById('cSend').onclick = async () => {
    if (!store.username) return openAuth('login', '评论需要先登录');
    const content = cText.value.trim();
    if (!content) return toast('评论不能为空', true);
    try {
      // 传 reply_to_id：服务端会自动推导所在楼层，
      // 保证「楼里不再起楼」——回复楼内任何一条都落在同一楼。
      const body = { content };
      if (replyTo) body.reply_to_id = replyTo;
      await api('/articles/' + art.id + '/comments', { method: 'POST', body, auth: true });
      cText.value = ''; document.getElementById('cNum').textContent = '0';
      replyTo = null; replyToName = ''; replying.hidden = true;
      toast('已发表'); loadComments();
    } catch (e) { toast(e.message, true); }
  };
  loadComments();
}

/* ================= 视图：写文章 / 编辑 ================= */
async function viewWrite(editId) {
  renderMast('write');
  let art = null;
  if (editId) { try { art = await api('/articles/' + editId); } catch (e) { toast(e.message, true); } }
  const isEdit = !!art;
  view.innerHTML = `<div class="wrap editor">
    <div>
      <h1 class="form-title">${isEdit ? '编辑文章' : '写一篇文章'}</h1>
      <p class="form-sub">${isEdit ? '编辑会整体覆盖这篇文章的内容，请确认每一项都填写正确。' : '标题与正文必填，摘要与标签可以留空。'}</p>
      ${store.username ? '' : '<div class="warn">发表文章需要先登录，请点击右上角「登录」。</div>'}
      <div class="field"><label for="fTitle">标题</label><input class="big" id="fTitle" type="text" placeholder="一句话说清这篇要讲什么" value="${esc(art ? art.title : '')}"></div>
      <div class="field"><label for="fPreview">摘要（可空）</label><input id="fPreview" type="text" placeholder="一到两句，列表里显示" value="${esc(art ? art.preview : '')}"></div>
      <div class="field"><label for="fTags">标签（逗号分隔，可空）</label><input id="fTags" type="text" placeholder="Go, 并发" value="${esc(art ? art.tags.join(', ') : '')}">
        <div class="tip">用逗号分隔多个标签，例如「Go, 并发」。重复的标签会自动合并。</div></div>
      <div class="field"><label for="fContent">正文</label><textarea id="fContent" placeholder="空行分段；纯文本，不渲染 HTML">${esc(art ? art.content : '')}</textarea>
        <div class="tip">正文以纯文本保存，读取时按空行分段，避免富文本带来的转义问题。</div></div>
      <div class="form-actions">
        <button class="solid" id="saveBtn">${isEdit ? '保存修改' : '发表文章'}</button>
        <button class="ghost" id="cancelBtn">取消</button>
        <span class="hint">发表后按创建时间倒序进入列表；删除是软删除，详情会返回 404。</span>
      </div>
    </div>
    <aside class="rail">
      <div class="card">
        <h4>提交校验<small>前端先挡一层</small></h4>
        <ul>
          <li><span>标题</span><em>必填</em></li>
          <li><span>正文</span><em>必填</em></li>
          <li><span>摘要</span><em>可空</em></li>
          <li><span>标签</span><em>可空</em></li>
        </ul>
        <p class="note">提交前请确认标题与正文已填写。</p>
      </div>
      <div class="card">
        <h4>写作提示<small>三条</small></h4>
        <ul>
          <li><span>先写结论，再写理由</span><em>—</em></li>
          <li><span>一个段落只说一件事</span><em>—</em></li>
          <li><span>删掉形容词，留下数字</span><em>—</em></li>
        </ul>
      </div>
    </aside>
  </div>`;
  const cancel = () => { location.hash = isEdit ? '#/article/' + art.id : '#/'; };
  document.getElementById('cancelBtn').onclick = cancel;
  document.getElementById('saveBtn').onclick = async () => {
    if (!store.username) return openAuth('login', '发表文章需要先登录');
    const title = document.getElementById('fTitle').value.trim();
    const content = document.getElementById('fContent').value.trim();
    const preview = document.getElementById('fPreview').value.trim();
    const tags = document.getElementById('fTags').value.split(/[,，]/).map(s => s.trim()).filter(Boolean);
    if (!title || !content) return toast('标题与正文不能为空', true);
    try {
      const body = { title, content, preview, tags };
      if (isEdit) {
        await api('/articles/' + art.id, { method: 'PUT', body, auth: true });
        toast('已保存'); location.hash = '#/article/' + art.id;
      } else {
        const created = await api('/articles', { method: 'POST', body, auth: true });
        toast('已发表'); location.hash = '#/article/' + created.id;
      }
    } catch (e) { toast(e.message, true); }
  };
}

/* ================= 视图：我的收藏 ================= */
async function viewFavorites() {
  renderMast('favorites');
  view.innerHTML = `<div class="wrap fav"><div>
    <div class="section-head"><h2>我的收藏</h2><small id="favCount"></small></div>
    <div class="fav-list" id="favList"><p class="empty">读取中…</p></div>
    </div><aside class="rail">
      <div class="card"><h4>关于收藏<small>仅自己可见</small></h4>
      <p class="note" style="margin:0">收藏只有你自己能看到，按收藏时间由近到远排列。作者删除的文章会自动从收藏列表消失。</p></div>
      <div class="card"><h4>重复操作<small>不会出错</small></h4>
      <p class="note" style="margin:0">重复收藏或重复取消都不会报错，结果始终一致。</p></div>
    </aside></div>`;
  if (!store.username) {
    document.getElementById('favList').innerHTML = `<p class="empty">登录后查看收藏。<br><br><button class="solid" id="goLogin">去登录</button></p>`;
    document.getElementById('goLogin').onclick = () => openAuth('login', '查看收藏需要先登录');
    return;
  }
  try {
    const data = await api('/users/me/favorites?page=1&page_size=10', { auth: true });
    document.getElementById('favCount').textContent = '共 ' + data.total + ' 篇';
    document.getElementById('favList').innerHTML = data.list.length ? data.list.map(a => `
      <article class="row">
        <div class="stamp"><b>${fmtDateShort(a.favorited_at)}</b>收藏于</div>
        <div><h3><a href="#/article/${a.id}">${esc(a.title)}</a></h3>
        <p class="preview">${esc(a.preview || '（无摘要）')}</p>
        <div class="meta"><span>${esc(a.author_name)}</span>${a.tags.map(t => `<span class="tag">${esc(t)}</span>`).join('')}</div></div>
        <div class="right"><div class="likes">${a.likes}</div><span>次赞</span></div>
      </article>`).join('') : '<p class="empty">还没有收藏。去读几篇，点一下收藏。</p>';
  } catch (e) { document.getElementById('favList').innerHTML = `<p class="empty">${esc(e.message)}</p>`; }
}

/* ================= 视图：用户主页 ================= */
async function viewProfile(id) {
  renderMast('');
  view.innerHTML = `<div class="wrap profile"><div id="pf"><p class="empty">读取中…</p></div>
    <aside class="rail"><div class="card"><h4>关于关注<small>公开可见</small></h4>
    <p class="note" style="margin:0">谁关注了谁、谁有多少粉丝，都是公开信息，未登录也能查看。登录后可以关注或取消关注这位作者。</p></div></aside></div>`;
  let u;
  try { u = await api('/users/' + id); } catch (e) { document.getElementById('pf').innerHTML = `<p class="empty">${esc(e.message)}</p>`; return; }
  const meId = (MOCK.users.find(x => x.username === store.username) || {}).id;
  let following = u.is_following;
  document.getElementById('pf').innerHTML = `
    <div class="profile-head">
      <div><h1>${esc(u.username)}</h1><p>第 ${u.id} 位作者 · 公开主页</p>
        <div class="profile-stats">
          <div><b>${u.following_count}</b><span>关注</span></div>
          <div><b>${u.follower_count}</b><span>粉丝</span></div>
        </div>
      </div>
      <button class="solid" id="followBtn" ${meId === u.id ? 'disabled style="opacity:.4;cursor:not-allowed"' : ''}>${meId === u.id ? '这是你自己' : (following ? '已关注' : '关注')}</button>
    </div>
    <div class="tabs">
      <button data-tab="following" class="${store.profileTab === 'following' ? 'on' : ''}">关注的人</button>
      <button data-tab="followers" class="${store.profileTab === 'followers' ? 'on' : ''}">粉丝</button>
    </div>
    <div class="people" id="people"><p class="empty">读取中…</p></div>`;
  const fb = document.getElementById('followBtn');
  if (fb && meId !== u.id) fb.onclick = async () => {
    if (!store.username) return openAuth('login', '关注需要先登录');
    const next = !following;
    try {
      const d = await api('/users/' + u.id + '/follow', { method: next ? 'POST' : 'DELETE', auth: true });
      following = d.following; fb.textContent = following ? '已关注' : '关注';
      u.follower_count += next ? 1 : -1; document.querySelectorAll('.profile-stats b')[1].textContent = u.follower_count;
      toast(following ? '已关注' : '已取消关注');
    } catch (e) { toast(e.message, true); }
  };
  const loadPeople = async (tab) => {
    store.profileTab = tab;
    document.querySelectorAll('.tabs button').forEach(b => b.classList.toggle('on', b.dataset.tab === tab));
    const data = await api('/users/' + u.id + '/' + tab + '?page=1&page_size=10').catch(() => ({ list: [] }));
    document.getElementById('people').innerHTML = data.list.length ? data.list.map(p => `
      <div class="person">
        <div class="id"><span class="avatar">${esc(p.username.slice(0, 1).toUpperCase())}</span>
          <div><div class="nm"><a href="#/user/${p.id}">${esc(p.username)}</a></div><div class="sm">${tab === 'followers' ? '关注了 TA' : 'TA 关注的人'} · ${fmtDate(p.followed_at)}</div></div></div>
        <a class="ghost" href="#/user/${p.id}">查看主页</a>
      </div>`).join('') : '<p class="empty">这里还没有人。</p>';
  };
  document.querySelectorAll('.tabs button').forEach(b => b.onclick = () => loadPeople(b.dataset.tab));
  loadPeople(store.profileTab);
}

/* ================= 视图：个人中心（自己） ================= */
// 六个页签对应的接口与说明。抽成配置，避免六段几乎相同的代码。
const ME_TABS = [
  { key: 'articles', label: '我的文章', api: '/users/me/articles', hint: '按发布时间倒序' },
  { key: 'likes', label: '我的点赞', api: '/users/me/likes', hint: '按点赞时间倒序' },
  { key: 'comments', label: '我的评论', api: '/users/me/comments', hint: '按最近评论时间倒序，同一篇文章只出现一次' },
  { key: 'favorites', label: '我的收藏', api: '/users/me/favorites', hint: '仅自己可见' },
];

async function viewMe() {
  if (!store.username) { openAuth('login', '请先登录'); location.hash = '#/'; return; }
  renderMast('');

  view.innerHTML = `<div class="wrap profile"><div id="me"><p class="empty">读取中…</p></div>
    <aside class="rail">
      <div class="card"><h4>关于个人中心<small>仅自己可见</small></h4>
      <p class="note" style="margin:0">这里能看到你发布的文章、点过赞和评论过的文章、收藏的内容，以及关注与粉丝。修改用户名后，历史文章与评论会自动显示新名字。</p></div>
    </aside></div>`;

  let me;
  try { me = await api('/users/me', { auth: true }); }
  catch (e) { document.getElementById('me').innerHTML = `<p class="empty">${esc(e.message)}</p>`; return; }

  document.getElementById('me').innerHTML = `
    <div class="profile-head">
      <div>
        <h1>${esc(me.username)}</h1>
        <p class="bio" id="meBio">${me.bio ? esc(me.bio) : '还没有填写个人简介'}</p>
        <div class="profile-stats">
          <div><b>${me.article_count}</b><span>文章</span></div>
          <div><b>${me.following_count}</b><span>关注</span></div>
          <div><b>${me.follower_count}</b><span>粉丝</span></div>
          <div><b>${me.like_count}</b><span>点赞</span></div>
          <div><b>${me.favorite_count}</b><span>收藏</span></div>
        </div>
      </div>
      <button class="ghost" id="editProfileBtn">编辑资料</button>
    </div>

    <div id="editPanel" hidden>
      <div class="field"><label for="meName">用户名</label>
        <input id="meName" type="text" value="${esc(me.username)}" placeholder="3–32 个字符">
        <div class="tip">改名后，你过去发布的文章与评论会自动显示新名字。</div></div>
      <div class="field"><label for="meBioInput">个人简介</label>
        <input id="meBioInput" type="text" value="${esc(me.bio)}" placeholder="一句话介绍自己，最多 200 字"></div>
      <div class="row2" style="margin-bottom:18px">
        <button class="solid" id="saveProfile">保存</button>
        <button class="ghost" id="cancelProfile">取消</button>
      </div>
    </div>

    <div class="tabs" id="meTabs">
      ${ME_TABS.map(t => `<button data-tab="${t.key}" class="${store.profileTab === t.key ? 'on' : ''}">${t.label}</button>`).join('')}
      <button data-tab="following" class="${store.profileTab === 'following' ? 'on' : ''}">我的关注</button>
      <button data-tab="followers" class="${store.profileTab === 'followers' ? 'on' : ''}">我的粉丝</button>
    </div>
    <div id="meList"><p class="empty">读取中…</p></div>`;

  // 编辑资料
  const panel = document.getElementById('editPanel');
  document.getElementById('editProfileBtn').onclick = () => { panel.hidden = !panel.hidden; };
  document.getElementById('cancelProfile').onclick = () => { panel.hidden = true; };
  document.getElementById('saveProfile').onclick = async () => {
    const username = document.getElementById('meName').value.trim();
    const bio = document.getElementById('meBioInput').value.trim();
    if (username.length < 3 || username.length > 32) return toast('用户名需为 3–32 个字符', true);
    if (bio.length > 200) return toast('简介最多 200 字', true);
    try {
      const updated = await api('/users/me', { method: 'PUT', auth: true, body: { username, bio } });
      // 改名后本地保存的用户名要同步，否则「我的文章」判断会失准
      store.username = updated.username;
      localStorage.setItem('zili_user', updated.username);
      toast('已保存');
      viewMe();
    } catch (e) { toast(e.message, true); }
  };

  // 页签
  document.querySelectorAll('#meTabs button').forEach(b => b.onclick = () => {
    store.profileTab = b.dataset.tab;
    document.querySelectorAll('#meTabs button').forEach(x => x.classList.toggle('on', x === b));
    loadMeTab(b.dataset.tab);
  });
  loadMeTab(store.profileTab);
}

async function loadMeTab(tab) {
  const box = document.getElementById('meList');
  box.innerHTML = '<p class="empty">读取中…</p>';

  if (tab === 'following' || tab === 'followers') {
    const data = await api('/users/me/' + tab + '?page=1&page_size=10', { auth: true })
      .catch(() => ({ list: [] }));
    box.innerHTML = data.list.length ? data.list.map(p => `
      <div class="person">
        <div class="id"><span class="avatar">${esc(p.username.slice(0, 1).toUpperCase())}</span>
          <div><div class="nm"><a href="#/user/${p.id}">${esc(p.username)}</a></div>
          <div class="sm">${tab === 'followers' ? '关注了你' : '你关注的人'} · ${fmtDate(p.followed_at)}</div></div></div>
        <a class="ghost" href="#/user/${p.id}">查看主页</a>
      </div>`).join('') : `<p class="empty">${tab === 'followers' ? '还没有粉丝。' : '还没有关注任何人。'}</p>`;
    return;
  }

  const conf = ME_TABS.find(t => t.key === tab);
  if (!conf) return;

  const data = await api(conf.api + '?page=1&page_size=10', { auth: true })
    .catch(e => { box.innerHTML = `<p class="empty">${esc(e.message)}</p>`; return null; });
  if (!data) return;

  if (!data.list.length) {
    const emptyText = {
      articles: '还没有发表文章。',
      likes: '还没有点赞过文章。',
      comments: '还没有评论过文章。',
      favorites: '还没有收藏文章。',
    }[tab];
    box.innerHTML = `<p class="empty">${emptyText}</p>`;
    return;
  }

  box.innerHTML = `<p class="note" style="margin:0 0 10px">共 ${data.total} 篇 · ${conf.hint}</p>` +
    data.list.map(a => `
      <article class="row">
        <div class="stamp"><b>${fmtDateShort(a.favorited_at || a.created_at)}</b></div>
        <div><h3><a href="#/article/${a.id}">${esc(a.title)}</a></h3>
        <p class="preview">${esc(a.preview || '（无摘要）')}</p>
        <div class="meta"><span>${esc(a.author_name)}</span>${a.tags.map(t => `<span class="tag">${esc(t)}</span>`).join('')}</div></div>
        <div class="right"><div class="likes">${a.likes}</div><span>次赞</span></div>
      </article>`).join('');
}

/* ================= 视图：通知中心 ================= */
async function viewNotifications() {
  if (!store.username) { openAuth('login', '请先登录'); location.hash = '#/'; return; }
  renderMast('');

  view.innerHTML = `<div class="wrap profile"><div>
    <div class="section-head"><h2>通知</h2><small id="notifyCount"></small></div>
    <div class="tools" style="padding:12px 0">
      <button class="chip on" data-only="0">全部</button>
      <button class="chip" data-only="1">未读</button>
      <button class="ghost" id="readAllBtn" style="margin-left:auto">全部标记已读</button>
    </div>
    <div id="notifyList"><p class="empty">读取中…</p></div>
  </div>
  <aside class="rail"><div class="card"><h4>关于通知<small>每 30 秒刷新</small></h4>
    <p class="note" style="margin:0">有人评论你的文章、回复你的评论、点赞你的文章或关注你时，会在这里看到。顶栏的铃铛会显示未读数。</p></div></aside></div>`;

  let unreadOnly = false;

  const load = async () => {
    const qs = new URLSearchParams({ page: 1, page_size: 20 });
    if (unreadOnly) qs.set('unread_only', '1');
    try {
      const d = await api('/notifications?' + qs.toString(), { auth: true });
      document.getElementById('notifyCount').textContent =
        d.unread_count > 0 ? `${d.unread_count} 条未读` : '全部已读';

      // 同步顶栏红点
      if (d.unread_count !== store.unread) { store.unread = d.unread_count; renderMast(''); }

      document.getElementById('notifyList').innerHTML = d.list.length ? d.list.map(n => `
        <div class="notify ${n.read ? '' : 'unread'}" data-id="${n.id}">
          <div class="n-head">
            <b>${esc(n.actor_name)}</b>
            <span>${notifyText(n)}</span>
            <span class="n-time">${fmtDateTime(n.created_at)}</span>
          </div>
          ${n.comment_preview ? `<p class="n-preview">「${esc(n.comment_preview)}」</p>` : ''}
          <div class="n-act">
            ${n.article_id ? `<a class="link-btn" href="#/article/${n.article_id}">查看原文</a>` : ''}
            ${n.read ? '' : `<button class="link-btn" data-read="${n.id}">标为已读</button>`}
          </div>
        </div>`).join('') : '<p class="empty">暂时没有通知。</p>';

      document.querySelectorAll('[data-read]').forEach(b => b.onclick = async (ev) => {
        ev.stopPropagation();
        try {
          await api('/notifications/' + b.dataset.read + '/read', { method: 'PUT', auth: true });
          load();
        } catch (e) { toast(e.message, true); }
      });
    } catch (e) {
      document.getElementById('notifyList').innerHTML = `<p class="empty">${esc(e.message)}</p>`;
    }
  };

  document.querySelectorAll('.tools .chip').forEach(b => b.onclick = () => {
    document.querySelectorAll('.tools .chip').forEach(x => x.classList.toggle('on', x === b));
    unreadOnly = b.dataset.only === '1';
    load();
  });
  document.getElementById('readAllBtn').onclick = async () => {
    try {
      await api('/notifications/read-all', { method: 'PUT', auth: true });
      toast('已全部标记为已读');
      load();
    } catch (e) { toast(e.message, true); }
  };

  load();
}

// notifyText 把通知类型翻译成一句人话。
function notifyText(n) {
  const t = n.article_title ? `《${esc(n.article_title)}》` : '';
  switch (n.type) {
    case 'comment': return `评论了你的文章${t}`;
    case 'reply': return `回复了你的评论${t}`;
    case 'like': return `点赞了你的文章${t}`;
    case 'follow': return '关注了你';
    default: return '有新动态';
  }
}

/* ================= 视图：汇率 ================= */
async function viewFx() {
  renderMast('fx');
  // 下拉选项显示「中文名 代码」，只显示缩写的话普通用户看不懂。
  const opts = (sel) => CURRENCIES.map(c => `<option value="${c}" ${c === sel ? 'selected' : ''}>${ccyLabel(c)}</option>`).join('');
  view.innerHTML = `<div class="wrap fx"><div class="fx-grid">
    <section class="fx-panel">
      <h1>汇率换算</h1>
      <p class="lead">输入金额，选择源币种与目标币种，即可按最新汇率换算。数据每小时从欧洲央行同步一次，以美元为基准，因此非美元之间的币种对可能查不到。</p>
      <div class="convert">
        <div class="field-sm"><label for="fxFrom">源币种</label><select id="fxFrom">${opts('USD')}</select></div>
        <div class="field-sm"><label for="fxTo">目标币种</label><select id="fxTo">${opts('CNY')}</select></div>
      </div>
      <div class="amount-row">
        <div class="field-sm"><label for="fxAmount">金额</label><input id="fxAmount" type="text" inputmode="decimal" value="100"></div>
        <button class="solid" id="fxGo">换算</button>
      </div>
      <div class="result" id="fxResult">
        <span class="lbl">换算结果</span>
        <b id="fxOut">—</b>
        <small id="fxMeta">输入金额后点「换算」</small>
      </div>
      <p class="note">同一币种之间无需换算；金额需为非负数；若查不到该币种对，说明当前数据源未提供这组汇率。</p>
    </section>
    <section>
      <div class="section-head"><h2>最新汇率</h2><small id="rateCount"></small></div>
      <div class="cur-filter"><span style="font-size:12px;color:var(--ink-3)">源币种</span><button class="chip on" data-from="">全部</button>
        ${['USD', 'EUR', 'CNY'].map(c => `<button class="chip" data-from="${c}">${ccyName(c)}</button>`).join('')}</div>
      <div class="rates-table" id="rates"><p class="empty">读取中…</p></div>
    </section>
  </div></div>`;
  const from = document.getElementById('fxFrom'), to = document.getElementById('fxTo'), amt = document.getElementById('fxAmount');
  document.getElementById('fxGo').onclick = async () => {
    const out = document.getElementById('fxOut'), meta = document.getElementById('fxMeta');
    try {
      const d = await api('/exchange-rates/convert?from=' + from.value + '&to=' + to.value + '&amount=' + encodeURIComponent(amt.value.trim()));
      out.textContent = d.result + ' ' + (ccyName(d.to_currency) || d.to_currency);
      meta.textContent = '1 ' + (ccyName(d.from_currency) || d.from_currency) + ' = ' + d.rate + ' ' + (ccyName(d.to_currency) || d.to_currency) + '　汇率日期 ' + fmtDateTime(d.rate_date);
    } catch (e) { out.textContent = '—'; meta.textContent = e.message; toast(e.message, true); }
  };
  let rateFrom = '';
  const loadRates = async () => {
    const qs = new URLSearchParams({ page: 1, page_size: 12 });
    if (rateFrom) qs.set('from', rateFrom);
    try {
      const d = await api('/exchange-rates?' + qs.toString());
      document.getElementById('rateCount').textContent = '共 ' + d.total + ' 条';
      document.getElementById('rates').innerHTML = d.list.length ? `<table>
        <colgroup><col style="width:26%"><col style="width:26%"><col style="width:26%"><col style="width:22%"></colgroup>
        <thead><tr><th>源</th><th>目标</th><th style="text-align:right">汇率</th><th style="text-align:right">日期</th></tr></thead>
        <tbody>${d.list.map(r => `<tr><td class="ccy"><b>${esc(ccyName(r.from_currency) || r.from_currency)}</b><small>${esc(r.from_currency)}</small></td><td class="ccy"><b>${esc(ccyName(r.to_currency) || r.to_currency)}</b><small>${esc(r.to_currency)}</small></td>
          <td class="num">${esc(r.rate)}</td><td class="num" style="color:var(--ink-3)">${fmtDateShort(r.date)}</td></tr>`).join('')}</tbody></table>`
        : '<p class="empty">没有匹配的汇率记录。</p>';
    } catch (e) { document.getElementById('rates').innerHTML = `<p class="empty">${esc(e.message)}</p>`; }
  };
  document.querySelectorAll('.cur-filter .chip').forEach(b => b.onclick = () => {
    document.querySelectorAll('.cur-filter .chip').forEach(x => x.classList.remove('on')); b.classList.add('on');
    rateFrom = b.dataset.from; loadRates();
  });
  loadRates();
  document.getElementById('fxGo').click();
}

/* ================= 登录 / 注册 ================= */
let authMode = 'login';
function openAuth(mode, note) {
  authMode = mode || 'login';
  const dlg = document.getElementById('authDialog');
  document.getElementById('authTitle').textContent = authMode === 'register' ? '注册' : '登录';
  document.getElementById('authSub').textContent = note || (authMode === 'register' ? '注册成功会直接返回 token，不需要再登录一次。' : '登录后可以点赞、收藏、评论与关注。');
  document.querySelectorAll('.auth-tabs button').forEach(b => b.classList.toggle('on', b.dataset.authTab === authMode));
  document.getElementById('authSubmit').textContent = authMode === 'register' ? '注册并登录' : '登录';
  document.getElementById('authErr').hidden = true;
  document.getElementById('au').value = store.username || '';
  document.getElementById('ap').value = '';
  if (!dlg.open) dlg.showModal();
  setTimeout(() => document.getElementById('au').focus(), 60);
}
document.querySelectorAll('.auth-tabs button').forEach(b => b.onclick = (e) => {
  e.preventDefault(); authMode = b.dataset.authTab;
  document.getElementById('authTitle').textContent = authMode === 'register' ? '注册' : '登录';
  document.getElementById('authSubmit').textContent = authMode === 'register' ? '注册并登录' : '登录';
  document.querySelectorAll('.auth-tabs button').forEach(x => x.classList.toggle('on', x === b));
  document.getElementById('authErr').hidden = true;
});
document.getElementById('authClose').onclick = (e) => { e.preventDefault(); document.getElementById('authDialog').close(); };
document.getElementById('authSubmit').onclick = async (e) => {
  e.preventDefault();
  const username = document.getElementById('au').value.trim();
  const password = document.getElementById('ap').value;
  const errEl = document.getElementById('authErr');
  const fail = (m) => { errEl.textContent = m; errEl.hidden = false; };
  if (username.length < 3) return fail('用户名至少 3 个字符');
  if (password.length < 6) return fail('密码至少 6 个字符');
  try {
    const d = await api('/auth/' + authMode, { method: 'POST', body: { username, password } });
    store.token = d.token; store.username = username;
    localStorage.setItem('zili_token', d.token); localStorage.setItem('zili_user', username);
    document.getElementById('authDialog').close();
    toast(authMode === 'register' ? '注册成功，已登录' : '已登录');
    startUnreadPolling();   // 登录后开始轮询未读数
    route();
  } catch (err) { fail(err.message); }
};
document.getElementById('authDialog').addEventListener('cancel', (e) => { e.preventDefault(); });

/* ================= 设置 ================= */
const gearBtn = document.getElementById('gearBtn'), pop = document.getElementById('settingsPop');
gearBtn.onclick = () => {
  pop.classList.toggle('open');
  document.getElementById('apiBase').value = BASE;
  document.getElementById('forceMock').checked = FORCE_MOCK;
};
document.getElementById('saveSettings').onclick = () => {
  BASE = document.getElementById('apiBase').value.trim() || DEFAULT_BASE;
  FORCE_MOCK = document.getElementById('forceMock').checked;
  localStorage.setItem('zili_cfg', JSON.stringify({ base: BASE, mock: FORCE_MOCK }));
  MODE = FORCE_MOCK ? 'mock' : 'detecting';
  pop.classList.remove('open'); toast('已保存，正在重试连接'); route();
};
document.getElementById('resetSettings').onclick = () => {
  BASE = DEFAULT_BASE; FORCE_MOCK = false;
  localStorage.removeItem('zili_cfg'); MODE = 'detecting';
  pop.classList.remove('open'); toast('已恢复默认'); route();
};
document.addEventListener('click', (e) => {
  if (!pop.classList.contains('open')) return;
  if (pop.contains(e.target) || e.target.closest('#gearBtn')) return;
  pop.classList.remove('open');
});

/* ================= 路由 ================= */
function parseHash() {
  const h = location.hash.replace(/^#/, '') || '/';
  const [pathPart, queryPart] = h.split('?');
  const q = new URLSearchParams(queryPart || '');
  const seg = pathPart.split('/').filter(Boolean);
  return { seg, q };
}
async function route() {
  const { seg, q } = parseHash();
  document.getElementById('settingsPop').classList.remove('open');
  if (seg.length === 0) {
    if (q.get('tag')) { store.list.tag = q.get('tag'); store.list.page = 1; }
    return viewHome();
  }
  if (seg[0] === 'article') return viewArticle(seg[1]);
  if (seg[0] === 'edit') return viewWrite(seg[1]);
  if (seg[0] === 'write') return viewWrite(null);
  if (seg[0] === 'favorites') return viewFavorites();
  if (seg[0] === 'user') return viewProfile(seg[1]);
  if (seg[0] === 'me') return viewMe();
  if (seg[0] === 'notifications') return viewNotifications();
  if (seg[0] === 'fx') return viewFx();
  location.hash = '#/';
}
window.addEventListener('hashchange', route);
window.addEventListener('DOMContentLoaded', () => {
  document.getElementById('apiBase').value = BASE;
  // 已登录时启动未读数轮询，刷新页面后红点也能恢复
  if (store.token) startUnreadPolling();
  route();
});
