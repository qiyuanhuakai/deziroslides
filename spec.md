# DeziroSlides 技术规格说明书 (SPEC)

- **文档版本**：v2.2（与数据 Schema 版本独立演进）
- **数据 Schema 版本**：`1.0.0`（规范文件：[schema/deziro.schema.json](schema/deziro.schema.json)，[一致性用例](schema/conformance-tests/steps.json)）
- **应用名称**：DeziroSlides
- **项目文件格式**：`.deziro.json`
- **目标平台**：Windows（主，WebView2 + Direct3D 11）、Linux（适配，WebKitGTK + Vulkan）
- **核心定位**：面向算法原理（尤其是生物信息学基因组组装算法）讲解的**单画布分步动画演示编辑器**，融合 **HTML/2.5D 类 3D 可自定义分步动画**、**PPT 级可视化排版与放映控制**，以及 **MCP + `mygo-automation` + Skill 协同**。

---

## 1. 产品目标与核心原则

### 1.1 解决的痛点
1. **代码流工具（Manim / Slidev）**：动画表现力强，但手动微调文本框位置、字形字号、局部排版极其痛苦；Manim Slides 导出 PPT 为内置视频，演讲卡顿且无法真正实现可控的分步倒放。
2. **GUI 流工具（PowerPoint / Keynote）**：手动排版与演讲者视图体验极佳，但面对几十步的算法推演（如 Read 切分 k-mer、De Bruijn 图构建、欧拉路径遍历）制作成本极高，且修改前置步骤的样式难以自动同步后续步骤。

### 1.2 核心设计原则
- **分步动画为第一公民（Step-First）**：一切演示逻辑围绕“**按步触发、步内编排、双向可逆**”构建。每个 Step 严格定义一次状态过渡，播放完毕自动停驻，支持随时无损倒退与任意步跳转。
- **轻量类 3D 表现力（2.5D / CSS 3D）**：基于 GPU 加速的 CSS 3D 透视变换与景深分层，实现卡片翻转、序列层叠、画布倾斜俯视等动效，同时保证单文件 HTML 导出体积轻量、易于跨平台适配。
- **PPT 级专业放映体验**：提供双屏演讲者视图、演讲备注、计时器、虚拟激光笔、画笔批注、黑屏/白屏切出与任意步跳转。
- **充分榨干 MyGo 原生能力**：多窗口管理、系统弹窗、防息屏、菜单、剪贴板、GPU 原生控台、无头单测及 Agent 视觉自检全部复用 MyGo 内置模块，**零自写跨平台原生 API**。
- **原子图元，拒绝黑盒**：不封装写死的“生信专用组件”，提供高度灵活的原子图元与可编程动画原语。
- **全栈宽松开源协议（MIT / BSD / Apache-2.0 / ISC）**：核心依赖全部选用无传染性的宽松开源库。

---

## 2. 系统架构与 MyGo 能力复用

DeziroSlides 采用 **MyGo (Native UI + Webview)** 单进程混合架构，Go 后端作为文档与放映状态的唯一真相源（Single Source of Truth）。

| 模块 | 实现载体 | 复用的 MyGo / 框架能力 |
| :--- | :--- | :--- |
| **多窗口与系统能力** | **MyGo 内置模块** | 多窗口管理（主控台 + 演讲者视图窗 + 投影仪全屏窗）、`DialogModule`（文件打开/保存/导出）、`Menu`、`Clipboard`、`mygo.Power.KeepAwake`（演讲防息屏）。 |
| **编辑器外壳控台** | **MyGo Native + `deziro-ui`** | GPU 渲染的顶部工具栏、右侧属性与动画检视器、底部步骤时间轴与备注编辑区；通过 `ui.Signal` 读取 Go 状态并提交编辑命令。 |
| **无限单画布与动画** | **Webview (React + `deziro-ui`)** | 画布内浮动样式条与 Native 端共享同一套 `deziro-ui` 主题配方；承载富文本、SVG 锚点连线、CSS 3D 分层与分步动画引擎（同时复用于离线 HTML 导出）。 |
| **核心状态机** | **Go (`internal/store`)** | 维护 `Base + Step Ops` 状态树、Step 编译校验、事务与 Undo/Redo 栈、引用完整性校验、`.deziro.json` 持久化、双屏放映指令广播；通过 `mygo.Bind` 自动生成强类型 TS 客户端。 |
| **Agent 协同与自检** | **内嵌 MCP + `mygo-automation`** | MCP 负责带乐观锁与原子事务的文档编辑命令；视觉自检截图与界面操控直接复用 `mygo-automation`（`screenshot` / `snapshot -i`）。 |
| **测试与未来扩展** | **MyGo 插件** | `ui.NewTester` 用于 Go 侧无窗口 UI 单元测试；预留 `ui.Recorder`（GPU 硬件编码）作为未来高清视频导出扩展口。 |

---

## 3. 开源组件选型清单（MIT / BSD / Apache-2.0 / ISC）

| 功能模块 | 推荐开源库 | 开源协议 | 替代的自研工作量 |
| :--- | :--- | :---: | :--- |
| **分步与类 3D 动画引擎** | **`animejs` (v4)** | **MIT** | 原生支持 `Timeline`、`reverse()` 倒放、`seek()`、`stagger()`、SVG 路径描边（`svg.createDrawable`）及 CSS 3D 属性补间。 |
| **画布拖拽 / 缩放 / 吸附** | **`react-moveable` (`daybrush/moveable`)** | **MIT** | 开箱即用支持 8 向缩放、旋转、多选框选、智能对齐参考线（Snapping）。 |
| **画布双击富文本编辑** | **`@tiptap/react`** | **MIT** | 画布内 `text` / `shape` 元素的原地富文本编辑（局部碱基变色、加粗、字号）。 |
| **节点间智能曲线连线** | **`perfect-arrows`** | **MIT** | 根据两个图元的包围盒自动计算弧线、切角与箭头方向。 |
| **图自动布局（供 Agent）** | **`@dagrejs/dagre`** + **`d3-force`** | **MIT / ISC** | 前者负责 De Bruijn 图/DAG 分层布局，后者负责复杂网络防重叠力导向布局。 |
| **数学公式渲染** | **`katex`** | **MIT** | 极速渲染动态规划递推式与概率公式。 |
| **HTML / Markdown 净化** | **`dompurify`** | **Apache-2.0 / MPL-2.0** | 过滤富文本与 Markdown 渲染结果，防止导出 HTML 的 XSS 风险。 |
| **Go 内嵌 MCP Server** | **`github.com/modelcontextprotocol/go-sdk`** 或 **`github.com/mark3labs/mcp-go`** | **MIT** | 注册 MCP Tool，原生支持 `stdio` 与 `HTTP/SSE`。 |
| **跨平台系统字体枚举** | **`github.com/adrg/sysfont`** | **MIT** | 跨 Windows / Linux 直接返回本地已安装字体列表。 |
| **JSON Schema 校验** | **`github.com/santhosh-tekuri/jsonschema/v6`** | **Apache-2.0** | Go 侧严格校验 `.deziro.json` 与 MCP 输入参数。 |
| **状态补丁与不可变更新** | **`immer`**（前端） | **MIT** | 前端本地快照计算与临时交互态管理。 |

