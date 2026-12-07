# 实现计划：数学题图片 OCR 识别率提升

## 概述

基于需求文档和设计文档，将改进拆分为三条主线：预处理保护（image_preprocessor.py）、后处理修正与候选择优（ocr_handler.py）、版面区域全覆盖与图形嵌入（formula_recognizer.py）。每条主线内部按增量步骤推进，测试紧跟实现，最后用实际样图做端到端回归验证。

## 任务

- [x] 1. 预处理模块改进 — 连通域保护与参数调优
  - [x] 1.1 调整 `_remove_black_handwriting` 连通域保护规则
    - 确认/补充四条保护规则：高填充率小区域（fill_ratio > 0.4 且 area > 30）、细长结构（宽高比 > 5:1 或 < 1:5）、大面积连通域（> 图片总面积 1%）、单字母标注（宽高 < 典型字符 1.5 倍且 fill_ratio > 0.35）
    - 确保跳过逻辑在连通域循环中正确生效
    - _需求: 1.1, 1.2, 1.4, 7.1, 7.2_

  - [x] 1.2 调整 `enhance_for_math` 彩色手写去除参数
    - 确认 HSV 饱和度阈值 S > 40，避免误删灰色印刷体
    - 确认彩色掩码膨胀 iterations=2，5×5 椭圆核
    - _需求: 1.3, 7.3_

  - [x] 1.3 确认 `enhance_for_math` 增强参数
    - CLAHE: clipLimit=1.5, tileGridSize=(8,8)
    - 双边滤波: d=3, sigmaColor=30, sigmaSpace=30
    - Unsharp Mask: sigmaX=1
    - 形态学闭运算: 不超过 3×3 结构元素
    - _需求: 1.7, 3.1, 3.2, 3.3, 3.5_

  - [x] 1.4 确认 `_make_binary_math_view` 参数
    - 自适应阈值: blockSize=31, C=11
    - 闭运算: 2×2 MORPH_RECT
    - _需求: 3.4_

  - [x] 1.5 确认 `add_white_border` 参数
    - border_ratio=0.035, min_border=12
    - _需求: 1.8_

  - [x] 1.6 编写属性测试 — Property 1: 连通域保护不变性
    - **Property 1: 连通域保护不变性**
    - 生成含不同特征连通域的随机图片，验证满足保护条件的连通域像素不被替换为白色
    - 在 `test_image_preprocessor.py` 中扩展
    - **验证: 需求 1.1, 1.2, 1.4, 7.1, 7.2**

  - [x] 1.7 编写属性测试 — Property 2: 彩色手写去除饱和度阈值
    - **Property 2: 彩色手写去除饱和度阈值**
    - 生成随机 BGR 图片，验证 HSV 饱和度 ≤ 40 的像素不被彩色去除步骤替换为白色
    - 在 `test_image_preprocessor.py` 中扩展
    - **验证: 需求 1.3**

  - [x] 1.8 编写属性测试 — Property 3: 白边宽度计算正确性
    - **Property 3: 白边宽度计算正确性**
    - 生成不同尺寸的随机图片，验证白边宽度 = max(round(min(h,w)*0.035), 12)，输出尺寸正确
    - 在 `test_image_preprocessor.py` 中扩展
    - **验证: 需求 1.8**

  - [x] 1.9 编写属性测试 — Property 7: 预处理保持图片尺寸
    - **Property 7: 预处理保持图片尺寸**
    - 生成随机 BGR 图片，验证 `enhance_for_math` 输出与输入具有相同的高度和宽度
    - 在 `test_image_preprocessor.py` 中扩展
    - **验证: 需求 3.5**

  - [x] 1.10 编写冒烟测试 — 预处理参数检查
    - 新建 `test_smoke_params.py`，检查 CLAHE、双边滤波、Unsharp Mask、形态学、自适应阈值、彩色膨胀等参数值
    - _需求: 1.7, 3.1, 3.2, 3.3, 3.4, 7.3_

- [x] 2. 检查点 — 预处理模块
  - 确保所有测试通过，如有问题请向用户确认。

