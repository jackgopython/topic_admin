# 技术设计文档：数学题图片 OCR 识别率提升

## 概述

本设计针对纯 CPU 环境下初中数学几何试卷照片的三个核心痛点进行改进：

1. **题目文字不完整** — 预处理阶段误删小号印刷字符、细长结构；版面检测遗漏贴边区域
2. **数学符号识别丢失** — 预处理破坏 ∠、°、//、⊥ 等符号的视觉特征；OCR 后处理未能修正误识别
3. **几何示意图缺失** — 图形区域未被裁剪嵌入；预处理破坏图形线条导致版面检测失败

系统已有基础能力：PP-StructureV3 版面分析 + OCR + 公式识别、手写去除、图像增强、纠偏、多视图兜底。本次改进聚焦于根因修复，不引入 GPU 依赖，主要修改集中在三个模块：

- `image_preprocessor.py` — 调整预处理参数，增加连通域保护规则
- `ocr_handler.py` — 增强后处理符号修正、角度条件交叉修补、候选评分择优
- `formula_recognizer.py` — 完善版面区域排序、图形裁剪与嵌入

## 架构

### 现有处理流水线

```mermaid
flowchart TD
    A[图片输入 image_bytes] --> B[解码 + 归一化]
    B --> C[enhance_for_math 预处理]
    C --> D[PP-StructureV3 版面分析+OCR]
    D --> E{主路径结果足够好?}
    E -->|是| F[_fix_math_symbols 后处理]
    E -->|否| G[build_ocr_variants 兜底视图]
    G --> H[多视图择优]
    H --> F
    F --> I[_markdown_to_html 转换]
    I --> J[返回 HTML + ocr_text]
```

### 改进后流水线

```mermaid
flowchart TD
    A[图片输入 image_bytes] --> B[解码 + 归一化]
    B --> C["enhance_for_math 预处理<br/>(调整参数保护符号+小字符)"]
    B --> C2["保留原图/仅几何校正版本<br/>作为 Crop_Source"]
    C --> D["PP-StructureV3 版面分析+OCR<br/>(含 image/figure_title 区域)"]
    D --> E{主路径结果足够好<br/>且符号无可疑?}
    E -->|是| F["_fix_math_symbols 后处理<br/>(增强修正规则)"]
    E -->|否| G["build_ocr_variants 兜底视图<br/>(最多 OCR_MAX_VARIANTS 个)"]
    G --> H["多视图择优 + 角度条件交叉修补"]
    H --> F
    F --> I["_markdown_to_html 转换<br/>(支持图片/标题标签)"]
    C2 --> D2["图形区域裁剪<br/>(从 Crop_Source 按 bbox 裁剪)"]
    D --> D2
    D2 --> I
    I --> J[返回 HTML + ocr_text]
```

### 设计决策

1. **不引入新依赖**：所有改进基于 OpenCV 参数调整和 Python 正则后处理，零新依赖
2. **主路径优先策略**：兜底视图仅在主路径偏弱时触发，避免不必要的 CPU 推理开销
3. **Crop_Source 分离**：图形裁剪使用未经激进预处理的原图，保留线条完整性；文字识别使用增强后的图片
4. **幂等后处理**：`_fix_math_symbols` 设计为幂等函数，多次调用结果不变

## 组件与接口

### image_preprocessor.py 改动

#### `_remove_black_handwriting(img_bgr) -> np.ndarray`

现有函数，调整连通域过滤规则：

| 保护规则 | 条件 | 目的 |
|---------|------|------|
| 高填充率小区域 | `fill_ratio > 0.4 and area > 30` | 保护上下标、序号等小号印刷字符 |
| 细长结构 | `aspect > 5:1 or inv_aspect > 5:1` | 保护分数线、等号、几何线段 |
| 大面积连通域 | `area > h_img * w_img * 0.01` | 保护几何图形线条组合 |
| 单字母标注 | 宽高 < 典型字符 1.5 倍 且 `fill_ratio > 0.35` | 保护 A、B、C 等几何标注 |

#### `enhance_for_math(img_array) -> np.ndarray`

现有函数，确认/调整参数：

- 彩色手写去除：HSV 饱和度阈值 `S > 40`，避免误删灰色印刷体
- 彩色掩码膨胀：`iterations=2`，5×5 椭圆核，避免过度膨胀
- CLAHE：`clipLimit=1.5, tileGridSize=(8,8)`
- 双边滤波：`d=3, sigmaColor=30, sigmaSpace=30`
- Unsharp Mask：`sigmaX=1`
- 形态学闭运算：不超过 3×3 结构元素

#### `_make_binary_math_view(img_bgr) -> np.ndarray`

现有函数，确认参数：
- 自适应阈值：`blockSize=31, C=11`
- 闭运算：`2×2 MORPH_RECT`