---

## 4. 单画布模型、坐标系与原子图元

画布由 **4 种原子图元** 与 **1 个全局单例摄像机（`camera`）** 构成（`camera` 独立存储于 `base.camera`，不混入 `elements`）。

| 类型 (`type`) | 核心属性 | 典型应用场景 |
| :--- | :--- | :--- |
| **`text`** | `x, y, z, w, h, scale, rotateX/Y/Z, opacity, visible, content (HTML), backContent (HTML), style, meta` | 标题、公式说明、DNA Read 序列（支持局部碱基着色与 3D 翻转）。 |
| **`shape`** | `x, y, z, w, h, scale, rotateX/Y/Z, opacity, visible, shape, text, backContent (HTML), style, meta` | k-mer 滑窗高亮框、De Bruijn 图节点、支持 3D 翻转展示双面信息的卡片。 |
| **`edge`** | `from (elementId), to (elementId), curve, label, opacity, visible, style, meta` | 有向边（如 `ATG -> TGC`）、注释箭头。 |
| **`group`** | `x, y, z, pivotX, pivotY, scale, rotateX/Y/Z, opacity, visible, meta`（子元素通过 `parentId` 挂载） | 将节点与标签打组，或将一整层图结构打组后整体做 3D 倾斜与抬升。 |
| **`camera`（全局单例）** | `x, y, zoom, perspective, tiltX, tiltY, roll` | 独立存储于 `base.camera`，通过 `action: "camera"` 控制运镜。`perspective` 统一归口于此（默认 `1200`）。 |

### 4.1 坐标系、摄像机投影与变换顺序
- 世界坐标以基准视口（默认 1280 × 720）左上角为原点，X 向右、Y 向下、Z 指向观众。长度为 CSS px，角度为度。`text` 和 `shape` 的 `x/y` 是变换前左上角，旋转中心为 `(w/2,h/2)`。`group` 的 `x/y` 定位局部原点，轴心 `(pivotX,pivotY)` 默认 `(0,0)`，不随子元素改变。
- 使用列向量，矩阵从右往左作用。`T` 为平移，`R` 为绕指定轴旋转，`S` 为缩放。文本与形状的 scale 默认 1。对非连线图元，令 `q` 为上述局部轴心，`L = T(x,y,z) T(q) Rz Ry Rx S(scale,scale,scale) T(-q)`，`W = W_parent L`。根的父矩阵为单位矩阵。仅 `group` 可作父级。子元素的 `parentId` 缺省或为 `null` 表示挂在根上。
- **摄像机投影**。令 `C=(width/2,height/2)`，相机对准世界中心 `(camera.x,camera.y)`，缺省为 C。对世界点求 `(u,v,d) = Rz(-roll) Rx(tiltX) Ry(tiltY) T(-camera.x,-camera.y,0) W p`。在相机空间对深度取 `d' = min(d, perspective-100)`，再投影到 `C + zoom × perspective/(perspective-d') × (u,v)`。对角点及锚点使用同一公式。默认相机下世界原点投影至左上角，相机中心投影至 C。`perspective > 100`，默认 1200，`zoom > 0`，默认 1，各角度默认 0。
- 逻辑视口以 `contain` 等比缩放至窗口并居中留黑边。激光笔与批注使用去除黑边后的视口归一化坐标；黑边输入忽略。连线在顶层 2D SVG 中绘制，取两端投影后的轴对齐包围盒交给 `perfect-arrows`。读取 DOM 包围盒时只撤销窗口适配的缩放与偏移，避免重复应用相机。
- `edge` 仅在根层，端点引用 `text` 或 `shape`。自身或任一端点（含其祖先）不可见或有效透明度为零时隐藏。有效可见性为祖先与自身 `visible` 的逻辑与，透明度为其 `opacity` 的乘积。隐藏不解除引用。

- **正交编辑模式（Orthographic Edit Mode，MVP 必选）**：
  - 开启后，渲染层**临时忽略**：摄像机的 `perspective` / `tiltX` / `tiltY` / `roll`，以及所有图元与 `group` 自身的 `rotateX` / `rotateY` 与 `z` 偏移，将画布完全压平至纯 2D 正交平面进行精确拖拽、缩放与多选。
  - 该临时压平仅作用于视图层，**绝不写入文档数据与 Undo 栈**；关闭后即刻恢复真实 3D 透视预览。

### 4.2 图元生命周期与引用完整性
- 图元 ID 在全文档唯一，删除后不可复用。`create` 在入场开始时建立逻辑对象，`delete` 在退场结束时移除。引用按 §6.1 的事件顺序校验，同刻先创建 A、B 再创建边合法，反序非法。`source.elementId` 只在采样时需要，`parentId` 和连线端点在引用关系存续期间必须始终有效。
- 删除仍被连线引用的节点或仍有子元素的组，返回 `DANGLING_REFERENCE` 和依赖 ID。禁止父子成环。移动、删除步骤或修改 Base 时重新校验受影响的全部后缀。允许一个事务同时修正依赖，最终文档不合法则整体回滚。
- `reparent` 保持完整世界变换。切换瞬间计算 `L_new = inverse(W_newParent) W_old`，按 §4.1 分解为局部平移、旋转、均匀缩放，保留原轴心。派生结果按十进制小数点后 9 位四舍五入（中点远离零，负零归零）后存入逻辑快照，矩阵与世界坐标校验绝对误差限为 1e-4。欧拉角按 `Rz Ry Rx` 取 Y 在 [-90°,90°]、X/Z 在 (-180°,180°] 的主值，奇异时置 X=0。若矩阵不可逆或无法表示，拒绝写入。保存旧父级及原局部值用于倒放，禁止反复分解来恢复旧值。
- MVP 中 `reparent` 不与同一步内该图元、旧/新父链的其他层级、位置、尺寸、轴心、旋转或缩放变更并用。临时态恢复涉及该链的变换时，须先完成恢复再切换。

