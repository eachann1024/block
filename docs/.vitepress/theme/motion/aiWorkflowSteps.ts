export interface WorkflowStepMeta {
  id: string;
  num: string;
  startSec: number;
  endSec: number;
  zh: string;
  en: string;
  descZh: string;
  descEn: string;
}

export const SCENE_WIDTH = 960;
export const SCENE_HEIGHT = 540;
export const SCENE_FPS = 60;
export const TOTAL_DURATION_SEC = 12.77;
export const REDUCED_MOTION_PREVIEW_SEC = 11.4;

export const WORKFLOW_STEPS: WorkflowStepMeta[] = [
  {
    id: "copy",
    num: "01",
    startSec: 0.0,
    endSec: 2.4,
    zh: "复制 AI 提示词",
    en: "Copy AI Prompt",
    descZh: "一键复制 2.9 KB 离线自包含提示词（与 App 商店一致）",
    descEn: "One click copies the 2.9 KB offline self-contained prompt",
  },
  {
    id: "prompt",
    num: "02",
    startSec: 2.4,
    endSec: 6.36,
    zh: "发给任意 AI",
    en: "Send to Any AI",
    descZh: "粘贴提示词并写下需求，无需 Git 或命令行即出完整代码",
    descEn: "Paste with your idea — any AI outputs paste-ready plugin code",
  },
  {
    id: "verify",
    num: "03",
    startSec: 6.36,
    endSec: 9.49,
    zh: "粘贴一键安装",
    en: "Paste to Install",
    descZh: "复制 AI 回复粘贴到 Block 应用商店，自动拆盘落入沙盒",
    descEn: "Paste the AI reply into Block App Store to unpack automatically",
  },
  {
    id: "run",
    num: "04",
    startSec: 9.49,
    endSec: 12.77,
    zh: "默认启用即生效",
    en: "Live in Block",
    descZh: "首次安装默认启用，支持 3 GiB 堆外内存与零拷贝大文件流",
    descEn: "Auto-enabled on install with 3 GiB off-heap & zero-copy streams",
  },
];
