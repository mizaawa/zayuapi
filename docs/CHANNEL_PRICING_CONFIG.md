# 渠道定价配置 JSON v1：导出与导入

**导入前先导出目标渠道作备份。** 导入会一次性替换该渠道的整份定价配置，不是合并。只想改一项时，应编辑目标渠道导出的副本，保留其他平台和规则。校验失败不会写入部分配置。

## 管理员操作

在管理后台打开已保存的渠道，选择「导出渠道定价配置」或「导入渠道定价配置」。导出包含**所有平台已保存的数据**，即使平台当前未勾选或没有绑定分组；不含编辑器草稿。导入会替换未保存的定价编辑。渠道 ID、名称、描述、状态、时间戳、凭证及定价或规则的行 ID 不随文件传输，也不会修改其他渠道。

| API | 用法 |
| --- | --- |
| `GET /api/v1/admin/channels/:id/pricing-config` | `:id` 为已有渠道的正整数 ID。只把成功响应的 **`data` 对象**保存为 UTF-8 `.json` 文件。 |
| `PUT /api/v1/admin/channels/:id/pricing-config` | URL 指定目标渠道。以 `Content-Type: application/json` 发送文件原文，不包 `data`，不用 multipart。请求体最大 **2 MiB（2,097,152 字节）**；服务器不保存上传文件。 |

两个接口都需要管理员权限：`Authorization: Bearer <管理员 JWT>` 或 `x-api-key: <管理员 API Key>`。凭证只放在请求头。

## 模型 ID 大小写

同一平台可以分别给 `Studio` 和 `studio` 定价，也可以为它们设置不同的映射目标。配置了两种拼写时，请求必须使用广场列出的准确 ID；`STUDIO` 不会随机命中某张卡。只配置一种拼写的旧渠道仍可忽略大小写匹配定价；这不代表上游也接受任意拼写。映射目标按原样转发，广场只展示当前分组可用的 ID。

通配符仍忽略大小写，不能与其覆盖的规则重复配置。视频分辨率标签也仍忽略大小写，例如 `720p` 与 `720P` 是同一档。

## 可直接导入的示例

下例不依赖任何分组、账号 ID 或官方模型价格。**直接导入会解除目标渠道的所有分组绑定、清空其账号统计规则，并替换原有映射和价格。**

```json
{
  "version": 1,
  "billing_model_source": "channel_mapped",
  "restrict_models": false,
  "apply_pricing_to_account_stats": false,
  "features_config": {
    "pricing_currency": {
      "custom": { "official_cny": false, "discounted_cny": false }
    }
  },
  "group_ids": [],
  "model_mapping": { "custom": { "demo-chat": "demo-chat-v1" } },
  "model_pricing": [
    {
      "platform": "custom",
      "models": ["demo-chat-v1"],
      "billing_mode": "token",
      "input_price": 0.000002,
      "output_price": 0.000006,
      "cache_write_price": null,
      "cache_read_price": 0,
      "image_input_price": null,
      "image_output_price": null,
      "per_request_price": null,
      "intervals": []
    }
  ],
  "account_stats_pricing_rules": []
}
```

价格使用数据库单位，**不是界面上的每百万 token 价格**。上例每个输入 token 为 `0.000002`，即每百万为 `2`；输出每百万为 `6`。`null` 表示未配置，不等于免费；`0` 是明确的零价。价格须为非负 JSON 数字，不能加引号或超过对应字段的存储精度。

## v1 字段速查

示例中的 **9 个顶层字段全部必填**。`version` 只能是整数 `1`。集合中的 `[]` 或 `{}` 清空对应项，不表示沿用旧值；缺字段、顶层空对象或用 `null` 代替集合都会被拒绝。

