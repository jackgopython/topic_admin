# 需求文档：数学题图片 OCR 识别率提升（CPU 环境）

## 简介

在纯 CPU 环境下，针对初中数学几何试卷照片的 OCR 识别，解决三个核心痛点：**题目文字不完整**、**数学符号识别丢失**、**几何示意图缺失**。当前系统基于 PP-StructureV3 做版面分析 + OCR + 公式识别，已具备手写去除、图像增强、纠偏、多视图兜底等基础能力。本次改进聚焦于上述三个实际问题的根因修复，不引入 GPU 依赖。

## 术语表

- **Preprocessor**: `image_preprocessor.py` 模块，负责图片预处理（手写去除、增强、纠偏等）
- **OCR_Handler**: `ocr_handler.py` 模块，负责 OCR 主路径调度、多候选评分择优、数学符号后处理修正
- **Formula_Recognizer**: `formula_recognizer.py` 模块，封装 PP-StructureV3 pipeline 的调用和版面区域排序
- **Symbol_Fixer**: `_fix_math_symbols` 函数，负责修正 OCR 常见的数学符号误识别
- **Candidate**: OCR 识别的一个候选结果，包含 variant 名称、markdown 文本、纯文本和质量评分
- **Parsing_Block**: PP-StructureV3 返回的版面区域块，包含 block_label（text/image/formula/figure_title）、block_content、block_bbox 等字段
- **Crop_Source**: 用于裁剪图形区域的原始图片，应为未经激进预处理的版本，以保留图形完整性

## 需求

### 需求 1：题目文字完整性 — 减少预处理误伤

**用户故事：** 作为一名使用 OCR 系统的学生，我想要系统识别出完整的题目文字，以便我能看到题目的全部内容而不是残缺的片段。

#### 验收标准

1. WHILE 执行黑色手写去除时，THE Preprocessor SHALL 跳过填充率高于 0.4 且面积大于 30 像素的连通域，避免将小号印刷字符（上下标、序号等）误判为手写痕迹
2. WHILE 执行黑色手写去除时，THE Preprocessor SHALL 跳过宽高比大于 5:1 或小于 1:5 的细长连通域，保护分数线、等号、几何线段等结构
3. WHILE 执行彩色手写去除时，THE Preprocessor SHALL 仅去除 HSV 饱和度大于 40 的彩色像素，避免将低饱和度的灰色印刷体文字误判为彩色笔迹
4. WHILE 执行黑色手写去除时，THE Preprocessor SHALL 对宽高均小于典型印刷字符尺寸 1.5 倍且填充率高于 0.35 的单个连通域予以保留，保护几何题中 A、B、C 等单个大写字母标注不被误删为手写痕迹
5. WHEN 主路径识别结果的纯文本长度不足 24 字符或评分低于 18 时，THE OCR_Handler SHALL 触发兜底视图识别，最多尝试 OCR_MAX_VARIANTS 个视图（默认 2，范围 1-3），从中择优
6. WHEN 兜底视图的总评分高于主路径结果且纯文本更长时，THE OCR_Handler SHALL 选择兜底视图结果，确保文字更完整的候选被优先采用
7. THE Preprocessor SHALL 在双边滤波时使用 d=3、sigmaColor=30、sigmaSpace=30，避免过度平滑导致浅色印刷体文字边缘模糊而被 OCR 漏识别
8. THE Preprocessor SHALL 为图片补充白边（边框比例 3.5%，最小 12 像素），减少贴边文字被版面检测遗漏的情况

### 需求 2：题目文字完整性 — 版面区域全覆盖

**用户故事：** 作为一名使用 OCR 系统的学生，我想要系统不遗漏图片中任何文字区域，以便题目的每一行文字都能被识别出来。

#### 验收标准

1. WHEN PP-StructureV3 返回 parsing_res_list 时，THE Formula_Recognizer SHALL 按 block_order 排序所有 Parsing_Block，对 block_order 为 None 的区域（image/figure_title）按 bbox 的 y 坐标插入到正确的阅读位置
2. WHEN PP-StructureV3 未返回 parsing_res_list 时，THE Formula_Recognizer SHALL 尝试从 res.markdown 属性获取识别结果作为兜底，不直接返回空结果
3. WHEN Parsing_Block 的 block_label 为 text、formula、paragraph_title 或 doc_title 且 block_content 非空时，THE Formula_Recognizer SHALL 将其内容加入最终输出，不遗漏任何文本类型的区域
4. THE OCR_Handler SHALL 对每个候选结果计算质量评分，评分公式包含：核心字符数（中文/英文/数字）+ 数学符号数 × 2 + min(行数, 4) × 2 - 可疑字符数 × 5 - 孤立噪声数 × 3

