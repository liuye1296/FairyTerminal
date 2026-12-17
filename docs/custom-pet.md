# 自定义桌面宠物规范

FairyTerminal 支持像自定义主题一样，通过标准文件夹导入自定义桌面宠物。

## 1. 文件夹结构

每个宠物是一个独立文件夹，内部至少包含清单文件 `pet.json` 和待机素材（`idle`）：

```text
my-cat/
├── pet.json          # 必须：宠物清单文件
├── idle.webp         # 必须：待机动画或静态图
├── working.gif       # 可选：忙碌状态
├── waiting.png       # 可选：等待确认状态
├── done.webp         # 可选：完成庆祝状态
├── error.webp        # 可选：出错状态
├── press.webp        # 可选：点击回应状态
└── sleep.webp        # 可选：休眠状态
```

> 只需提供 `idle`，未配置的其他状态会自动回退显示 `idle`。

## 2. 支持的素材格式

- **动画 WebP**（推荐，体积小、支持透明通道）
- **GIF**（支持动态与静态）
- **静态 WebP / PNG**（支持透明通道）

宠物在窗口中的高度会根据 `idle` 素材的原始宽高比自动计算，无需手动填写尺寸。

## 3. `pet.json` 字段说明

```json
{
  "name": "橘猫小助手",
  "author": "your-name",
  "clips": {
    "idle": "idle.webp",
    "working": "working.gif",
    "waiting": "waiting.png",
    "done": "done.webp",
    "error": "error.webp",
    "press": "press.webp",
    "sleep": "sleep.webp"
  },
  "lines": {
    "working": ["正在努力干活中…", "别急，马上就好喵~"],
    "waiting": ["主人，这里需要确认一下喵"],
    "done": ["搞定啦！求摸头~"],
    "error": ["喵呜，好像出错了"],
    "sleep": ["好困……先打个盹。"],
    "wake": ["唔……我醒了喵！"]
  },
  "timing": {
    "cheerSeconds": 4,
    "dozeSeconds": 300,
    "pressSeconds": 5,
    "bubbleSeconds": 4
  }
}
```

### 字段说明

- `name`（可选）：设置页显示的宠物名称，不填时使用文件夹名称。
- `author`（可选）：作者信息。
- `clips`（必填）：各状态对应的相对素材路径（禁止绝对路径或 `..` 越出宠物目录）。
  - 支持的状态键：`idle`（必填）、`working`、`waiting`、`done`、`error`、`press`、`sleep`。
- `lines`（可选）：各状态切换时头顶气泡随机展示的文案列表。
  - 支持的状态键：`idle`、`working`、`waiting`、`done`、`error`、`press`、`sleep` 以及从休眠被点击唤醒时的 `wake`。
- `timing`（可选）：阶段时长（单位：秒），省略或 `<= 0` 时使用默认值：
  - `cheerSeconds`：任务完成后的庆祝时长（默认 `4`）
  - `dozeSeconds`：平静多久后进入休眠（默认 `300`）
  - `pressSeconds`：点击回应动画播放时长（默认 `5`）
  - `bubbleSeconds`：头顶文案气泡停留时长（默认 `4`）

## 4. 导入与使用方式

1. **通过设置界面导入**：打开「设置 → 宠物」，点击右上角 **「导入宠物…」**，选择包含 `pet.json` 的文件夹。导入后会自动校验并复制到 `~/.fairyterminal/pets/<文件夹名>/`，直接在宠物卡片列表中点击即可切换。
2. **手动放入本地目录**：直接将宠物文件夹放入 `~/.fairyterminal/pets/` 目录，重新打开设置即可选择，或在 `~/.fairyterminal/config.json` 中设置 `"pet": "<文件夹名>"`。