| 字段 | 含义与约束 |
| --- | --- |
| `billing_model_source` | 计费用的模型名：`requested`（请求名）、`upstream`（上游名）、`channel_mapped`（渠道映射后的名）。 |
| `restrict_models` / `apply_pricing_to_account_stats` | 都是布尔值。前者限制可用模型到定价列表：开启后未定价模型的请求被拒绝，API Key 拉取的模型列表也只显示已定价模型（新建渠道默认开启；导入文件必须显式给值）；后者决定未命中自定义统计规则时是否对账号统计使用渠道定价。 |
| `features_config` | 只接受四项：`pricing_currency` 按平台填 `official_cny` 和 `discounted_cny` 两个布尔值（仅控制显示符号，不换算价格）；`web_search_emulation` 为平台到布尔值的对象；`bedrock_cc_compat` 和 `codex_image_generation_bridge` 各可为布尔值或平台到布尔值的对象。`{}` 清除这四项；数据库内其他功能键不导出、不覆盖。 |
| `model_mapping` / `model_pricing` | 映射格式为 `{平台: {源模型: 目标模型}}`；定价为价格卡数组。平台值：`anthropic`、`openai`、`gemini`、`antigravity`、`grok`、`custom`、`composite`。不以当前界面所选平台为限。 |
| `group_ids` | 该渠道绑定的分组 ID 数组。ID 必须在**目标数据库**存在、为正整数且在同一数组内不重复；不能占用别的渠道已绑定的分组。跨实例时先按实际分组核对并改写 ID，同号不代表同一分组。 |
| `account_stats_pricing_rules` | 按数组顺序匹配，首条匹配的规则优先。规则由 `name`（可选名称）、`group_ids`、`account_ids`、`pricing`（非空价格卡数组）组成。至少指定一个分组或账号；规则分组须在顶层 `group_ids` 内。账号 ID 也须按目标数据库核对。规则定价须覆盖所选分组和账号的平台；历史统计价格卡的 `platform: ""` 匹配任意平台，普通渠道价格卡不能留空。 |

### 价格卡、阶梯与时段

- 价格卡必填 `platform`、`models`（1–100 个模型名或末尾带 `*` 的模式）、`billing_mode`。同一平台的定价模式不能重复或相互覆盖；映射源也不能互相冲突。
- `token`、`token_peak` 的六个单 token 价格是 `input_price`、`output_price`、`cache_write_price`、`cache_read_price`、`image_input_price`、`image_output_price`。`per_request`、`image`、`video`、`video_per_request` 使用 `per_request_price`，单位分别是**每次请求、每张图、每生成一秒视频、每条完成的视频**；须有默认价或已定价的层级。
- 两种视频价格卡都支持 `media_limits`。其中 `max_images`、`max_audios`、`max_videos` 分别限制每次请求的参考图片、音频和视频数量。省略或填 `null` 表示该价格卡不设上限；`0` 表示禁止；正整数表示最多允许的数量。例如 `"media_limits": {"max_audios": 0, "max_videos": 2}` 允许最多两段参考视频，不允许参考音频。工作台同时计算上传文件和 URL，并遵守分组、渠道和模型本身更严格的限制。模型广场将参考素材的正数上限显示为 `0-上限`（例如最多 3 张参考图显示 `0-3`），上限为 0 显示「不支持」，没有有效上限显示「不限」。
- **视频按秒**（`video`）可以在 `media_limits` 里单独设置 `min_seconds`（最小时长）和 `max_seconds`（最大时长）。两端均可留空：省略或 `null` 表示该卡不限制这一端，旧配置无需修改。两端接受非负整数、含边界；最小值不得超过最大值。例如 `{"min_seconds": 5, "max_seconds": 12}` 允许 5–12 秒；两端都填 `5` 则只允许 5 秒。下限填 `0` 不增加门槛，生成时长仍须为正。分组和渠道同时配置时取交集；工作台同时遵守模型支持的时长。过短请求直接拒绝，不会补足秒数计费。**视频按次**仍使用下述分辨率时长分档。
- `intervals` 是阶梯数组。每项必填 `min_tokens`，可填 `max_tokens`、`tier_label`、`sort_order` 和至少一个价格（输入、输出、缓存写、缓存读或 `per_request_price`）。token 区间为 `(min_tokens, max_tokens]`，不能重叠；`max_tokens: null` 表示最后一档无上限。按次或媒体计费每档须填非空的 `tier_label` 和 `per_request_price`。`per_request`、`image`、`video` 的档名不能重复；`video_per_request` 可按下述规则在同一分辨率下分档。
- `time_windows` 仅用于 `token_peak`。每项含 `start`、`end` 和上述六个 token 价格中的至少一个。时间用上海时区 `HH:MM`，包含开始、不含结束，可跨午夜。可选 `weekdays` 是不重复的 1–7 整数数组（周一至周日），省略表示每日，显式 `null` 或空数组无效。只有上海自然日和时刻同时命中才覆盖兜底价；同一天的时间段不能重叠，不同星期允许相同时段。卡上必须有兜底 `input_price` 和 `output_price`，且不能同时设阶梯。