### 需求 3：数学符号识别 — 预处理阶段保护

**用户故事：** 作为一名使用 OCR 系统的学生，我想要系统在预处理阶段保护数学符号的视觉特征，以便 ∠、°、//、⊥ 等符号不会在图像增强过程中被破坏。

#### 验收标准

1. THE Preprocessor SHALL 在 CLAHE 增强时使用 clipLimit=1.5 和 tileGridSize=(8,8)，避免过度增强导致 ∠ 符号的两条细线被噪点淹没
2. THE Preprocessor SHALL 在 Unsharp Mask 锐化时使用 sigmaX=1，对 ∠ 的尖角、° 的小圆圈、// 的两条斜线等细小结构更友好
3. WHILE 执行形态学操作时，THE Preprocessor SHALL 使用不超过 3×3 的结构元素进行闭运算，避免将 // 的两条斜线合并为一条粗线或将 ∠ 的开口封闭
4. THE Preprocessor SHALL 在生成 Binary_View 兜底视图时，使用自适应阈值（blockSize=31, C=11）并配合 2×2 闭运算，补救因二值化导致的符号断裂
5. WHILE 执行双边滤波和锐化时，THE Preprocessor SHALL 对数学符号（∠、⊥、√ 等）与紧邻字母的粘连区域保持原始像素分辨率，避免因滤波模糊导致紧邻符号的第一个字母（如 ∠A 中的 A）笔画被破坏或与符号笔画融合而无法被 OCR 引擎分割识别

### 需求 4：数学符号识别 — 后处理修正

**用户故事：** 作为一名使用 OCR 系统的学生，我想要系统能在 OCR 识别后修正被误识别的数学符号，以便 ∠、°、//、⊥ 等符号在最终结果中是正确的。

#### 验收标准

1. WHEN OCR 结果中出现角度符号的误识别模式（Z、z、<、L、乙、∟ 出现在大写字母或数字前）时，THE Symbol_Fixer SHALL 将其修正为 ∠（U+2220）
2. WHEN OCR 结果中出现度数符号的误识别模式（∘、o、O、^、º、˚、◦ 出现在数字后且后面不跟字母）时，THE Symbol_Fixer SHALL 将其修正为 °（U+00B0）
3. WHEN OCR 结果中出现平行符号的误识别模式（11、/1、1/、||、\\、Il、lI 出现在两个大写字母之间）时，THE Symbol_Fixer SHALL 将其修正为 //
4. WHEN OCR 结果中出现垂直符号的误识别模式（丄 后跟字母）时，THE Symbol_Fixer SHALL 将其修正为 ⊥（U+22A5）
5. WHEN OCR 结果中出现因果推理符号的误识别模式（行首 ... 后跟大写字母或 ∠）时，THE Symbol_Fixer SHALL 将其修正为 ∵（U+2235）；行首 .. 修正为 ∴（U+2234）
6. WHEN OCR 结果中 ∠ 后紧跟三个大写字母且字母间有空格时，THE Symbol_Fixer SHALL 去除空格归一化为 ∠ABC 格式
7. WHEN OCR 结果中出现三个大写字母后跟 =数字° 但前面没有 ∠ 时，THE Symbol_Fixer SHALL 自动补充 ∠ 前缀（如 AEG=30° → ∠AEG=30°）
8. THE Symbol_Fixer SHALL 去除 ∠角 这类重复表达
9. FOR ALL 包含数学符号的输入文本，经过 Symbol_Fixer 处理后再次处理 SHALL 产生相同的结果（幂等性）
10. WHEN OCR 结果中 ∠ 后仅跟 2 个大写字母（如 ∠BC）时，THE Symbol_Fixer SHALL 将其标记为可疑角名（几何题中角通常由 3 个大写字母表示顶点和两边上的点），并尝试从上下文或兜底候选中恢复缺失的第一个字母；若无法恢复，SHALL 在该角名旁添加可疑标记以提示用户核对