---

## 5. 数据结构、Schema 与状态管理

### 5.1 完整示例 (`.deziro.json`)

```json
{
  "schemaVersion": "1.0.0",
  "meta": {
    "title": "De Bruijn 图基因组组装原理",
    "viewport": { "width": 1280, "height": 720 },
    "fps": 60
  },
  "base": {
    "camera": { "x": 640, "y": 360, "zoom": 1.0, "perspective": 1200, "tiltX": 0, "tiltY": 0, "roll": 0 },
    "elements": [
      {
        "id": "read_1",
        "type": "text",
        "x": 200, "y": 100, "z": 0, "w": 360, "h": 56,
        "content": "<span style=\"color:#2563eb\">AT</span><b>GCG</b>",
        "style": { "fontFamily": "Consolas", "fontSize": 36, "color": "#0f172a", "letterSpacing": 6 }
      }
    ]
  },
  "steps": [
    {
      "id": "step_1",
      "title": "提取 3-mer 并浮起至图平面",
      "note": "强调：这里我们把 **k=3** 的子串 `ATG` 从底层 Read 中剥离出来，**抬升到上层平面**准备建图。",
      "ops": [
        {
          "op_id": "op_001",
          "action": "create",
          "scope": "from-step",
          "at": 0,
          "element": {
            "id": "node_atg",
            "type": "shape",
            "shape": "pill",
            "x": 180, "y": 280, "z": 80, "w": 120, "h": 50,
            "text": "ATG",
            "backContent": "Depth: 42x",
            "style": { "bg": "#dbeafe", "border": "#2563eb", "fontSize": 24, "shadow": "lg" }
          },
          "anim": {
            "type": "spawnFrom",
            "source": { "elementId": "read_1", "range": [0, 3], "anchor": "center" },
            "duration": 600,
            "ease": "outBack(1.4)"
          }
        },
        {
          "op_id": "op_002",
          "action": "camera",
          "scope": "from-step",
          "at": "<<",
          "to": { "x": 360, "y": 260, "zoom": 1.15, "tiltX": 25, "tiltY": -10 },
          "anim": { "type": "camera3d", "duration": 800, "ease": "outCubic" }
        }
      ]
    },
    {
      "id": "step_2",
      "title": "3D 翻转展示 k-mer 覆盖度",
      "note": "点击翻转节点卡片，展示该 k-mer 在测序数据中的 **深度（Depth = 42x）**。",
      "ops": [
        {
          "op_id": "op_003",
          "action": "update",
          "scope": "step-only",
          "at": 0,
          "targetId": "node_atg",
          "set": { "rotateY": 180 },
          "anim": { "type": "flip3d", "axis": "Y", "duration": 600, "ease": "inOutQuad" }
        }
      ]
    },
    {
      "id": "step_3",
      "title": "回到序列正面",
      "note": "本步只恢复上一步的临时翻面。",
      "ops": []
    }
  ]
}
```

### 5.2 正式 JSON Schema 契约 (`schema/deziro.schema.json`)
- 结构校验使用 JSON Schema Draft 2020-12。跨对象 ID、图元类型、引用时序、冲突和动画参数语义由编译器校验。导入、编辑器事务和 MCP 保存共用这两层校验。错误至少包含 `code`、JSON Pointer `path` 和相关 ID。`meta`、`base.elements` 和 `steps` 必填，空项目可使用空对象和空数组。省略 `base.camera` 时按 §4.1 初始化。
- `step.id`、`op.op_id` 分别在全文档内唯一。`update.set` 仅可更新目标类型已有的可编辑属性，禁止写身份、类型、父级、端点和 `meta`。`style` 按键浅合并，单个样式键传 `null` 表示删除。`camera.to` 仅更新指定字段。
- 缺省 `z=0`、各旋转角为 0、`opacity=1`（范围 [0,1]）、`visible=true`、`scale=1`（>0）、`scope="from-step"`、`note=""`。所有数字有限，宽高为正。缺省 `anim` 为瞬时操作。显式动画的时长按 `anim.duration`、§6.2 原语默认值、500ms 依次取值，单位为非负整数毫秒。
- `meta.lockedLayout` 默认为 false，手动拖拽、缩放后在图元初始定义上置 true，右侧面板可解锁。锁定和几何变更属于同一撤销事务。
- Schema 与本文档独立版本化。本版仅直接写入 `1.0.0`，保留 `x-*` 扩展。其他版本先经已注册迁移器转换，缺少迁移器则只读提示，禁止静默降级保存。

### 5.3 持久态 ($P_n$) 与显示态 ($S_n$) 及作用域矩阵
为彻底消除 `step-only` 与 `from-step` 的语义冲突，正式区分**持久态 $P_n$** 与 **显示态 $S_n$**：

$$S_0 = P_0 = \text{Base}$$
$$P_n = \text{Apply}(P_{n-1},\; \text{PersistentOps}_n)$$
$$S_n = \text{Apply}(P_n,\; \text{TemporaryOps}_n)$$