### 视频按次：同一分辨率按成片时长分档

仅 `video_per_request` 支持区间字段 `start_seconds` / `end_seconds`，渠道价格卡和账号统计规则内的价格卡写法相同。档名可用 `480p`、`720p`、`768p`、`1080p`、`2k` 或 `4k`，比较时不区分大小写。

- 两端都不填或都为 `null`：该分辨率沿用旧的全时长价。导出时省略空端点；旧配置无需修改。
- 分段时两端都要填正整数（不超过 2147483647），且起点不大于终点。两端都包含，`[5,5]` 只支持生成 5 秒的视频，模型广场显示为「5 秒」，不显示为「5–5 秒」。同一分辨率的区间可以不连续，不能重叠，也不能和全时长档混用。不同分辨率互不冲突。
- 例如下列三档合法：720p 的 1–5 秒与 6–10 秒分别按条定价，1080p 则不限时长。若将第二档起点改成 5，两档都包含第 5 秒，导入会报错。这里的 `min_tokens: 0` 是配置必填字段，不代表视频时长。

```json
{
  "platform": "custom", "models": ["example-video"], "billing_mode": "video_per_request",
  "intervals": [
    {"min_tokens": 0, "tier_label": "720p", "start_seconds": 1, "end_seconds": 5, "per_request_price": 0.20},
    {"min_tokens": 0, "tier_label": "720p", "start_seconds": 6, "end_seconds": 10, "per_request_price": 0.35},
    {"min_tokens": 0, "tier_label": "1080p", "per_request_price": 0.50}
  ]
}
```

## 怎么看导入结果

成功响应的 `data` 给出 `added`、`modified`、`removed`（新增、修改、移除）。它们数的是配置项，不是 SQL 行：每个基础开关或设置、功能开关、分组绑定、平台映射源、平台/模型价格或整条统计规则各算一项。一张卡共用在两个模型上，改价可算两项修改。只调整时长端点也计为修改；仅调换同一价格卡内同排序值的视频分段在文件中的先后，不计修改。同一目标未再改动时，原样再次导入得到 `{"added":0,"modified":0,"removed":0}`。

导入先检查整份 JSON 语法，再检查字段、取值和数据库引用。遇到文件错误，看 `reason`、`message` 和 `metadata.path` / `metadata.line`：**行号从 1 起，取自上传原文；数组下标从 0 起**。例如把上例第 8 行的 `discounted_cny` 改为字符串 `"false"`，会指向 `features_config.pricing_currency.custom.discounted_cny` 第 8 行；应改回布尔值 `false`。

| HTTP | 如何处理 |
| --- | --- |
| `400` | `INVALID_PRICING_JSON`：先修语法。字段错误则按路径检查版本、未知或重复键、类型、单位、阶梯范围及目标库引用。 |
| `401` / `403` / `404` | 分别检查认证、管理员权限、URL 中的渠道 ID 是否存在。 |
| `409` | PUT：目标分组已绑定其他渠道，核对归属，不会自动抢占。GET 若返回 `UNSUPPORTED_PRICING_FEATURES`：已有配置中可导出的功能字段不符合 v1，须先修正再导出。 |
| `413` | 文件超过 2 MiB。可去掉无意义的空白后重试；不要把文件拆成多次 PUT，每次都是覆盖。 |

## 失败视频的运营统计

Custom 视频通过用户 API 调用、生成失败且钱包已全额退款时，「运营管理」的用户消费、分组消费和模型消费者均应扣除该笔消费及对应的渠道成本。冲减归属**原请求记账日**，不会在退款日记成新的负消费，也不会再退一次余额。默认的组合分组按实际承接请求的 Custom 账号识别；同一组合分组内的其他平台账号不会被这项规则误冲。

升级时，系统按原扣费及退款凭据核对历史记录。只退款一部分、仅任务失败但没有全额退款凭据，或明细和对应统计凭据都已清理时，不猜算渠道成本。核账时请先核对请求 ID、原记账日以及该请求的全额退款记录，而不是手工重退钱包。