### 需求 5：数学符号识别 — 角度条件修补

**用户故事：** 作为一名使用 OCR 系统的学生，我想要系统能在多候选结果之间交叉修补角度条件中的错误，以便 ∠AEG=30° 这类关键几何条件不会因为单次 OCR 误读而丢失。

#### 验收标准

1. WHEN 主路径结果中角名存在重复字母（如 ∠CBC、∠ABA）时，THE OCR_Handler SHALL 判定角名可疑并触发兜底视图再识别
2. WHEN 主路径结果中出现度数符号的异常模式（数字后跟 ^ 而非 °）时，THE OCR_Handler SHALL 判定结果可疑并触发兜底视图再识别
3. WHEN 主路径和兜底路径都包含角度条件（∠ABC=N°）时，THE OCR_Handler SHALL 按位置对齐两组角度条件，用兜底结果中角名不重复的条目替换主路径中角名可疑的条目
4. WHILE 执行角度条件修补时，THE OCR_Handler SHALL 仅替换题干开头的条件片段和第一问中的求角名称，保留主路径中更干净的中文正文部分
5. WHEN 兜底结果的符号质量评分高出主路径 10 分以上且总评分差距在 40 分以内时，THE OCR_Handler SHALL 整体选择兜底结果

### 需求 6：几何示意图识别与嵌入

**用户故事：** 作为一名使用 OCR 系统的学生，我想要系统能识别并保留题目中的几何示意图（图1、图2、备用图），以便我在查看识别结果时能看到完整的图形信息。

#### 验收标准

1. WHEN PP-StructureV3 检测到 block_label 为 image 的 Parsing_Block 时，THE Formula_Recognizer SHALL 从 Crop_Source（原始图片，未经手写去除）中按 block_bbox 坐标裁剪该区域
2. WHEN 裁剪的图形区域有效（宽度 > 0 且高度 > 0 且像素数据非空）时，THE Formula_Recognizer SHALL 将其编码为 PNG 格式的 base64 Data URI，并以 Markdown 图片语法 `![示意图](data:image/png;base64,...)` 嵌入到输出中
3. WHEN PP-StructureV3 检测到 block_label 为 figure_title 的 Parsing_Block 时，THE Formula_Recognizer SHALL 将其内容以斜体格式（`*标题文字*`）输出，并按 y 坐标位置紧邻对应的图形区域
4. THE Formula_Recognizer SHALL 将图形区域和图形标题按 bbox 的 y 坐标插入到有序文本块的正确阅读位置，而非统一追加到末尾
5. THE OCR_Handler SHALL 在将 Markdown 转换为 HTML 时，将 `![alt](src)` 转换为 `<img>` 标签包裹在 `<div class="figure">` 中，将 `*text*` 转换为 `<em>` 标签包裹在 `<div class="figure-title">` 中
6. IF 图形区域的 bbox 坐标超出图片边界或裁剪结果为空时，THEN THE Formula_Recognizer SHALL 跳过该区域并记录警告日志，不中断整体识别流程

### 需求 7：几何示意图识别 — 预处理保护

**用户故事：** 作为一名使用 OCR 系统的学生，我想要系统在预处理阶段不破坏几何图形的线条和标注，以便 PP-StructureV3 能正确检测到图形区域并裁剪出清晰的示意图。

#### 验收标准

1. THE Preprocessor SHALL 在执行黑色手写去除时，跳过面积超过图片总面积 1% 的大连通域，避免将几何图形的线条组合误判为手写痕迹
2. THE Preprocessor SHALL 在执行黑色手写去除时，保护宽高比大于 5:1 或小于 1:5 的细长连通域（几何线段、辅助线等）
3. WHILE 执行彩色手写去除时，THE Preprocessor SHALL 仅膨胀彩色掩码 2 次（5×5 椭圆核），避免过度膨胀覆盖到相邻的几何图形线条
4. THE Formula_Recognizer SHALL 在调用 PP-StructureV3 时传入预处理后的图片用于版面检测和 OCR，同时保留原始图片（或仅做几何校正的版本）作为 Crop_Source 用于图形区域裁剪