- **$P_n$**：第 $n$ 步结束后的持久状态（由所有 `from-step` 操作累积而成）。
- **$S_n$**：第 $n$ 步实际展示的终态（在 $P_n$ 基础上叠加当前步的 `step-only` 临时操作）。
- **跨步过渡**。第 n 步动画起点为 `S[n-1]`，持久计算基底为 `P[n-1]`。上一步的临时属性若在本步被显式改写，保持当前显示值直到首次改写开始，直接过渡到新目标，不插入回弹。例：持久 x=0，临时 x=100，下步 600ms 改至 200，应为 100→200。
- 从上一显示态与持久态的差异中找出未改写的临时属性，在本步 0ms 起并行恢复至 `P[n-1]`，连续属性默认 200ms、`inOutQuad`，离散值在 200ms 切换，显隐按 §6.1 处理。恢复到缺省值时按原属性是否存在恢复，清除临时新增键。若本步删除目标则保持当前显示直到退场，跳过该目标的恢复。恢复计入总时长和倒放，不占用户 `at` 的相对定位。空步也执行恢复，无任何变化的空步时长为 0，仍消耗一次翻页。
- **跨作用域冲突**。同一步内两种作用域不得写同一目标的同一属性路径，即使时间错开也拒绝。`hide/show` 等价于写 `visible`，`camera` 使用单例路径，样式按叶键比较。`create` 提供初值，不占用整个入场期间的属性写入权。对本步将删除的图元禁止所有本步临时操作。`reparent` 的隐式写入按 §4.2 校验。
- **编辑器的“全局修改 (`global`)”**：属于编辑器写入模式——若图元在 `base` 定义则改 `base.elements`，若在 `Step K` 才 `create` 则改 `Step K` 的 `create.element`。

#### Action 与 Scope 兼容性矩阵（MVP）

| Action | `from-step`（持久） | `step-only`（临时） | 说明 |
| :--- | :---: | :---: | :--- |
| **`create`** | ✅ | ❌ | 避免临时创建图元导致生命周期与引用断裂 |
| **`update`** | ✅ | ✅ | 支持持久变更与单步临时高亮/翻转 |
| **`delete`** | ✅ | ❌ | 避免临时删除恢复违反 ID 不可复用规则 |
| **`hide` / `show`** | ✅ | ✅ | 临时显隐用 `hide`/`show` 替代临时增删 |
| **`reparent`** | ✅ | ❌ | 防止父子层级在单步间反复震荡 |
| **`camera`** | ✅ | ✅ | 支持持久运镜与单步临时拉近特写 |

### 5.4 事务、Undo/Redo 与状态所有权

| 状态类别 | 唯一所有者 | 同步与 Undo 规则 |
| :--- | :--- | :--- |
| 项目文档、步骤、图元属性、`revision` | **Go (`DeckStore`)** | 每次有实际变更的提交、Undo、Redo 均使 `revision` 单调加一，恢复数据不回退版本号。失败或空事务不改版本及撤销栈。 |
| Undo / Redo 栈、文件保存 | **Go (`DeckStore`)** | 一次完整拖拽（`pointerdown` → `pointerup`）、一次文本失焦、或一次 MCP 批量命令，均只生成 **1 条 Undo 记录**。 |
| 拖拽/缩放临时坐标、框选、悬停、正交压平 | **Webview 前端** | 60fps 本地即时渲染，不向 Go 发送逐帧 IPC；手势结束时提交最终事务。 |
| 动画逐帧插值 | **Webview 引擎** | 由 Anime.js 在前端独立驱动，不回写 Go。 |
| 放映状态、播放指令、激光笔/画笔 | **Go（原生）** / **Leader 窗（HTML 导出）** | 经由统一 `PlaybackState` 协议广播。 |

---

## 6. 分步动画编译与执行引擎 (`frontend/engine/`)

### 6.1 Step 编译与事件顺序

每步可独立执行 `CompileStep(P[n-1], S[n-1], ops)`。Go、Webview、HTML 对同一输入生成相同的时间、事件和逻辑终态。计划包含逻辑事件 `events`、视觉区间 `animations`、总时长 `duration`、起止快照与逆向所需的旧值。渲染器只负责采样视觉效果。

1. **定位**。按原数组顺序解析 `at`。省略时取当前用户时间轴末尾（初始 0）。支持非负整数绝对毫秒、`<<` 上一项起点、`<` 上一项终点、`+=N` 当前最大终点加 N、`<<+=N` 上一项起点加 N。N 为非负整数。首项引用不存在的上一项报 `INVALID_AT`。求出绝对 `start` 与 `end = start + duration` 后不再解释相对时间。
2. **校验**。执行 §4.2、§5.3 和 §6.2。相同路径的正时长写入区间采用 `[start,end)`，重叠报 `OVERLAP`，首尾相接合法。瞬时写入不可位于其他写入区间内部。同刻起点按数组顺序执行，瞬时写入须排在同路径正时长写入之前。瞬时之间依数组顺序。同路径临时和持久混写报 `SCOPE_CONFLICT`，临时操作与删除冲突报 `TEMP_ON_DELETE`。
3. **生成事件**。按时间升序处理。同一时刻先按原索引完成此前开始的动画，再按原索引启动新操作。零时长操作在其启动位置立即完成。启动时校验目标和来源、采样起值；结束时校验提交目标仍有效。`delete` 启动前，目标的入场和已有写入必须完成。退场开始后禁止再启动以该对象为目标的其他操作。缺失或已删除的引用统一报 `DANGLING_REFERENCE`。退场结束时检查所有存续依赖。
4. **计算快照**。从 `P[n-1]` 建立持久状态，按下表事件顺序提交持久写入，单独记录当前步临时覆盖，得到 §5.3 的 `P[n]` 和 `S[n]`。以 `S[n-1]` 为起点，逐时刻求值。同一属性的后续动画从启动时该属性的实际显示值开始。视觉特效不得写回逻辑属性。总时长取所有用户动画、瞬时事件和隐式恢复的最大终点，空集为 0。
5. **播放与跳转**。以解析好的绝对毫秒构建 Timeline。停驻时直接采用目标快照。`seek(n)` 可从 Base 或缓存的持久态重建所需前缀，保留或重建 `S[n-1]` 和第 n 步计划。直接跳转后按上一页，从该计划末尾反向采样，终点为 `S[n-1]`。须恢复删除前的对象、原父链、原属性及临时显示值。每个瞬时事件保留前值；倒放时按相反顺序撤回，包括起点 0ms 的事件。零时长步骤正反向均直接换到对应快照。编辑后使首个受影响步骤及后缀缓存失效。

