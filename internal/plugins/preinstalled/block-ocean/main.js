import { callHost, serve } from '/runtime/block-sdk.js';

const COAST = 'ocean-coast';
const SALT = 'ocean-salt';
const COLORS = ['ocean-blue', 'ocean-green', 'ocean-clay'];
const copy = {
  zh: {
    title: '海洋', style: '主题样式', coast: '搭配海景', plain: '纯色海洋',
    accent: '强调色', colors: ['海洋蓝', '青野绿', '陶土橙'],
    appearance: '外观与字体', choose: '界面配色选「海盐蓝」',
    palette: '界面配色', follow: '跟随应用', salt: '海盐蓝',
    controls: '插件管理', elements: '当前主题的界面元素',
    sidebar: '侧栏装饰动画', motion: '简约或舒缓',
    blocked: '请在「插件管理 → 主题」中开启海洋，选择「优先使用」。',
    apply: '应用海洋', failed: '无法切换主题，请重试。',
  },
  en: {
    title: 'Ocean', style: 'Style', coast: 'With scenery', plain: 'Colors only',
    accent: 'Accent color', colors: ['Ocean', 'Meadow', 'Clay'],
    appearance: 'Appearance & Fonts', choose: 'Color palette > Sea Salt Blue',
    palette: 'Color palette', follow: 'Use app colors', salt: 'Sea Salt Blue',
    controls: 'Plugin Controls', elements: 'Active theme elements',
    sidebar: 'Sidebar Decoration', motion: 'Minimal or Calm',
    blocked: 'In Plugin Controls > Themes, enable Ocean and select Prefer.',
    apply: 'Apply Ocean', failed: 'Could not apply Ocean. Please try again.',
  },
};
let t = copy.zh;
let color = COLORS[0];
let uiVersion = 0;
let coast = COAST;

function setLocale(locale) {
  t = String(locale).toLowerCase().startsWith('en') ? copy.en : copy.zh;
}

function currentSkin(initial = false) {
  const skin = callHost('host.ui.theme_skin_state', {});
  uiVersion = skin.ui_version || 0;
  if (initial) loadChoices();
  if (skin.id === COAST || skin.id === SALT) coast = skin.id;
  if (COLORS.includes(skin.id)) color = skin.id;
  return skin;
}

function loadChoices() {
  try {
    const saved = callHost('host.storage.get', { key: 'choices' })?.value;
    if (saved?.coast === SALT && uiVersion >= 2) coast = SALT;
    if (COLORS.includes(saved?.color)) color = saved.color;
  } catch { /* Older hosts can keep the active preset alone. */ }
}

function apply(id) {
  const skin = callHost('host.ui.set_theme_skin', { id, enabled: true });
  if (skin.enabled) {
    if (COLORS.includes(skin.id)) color = skin.id;
    if (skin.id === COAST || skin.id === SALT) coast = skin.id;
    try {
      callHost('host.storage.set', { key: 'choices', value: { coast, color } });
    } catch { /* The selected theme still works without persistent storage. */ }
  }
  return skin;
}

function settings(skin, status = '') {
  const scenic = skin.id === COAST || skin.id === SALT;
  const style = scenic ? 'coast' : 'plain';
  const items = [{
    kind: 'segmented', id: 'style', label: t.style, value: style,
    options: [{ value: 'coast', label: t.coast }, { value: 'plain', label: t.plain }],
  }];
  const values = { style };
  if (scenic) {
    if (uiVersion >= 2) {
      values.palette = skin.id;
      items.push({ kind: 'segmented', id: 'palette', label: t.palette, value: skin.id,
        options: [{ value: COAST, label: t.follow }, { value: SALT, label: t.salt }] });
    }
    items.push({ kind: 'kv', rows: [
      uiVersion ? { label: t.controls, value: t.elements } : { label: t.appearance, value: t.choose },
      { label: t.sidebar, value: t.motion },
    ] });
  } else {
    items.push({
      kind: 'segmented', id: 'color', label: t.accent, value: color,
      options: COLORS.map((value, i) => ({ value, label: t.colors[i] })),
    });
  }
  return {
    page: {
      title: t.title, status, cards: [{ id: 'ocean', items }],
      header_actions: skin.enabled ? [] : [{ id: 'apply', label: t.apply, variant: 'primary' }],
    },
    values: scenic ? values : { style, color },
  };
}

serve((method, params = {}) => {
  switch (method) {
    case 'plugin.initialize': {
      setLocale(params.locale);
      const skin = currentSkin(true);
      // Block retains the preset ID when a disabled plugin is enabled again.
      if (!skin.enabled) apply(skin.id || COAST);
      return { ready: true };
    }
    case 'plugin.render': {
      const skin = currentSkin();
      const values = params.values || {};
      // Block can send just the edited control, including after a page reload.
      const plain = values.style === 'plain' || (values.style === undefined && COLORS.includes(skin.id));
      const selected = uiVersion >= 2 && [COAST, SALT].includes(values.palette) ? values.palette : coast;
      const next = plain ? (COLORS.includes(values.color) ? values.color : color) : selected;
      if (next === skin.id) return settings(skin);
      try {
        const updated = apply(next);
        return updated.enabled ? settings(updated) : settings(skin, t.blocked);
      } catch {
        return settings(skin, t.failed);
      }
    }
    case 'plugin.action': {
      const skin = currentSkin();
      if (params.action_id === 'apply') {
        try {
          const updated = apply(skin.id);
          if (!updated.enabled) return { ok: false, ...settings(skin, t.blocked) };
          return { ok: true, ...settings(updated) };
        } catch {
          return { ok: false, status: t.failed, ...settings(skin, t.failed) };
        }
      }
      return { ok: false, ...settings(skin) };
    }
    case 'plugin.event':
      if (params.event === 'locale.changed') setLocale(params.locale);
      return { handled: params.event === 'locale.changed' };
    case 'plugin.shutdown':
      return { ok: true };
    default:
      throw new Error(t.failed);
  }
});