#### `add_white_border(img_array, border_ratio=0.035, min_border=12) -> np.ndarray`

现有函数，参数已符合需求。

### ocr_handler.py 改动

#### `_fix_math_symbols(text) -> str`

现有函数，增强修正规则：

| 符号 | 误识别模式 | 修正目标 |
|------|-----------|---------|
| ∠ (U+2220) | Z, z, <, L, 乙, ∟ + 大写字母/数字 | ∠ |
| ° (U+00B0) | ∘, o, O, ^, º, ˚, ◦ + 数字后 | ° |
| // | 11, /1, 1/, \|\|, \\\\, Il, lI + 大写字母间 | // |
| ⊥ (U+22A5) | 丄 + 字母 | ⊥ |
| ∵ (U+2235) | 行首 ... + 大写/∠ | ∵ |
| ∴ (U+2234) | 行首 .. + 大写/∠ | ∴ |

新增规则：
- ∠ 后三字母间空格归一化：`∠ A E G` → `∠AEG`
- 缺失 ∠ 前缀补充：`AEG=30°` → `∠AEG=30°`
- ∠角 冗余去除
- ∠ 后仅 2 字母标记为可疑

#### `_needs_secondary_symbol_pass(candidate) -> bool`

现有函数，触发条件：
- 角名重复字母（如 ∠CBC）
- 度数异常模式（数字后 ^ 而非 °）
- 缺失 ∠ 前缀的角度条件

#### `_merge_angle_assignments(primary, fallback) -> Optional[dict]`

现有函数，角度条件交叉修补：
- 仅替换题干开头条件片段和第一问求角名称
- 保留主路径中更干净的中文正文

#### `_select_preferred_candidate(primary, fallback) -> dict`

现有函数，择优逻辑：
1. 优先尝试角度条件合并修补
2. 兜底符号质量评分高出 10 分以上且总评分差距在 40 分以内 → 选兜底
3. 否则保持主路径

#### `_score_ocr_candidate(markdown_text, ocr_text) -> int`

现有函数，评分公式：
```
score = 核心字符数 + 数学符号数 × 2 + min(行数, 4) × 2 - 可疑字符数 × 5 - 孤立噪声数 × 3
```

#### `_is_strong_candidate(candidate) -> bool`

现有函数，强候选判定：
- `score >= 18` 或 `len(ocr_text) >= 24`

### formula_recognizer.py 改动

#### `recognize_with_structure(img_input, original_img=None) -> Optional[str]`

现有函数，改进：
- 接受 `original_img` 参数作为 Crop_Source
- 处理 `image` 类型 block：从 Crop_Source 裁剪 → PNG base64 → Markdown 图片
- 处理 `figure_title` 类型 block：斜体格式输出
- 处理 `text/formula/paragraph_title/doc_title` 类型 block：内容直接输出
- 无 `parsing_res_list` 时从 `res.markdown` 兜底

#### `_sort_blocks(parsing_list) -> List[dict]`

现有函数，排序逻辑：
- 有 `block_order` 的按 `block_order` 排序
- 无 `block_order` 的（image/figure_title）按 bbox y 坐标插入正确位置

#### `_crop_and_encode_image(img, bbox) -> Optional[str]`

现有函数，裁剪逻辑：
- bbox 坐标裁剪，边界检查
- 有效区域编码为 PNG base64 Data URI
- 无效/越界区域跳过并记录警告

### app.py

无需改动。现有接口已支持 `keep_original` 参数和完整的请求/响应流程。

## 数据模型

### Candidate（OCR 候选结果）

```python
{
    "variant": str,           # 视图名称，如 "legacy", "raw", "binary", "legacy+angle_repair"
    "markdown_text": str,     # 经 _fix_math_symbols 处理后的 Markdown 文本
    "ocr_text": str,          # 去除 LaTeX/图片标记后的纯文本
    "score": int,             # 质量评分
}
```

### Parsing_Block（PP-StructureV3 版面区域）

```python
{
    "block_label": str,       # "text" | "image" | "formula" | "figure_title" | "paragraph_title" | "doc_title"
    "block_content": str,     # 区域文本内容（image 类型为空）
    "block_bbox": List[float],# [x1, y1, x2, y2] 区域坐标
    "block_order": Optional[int],  # 阅读顺序（image/figure_title 为 None）
    "block_id": Optional[int],     # 区域 ID
}
```

### 角度条件（提取结构）

```python
{
    "full": str,    # 完整匹配文本，如 "∠AEG=30°"
    "label": str,   # 角名，如 "AEG"
    "degree": str,  # 度数，如 "30"
}
```



## 正确性属性

*属性（Property）是在系统所有合法执行中都应成立的特征或行为——本质上是对系统应做什么的形式化陈述。属性是人类可读规格与机器可验证正确性保证之间的桥梁。*

