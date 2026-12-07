# Bugfix Requirements Document

## Introduction

题目（subject_topic）与用户（user）之间缺少关联关系。当前系统中，用户上传题目后，题目表不记录上传者信息（缺少 `user_id` 字段），导致无法追溯题目归属，也无法按用户筛选题目列表。这是一个数据模型层面的缺陷，影响多租户场景下的数据隔离和用户体验。

数据库中已有题目数据存在，系统目前只有一个用户。在添加 `user_id` 字段时，需要将已有题目数据全部关联到该已有用户，确保数据不丢失。迁移策略为：先添加 nullable 的 `user_id` 列，将已有数据的 `user_id` 更新为当前唯一用户的 ID，然后将该列设为 NOT NULL。

## Bug Analysis

### Current Behavior (Defect)

1.1 WHEN 已认证用户通过 `/api/confirm` 上传题目 THEN 系统将题目写入 `topic.subject_topic` 表但不记录上传者的 `user_id`，题目与用户之间没有任何关联

1.2 WHEN 用户请求 `/api/problems` 查询题目列表 THEN 系统返回所有用户的全部题目，无法按当前用户过滤，用户无法只查看自己上传的题目

1.3 WHEN 查看 `topic.subject_topic` 表结构 THEN 表中不存在 `user_id` 列，缺少与 `topic."user"` 表的外键关联

1.4 WHEN 系统为 `topic.subject_topic` 表添加 NOT NULL 的 `user_id` 列 THEN 已有题目数据因缺少 `user_id` 值而导致迁移失败或数据丢失

### Expected Behavior (Correct)

2.1 WHEN 已认证用户通过 `/api/confirm` 上传题目 THEN 系统 SHALL 从请求 context 中提取当前用户 ID，并将其作为 `user_id` 存入 `topic.subject_topic` 表，建立题目与上传者的关联

2.2 WHEN 用户请求题目列表并提供用户筛选参数 THEN 系统 SHALL 支持按 `user_id` 过滤题目，使用户能够只查看自己上传的题目

2.3 WHEN `topic.subject_topic` 表结构被检查 THEN 表中 SHALL 存在 `user_id` 整型列，引用 `topic."user"(id)`，用于记录题目的上传者

2.4 WHEN 系统执行数据库迁移添加 `user_id` 列 THEN 系统 SHALL 先添加 nullable 的 `user_id` 列，然后将所有已有题目的 `user_id` 更新为系统中已有唯一用户的 ID，最后将该列设为 NOT NULL，确保已有数据不丢失

### Unchanged Behavior (Regression Prevention)

3.1 WHEN 用户按标签（tag_id）、题目类型（several）、正确状态（right）或日期范围筛选题目 THEN 系统 SHALL CONTINUE TO 正确返回符合条件的题目列表

3.2 WHEN 用户通过 `/api/upload` 上传图片进行 OCR 识别 THEN 系统 SHALL CONTINUE TO 正常完成图片清洁和识别流程，不受用户关联改动影响

3.3 WHEN 用户对已有题目执行删除、更新正确状态、更新题目内容等操作 THEN 系统 SHALL CONTINUE TO 正常执行这些操作

3.4 WHEN 用户通过 `/api/confirm` 入库题目并关联标签 THEN 系统 SHALL CONTINUE TO 在事务中正确关联标签，标签功能不受影响

3.5 WHEN 数据库迁移完成后查询已有题目数据 THEN 系统 SHALL CONTINUE TO 返回所有已有题目，数据条数和内容与迁移前一致，不存在数据丢失