| Action | 逻辑生效点 | 视觉处理 |
|---|---|---|
| `create` | start 建立对象及完整初值 | 入场效果单独叠加，可立即引用 |
| `update` / `camera` | end 提交补丁 | 从 start 的显示值插值，离散值在 end 切换 |
| `show` / `hide` | show 在 start 可见，hide 在 end 隐藏 | 淡入淡出使用独立视觉透明度 |
| `delete` | end 移除 | 保留退场前快照，逆向先恢复对象 |
| `reparent` | start 即时换父级 | 无动画，按 §4.2 保持世界变换 |

### 6.2 Action 与动画契约

`action` 唯一决定终态。所有动作均可省略 `anim`。提供 `anim` 时必须指定 `type`，表中时长为毫秒。默认缓动 `inOutQuad`，`camera3d` 默认 `outCubic`。`duration: 0` 立即提交。缓动限定为 Schema 列出的子集，未知值拒绝。入退场的位移、缩放和透明度仅叠加在视觉层，结束时移除。

| 动画 | 允许的 Action 与目标 | 默认时长 | 参数与约束 |
|---|---|---:|---|
| `morph` | update，全部图元 | 500 | 数值和颜色插值，其他字段在终点提交 |
| `draw` | create，edge | 500 | 描边从 0% 到 100% |
| `spawnFrom` | create，text / shape / group | 600 | 必填 source，见下文 |
| `fade` | create / delete / hide / show，全部图元 | 400 | 入场透明度因子 0→1，退场相反 |
| `scale` / `slide` | 同上，限非 edge | 400 | 缩放因子 0→1 或沿 direction 偏移 32px→0，默认 left，退场相反 |
| `highlight` | update，text / shape / edge | 500 | 需显式修改 style，视觉脉冲峰值 1.08，最终样式由 set 决定 |
| `flip3d` | update，text / shape | 600 | axis 默认 Y，可为 X，set 对应轴须相对起值改变 ±180°；无背面内容显示空白 |
| `elevate` | update，非 edge | 500 | set.z 必填 |
| `tilt3d` | update，非 edge | 600 | set 含 rotateX 或 rotateY |
| `camera3d` | camera | 800 | 插值 to 中的字段 |
| 无 | reparent | 0 | 不接受 anim |

#### 字符级 `spawnFrom` 索引规范
- `source: { elementId, range?: [start, end], anchor?: "center" }`。
- `range` 采用 **0-based 半开区间 `[start, end)`**，按源元素**渲染纯文本的 UTF-16 偏移量**计算（与 JS `String.length` 及 DOM `Text` 节点偏移完全一致），通过 `TreeWalker` 跨 HTML 标签（如 `<span>AT</span><b>GCG</b>`）精确定位 DOM `Range` 包围盒。
- 以净化后的逻辑文本为准，`<br>` 和相邻段落边界各映射一个 LF，忽略自动折行。要求 `start < end`。换行符与可见空格计入偏移。若文本修改导致 `range` 越界，自动降级为取整个源元素的包围盒。
- 起点在该操作启动时采样，取当时相机和源文本投影后的逻辑视口坐标。直接跳转后倒放时，在独立渲染上下文按计划重建该时刻并采样，禁止使用跳转终态代替源位置。带 `range` 的源限 text / shape。

### 6.3 播放状态机与输入事件转移表
边界规则优先于下表的通用转移。第一步倒放中再次后退直接停驻 Base。最后一步正放中再次前进仅完成该步，再按一次才触发结束提示。回到 Base 时显示启动时的备注。任意时刻 Esc 退出并释放放映资源。

严格定义 **Step 为一次状态过渡**：`Base ──[Step 1]──▶ S1 ──[Step 2]──▶ S2`。

| 场景 / 用户输入 | 状态机行为 | 演讲者备注 (`note`) 显示 |
| :--- | :--- | :--- |
| **空项目 (`steps.length == 0`) 放映** | 停驻在 `Base` 终态，翻页键无操作。 | 显示项目标题/空备注提示。 |
| **`F5` 启动放映** | 停驻在 `Base` 终态，等待第一次翻页。 | 显示项目简介或 `Step 1` 预告。 |
| **`Shift + F5` 启动放映** | 瞬间 `seek` 并停驻在当前选中 `Step K` 的终态 $S_K$。 | 显示 `Step K` 备注。 |
| **`Base` 停驻态按 `上一页`** | 无操作（已到达起点）。 | 保持当前显示。 |
| **停驻态 ($S_K$) 按 `下一页`** | 播放 `Step K+1`（依 §5.3 直接过渡或恢复临时属性），播完停驻 $S_{K+1}$。 | **按下瞬间立即切换**为 `Step K+1` 备注。 |
| **停驻态 ($S_K, K \ge 1$) 按 `上一页`** | 逆向播放 `Step K` 退回 $S_{K-1}$（$K=1$ 时退回 `Base`）。 | 立即切回 `Step K-1` 备注。 |
| **正放过程中按 `下一页`** | 当前步瞬间 `complete()` 到达终态，立即开始播放下一步。 | 立即切换为下一步备注。 |
| **正放过程中按 `上一页`** | 从当前进度无缝 `reverse()` 倒回 $S_K$。 | 立即切回 `Step K` 备注。 |
| **倒放过程中按 `下一页`** | 从当前进度恢复正放至 $S_{K+1}$。 | 切回 `Step K+1` 备注。 |
| **倒放过程中再次按 `上一页`** | 当前倒放瞬间完成退回 $S_K$，立即开始倒放 `Step K` 退向 $S_{K-1}$。 | 切回 `Step K-1` 备注。 |
| **跳转至 `Step N`（`G` 或数字回车）** | 停止当前动画，纯函数计算并直接渲染 $S_N$ 终态。 | 切换为 `Step N` 备注。 |
| **到达最后一步继续按 `下一页`** | 停驻终态并弹出轻量“演示结束”提示（再按 `Esc` 或 `下一页` 退出）。 | 保持最后一步备注。 |

---

## 7. 编辑器交互与 `deziro-ui` 界面