### Property 1: 连通域保护不变性

*对于任意* 图片中满足以下任一保护条件的连通域：(a) 填充率 > 0.4 且面积 > 30 像素，(b) 宽高比 > 5:1 或 < 1:5，(c) 面积超过图片总面积 1%，(d) 宽高均小于典型印刷字符 1.5 倍且填充率 > 0.35，`_remove_black_handwriting` 处理后该连通域的像素 SHALL 保持不变（不被替换为白色）。

**Validates: Requirements 1.1, 1.2, 1.4, 7.1, 7.2**

### Property 2: 彩色手写去除饱和度阈值

*对于任意* BGR 图片中 HSV 饱和度 ≤ 40 的像素，`enhance_for_math` 的彩色手写去除步骤 SHALL 不将其替换为白色。

**Validates: Requirements 1.3**

### Property 3: 白边宽度计算正确性

*对于任意* 非空图片，`add_white_border` 添加的白边宽度 SHALL 等于 `max(round(min(h, w) * 0.035), 12)` 像素，且输出图片的宽高 SHALL 分别增加 2 倍白边宽度。

**Validates: Requirements 1.8**

### Property 4: 版面区域排序正确性

*对于任意* parsing_block 列表，`_sort_blocks` 的输出 SHALL 满足：(a) 所有有 block_order 的 block 按 block_order 升序排列，(b) 所有无 block_order 的 block 按 bbox y 坐标插入到第一个 y 坐标大于自身的有序 block 之前。

**Validates: Requirements 2.1, 6.4**

### Property 5: 文本类型区域全覆盖

*对于任意* 包含 block_label 为 text/formula/paragraph_title/doc_title 且 block_content 非空的 parsing_block 列表，`recognize_with_structure` 的输出 SHALL 包含每个此类 block 的 block_content 文本。

**Validates: Requirements 2.3**

### Property 6: 候选评分公式正确性

*对于任意* markdown_text 和 ocr_text，`_score_ocr_candidate` 的返回值 SHALL 等于：`核心字符数(中文/英文/数字) + 数学符号数 × 2 + min(行数, 4) × 2 - 可疑字符数(�\`~) × 5 - 孤立噪声数(Il|连续) × 3`。

**Validates: Requirements 2.4**

### Property 7: 预处理保持图片尺寸

*对于任意* BGR 格式图片，`enhance_for_math` 的输出 SHALL 与输入具有相同的高度和宽度（像素分辨率不变）。

**Validates: Requirements 3.5**

### Property 8: 数学符号修正正确性

*对于任意* 包含以下误识别模式的文本：(a) Z/z/</L/乙/∟ + 大写字母 → ∠，(b) 数字 + ∘/o/O/^/º/˚/◦ → °，(c) 大写字母 + 11/\|1/1\|/\|\|/\\\\/Il/lI + 大写字母 → //，`_fix_math_symbols` SHALL 将其修正为对应的正确数学符号。

**Validates: Requirements 4.1, 4.2, 4.3, 4.6, 4.7**

### Property 9: Symbol_Fixer 幂等性

*对于任意* 包含数学符号的输入文本 t，`_fix_math_symbols(_fix_math_symbols(t))` SHALL 等于 `_fix_math_symbols(t)`。

**Validates: Requirements 4.9**

### Property 10: 角名可疑检测触发兜底

*对于任意* 包含 ∠XYZ 格式角名的候选结果，当角名中存在重复字母（如 ∠ABA、∠CBC）时，`_needs_secondary_symbol_pass` SHALL 返回 True；当所有角名字母均不重复时 SHALL 返回 False。

**Validates: Requirements 5.1**

### Property 11: 角度条件交叉修补正确性

*对于任意* 主路径候选（含可疑角名）和兜底候选（含正确角名）的配对，`_merge_angle_assignments` SHALL 用兜底结果中角名不重复的条目替换主路径中角名可疑的条目，且仅修改题干开头的条件片段。

**Validates: Requirements 5.3, 5.4**

### Property 12: 候选择优逻辑

*对于任意* 主路径候选和兜底候选的配对：(a) 当主路径纯文本长度 ≥ 24 且评分 ≥ 18 且符号无可疑时，SHALL 不触发兜底视图；(b) 当兜底符号质量评分高出主路径 10 分以上且总评分差距在 40 分以内时，SHALL 选择兜底结果。

**Validates: Requirements 1.5, 1.6, 5.5**

### Property 13: 图形裁剪编码正确性

*对于任意* 有效的图片和 bbox（x2 > x1, y2 > y1, 在图片边界内），`_crop_and_encode_image` SHALL 返回格式为 `![示意图](data:image/png;base64,...)` 的 Markdown 字符串，且 base64 解码后为有效的 PNG 图片。

