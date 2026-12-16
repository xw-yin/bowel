<!--
Please read CONTRIBUTING.md first. / 请先阅读 CONTRIBUTING.zh-CN.md。
A pull request that doesn't follow it is usually closed without a detailed review.
不符合贡献规则的 PR 一般会直接关闭，不逐项审查。
-->

## What and why / 改了什么、为什么

<!-- A change to product logic needs an issue agreed beforehand. / 涉及产品逻辑的改动，需要事先在 issue 里达成一致。 -->
Closes #

## What changes for existing users / 对已有用户和设置的影响

<!-- Changed defaults, how saved settings read after the update. Write "None" if nothing changes.
     默认值变化、旧设置更新后怎么理解。没有就写"无"。 -->

## Where it applies / 覆盖范围

- [ ] Desktop / 桌面
- [ ] Android
- [ ] MCP
- [ ] CLI / TUI
- [ ] Backup and import / 备份与导入

<!-- For each one left unticked that the change could affect, say why. / 可能受影响却没勾的，说明原因。 -->

## Tests / 测试

<!-- The commands you ran and their results. Name any failure and say whether it also fails on main.
     跑了哪些命令、结果如何。有失败的写出名字，并说明 main 上是否也失败。 -->

```
CGO_ENABLED=0 go test ./...
```

## Made with / 生成方式

<!-- Written by hand, or the AI tool and model, e.g. Claude Code with Claude Opus 5.5.
     手写，或用的 AI 工具和模型，例如 Claude Code + Claude Opus 5.5。 -->

## Screenshots / 截图

<!-- Before and after, on each platform the change touches. / 改动前后，每个涉及的平台。 -->

## Checklist / 自查

- [ ] One change only; every file in `git diff origin/main --stat` is explained above. / 只做一件事，diff 里每个文件上面都有解释。
- [ ] Rebased on `main`, no conflicts. / 已 rebase 到 main，无冲突。
- [ ] Any change to product logic has an agreed issue. / 涉及产品逻辑的改动，已有达成一致的 issue。
