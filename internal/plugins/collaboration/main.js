import { serve } from '/runtime/block-sdk.js';

let english = false;
serve((method, params) => {
  if (method === 'plugin.initialize') {
    english = String(params.locale).startsWith('en');
    return { ready: true };
  }
  if (method !== 'plugin.render') return {};
  const tr = (zh, en) => english ? en : zh;
  return { page: {
    title: tr('协同工作', 'Collaboration'),
    cards: [{ id: 'sharing', title: tr('共享笔记', 'Share a note'), items: [{ kind: 'kv', rows: [
      { label: tr('发起邀请', 'Invite'), value: tr('打开笔记，选择右上角的「工具 → 协同工作」', 'Open a note and choose Tools → Collaboration') },
      { label: tr('结束共享', 'Stop sharing'), value: tr('右键点击笔记，选择「结束协同」', 'Right-click the note and choose End Sharing') },
    ] }] }],
  } };
});