**Validates: Requirements 6.1, 6.2**

### Property 14: Markdown 图片转 HTML 标签

*对于任意* 包含 `![alt](src)` 格式的 Markdown 文本，`_markdown_to_html` SHALL 将其转换为 `<div class="figure"><img src="..." alt="..." ...></div>` 格式；包含 `*text*` 格式的文本 SHALL 转换为 `<div class="figure-title"><em>text</em></div>` 格式。

**Validates: Requirements 6.5**

### Property 15: bbox 越界安全处理

*对于任意* 无效的 bbox（x2 ≤ x1, y2 ≤ y1, 坐标超出图片边界, 或裁剪结果为空），`_crop_and_encode_image` SHALL 返回 None 而不抛出异常。

**Validates: Requirements 6.6**

## 错误处理

| 场景 | 处理方式 | 模块 |
|------|---------|------|
| PP-StructureV3 pipeline 加载失败 | 记录错误日志，返回 None | formula_recognizer |
| PP-StructureV3 predict 抛异常 | 捕获异常，记录错误日志，返回 None | formula_recognizer |
| 无 parsing_res_list | 尝试从 res.markdown 兜底，仍无则跳过 | formula_recognizer |
| 图形 bbox 越界或裁剪为空 | 跳过该区域，记录警告日志，不中断流程 | formula_recognizer |
| 图形编码失败 | 跳过该区域，记录警告日志 | formula_recognizer |
| 主路径 OCR 无结果 | 触发兜底视图识别 | ocr_handler |
| 所有视图均无结果 | 返回空 ocr_text 和仅含原图的 HTML | ocr_handler |
| 图片解码失败 | Flask 层捕获异常，返回 500 错误 | app |
| 环境变量 OCR_MAX_VARIANTS 非法 | 默认值 2，限制 1-3 | ocr_handler |

## 测试策略

### 属性测试（Property-Based Testing）

使用 **pytest + hypothesis** 框架，每个属性测试最少 100 次迭代。

项目已有 hypothesis 测试基础（见 `test_image_preprocessor.py`、`test_recognize_image_properties.py`），新增属性测试遵循相同模式。

每个属性测试必须以注释标注对应的设计属性：
```python
# Feature: math-ocr-enhancement, Property 9: Symbol_Fixer 幂等性
```

重点属性测试：

| Property | 测试函数 | 生成策略 |
|----------|---------|---------|
| P1 连通域保护 | 生成含不同特征连通域的随机图片 | hypothesis numpy arrays + 绘制连通域 |
| P3 白边宽度 | 生成不同尺寸的随机图片 | st.integers(min/max) 控制宽高 |
| P4 block 排序 | 生成随机 parsing_block 列表 | st.lists + st.fixed_dictionaries |
| P6 评分公式 | 生成随机 markdown/ocr 文本 | st.text 含中文/英文/数学符号 |
| P8 符号修正 | 生成含误识别模式的随机文本 | 自定义策略组合误识别模式 |
| P9 幂等性 | 生成含数学符号的随机文本 | st.text 含数学符号字符集 |
| P13 图形裁剪 | 生成随机图片 + 有效 bbox | hypothesis numpy arrays + st.tuples |
| P15 bbox 越界 | 生成无效 bbox | st.tuples 含越界坐标 |

### 单元测试（Example-Based）

使用 **pytest**，覆盖以下场景：

- 需求 2.2：无 parsing_res_list 时从 markdown 兜底
- 需求 4.4：丄 → ⊥ 修正
- 需求 4.5：行首 .../.. → ∵/∴ 修正
- 需求 4.8：∠角 → ∠ 冗余去除
- 需求 4.10：∠ 后仅 2 字母标记可疑
- 需求 5.2：度数异常模式（数字+^）触发兜底
- 需求 5.4：角度修补仅替换题干开头和第一问
- 需求 6.3：figure_title 斜体格式输出
- 需求 7.4：recognize_with_structure 传入 original_img 参数

### 冒烟测试（Smoke）

- 需求 1.7：双边滤波参数 d=3, sigmaColor=30, sigmaSpace=30
- 需求 3.1-3.4：CLAHE、Unsharp Mask、形态学、自适应阈值参数检查
- 需求 7.3：彩色掩码膨胀 iterations=2

### 测试文件组织

```
ocr_service/
├── test_image_preprocessor.py          # 已有，扩展 P1/P2/P3/P7 属性测试
├── test_ocr_handler_symbols.py         # 已有，扩展 P8/P9 属性测试和符号修正示例
├── test_recognize_image_properties.py  # 已有，扩展 P12 候选择优属性测试
├── test_formula_recognizer.py          # 新增，P4/P5/P13/P14/P15 属性测试
└── test_smoke_params.py                # 新增，参数冒烟测试
```