- **顶部工具栏（MyGo Native + `deziro-ui`）**：文件操作（`DialogModule`）、图元添加、Undo/Redo、三态编辑作用域选择器（`全局 Global` / `从当前步 From-Step` / `仅当前步 Step-Only`）、**正交编辑模式开关**、单步试播、`F5` / `Shift+F5` 放映。
- **中央无限画布（Webview + React `deziro-ui`）**：`react-moveable` 拖拽缩放吸附、`@tiptap/react` 双击富文本、`perfect-arrows` 锚点连线。
- **右侧属性与动画检视器（MyGo Native + `deziro-ui`）**：系统字体（`adrg/sysfont`）、排版样式、布局锁定开关（`lockedLayout`）、3D 空间参数（`Z / rotateX / Y / Z`）、动画原语与 Anime.js v4 `at` 参数配置。
- **底部区域（MyGo Native + `deziro-ui`）**：
  - **步骤时间轴**：横向步骤卡片，支持拖拽排序与增删（受 §4.2 引用完整性校验保护）。
  - **统一备注编辑器**：`step.note` 统一存储为 **Markdown 纯文本**，在 MyGo Native 底部面板中直接编辑，在演讲者视图中经 `DOMPurify` 净化后渲染为富文本 HTML。

---

## 8. Agent 协同架构：MCP + `mygo-automation` + Skill

### 8.1 MCP Tool 接口契约与命令集
MCP 外层参数采用 `snake_case`，嵌套项目对象和补丁保留文件字段原名。步骤查询接受 `step_id` 或 `step_index` 二选一，索引 0 是 Base，1..N 对应步骤。所有读取返回所用 `revision`。读写使用同一文档会话，切换文件后旧会话失效。

| Tool | 输入 | 结果 |
|---|---|---|
| `get_document` | `{}` | 原始项目，含 Base、所有 Step 和 Op |
| `get_step_definition` | 步骤定位，限 1..N | 原始 Step、note、ops 和 op_id |
| `get_scene_summary` | 可选步骤定位，默认当前 | 步骤列表、可见图元 id/type、逻辑视口边界框、纯文本及 locked_layout |
| `get_step_state` | 步骤定位 | 指定步的 P、S 快照 |
| `validate_commands` / `mutate_scene` | `{expected_revision, commands, respect_user_layout?}` | 前者仅预检，后者提交。返回 revision、applied（命令数）及 skipped（command_index、element_id、fields、reason） |
| `auto_layout_graph` | 步骤定位、node_ids、edge_ids、algo（dagre / force） | 返回建议坐标，不改文档 |
| `wait_for_render_settle` | 步骤定位、timeout_ms（默认 5000） | 返回 ready、preview_id、capture_target、revision、step_id |
| `release_preview` | `{preview_id}` | 释放预览，可重复调用 |

`commands` 为非空有序数组，每项有 `type` 和下列参数。按顺序在副本上执行，最后完整校验。提交时再次核对版本，不符返回 `CONFLICT`、最新 revision 与摘要。校验失败返回命令索引、路径和错误码，整批回滚。预检不占用版本。提交按 §5.4 合并为一次撤销。

| type | 参数与约束 |
|---|---|
| `create_base_element` / `delete_base_element` | 前者传 element，后者传 element_id |
| `update_base_element` | element_id、patch，按 §5.2 的 set 规则 |
| `insert_step` / `delete_step` | 前者传 after_step_id、step，后者传 step_id |
| `reorder_steps` | step_ids 必须是全部现有步骤 ID 的排列 |
| `update_step_meta` | step_id、patch（title、note 至少一项） |
| `insert_op` | step_id、after_op_id、op |
| `update_op` / `delete_op` | step_id、op_id，更新另传 patch，禁止更改 op_id |
| `set_camera` | target 为 base 时传 patch；为 step 时传 step_id、after_op_id 和完整 camera op，等价于 insert_op |

插入锚点显式传 `null` 表示插到最前。`update_op` 递归合并对象、整体替换数组，保留样式中的 null 删除标记。字段变更后必须重新通过对应 action 的校验。未知 ID 报 `NOT_FOUND`。

`respect_user_layout` 默认 true。按事务开始时的锁定状态保护初始定义和现有步骤中的 `x/y/z/w/h/scale/pivotX/pivotY/rotateX/rotateY/rotateZ` 及祖先变换。直接修改受保护字段时跳过并返回 `USER_LAYOUT_LOCKED` 明细。跳过后无内容的命令不计入 applied。删除、换父、删除已有几何操作或重排导致锁定对象已有步骤布局变化时整批拒绝。样式与文本引起的排版变化不属于几何锁。显式 false 允许本次修改，不清除锁标记。

**预览生命周期**。以请求时的文档快照创建独立、可指定截图目标的预览，按放映视角渲染 S，等待字体、图片、连线和最终绘制完成再返回。主编辑窗口保持原状。截图必须绑定返回的 `capture_target`，不得回退到当前活动窗口。成功或失败后调用 `release_preview`，遗留目标 60 秒后自动释放。超时报 `TIMEOUT`，无法提供可截图目标时报 `CAPTURE_UNAVAILABLE`，均清理资源。Phase 1 验证自动化工具是否能指定目标；若不支持则由应用提供同一预览的静态截图结果并标记来源。

### 8.2 配套 Agent Skill (`skills/deziro-assembly-animator/SKILL.md`)
沉淀基因组组装的分步与类 3D 动画范式（k-mer 字符级 `spawnFrom` 滑窗、De Bruijn 图 `dagre` 布局 + `draw` 生长、类 3D 分层与 Markdown 演讲备注生成），并强制要求在关键步骤执行 `wait_for_render_settle` → 对指定预览截图 → `release_preview` 的视觉自检流程。

---

## 9. 播放模式、双屏同步协议与单文件 HTML 导出

### 9.1 统一放映控制与快捷键

观众窗全屏显示画布、批注和激光笔。演讲者窗包含当前画面与操作区、下一步终态缩略图（末步显示结束）、备注、系统时钟、正/倒计时器和步骤快选条。放映使用启动时的只读文档版本，编辑不改变当前放映。

