# 文档索引

> 本目录记录项目的需求、架构、开发过程、问题与知识沉淀。
> 目标：任何人（包括未来的你、面试官、AI 助手）读完这些文档，都能理解项目「做了什么、为什么这么做、踩过哪些坑」。

## 阅读顺序

| 顺序 | 文档 | 解决什么问题 | 适合谁 |
|------|------|--------------|--------|
| 1 | [requirements.md](requirements.md) | 项目做什么、给谁用、有哪些功能、用了什么技术、为什么 | 第一次接触项目的人 |
| 2 | [architecture.md](architecture.md) | 代码怎么分层、目录怎么组织、数据库怎么设计、API 长什么样 | 要读代码/改代码的人 |
| 3 | [development-journal.md](development-journal.md) | 项目做到哪了、每个决策为什么这么定、每次会话做了什么 | 要接着开发的人 |
| 4 | [troubleshooting.md](troubleshooting.md) | 踩过哪些坑、根因是什么、怎么修的 | 遇到类似问题的人 |
| 5 | [interview-notes.md](interview-notes.md) | 开发中沉淀的知识点与面试话术 | 准备面试的人 |
| 6 | [frontend-api-guide.md](frontend-api-guide.md) | 36 个接口怎么调、请求响应长什么样、有哪些坑 | 写前端的人 |
| 7 | [deployment.md](deployment.md) | 怎么部署到服务器、Nginx 怎么配、出问题怎么排查 | 要上线的人 |
| 8 | [monitoring.md](monitoring.md) | 怎么知道服务活着、用户在报错、服务器快撑不住 | 运维/排查问题的人 |

> **只是想跑起来看看**：直接看根目录 [README.md](../README.md) 的「快速开始」。
> **想部署到服务器**：直接看 [deployment.md](deployment.md)。
> **部署后怎么盯**：看 [monitoring.md](monitoring.md)。

## 文档维护约定

- **需求变更** → 更新 `requirements.md`，并在 `development-journal.md` 的决策记录里加一行。
- **架构调整** → 更新 `architecture.md`，并记录原因。
- **每完成一个阶段** → 在 `development-journal.md` 追加会话记录（做了什么、验证结果、待办）。
- **遇到并解决一个非平凡问题** → 追加到 `troubleshooting.md`（现象 / 根因 / 解决 / 教训）。
- **学到可复用的知识点** → 追加到 `interview-notes.md`。

## 文档与代码的一致性

文档描述的是**设计意图**，代码是**当前实现**。若两者不一致，以代码为准，并应立即更新对应文档。