- [x] 3. 后处理模块改进 — 符号修正与候选择优
  - [x] 3.1 增强 `_fix_math_symbols` 修正规则
    - 确认/补充所有误识别模式修正：∠、°、//、⊥、∵、∴
    - 新增：∠ 后三字母间空格归一化、缺失 ∠ 前缀补充、∠角冗余去除
    - 新增：∠ 后仅 2 字母标记为可疑（添加注释标记或日志）
    - _需求: 4.1, 4.2, 4.3, 4.4, 4.5, 4.6, 4.7, 4.8, 4.10_

  - [x] 3.2 确认 `_needs_secondary_symbol_pass` 触发条件
    - 角名重复字母（∠CBC）、度数异常（数字+^）、缺失 ∠ 前缀
    - _需求: 5.1, 5.2_

  - [x] 3.3 确认 `_merge_angle_assignments` 交叉修补逻辑
    - 仅替换题干开头条件片段和第一问求角名称
    - 保留主路径中更干净的中文正文
    - _需求: 5.3, 5.4_

  - [x] 3.4 确认 `_select_preferred_candidate` 择优逻辑
    - 兜底符号质量评分高出 10 分以上且总评分差距在 40 分以内 → 选兜底
    - _需求: 5.5_

  - [x] 3.5 确认 `_score_ocr_candidate` 评分公式
    - 核心字符数 + 数学符号数×2 + min(行数,4)×2 - 可疑字符数×5 - 孤立噪声数×3
    - _需求: 2.4_

  - [x] 3.6 确认 `_is_strong_candidate` 和兜底触发阈值
    - score >= 18 或 ocr_text 长度 >= 24 时为强候选
    - 主路径偏弱时触发兜底，最多 OCR_MAX_VARIANTS 个视图（默认 2，范围 1-3）
    - _需求: 1.5, 1.6_

  - [x] 3.7 编写属性测试 — Property 8: 数学符号修正正确性
    - **Property 8: 数学符号修正正确性**
    - 生成含误识别模式的随机文本，验证修正为对应正确数学符号
    - 在 `test_ocr_handler_symbols.py` 中扩展
    - **验证: 需求 4.1, 4.2, 4.3, 4.6, 4.7**

  - [x] 3.8 编写属性测试 — Property 9: Symbol_Fixer 幂等性
    - **Property 9: Symbol_Fixer 幂等性**
    - 生成含数学符号的随机文本，验证 `_fix_math_symbols(f(t)) == f(t)`
    - 在 `test_ocr_handler_symbols.py` 中扩展
    - **验证: 需求 4.9**

  - [x] 3.9 编写属性测试 — Property 10: 角名可疑检测触发兜底
    - **Property 10: 角名可疑检测触发兜底**
    - 生成含 ∠XYZ 格式角名的候选结果，验证重复字母触发 True，不重复返回 False
    - 在 `test_ocr_handler_symbols.py` 中扩展
    - **验证: 需求 5.1**

  - [x] 3.10 编写属性测试 — Property 6: 候选评分公式正确性
    - **Property 6: 候选评分公式正确性**
    - 生成随机 markdown/ocr 文本，验证评分公式计算结果
    - 在 `test_recognize_image_properties.py` 中扩展
    - **验证: 需求 2.4**

  - [x] 3.11 编写单元测试 — 符号修正示例
    - 测试 丄→⊥ 修正、行首 .../.. → ∵/∴ 修正、∠角→∠ 冗余去除、∠ 后仅 2 字母标记可疑
    - 在 `test_ocr_handler_symbols.py` 中扩展
    - _需求: 4.4, 4.5, 4.8, 4.10_

  - [x] 3.12 编写属性测试 — Property 12: 候选择优逻辑
    - **Property 12: 候选择优逻辑**
    - 验证强候选不触发兜底、兜底符号质量高出 10 分且总评分差距在 40 分以内时选兜底
    - 在 `test_recognize_image_properties.py` 中扩展
    - **验证: 需求 1.5, 1.6, 5.5**

- [x] 4. 检查点 — 后处理模块
  - 确保所有测试通过，如有问题请向用户确认。