| 功能 | 快捷键 / 操作 | 说明 |
| :--- | :--- | :--- |
| **启动放映** | `F5` / `Shift + F5` | `F5` 从 `Base` 启动；`Shift + F5` 从当前编辑步骤终态启动。 |
| **分步前进 / 倒退** | `→` / `Space` / `PgDn` <br> `←` / `PgUp` | 兼容主流无线翻页笔；前进正放、倒退逆向 `reverse()` 倒放。 |
| **虚拟激光笔** | 按住 `Ctrl + 左键` 或按 `L` 切换 | 带余晖拖尾的红色激光点，按逻辑视口归一化坐标 `[0, 1]` 双屏实时同步。 |
| **画笔 / 荧光笔批注** | `P`（画笔）/ `H`（荧光笔）/ `E`（清屏） | 顶层透明 SVG 批注层；支持在设置中配置“切步时保留批注”或“切步时自动淡出”。 |
| **黑屏 / 白屏切出** | `B`（黑屏）/ `W`（白屏） | 一键切为纯黑/纯白，再按一次恢复。 |
| **快速跳转与总览** | `G`（网格总览）/ `数字 + Enter` | 按 `G` 弹出步骤缩略图网格；或盲打步骤编号回车瞬间 `seek`。 |
| **局部放大与复位** | 鼠标滚轮 / `R` 键 | 演讲中随时放大画布任意细节，按 `R` 平滑复位至当前步预设 `camera` 视口。 |
| **演讲者视图专属** | `A+` / `A-` / 计时器按钮 | 放大/缩小 Markdown 备注字号；支持正/倒计时器**暂停、继续与重置**。 |
| **防息屏保护** | 自动触发 | 原生端进入放映自动调用 `mygo.Power.KeepAwake`，`Esc` 退出释放。 |

### 9.2 双屏同步协议（Leader-Follower 模型）
原生由 Go、离线 HTML 由主观众窗担任 Leader。Leader 是唯一推进者。以下是可独立恢复的全量消息，全部时间为毫秒，坐标为归一化逻辑视口坐标。

```ts
interface PlaybackState {
  sessionId: string
  revision: number
  sequence: number
  sentAt: number
  stepId: string | null
  direction: 'forward' | 'reverse'
  status: 'idle' | 'playing' | 'ended'
  positionMs: number
  durationMs: number
  blackout: 'none' | 'black' | 'white'
  laser: { x: number, y: number, active: boolean }
  strokes: { id: string, tool: 'pen' | 'highlighter', points: [number, number][] }[]
  view: { zoom: number, center: [number, number] }
  timer: { mode: 'up' | 'down', running: boolean, valueMs: number }
}
```

- **输入**。只有焦点窗采集按键，忽略按键自动重复。每个事件生成唯一 `inputId`，转发和重试保留原 ID。Leader 在会话内按 ID 去重后执行一次，广播递增的 `sequence`。接收方只应用本会话同版本且序号更新的状态，禁止回传已应用的指令。
- **时间**。播放中 stepId 指当前过渡，positionMs 始终是正向时间轴上的位置。倒放到 0 后切到上一步的停驻态，Base 为 null。停驻时按 stepId 直接显示 S。sentAt 为 Leader 单调时钟，positionMs 和 timer.valueMs 均在该时刻取样。接收方用往返探测的中点估计时钟偏移，按方向补偿传输耗时并限制在 [0,durationMs]；暂停的计时器不补偿，倒计时下限为 0。到边界等待 Leader 确认，禁止自行翻页。
- **重连**。建连或窗口重开后发 `SYNC_REQUEST`，校时并获取全量状态；命令后立即广播，播放时至少每 250ms 校正一次，偏差超过 50ms 立即重新定位。版本不符先重载放映快照。黑白屏只遮挡观众画面。view 是预设相机之上的临时放大层，翻页、跳转或 R 恢复倍率 1 和中心 (0.5,0.5)，不写入文档。

### 9.3 单文件离线 HTML 导出与安全/降级矩阵

备注按 CommonMark 解析，禁用原始 HTML。解析后的 HTML 与图元富文本均经 DOMPurify 白名单净化后渲染。限制内联样式为排版属性，禁止外部资源 URL。图片仅允许内联的 PNG/JPEG/WebP，无法内联时中止导出并指明字段。
- **资源内联与安全**：
  - `player.html` 通过 `//go:embed` 内嵌精简引擎、`animejs`、`perfect-arrows`、`katex`（含字体）与 `DOMPurify`；富文本内嵌图片统一转为 Base64 内联，确保 0 外部请求。
  - JSON 注入 `<script id="deziro-data" type="application/json">` 时强制转义 `</script>` 等危险序列，严禁直接拼接可执行脚本。
  - 勾选“**剥离私密备注**”后，导出前在 Go 侧彻底删除所有 `step.note` 原文。
  - `file:///` 下采用 `window.open()` + `postMessage(msg, '*')` 通信。仅在用户操作时打开子窗，以本次放映新生成的随机会话 ID 初始化双方。只交换同步所需的放映状态与输入，禁止通过通道发送备注原文。窗口导航或关闭时使连接失效。收取消息时校验类型与字段，**必须校验 `event.source` 为已建连窗口且 `msg.sessionId` 匹配当前会话**，拒绝一切非法消息。

| 能力项 | 本应用 (Windows / Linux) | 单文件离线 HTML (`file:///`, Chrome/Edge/Firefox) | 降级行为 |
| :--- | :---: | :---: | :--- |
| 分步动画、双向倒放、2.5D/3D | 完整支持 | 完整支持 | — |
| 双屏演讲者视图 | 原生多窗口（Go Leader） | `window.open` + `postMessage`（校验 source & sessionId） | 弹窗被拦截时降级为单屏 + 快捷键 `N` 浮动备注 |
| 防息屏 | `mygo.Power.KeepAwake` | `navigator.wakeLock`（仅 HTTPS/localhost） | `file:///` 下不支持 Wake Lock，界面给出轻量提示 |
| 系统字体 | 本地系统字体直读 | 依赖目标机已装字体 + 通用回退栈 | 导出时自动附加安全回退字体栈 |
| 激光笔 / 画笔 / 黑白屏 / 网格 | 完整支持 | 完整支持 | — |

---

## 10. 项目目录结构与 MVP 路线图

