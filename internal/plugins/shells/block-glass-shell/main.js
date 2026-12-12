import { serve, callHost } from '/runtime/block-sdk.js';

let english = false;
serve((method, params = {}) => {
  if (params.locale) english = params.locale.toLowerCase().startsWith('en');
  switch (method) {
    case 'plugin.initialize':
      callHost('host.ui.set_theme_skin', { id: 'lustre-glass', enabled: true });
      return { ready: true };
    case 'plugin.render':
      return { page: {
        title: english ? 'Lustre Glass' : '澄光玻璃',
        cards: [{
          id: 'appearance', title: english ? 'Appearance' : '界面风格',
          items: [{ kind: 'kv', rows: english ? [
            { label: 'Layout', value: 'Floating panels' },
            { label: 'Transparency', value: 'Follows system and accessibility settings' },
          ] : [
            { label: '布局', value: '悬浮面板' },
            { label: '透明效果', value: '跟随系统和辅助功能设置' },
          ] }],
        }],
      } };
    case 'plugin.event':
      return { handled: params.event === 'locale.changed' };
    case 'plugin.shutdown':
      return { ok: true };
    default:
      throw new Error(english ? 'Unsupported action' : '不支持的操作');
  }
});