- [x] 5. 版面区域模块改进 — 区域排序、图形裁剪与嵌入
  - [x] 5.1 完善 `_sort_blocks` 排序逻辑
    - 有 block_order 的按 block_order 升序
    - 无 block_order 的（image/figure_title）按 bbox y 坐标插入正确位置
    - _需求: 2.1, 6.4_

  - [x] 5.2 完善 `recognize_with_structure` 区域处理
    - 处理 text/formula/paragraph_title/doc_title 类型 block：内容直接输出
    - 处理 image 类型 block：从 Crop_Source（original_img）裁剪 → PNG base64 → Markdown 图片
    - 处理 figure_title 类型 block：斜体格式 `*标题文字*` 输出
    - 无 parsing_res_list 时从 res.markdown 兜底
    - _需求: 2.1, 2.2, 2.3, 6.1, 6.2, 6.3, 6.4, 7.4_

  - [x] 5.3 确认 `_crop_and_encode_image` 裁剪与编码逻辑
    - bbox 边界检查，无效/越界区域跳过并记录警告
    - 有效区域编码为 PNG base64 Data URI
    - _需求: 6.1, 6.2, 6.6_

  - [x] 5.4 确认 `_markdown_to_html` 图片和标题转换
    - `![alt](src)` → `<div class="figure"><img ...></div>`
    - `*text*` → `<div class="figure-title"><em>text</em></div>`
    - _需求: 6.5_


  - [x] 5.5 新建 `test_formula_recognizer.py` — Property 4: 版面区域排序正确性
    - **Property 4: 版面区域排序正确性**
    - 生成随机 parsing_block 列表，验证有 block_order 的按升序排列，无 block_order 的按 bbox y 坐标插入正确位置
    - **验证: 需求 2.1, 6.4**

  - [x] 5.6 编写属性测试 — Property 5: 文本类型区域全覆盖
    - **Property 5: 文本类型区域全覆盖**
    - 生成含 text/formula/paragraph_title/doc_title 的 parsing_block 列表，验证输出包含所有非空 block_content
    - 在 `test_formula_recognizer.py` 中编写
    - **验证: 需求 2.3**

  - [x] 5.7 编写属性测试 — Property 13: 图形裁剪编码正确性
    - **Property 13: 图形裁剪编码正确性**
    - 生成随机图片和有效 bbox，验证返回 `![示意图](data:image/png;base64,...)` 格式且 base64 解码为有效 PNG
    - 在 `test_formula_recognizer.py` 中编写
    - **验证: 需求 6.1, 6.2**

  - [x] 5.8 编写属性测试 — Property 14: Markdown 图片转 HTML 标签
    - **Property 14: Markdown 图片转 HTML 标签**
    - 验证 `![alt](src)` → `<div class="figure">` 和 `*text*` → `<div class="figure-title">`
    - 在 `test_formula_recognizer.py` 中编写
    - **验证: 需求 6.5**

  - [x] 5.9 编写属性测试 — Property 15: bbox 越界安全处理
    - **Property 15: bbox 越界安全处理**
    - 生成无效 bbox（x2≤x1, y2≤y1, 坐标超出边界），验证返回 None 不抛异常
    - 在 `test_formula_recognizer.py` 中编写
    - **验证: 需求 6.6**

  - [x] 5.10 编写单元测试 — 版面区域处理示例
    - 测试无 parsing_res_list 时从 markdown 兜底（需求 2.2）
    - 测试 figure_title 斜体格式输出（需求 6.3）
    - 测试 recognize_with_structure 传入 original_img 参数（需求 7.4）
    - 在 `test_formula_recognizer.py` 中编写

- [x] 6. 检查点 — 版面区域模块
  - 确保所有测试通过，如有问题请向用户确认。

- [x] 7. 集成与端到端连接
  - [x] 7.1 确认 `recognize_image` 主流程串联
    - 主路径 → 强候选判定 → 符号可疑检测 → 兜底视图 → 角度条件交叉修补 → 择优 → HTML 转换
    - 确认 Crop_Source（original_img）在主路径和兜底路径中均正确传递给 `recognize_with_structure`
    - _需求: 1.5, 1.6, 5.1, 5.2, 5.3, 5.4, 5.5, 7.4_

  - [x] 7.2 编写属性测试 — Property 11: 角度条件交叉修补正确性
    - **Property 11: 角度条件交叉修补正确性**
    - 生成含可疑角名的主路径候选和含正确角名的兜底候选，验证修补逻辑仅修改题干开头条件片段
    - 在 `test_ocr_handler_symbols.py` 中扩展
    - **验证: 需求 5.3, 5.4**

- [x] 8. 实际样图回归测试
  - [x] 8.1 添加样图测试资源
    - 在 `ocr_service/test_fixtures/` 目录下放置初中数学几何试卷样图（含印刷体题目、手写解答、红色批改、几何图形）
    - 创建 `ocr_service/test_fixtures/README.md` 说明样图来源和预期识别内容
    - _需求: 全部_

  - [x] 8.2 编写样图回归测试
    - 新建 `ocr_service/test_regression_sample.py`
    - 测试用例加载实际样图，调用 `recognize_image` 端到端识别
    - 断言：返回结果非空、包含关键几何术语（∠、°、//、⊥ 等）、包含图形嵌入（`<div class="figure">`）、ocr_text 长度合理
    - 断言：预处理不破坏印刷体文字（识别出的核心字符数 > 阈值）
    - 断言：数学符号修正后无明显误识别残留（无 Z+大写字母、无数字+^等模式）
    - 使用 `@pytest.mark.regression` 标记，便于单独运行
    - _需求: 1.1-1.8, 2.1-2.4, 3.1-3.5, 4.1-4.10, 5.1-5.5, 6.1-6.6, 7.1-7.4_

- [x] 9. 最终检查点
  - 确保所有测试通过，如有问题请向用户确认。

## 说明

- 标记 `*` 的子任务为可选测试任务，可跳过以加速 MVP
- 每个任务引用了具体的需求编号，确保可追溯
- 检查点任务用于增量验证，确保每个模块改进后系统仍然稳定
- 属性测试验证设计文档中定义的正确性属性，使用 pytest + hypothesis
- 任务 8（实际样图回归测试）是用户特别要求的，使用真实初中数学几何试卷照片做端到端验证