```text
deziro-slides/
├── main.go                         # MyGo 入口：多窗口管理、系统模块、后台 MCP Server
├── go.mod
├── schema/
│   ├── deziro.schema.json          # Go / TS / MCP 共同遵循的正式 JSON Schema
│   └── conformance-tests/
│       └── steps.json              # 三端共用的状态机一致性用例
├── internal/
│   ├── store/                      # P_n/S_n 状态机、Step 编译器、事务、Undo/Redo、引用校验
│   ├── presenter/                  # 双屏 PlaybackState 同步（步骤、激光笔、画笔、黑白屏）
│   ├── mcp/                        # 内嵌 MCP Server（命令集、乐观锁、批量事务）
│   ├── exporter/                   # 单文件 HTML 导出器（go:embed player.html + 安全转义）
│   └── ui/                         # MyGo Native + deziro-ui（编辑器控台 + 演讲者视图）
├── frontend/                       # Webview 前端工程（TypeScript + Vite + React + deziro-ui）
│   ├── editor/                     # react-moveable、Tiptap、正交编辑模式、dagre/d3-force
│   ├── engine/                     # 单画布渲染器 + Step 编译器 + Anime.js v4 2.5D 动画引擎
│   ├── overlay/                    # 放映控制层（激光笔、画笔、黑白屏、网格总览、缩放复位）
│   └── player.html                 # 单文件离线播放器构建入口（postMessage 双屏 + 降级）
└── skills/
    └── deziro-assembly-animator/
        └── SKILL.md                # 基因组组装动画编排 Skill（含 render_settle + 截图自检）
```

### 分阶段实施路线图
1. **Phase 1 — 契约、状态机测试与双屏预研**：按 §11.1 验证 Schema、状态机与独立预览截图目标；实现 Go 与 TS 共用语义的 Step 编译器与 $P_n/S_n$ 状态机并跑通测试；**提前验证 `file:///` 下 `window.open + postMessage` 双屏通信**。
2. **Phase 2 — 单画布、2.5D 引擎与 `deziro-ui` 控台**：跑通 4 种原子图元、正交编辑模式、字符级 `spawnFrom` 与 2.5D 原语；完成 MyGo Native + `deziro-ui` 控台、PPT 级双屏放映与安全单文件 HTML 导出。
3. **Phase 3 — MCP + `mygo-automation` + Skill 闭环**：实现带 `commands[]`、乐观锁与无干扰 `wait_for_render_settle` 的 MCP Server，编写 `deziro-assembly-animator/SKILL.md` 并完成 De Bruijn 图组装动画端到端实测。
4. **Phase 4 — 验收测试与 Linux 适配**：用 `ui.NewTester` 补齐核心单测；按 §11 指标完成性能与一致性验收；完成 Linux（WebKitGTK + Vulkan）适配。

---

## 11. 性能指标与 MVP 验收标准

| 验收项目 | 量化标准 | 验证方式 |
| :--- | :--- | :--- |
| **三端状态一致性** | Go、Webview、离线 HTML 对 `conformance-tests/` 顺序播放、`seek`、倒放计算的 $P_n$ 与 $S_n$ **100% 一致** | 自动化跨端一致性测试集 |
| **动画性能** | 基准硬件（1080p 分辨率，Intel Iris Xe / AMD Radeon 680M 核显，16GB RAM）下，§11.1 基准场景每轮平均 **≥ 60 FPS** | 性能基准场景 + DevTools FPS 采样 |
| **步骤跳转耗时** | 100 步项目任意 `seek` 跳转渲染耗时 **≤ 100 ms** | 100 步压力测试脚本计时 |
| **双屏同步延迟** | 原生双屏与离线 HTML 双屏窗口间播放进度偏差 **≤ 50 ms** | 校时后对同一时刻两窗的时间轴位置采样 |
| **可逆性无漂移** | 连续执行 100 次“前进 → 倒退”后：**逻辑状态属性精确相等（0 漂移）**，DOM/CSS 渲染浮点误差 **≤ 1e-4** | 自动化循环回放测试 |
| **文件持久化** | 保存 `.deziro.json` 后重新加载，Schema 校验通过且所有步骤终态语义 100% 一致 | Round-trip 序列化单测 |
| **离线导出纯净度** | 断网环境下双击导出 HTML 可完整播放，浏览器 Network 面板 **0 外部资源请求**，剥离备注后源码无残留 | 断网 + DevTools Network + 源码检索 |
| **Agent 事务与撤销** | Agent 单次 `mutate_scene` 批量生成 20 步动画，用户在编辑器按 **1 次 `Ctrl+Z`** 完整撤销 | MCP 集成测试 |

### 11.1 最小一致性用例与基准

[steps.json](schema/conformance-tests/steps.json) 中每项的 `document` 是完整项目。先过 Schema，再编译。`error` 表示预期编译失败码。成功案例的 `expect` 按步给出 `durationMs`、持久态 `P` 和显示态 `S` 的断言。断言键为图元 ID，值为要比较的字段子集，`null` 表示对象不存在。`samples` 为该步正向时间轴上的显示值抽查。三端须对比完整快照，并从每个停驻点直接跳转后倒放，逐步返回 Base。中间帧视觉采样由两个播放器验证。

| 另外必须覆盖的集成路径 | 判定条件 |
|---|---|
| 同刻先建边后建点、删除有子节点的组、重排形成悬空引用 | 拒绝，错误附 ID 和路径，原文档不变 |
| §5.1 跨标签提取、翻面和空步恢复 | 提取 ATG，三步分别为 800、600、200ms。直接跳至第三步再倒放，能看到 Depth: 42x |
| 第 50 步含删除、换父或运镜，直接跳入再连续换向 | 独立于播放历史，退回第 49 步时对象、父链和视角一致 |
| 一批 20 条命令第 10 条无效，随后撤销一次成功提交并用旧版本重试 | 失败批次零写入；撤销递增版本；旧版本返回 CONFLICT |
| 演讲者窗口中途重开、重发同一翻页请求 | 计时器、批注、临时视角一致，重复请求只推进一次 |
| 自检时用户仍在另一页输入 | 截图匹配请求的 revision 和步骤，用户焦点、输入、选中与视角不变 |

性能项目固定为 100 步、80 个文本、60 个形状、60 条连线，端点均为形状。每步平移 20 个相连节点、翻转 10 个其他形状并同步运镜，时长 800ms。1080p、系统缩放 100%、接电运行，记录硬件、刷新率及渲染器版本。预热一轮后连续测三轮，动画帧率按每轮有效动画帧数除以动画秒数计算（排除停驻），取最低轮；跳转耗时从收到请求到目标步首次完整绘制，在每轮按 `(37 × i) mod 100 + 1` 遍历 100 步，取最大值。
